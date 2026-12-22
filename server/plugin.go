package main

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"sync/atomic"

	"github.com/debman/mattermost-finglish/internal/finglish"
	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
)

const (
	botUsername  = "finglish-transliterator"
	defaultEmoji = "globe_with_meridians"
)

type configuration struct {
	TargetUserID            string
	ChannelID               string
	TriggerEmoji            string
	AllAuthors              bool
	AllChannels             bool
	AllowPublicChannels     bool
	AllowPrivateChannels    bool
	AllowDirectMessages     bool
	AllowGroupMessages      bool
	TranslatorMode          string
	APIEndpoint             string
	APIAllowPublicChannels  bool
	APIAllowPrivateChannels bool
	APIAllowDirectMessages  bool
	APIAllowGroupMessages   bool
	AllowInsecureHTTP       bool
	remote                  translatorAPI
}

type translatorAPI interface {
	Translate(context.Context, string) (string, error)
}

func defaultConfiguration() configuration {
	return configuration{
		AllAuthors: true, AllChannels: true, TriggerEmoji: defaultEmoji,
		AllowPublicChannels: true, AllowPrivateChannels: true,
		AllowDirectMessages: true, AllowGroupMessages: true,
		TranslatorMode: "builtin", APIEndpoint: finglish.DefaultAPIEndpoint,
		APIAllowPublicChannels: true, APIAllowPrivateChannels: true,
	}
}

func (c configuration) allowsChannelType(channelType model.ChannelType) bool {
	switch channelType {
	case model.ChannelTypeOpen:
		return c.AllowPublicChannels
	case model.ChannelTypePrivate:
		return c.AllowPrivateChannels
	case model.ChannelTypeDirect:
		return c.AllowDirectMessages
	case model.ChannelTypeGroup:
		return c.AllowGroupMessages
	default:
		return false
	}
}

type Plugin struct {
	plugin.MattermostPlugin
	config atomic.Pointer[configuration]
	botID  string
}

var (
	mattermostID = regexp.MustCompile("^[a-z0-9]{26}$")
	emojiName    = regexp.MustCompile("^[a-z0-9_+-]{1,64}$")
)

func normalizeEmoji(raw string) string {
	value := strings.ToLower(strings.TrimSpace(raw))
	switch value {
	case "", "🌐", "🌐\ufe0f", "u+1f310":
		return defaultEmoji
	}
	if strings.HasPrefix(value, ":") && strings.HasSuffix(value, ":") && len(value) >= 2 {
		value = value[1 : len(value)-1]
	}
	if !emojiName.MatchString(value) {
		return ""
	}
	return value
}

func (p *Plugin) OnConfigurationChange() error {
	cfg := defaultConfiguration()
	if err := p.API.LoadPluginConfiguration(&cfg); err != nil {
		return fmt.Errorf("load Finglish configuration: %w", err)
	}
	cfg.TargetUserID = strings.TrimSpace(cfg.TargetUserID)
	cfg.ChannelID = strings.TrimSpace(cfg.ChannelID)
	cfg.TriggerEmoji = normalizeEmoji(cfg.TriggerEmoji)
	if cfg.TranslatorMode == "api" {
		api, err := finglish.NewRemote(cfg.APIEndpoint, cfg.AllowInsecureHTTP)
		if err != nil {
			p.API.LogWarn("Finglish API is inactive: " + err.Error() + "; local conversion remains enabled")
		} else {
			cfg.remote = api
		}
	}
	p.config.Store(&cfg)
	if (!cfg.AllAuthors && cfg.TargetUserID != "" && !mattermostID.MatchString(cfg.TargetUserID)) ||
		(!cfg.AllChannels && cfg.ChannelID != "" && !mattermostID.MatchString(cfg.ChannelID)) {
		p.API.LogWarn("Finglish is idle: use 26-character user and channel IDs")
	}
	if cfg.TriggerEmoji == "" {
		p.API.LogWarn("Finglish is idle: Trigger Emoji must be a Mattermost emoji name")
	}
	return nil
}

// apiDecision reports why a selected API won't receive this message.
// Built-in mode returns no notice, preserving its original quiet behavior.
func (c configuration) apiDecision(kind model.ChannelType, text string) (bool, string) {
	if c.TranslatorMode != "api" {
		return false, ""
	}
	switch kind {
	case model.ChannelTypeOpen:
		if !c.APIAllowPublicChannels {
			return false, "The external API is turned off for public channels."
		}
	case model.ChannelTypePrivate:
		if !c.APIAllowPrivateChannels {
			return false, "The external API is turned off for private channels."
		}
	case model.ChannelTypeDirect:
		if !c.APIAllowDirectMessages {
			return false, "The external API is turned off for direct messages."
		}
	case model.ChannelTypeGroup:
		if !c.APIAllowGroupMessages {
			return false, "The external API is turned off for group messages."
		}
	default:
		return false, ""
	}
	if _, eligible := finglish.RemoteInput(text); !eligible {
		return false, "The external API was skipped because this message isn't supported plain text."
	}
	if c.remote == nil {
		return false, "The external API isn't configured. Ask a Mattermost admin to check the Finglish settings."
	}
	return true, ""
}

