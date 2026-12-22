package main

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
)

const (
	userID    = "aaaaaaaaaaaaaaaaaaaaaaaaaa"
	channelID = "bbbbbbbbbbbbbbbbbbbbbbbbbb"
	botID     = "cccccccccccccccccccccccccc"
	readerID  = "dddddddddddddddddddddddddd"
	postID    = "eeeeeeeeeeeeeeeeeeeeeeeeee"
	replyID   = "ffffffffffffffffffffffffff"
)

type testAPI struct {
	plugin.API
	cfg        configuration
	channel    *model.Channel
	member     bool
	readAccess bool
	failCreate bool
	input      *model.Post
	mu         sync.Mutex
	claims     map[string][]byte
	posts      []*model.Post
}

func setup() (*Plugin, *testAPI) {
	api := &testAPI{
		cfg:     configuration{TargetUserID: userID, ChannelID: channelID, AllowPublicChannels: true, AllowPrivateChannels: true, AllowDirectMessages: true, AllowGroupMessages: true},
		channel: &model.Channel{Type: model.ChannelTypeOpen, TeamId: "team-for-fixture"},
		member:  true, readAccess: true,
		input:  &model.Post{Id: postID, ChannelId: channelID, UserId: userID, Message: "Salam @here"},
		claims: make(map[string][]byte),
	}
	p := &Plugin{}
	p.API = api
	return p, api
}

func (a *testAPI) LoadPluginConfiguration(dst any) error                 { *dst.(*configuration) = a.cfg; return nil }
func (a *testAPI) EnsureBotUser(_ *model.Bot) (string, error)            { return botID, nil }
func (a *testAPI) GetPost(_ string) (*model.Post, *model.AppError)       { return a.input, nil }
func (a *testAPI) GetChannel(_ string) (*model.Channel, *model.AppError) { return a.channel, nil }
func (a *testAPI) GetTeam(_ string) (*model.Team, *model.AppError) {
	return &model.Team{Name: "demo"}, nil
}
func (a *testAPI) GetConfig() *model.Config {
	s := "https://chat.example.test/mm"
	c := &model.Config{}
	c.ServiceSettings.SiteURL = &s
	return c
}
func (a *testAPI) HasPermissionToChannel(_, _ string, _ *model.Permission) bool { return a.readAccess }
func (a *testAPI) GetChannelMember(_, _ string) (*model.ChannelMember, *model.AppError) {
	if !a.member {
		return nil, nil
	}
	return &model.ChannelMember{}, nil
}
func (a *testAPI) CreatePost(p *model.Post) (*model.Post, *model.AppError) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.failCreate {
		return nil, &model.AppError{Id: "test_error"}
	}
	a.posts = append(a.posts, p)
	return p, nil
}
func (a *testAPI) KVCompareAndSet(key string, old, next []byte) (bool, *model.AppError) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !bytes.Equal(a.claims[key], old) {
		return false, nil
	}
	a.claims[key] = next
	return true, nil
}
func (a *testAPI) KVCompareAndDelete(key string, old []byte) (bool, *model.AppError) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if !bytes.Equal(a.claims[key], old) {
		return false, nil
	}
	delete(a.claims, key)
	return true, nil
}
func (a *testAPI) LogWarn(_ string, _ ...any) {}
func newReaction(emoji string) *model.Reaction {
	return &model.Reaction{EmojiName: emoji, PostId: postID, UserId: readerID}
}

