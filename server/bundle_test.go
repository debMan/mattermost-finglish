package main

import (
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mattermost/mattermost/server/public/model"
	"github.com/mattermost/mattermost/server/public/plugin"
	"github.com/mattermost/mattermost/server/public/shared/mlog"
)

type bundleAPI struct {
	*testAPI
	output chan *model.Post
}

func (a *bundleAPI) LoadPluginConfiguration(dst any) error {
	*dst.(*any) = a.cfg
	return nil
}

func (a *bundleAPI) CreatePost(p *model.Post) (*model.Post, *model.AppError) {
	a.output <- p
	return p, nil
}

type bundleDriver struct{ plugin.AppDriver }

func (d bundleDriver) ShutdownConns(_ string) {}

func TestBundleRPC(t *testing.T) {
	dir := os.Getenv("FINGLISH_SMOKE_BUNDLE_DIR")
	if dir == "" {
		t.Skip("use make smoke on Linux to exercise the bundled executable")
	}

	socket, err := net.Listen("unix", filepath.Join(t.TempDir(), "plugin.sock"))
	if err != nil {
		t.Fatalf("bundle smoke test requires permission to open local Unix sockets: %v", err)
	}
	if err := socket.Close(); err != nil {
		t.Fatal(err)
	}

	// The pinned SDK still identifies itself as 10.9; the fixture stands
	// in for the 10.11 server that imports that SDK.
	prev := model.CurrentVersion
	model.CurrentVersion = "10.11.0"
	t.Cleanup(func() { model.CurrentVersion = prev })

	logger, err := mlog.NewLogger()
	if err != nil {
		t.Fatal(err)
	}
	api := &bundleAPI{testAPI: &testAPI{
		cfg:        defaultConfiguration(),
		input:      &model.Post{Id: postID, UserId: userID, ChannelId: channelID, Message: "Salam, khoobi?"},
		readAccess: true, claims: make(map[string][]byte),
		member:  true,
		channel: &model.Channel{Type: model.ChannelTypeGroup},
	}, output: make(chan *model.Post, 1)}
	env, err := plugin.NewEnvironment(func(_ *model.Manifest) plugin.API { return api },
		bundleDriver{}, dir, t.TempDir(), logger, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer env.Shutdown()

	id := "com.debman.mattermost-finglish"
	if _, active, err := env.Activate(id); err != nil || !active {
		t.Fatalf("activate bundle: active=%t err=%v", active, err)
	}
	hook, err := env.HooksForPlugin(id)
	if err != nil {
		t.Fatal(err)
	}

	hook.ReactionHasBeenAdded(&plugin.Context{}, newReaction(defaultEmoji))
	select {
	case post := <-api.output:
		if post.RootId != postID || post.UserId != botID || post.Message != "نسخهٔ فارسی:\n\nسلام, خوبی?" {
			t.Fatalf("unexpected RPC output: %+v", post)
		}
	case <-time.After(time.Second):
		t.Fatal("bundled plugin did not emit a reply")
	}
}