func (p *Plugin) OnActivate() error {
	if err := p.OnConfigurationChange(); err != nil {
		return err
	}
	id, err := p.API.EnsureBotUser(&model.Bot{
		Username:    botUsername,
		DisplayName: "Finglish Transliterator",
		Description: "Posts Persian-script copies of opted-in Finglish messages when a reader reacts.",
	})
	if err != nil {
		return fmt.Errorf("set up Finglish bot: %w", err)
	}
	p.botID = id
	return nil
}

func (p *Plugin) ReactionHasBeenAdded(_ *plugin.Context, reaction *model.Reaction) {
	cfg := p.config.Load()
	if cfg == nil || p.botID == "" || reaction == nil ||
		cfg.TriggerEmoji == "" || reaction.EmojiName != cfg.TriggerEmoji ||
		reaction.UserId == "" || reaction.UserId == p.botID ||
		(!cfg.AllAuthors && !mattermostID.MatchString(cfg.TargetUserID)) ||
		(!cfg.AllChannels && (!mattermostID.MatchString(cfg.ChannelID) ||
			(reaction.ChannelId != "" && reaction.ChannelId != cfg.ChannelID))) ||
		!mattermostID.MatchString(reaction.PostId) {
		return
	}

	post, err := p.API.GetPost(reaction.PostId)
	if err != nil || post == nil || post.Id != reaction.PostId || post.DeleteAt != 0 ||
		post.Type != "" || post.UserId == p.botID ||
		(!cfg.AllAuthors && post.UserId != cfg.TargetUserID) ||
		(!cfg.AllChannels && post.ChannelId != cfg.ChannelID) {
		return
	}
	if !p.API.HasPermissionToChannel(reaction.UserId, post.ChannelId, model.PermissionReadChannel) {
		return
	}
	channel, err := p.API.GetChannel(post.ChannelId)
	if err != nil || channel == nil || channel.DeleteAt != 0 {
		return
	}
	if !cfg.allowsChannelType(channel.Type) {
		return
	}
	// In a one-to-one conversation with the bot, the other participant
	// must be able to request conversion of their own message.
	if reaction.UserId == post.UserId && channel.Type != model.ChannelTypeDirect {
		return
	}
	if member, err := p.API.GetChannelMember(post.ChannelId, p.botID); err != nil || member == nil {
		if !cfg.AllChannels {
			p.API.LogWarn("Finglish bot is not a member of the configured channel")
		}
		return
	}
	out, ok := finglish.Convert(post.Message)
	useAPI, notice := cfg.apiDecision(channel.Type, post.Message)
	if !ok && !useAPI && notice == "" {
		return
	}

	// The KV claim survives concurrent reactions, cluster nodes and restarts.
	// Release only on a known CreatePost error so a fresh reaction can retry.
	key := "converted_" + post.Id
	marker := []byte("1")
	claimed, err := p.API.KVCompareAndSet(key, nil, marker)
	if err != nil {
		p.API.LogWarn("Finglish could not claim the source post", "source_post_id", post.Id, "error_id", err.Id)
		return
	}
	if !claimed {
		return
	}
	release := func() {
		if _, releaseErr := p.API.KVCompareAndDelete(key, marker); releaseErr != nil {
			p.API.LogWarn("Finglish could not release the source post claim", "source_post_id", post.Id, "error_id", releaseErr.Id)
		}
	}
	if useAPI {
		if translated, err := cfg.remote.Translate(context.Background(), post.Message); err == nil {
			out, ok = translated, true
		} else {
			notice = "The external API couldn't convert this message."
			p.API.LogWarn("Finglish API conversion failed; using built-in conversion")
		}
	}

	var message string
	if ok {
		message = "نسخهٔ فارسی:\n\n" + finglish.QuietMentions(out)
		if notice != "" {
			message += "\n\n_" + notice + " Used the built-in translator._"
		}
	} else {
		message = notice + " The built-in translator didn't recognize any convertible text."
	}
	rootID := post.RootId
	if rootID == "" {
		rootID = post.Id
	} else if link := p.permalink(channel.TeamId, post.Id); link != "" {
		message += "\n\n[پیام اصلی](<" + link + ">)"
	}

	_, err = p.API.CreatePost(&model.Post{
		UserId: p.botID, ChannelId: post.ChannelId, RootId: rootID, Message: message,
	})
	if err != nil {
		p.API.LogWarn("Finglish could not post the conversion", "source_post_id", post.Id, "error_id", err.Id)
		release()
	}
}

func (p *Plugin) permalink(teamID, postID string) string {
	prefix := "_redirect"
	if teamID != "" {
		team, err := p.API.GetTeam(teamID)
		if err != nil || team == nil || team.Name == "" {
			return ""
		}
		prefix = team.Name
	}
	u := &url.URL{}
	if config := p.API.GetConfig(); config != nil && config.ServiceSettings.SiteURL != nil {
		candidate, err := url.Parse(*config.ServiceSettings.SiteURL)
		if err == nil && candidate.Host != "" && (candidate.Scheme == "https" || candidate.Scheme == "http") {
			u.Scheme, u.Host, u.Path = candidate.Scheme, candidate.Host, candidate.Path
		}
	}
	u.Path = strings.TrimRight(u.Path, "/") + "/" + prefix + "/pl/" + postID
	return u.String()
}

func main() {
	plugin.ClientMain(&Plugin{})
}