func TestNormalizeEmoji(t *testing.T) {
	for in, want := range map[string]string{"": defaultEmoji, "🌐": defaultEmoji, "U+1F310": defaultEmoji, " :Eyes: ": "eyes", "+1": "+1", "🌎": "", "!!": "", ":": ""} {
		if got := normalizeEmoji(in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

func TestReactionCreatesOneReplyAcrossConcurrentReaders(t *testing.T) {
	p, api := setup()
	if err := p.OnActivate(); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 12 {
		wg.Add(1)
		go func() { defer wg.Done(); p.ReactionHasBeenAdded(&plugin.Context{}, newReaction(defaultEmoji)) }()
	}
	wg.Wait()
	if len(api.posts) != 1 {
		t.Fatalf("got %d replies, want one", len(api.posts))
	}
	got := api.posts[0]
	if got.UserId != botID || got.ChannelId != channelID || got.RootId != postID || got.Message != "نسخهٔ فارسی:\n\nسلام @\u200bhere" || api.input.Message != "Salam @here" {
		t.Fatalf("unexpected reply: %+v", got)
	}
	restarted := &Plugin{}
	restarted.API = api
	if err := restarted.OnActivate(); err != nil {
		t.Fatal(err)
	}
	restarted.ReactionHasBeenAdded(&plugin.Context{}, newReaction(defaultEmoji))
	if len(api.posts) != 1 {
		t.Fatal("duplicate reply after plugin restart")
	}
}

func TestDifferentEmojiInExistingThreadAndRetry(t *testing.T) {
	p, api := setup()
	if err := p.OnActivate(); err != nil {
		t.Fatal(err)
	}
	api.cfg.TriggerEmoji = ":eyes:"
	if err := p.OnConfigurationChange(); err != nil {
		t.Fatal(err)
	}
	api.channel.Type = model.ChannelTypePrivate
	api.input.RootId = replyID
	p.ReactionHasBeenAdded(&plugin.Context{}, newReaction(defaultEmoji))
	if len(api.posts) != 0 {
		t.Fatal("default emoji should no longer match")
	}
	api.failCreate = true
	p.ReactionHasBeenAdded(&plugin.Context{}, newReaction("eyes"))
	if len(api.claims) != 0 {
		t.Fatal("failed post should release the claim")
	}
	api.failCreate = false
	p.ReactionHasBeenAdded(&plugin.Context{}, newReaction("eyes"))
	want := "نسخهٔ فارسی:\n\nسلام @\u200bhere\n\n[پیام اصلی](<https://chat.example.test/mm/demo/pl/" + postID + ">)"
	if len(api.posts) != 1 || api.posts[0].RootId != replyID || api.posts[0].Message != want {
		t.Fatal("no retry in correct thread with the exact source link")
	}
}

func TestReactionScope(t *testing.T) {
	cases := map[string]func(*testAPI, *model.Reaction){
		"wrong emoji":          func(_ *testAPI, r *model.Reaction) { r.EmojiName = "earth_americas" },
		"sender":               func(_ *testAPI, r *model.Reaction) { r.UserId = userID },
		"bot":                  func(_ *testAPI, r *model.Reaction) { r.UserId = botID },
		"wrong user":           func(a *testAPI, _ *model.Reaction) { a.input.UserId = readerID },
		"wrong channel":        func(a *testAPI, _ *model.Reaction) { a.input.ChannelId = readerID },
		"system":               func(a *testAPI, _ *model.Reaction) { a.input.Type = "system_join_channel" },
		"deleted":              func(a *testAPI, _ *model.Reaction) { a.input.DeleteAt = 1 },
		"DM without bot":       func(a *testAPI, _ *model.Reaction) { a.channel.Type = model.ChannelTypeDirect; a.member = false },
		"group without bot":    func(a *testAPI, _ *model.Reaction) { a.channel.Type = model.ChannelTypeGroup; a.member = false },
		"no membership":        func(a *testAPI, _ *model.Reaction) { a.member = false },
		"no reader access":     func(a *testAPI, _ *model.Reaction) { a.readAccess = false },
		"no match":             func(a *testAPI, _ *model.Reaction) { a.input.Message = "check Kubernetes" },
		"disabled":             func(a *testAPI, _ *model.Reaction) { a.cfg.TargetUserID = "" },
		"invalid emoji config": func(a *testAPI, _ *model.Reaction) { a.cfg.TriggerEmoji = "🌎" },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			p, a := setup()
			r := newReaction(defaultEmoji)
			change(a, r)
			if err := p.OnActivate(); err != nil {
				t.Fatal(err)
			}
			p.ReactionHasBeenAdded(&plugin.Context{}, r)
			if len(a.posts) != 0 || len(a.claims) != 0 {
				t.Fatal("unexpected reply or claim")
			}
		})
	}
}

func TestGlobalScopeDefaultsAndPerTypeSettings(t *testing.T) {
	type channelCase struct {
		kind    model.ChannelType
		disable func(*configuration)
		self    bool
	}
	cases := map[string]channelCase{
		"public":        {model.ChannelTypeOpen, func(c *configuration) { c.AllowPublicChannels = false }, false},
		"private":       {model.ChannelTypePrivate, func(c *configuration) { c.AllowPrivateChannels = false }, false},
		"bot DM":        {model.ChannelTypeDirect, func(c *configuration) { c.AllowDirectMessages = false }, true},
		"group message": {model.ChannelTypeGroup, func(c *configuration) { c.AllowGroupMessages = false }, false},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			for _, verdict := range []string{"by default", "type disabled", "bot removed", "reader unauthorized", "author scoped", "channel scoped"} {
				t.Run(verdict, func(t *testing.T) {
					p, a := setup()
					a.cfg = defaultConfiguration()
					a.channel.Type = tc.kind
					a.input.UserId = "gggggggggggggggggggggggggg"
					a.input.ChannelId = "hhhhhhhhhhhhhhhhhhhhhhhhhh"
					r := newReaction(defaultEmoji)
					if tc.self {
						r.UserId = a.input.UserId
					}
					switch verdict {
					case "type disabled":
						tc.disable(&a.cfg)
					case "bot removed":
						a.member = false
					case "reader unauthorized":
						a.readAccess = false
					case "author scoped":
						a.cfg.AllAuthors, a.cfg.TargetUserID = false, userID
					case "channel scoped":
						a.cfg.AllChannels, a.cfg.ChannelID = false, channelID
					}
					if err := p.OnActivate(); err != nil {
						t.Fatal(err)
					}
					p.ReactionHasBeenAdded(&plugin.Context{}, r)
					if verdict == "by default" {
						if len(a.posts) != 1 || a.posts[0].ChannelId != a.input.ChannelId || a.posts[0].RootId != a.input.Id {
							t.Fatal("default behavior must post only within the source conversation")
						}
					} else if len(a.posts) != 0 || len(a.claims) != 0 {
						t.Fatal("ineligible message generated a reply or deduplication claim")
					}
				})
			}
		})
	}
}

