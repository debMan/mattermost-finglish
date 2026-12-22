package finglish

import (
	"context"
	"io"
	"net/http"
	"net/netip"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestRemoteProviderFormAndHTML(t *testing.T) {
	r, err := NewRemote(DefaultAPIEndpoint, true)
	if err != nil {
		t.Fatal(err)
	}
	r.client.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.Method != "POST" || req.URL.Query().Get("lang") != "fa" || req.Header.Get("Cookie") != "" || req.Header.Get("Authorization") != "" {
			t.Fatal("unexpected API request")
		}
		if err := req.ParseForm(); err != nil {
			t.Fatal(err)
		}
		if req.PostForm.Get("pinglish") != "Hatta behtarin boodan kafi nist!!" || req.PostForm.Get("action") != "convert" || len(req.PostForm) != 2 {
			t.Fatal("wrong form or extra metadata")
		}
		src := `<a id="word0" onclick="ignored()">حتی</a> <a id="word1">بهترین</a> <a id="word2">بودن</a> <a id="word3">کافی</a> <a id="word4">نیست</a>! !`
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/html; charset=utf-8"}}, Body: io.NopCloser(strings.NewReader(src))}, nil
	})
	out, err := r.Translate(context.Background(), "Hatta behtarin boodan kafi nist!!")
	if err != nil || out != "حتی بهترین بودن کافی نیست! !" {
		t.Fatalf("got %q, err=%v", out, err)
	}
}

func TestRejectRemoteResponse(t *testing.T) {
	for name, body := range map[string]string{
		"unexpected HTML": `<p>سلام</p>`,
		"error page":      `<html><body>خطا</body></html>`,
		"nested markup":   `<a id="word0"><b>سلام</b></a>`,
		"external link":   `<a id="word0">سلام</a> https://remote.example/`,
		"no Persian":      "Internal error",
		"too long":        strings.Repeat("سلام ", maxAPIResponseBytes),
	} {
		t.Run(name, func(t *testing.T) {
			r, err := NewRemote("https://example.com/convert", false)
			if err != nil {
				t.Fatal(err)
			}
			r.client.Transport = roundTripFunc(func(_ *http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/html"}}, Body: io.NopCloser(strings.NewReader(body))}, nil
			})
			if _, err = r.Translate(context.Background(), "salam"); err == nil {
				t.Fatal("invalid response accepted")
			}
		})
	}
}

func TestRemoteConfigAndInput(t *testing.T) {
	for _, endpoint := range []string{"http://example.com/convert", "https://localhost/", "https://10.0.0.1/", "https://127.0.0.1/", "https://[::1]/", "https://person:pass@example.com/", "https://example.com:444/"} {
		if _, err := NewRemote(endpoint, false); err == nil {
			t.Errorf("accepted %s", endpoint)
		}
	}
	for _, target := range []string{"100.64.0.1", "169.254.169.254", "::ffff:127.0.0.1", "fc00::1", "192.0.2.5"} {
		if publicIP(netip.MustParseAddr(target)) {
			t.Errorf("accepted %s", target)
		}
	}
	for _, text := range []string{"salam @alice", "salam name@example.com", "salam example.com", "salam https://example.com", "salam `code`"} {
		if _, ok := RemoteInput(text); ok {
			t.Errorf("accepted protected text %q", text)
		}
	}
	if _, ok := RemoteInput("Salam, khoobi?"); !ok {
		t.Fatal("simple text rejected")
	}
}

func TestEmbeddedDictionary(t *testing.T) {
	if len(upstreamWords) < 650 {
		t.Fatalf("only %d dictionary entries", len(upstreamWords))
	}
	for in, want := range map[string]string{"acemoon": "آسمون", "Salam acemoon https://example.com": "سلام آسمون https://example.com", "khoobi": "خوبی"} {
		if converted, ok := Convert(in); !ok || converted != want {
			t.Errorf("%q => %q, want %q", in, converted, want)
		}
	}
}
