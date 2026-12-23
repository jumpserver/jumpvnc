package main

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/egoist/mygo"
	"golang.org/x/crypto/ssh"
)

type unlockChannel struct {
	ssh.Channel
	locked, refuse        bool
	calls, submits, locks int
	onRequest             func(string)
}

func (c *unlockChannel) SendRequest(name string, wantReply bool, data []byte) (bool, error) {
	if c.onRequest != nil {
		c.onRequest(name)
	}
	c.calls++
	if !wantReply {
		return false, nil
	}
	switch name {
	case "windows-unlock-supported@jumpvnc":
		return true, nil
	case "windows-locked@jumpvnc":
		return c.locked, nil
	case "windows-unlock-account@jumpvnc":
		var req struct{ Account string }
		return ssh.Unmarshal(data, &req) == nil && req.Account == "test-user", nil
	case "windows-unlock@jumpvnc":
		c.submits++
		var req struct{ Account, Password string }
		if c.refuse || !c.locked || ssh.Unmarshal(data, &req) != nil || req.Account != "test-user" || req.Password != " unlock-only " {
			return false, nil
		}
		c.locked = false
		return true, nil
	case "windows-lock@jumpvnc":
		c.locks++
		c.locked = true
		return true, nil
	}
	return false, nil
}

func unlockViewer(t *testing.T, auto, lock bool) (*Viewer, *session, *unlockChannel) {
	t.Helper()
	store, server, settings := savedUnlockFixture(t)
	if _, err := store.saveUnlock(server.ID, server.Profile, testUnlockKey, settings.Account, "", auto, lock); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	remote := &unlockChannel{locked: true}
	s := &session{id: "session", ctx: ctx, cancel: cancel, started: time.Now(), pingChannel: remote,
		unlock: &desktopUnlock{target: server.Profile, fingerprint: testUnlockKey}}
	page := &viewerSession{desktop: &Desktop{current: s}, server: server, store: store}
	t.Cleanup(page.desktop.Disconnect)
	return &Viewer{sessions: map[*mygo.Page]*viewerSession{nil: page}}, s, remote
}

func TestViewerUnlockExplicitClose(t *testing.T) {
	for _, mode := range []string{"detach", "disconnect", "network loss", "another lock", "disabled"} {
		t.Run(mode, func(t *testing.T) {
			v, s, remote := unlockViewer(t, true, mode != "disabled")
			ctx := t.Context()
			if state := v.UnlockStatus(ctx, s.id); !state.Supported || !state.Auto || !state.Locked || !state.Saved {
				t.Fatalf("initial state: %+v", state)
			}
			if state := v.UnlockWindows(ctx, s.id, true); state.Locked || state.Problem != "" || remote.submits != 1 {
				t.Fatalf("unlock: %+v", state)
			}
			want := 0
			switch mode {
			case "detach":
				v.detach(nil)
				v.closing.Wait()
				want = 1
			case "disconnect":
				v.LockBeforeDisconnect(ctx, s.id)
				v.LockBeforeDisconnect(ctx, s.id)
				want = 1
			case "another lock":
				remote.locked = true
				v.UnlockStatus(ctx, s.id)
				remote.locked = false
				v.LockBeforeDisconnect(ctx, s.id)
			case "disabled":
				v.LockBeforeDisconnect(ctx, s.id)
			}
			if mode != "detach" {
				if _, err := v.Disconnect(ctx); err != nil {
					t.Fatal(err)
				}
			}
			if remote.locks != want {
				t.Fatalf("lock requests %d want %d", remote.locks, want)
			}
		})
	}
}

func TestViewerUnlockGuards(t *testing.T) {
	for _, mode := range []string{"grant", "JumpServer", "ticket", "stale", "other host", "background", "already unlocked", "reconnect", "late", "failed"} {
		t.Run(mode, func(t *testing.T) {
			v, s, remote := unlockViewer(t, true, true)
			page := v.sessions[nil]
			id := s.id
			want := 0
			switch mode {
			case "grant":
				page.launch = &jumpServerLaunch{}
			case "JumpServer":
				page.server.FromJumpServer = true
			case "ticket":
				page.server.FromJumpServerFile = true
			case "stale":
				id = "previous"
			case "other host":
				s.unlock.fingerprint = "SHA256:another"
			case "background":
				v.front = &mygo.Page{}
			case "already unlocked":
				remote.locked = false
			case "reconnect":
				s.unlock.autoConsumed.Store(true)
			case "late":
				s.started = s.started.Add(-time.Minute)
			case "failed":
				remote.refuse = true
				want = 1
			}
			ctx := t.Context()
			v.UnlockStatus(ctx, id)
			remote.locked = true
			v.UnlockWindows(ctx, id, true)
			v.UnlockWindows(ctx, id, true)
			v.LockBeforeDisconnect(ctx, id)
			if remote.submits != want || remote.locks != 0 {
				t.Fatalf("unexpected submits %d locks %d", remote.submits, remote.locks)
			}
			if (mode == "grant" || mode == "JumpServer" || mode == "ticket" || mode == "stale") && remote.calls != 0 {
				t.Fatal("probed an ineligible session")
			}
		})
	}
}

func TestViewerUnlockSettings(t *testing.T) {
	v, s, remote := unlockViewer(t, false, false)
	ctx := t.Context()
	before := v.UnlockStatus(ctx, s.id)
	if before.Auto || before.Lock {
		t.Fatal("unexpected initial switches")
	}
	if got := v.SaveUnlock(ctx, s.id, "domain\\other", "sample", true, true); got.Problem != "invalid" {
		t.Fatalf("invalid account: %+v", got)
	}
	if got := v.SaveUnlock(ctx, s.id, "other", "sample", true, true); got.Problem != "account" {
		t.Fatalf("mismatched owner: %+v", got)
	}
	if got := v.SaveUnlock(ctx, s.id, before.Account, "", true, true); !got.Auto || !got.Lock || got.Problem != "" {
		t.Fatalf("switches: %+v", got)
	}
	v.UnlockWindows(ctx, s.id, true)
	if remote.submits != 0 {
		t.Fatal("enabling automatic unlock triggered a submission")
	}
	if got := v.UnlockWindows(ctx, s.id, false); got.Locked || remote.submits != 1 {
		t.Fatalf("manual unlock: %+v", got)
	}
	if got := v.SaveUnlock(ctx, s.id, "", "", false, false); got.Saved || got.Auto || got.Lock || got.Problem != "" {
		t.Fatalf("forget: %+v", got)
	}
	v.LockBeforeDisconnect(ctx, s.id)
	if remote.locks != 0 {
		t.Fatal("locked after forget")
	}
}

func TestUnlockProbeTimeoutKeepsDesktop(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v, s, remote := unlockViewer(t, false, false)
		release := make(chan struct{})
		defer close(release)
		remote.onRequest = func(string) { <-release }
		if v.UnlockStatus(t.Context(), s.id).Supported || s.ctx.Err() != nil || !s.unlock.disabled {
			t.Fatal("optional request timeout affected the session")
		}
	})
}

func TestCloseDuringUnlock(t *testing.T) {
	v, s, remote := unlockViewer(t, true, true)
	ctx := t.Context()
	v.UnlockStatus(ctx, s.id)
	remote.onRequest = func(name string) {
		if name == "windows-unlock@jumpvnc" {
			v.detach(nil)
		}
	}
	v.UnlockWindows(ctx, s.id, true)
	v.closing.Wait()
	if remote.submits != 1 || remote.locks != 1 {
		t.Fatal("close missed the in-flight unlock")
	}
}