func TestConfigurationReloadDisablesPrivateChannel(t *testing.T) {
	p, a := setup()
	a.cfg = defaultConfiguration()
	a.channel.Type = model.ChannelTypePrivate
	if err := p.OnActivate(); err != nil {
		t.Fatal(err)
	}
	a.cfg.AllowPrivateChannels = false
	if err := p.OnConfigurationChange(); err != nil {
		t.Fatal(err)
	}
	p.ReactionHasBeenAdded(&plugin.Context{}, newReaction(defaultEmoji))
	if len(a.posts) != 0 {
		t.Fatal("changed setting did not take effect")
	}
}

type mockTranslator struct {
	text  string
	err   error
	calls int
}

func (m *mockTranslator) Translate(_ context.Context, _ string) (string, error) {
	m.calls++
	return m.text, m.err
}

func TestDefaultAPIScopeAndHTTPOptIn(t *testing.T) {
	p, a := setup()
	a.cfg = defaultConfiguration()
	a.cfg.APIEndpoint = "https://example.com/convert"
	if err := p.OnActivate(); err != nil {
		t.Fatal(err)
	}
	if use, note := p.config.Load().apiDecision(model.ChannelTypeOpen, "salam"); use || note != "" {
		t.Fatal("default must remain local without a notice")
	}
	a.cfg.TranslatorMode = "api"
	if err := p.OnConfigurationChange(); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []model.ChannelType{model.ChannelTypeOpen, model.ChannelTypePrivate} {
		if use, note := p.config.Load().apiDecision(kind, "salam"); !use || note != "" {
			t.Errorf("%s should use API by default", kind)
		}
	}
	for _, kind := range []model.ChannelType{model.ChannelTypeDirect, model.ChannelTypeGroup} {
		if use, note := p.config.Load().apiDecision(kind, "salam"); use || note == "" {
			t.Errorf("%s should default to local with a notice", kind)
		}
	}
	a.cfg.APIAllowGroupMessages = true
	a.cfg.APIAllowDirectMessages = true
	a.cfg.APIAllowPrivateChannels = false
	if err := p.OnConfigurationChange(); err != nil {
		t.Fatal(err)
	}
	for _, kind := range []model.ChannelType{model.ChannelTypeDirect, model.ChannelTypeGroup} {
		if use, _ := p.config.Load().apiDecision(kind, "salam"); !use {
			t.Errorf("explicit %s opt-in ignored", kind)
		}
	}
	if use, _ := p.config.Load().apiDecision(model.ChannelTypePrivate, "salam"); use {
		t.Fatal("private opt-out ignored")
	}
	a.cfg.APIEndpoint = "http://example.com/convert"
	if err := p.OnConfigurationChange(); err != nil {
		t.Fatal(err)
	}
	if use, _ := p.config.Load().apiDecision(model.ChannelTypeOpen, "salam"); use {
		t.Fatal("HTTP enabled without opt-in")
	}
	a.cfg.AllowInsecureHTTP = true
	if err := p.OnConfigurationChange(); err != nil {
		t.Fatal(err)
	}
	if use, _ := p.config.Load().apiDecision(model.ChannelTypeOpen, "salam"); !use {
		t.Fatal("explicit HTTP opt-in ignored")
	}
}

