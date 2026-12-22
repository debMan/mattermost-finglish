package finglish

import (
	"context"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

const DefaultAPIEndpoint = "http://syavash.com/portal/modules/pinglish2farsi/convertor.php?lang=fa"

const maxAPIResponseBytes = 32 * 1024

var (
	errRemote       = errors.New("invalid or unavailable transliteration response")
	sensitiveTokens = regexp.MustCompile("(?i)(?:[a-z][a-z0-9+.-]*://|www\\.|@|(?:[a-z0-9-]+\\.)+[a-z]{2,})")
	apiWordID       = regexp.MustCompile("^word[0-9]+$")
	markdownEscape  = strings.NewReplacer(
		"\\", "\\\\", "*", "\\*", "_", "\\_", "~", "\\~", "#", "\\#",
		"[", "\\[", "]", "\\]", "(", "\\(", ")", "\\)", "`", "\\`", "|", "\\|",
	)
	nonPublicNetworks = []netip.Prefix{
		netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"),
		netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"),
		netip.MustParsePrefix("198.18.0.0/15"), netip.MustParsePrefix("198.51.100.0/24"),
		netip.MustParsePrefix("203.0.113.0/24"), netip.MustParsePrefix("240.0.0.0/4"),
		netip.MustParsePrefix("64:ff9b::/96"), netip.MustParsePrefix("64:ff9b:1::/48"),
		netip.MustParsePrefix("100::/64"), netip.MustParsePrefix("2001::/23"),
		netip.MustParsePrefix("2001:db8::/32"), netip.MustParsePrefix("2002::/16"),
	}
)

type Remote struct {
	endpoint string
	client   *http.Client
	slots    chan struct{}
}

// NewRemote configures a Syavash-compatible form API. Network access occurs
// only when Translate is called, not when settings are saved.
func NewRemote(endpoint string, allowHTTP bool) (*Remote, error) {
	u, err := url.Parse(strings.TrimSpace(endpoint))
	if err != nil || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
		return nil, errors.New("use an API URL without credentials or a fragment")
	}
	if u.Scheme != "https" && !(u.Scheme == "http" && allowHTTP) {
		return nil, errors.New("HTTPS required unless Allow insecure HTTP is enabled")
	}
	expectedPort := "443"
	if u.Scheme == "http" {
		expectedPort = "80"
	}
	if u.Port() != "" && u.Port() != expectedPort {
		return nil, errors.New("only the standard HTTP and HTTPS ports are supported")
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if ip, err := netip.ParseAddr(host); err == nil {
		if !publicIP(ip) {
			return nil, errors.New("API URL must resolve to a public address")
		}
	} else if !strings.Contains(host, ".") || strings.HasSuffix(host, ".local") || strings.HasSuffix(host, ".localhost") {
		return nil, errors.New("API URL must use a public hostname")
	}
	query := u.Query()
	if !query.Has("lang") {
		query.Set("lang", "fa")
		u.RawQuery = query.Encode()
	}
	return &Remote{
		endpoint: u.String(),
		slots:    make(chan struct{}, 4),
		client: &http.Client{
			Timeout: 4 * time.Second,
			Transport: &http.Transport{
				DialContext:            dialPublic,
				DisableKeepAlives:      true,
				MaxResponseHeaderBytes: 16 * 1024,
				TLSHandshakeTimeout:    3 * time.Second,
			},
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse },
		},
	}, nil
}

func publicIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	if ip.Zone() != "" || !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
		return false
	}
	for _, p := range nonPublicNetworks {
		if p.Contains(ip) {
			return false
		}
	}
	return true
}

func dialPublic(ctx context.Context, network, address string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		return nil, errRemote
	}
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return nil, errRemote
	}
	dialer := net.Dialer{Timeout: 2 * time.Second}
	for _, ip := range ips {
		if !publicIP(ip) {
			continue
		}
		conn, err := dialer.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
		if err == nil {
			return conn, nil
		}
	}
	return nil, errRemote
}

// RemoteInput avoids sending URLs, emails, mentions, or common markup to an
// external provider. The result may still contain sensitive plain text.
func RemoteInput(message string) (string, bool) {
	body, ok := cleanInput(message)
	return body, ok && !sensitiveTokens.MatchString(body) && !strings.ContainsAny(body, "<>")
}

func (r *Remote) Translate(ctx context.Context, message string) (string, error) {
	text, ok := RemoteInput(message)
	if !ok {
		return "", errRemote
	}
	select {
	case r.slots <- struct{}{}:
		defer func() { <-r.slots }()
	default:
		return "", errRemote
	}
	form := url.Values{"pinglish": {text}, "action": {"convert"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return "", errRemote
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "text/plain, text/html")
	req.Header.Set("User-Agent", "Mattermost-Finglish/0.4")
	res, err := r.client.Do(req)
	if err != nil {
		return "", errRemote
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", errRemote
	}
	content, err := io.ReadAll(io.LimitReader(res.Body, maxAPIResponseBytes+1))
	if err != nil || len(content) > maxAPIResponseBytes || !utf8.Valid(content) {
		return "", errRemote
	}
	kind, _, _ := mime.ParseMediaType(res.Header.Get("Content-Type"))
	out := strings.TrimSpace(string(content))
	switch kind {
	case "text/plain":
	case "text/html":
		out, err = apiHTMLText(out)
		if err != nil {
			return "", errRemote
		}
	default:
		return "", errRemote
	}
	if len(out) == 0 || utf8.RuneCountInString(out) > MaxMessageRunes || sensitiveTokens.MatchString(out) ||
		strings.ContainsAny(out, "<>") || !strings.ContainsFunc(out, func(c rune) bool {
		return unicode.In(c, unicode.Arabic) && unicode.IsLetter(c)
	}) {
		return "", errRemote
	}
	return markdownEscape.Replace(out), nil
}

// Syavash sends text and word-numbered anchors. Accept only that fragment
// shape. Discard attributes and never emit HTML, scripts, or external links.
func apiHTMLText(fragment string) (string, error) {
	contextNode := &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div}
	nodes, err := html.ParseFragment(strings.NewReader(fragment), contextNode)
	if err != nil {
		return "", errRemote
	}
	var out strings.Builder
	words := 0
	for _, n := range nodes {
		switch {
		case n.Type == html.TextNode:
			out.WriteString(n.Data)
		case n.Type == html.ElementNode && n.DataAtom == atom.A:
			validID := false
			for _, a := range n.Attr {
				if a.Key == "id" && apiWordID.MatchString(a.Val) {
					validID = true
				}
			}
			if !validID {
				return "", errRemote
			}
			words++
			for child := n.FirstChild; child != nil; child = child.NextSibling {
				if child.Type != html.TextNode {
					return "", errRemote
				}
				out.WriteString(child.Data)
			}
		default:
			return "", errRemote
		}
	}
	if words == 0 {
		return "", errRemote
	}
	return strings.TrimSpace(out.String()), nil
}