func TestAPIRepliesAreUsefulAndDeduplicated(t *testing.T) {
	cases := []struct {
		name, input    string
		kind           model.ChannelType
		optIn, fail    bool
		calls          int
		expect, forbid string
	}{
		{"group excluded with local result", "salam", model.ChannelTypeGroup, false, false, 0, "turned off for group messages.", "couldn't convert"},
		{"group excluded without local result", "zzzzq", model.ChannelTypeGroup, false, false, 0, "didn't recognize any convertible text", "Used the built-in"},
		{"direct excluded", "salam", model.ChannelTypeDirect, false, false, 0, "turned off for direct messages.", "couldn't convert"},
		{"public API failure with result", "salam", model.ChannelTypeOpen, false, true, 1, "Used the built-in translator.", "پاسخ خارجی"},
		{"public API failure without result", "zzzzq", model.ChannelTypeOpen, false, true, 1, "didn't recognize any convertible text", "پاسخ خارجی"},
		{"private API success", "salam", model.ChannelTypePrivate, false, false, 1, "پاسخ خارجی", "Used the built-in"},
		{"group API opt-in", "salam", model.ChannelTypeGroup, true, false, 1, "پاسخ خارجی", "turned off"},
		{"protected text", "salam @reader", model.ChannelTypeOpen, false, false, 0, "isn't supported plain text", "پاسخ خارجی"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p, a := setup()
			a.cfg = defaultConfiguration()
			a.cfg.TranslatorMode = "api"
			a.cfg.APIEndpoint = "https://example.com/convert"
			a.cfg.APIAllowGroupMessages = tc.optIn
			a.channel.Type = tc.kind
			a.input.Message = tc.input
			if err := p.OnActivate(); err != nil {
				t.Fatal(err)
			}
			cfg := *p.config.Load()
			mock := &mockTranslator{text: "پاسخ خارجی"}
			if tc.fail {
				mock.err = errors.New("timeout with private details")
			}
			cfg.remote = mock
			p.config.Store(&cfg)
			for range 2 {
				p.ReactionHasBeenAdded(&plugin.Context{}, newReaction(defaultEmoji))
			}
			if mock.calls != tc.calls || len(a.posts) != 1 {
				t.Fatalf("got %d calls and %d replies", mock.calls, len(a.posts))
			}
			out := a.posts[0]
			if out.ChannelId != channelID || out.RootId != postID || !strings.Contains(out.Message, tc.expect) ||
				strings.Contains(out.Message, tc.forbid) || strings.Contains(out.Message, "private details") {
				t.Fatalf("unexpected reply: %q", out.Message)
			}
		})
	}
}
