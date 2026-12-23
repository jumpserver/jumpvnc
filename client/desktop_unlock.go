package main

import (
	"context"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/egoist/mygo"
	"golang.org/x/crypto/ssh"
)

// UnlockState is the only information about a saved Windows login sent to a page.
type UnlockState struct {
	Supported bool   `json:"supported"`
	Locked    bool   `json:"locked"`
	Saved     bool   `json:"saved"`
	Account   string `json:"account"`
	Auto      bool   `json:"auto"`
	Lock      bool   `json:"lock"`
	Problem   string `json:"problem"`
}

type desktopUnlock struct {
	target       Profile
	fingerprint  string
	mu           sync.Mutex
	initialized  bool
	disabled     bool
	settings     unlockSettings
	autoConsumed atomic.Bool
	closing      atomic.Bool
	submitting   atomic.Bool
	relock       atomic.Bool
	owned        bool
}

func (v *Viewer) unlockSession(ctx context.Context, id string) (*viewerSession, *session) {
	page, err := v.caller(ctx)
	if err != nil || page.launch != nil || page.server.FromJumpServer || page.server.FromJumpServerFile ||
		page.store == nil || !page.store.unlockAvailable() {
		return nil, nil
	}
	s, err := page.desktop.sessionByID(id)
	if err != nil || s.unlock == nil || s.unlock.fingerprint == "" {
		return nil, nil
	}
	return page, s
}

func (s *session) consoleRequest(name string, payload []byte) bool {
	if s.ctx.Err() != nil || (s.unlock.disabled && name != "windows-lock") {
		return false
	}
	send := func() bool {
		ok, err := s.pingChannel.SendRequest(name+"@jumpvnc", true, payload)
		return ok && err == nil && s.ctx.Err() == nil
	}
	// A slow optional probe must not tear down the RFB session. If a peer
	// stops answering, leave at most one pending request until SSH closes.
	if name != "windows-unlock" && name != "windows-lock" {
		done := make(chan bool, 1)
		go func() { done <- send() }()
		select {
		case ok := <-done:
			return ok
		case <-s.ctx.Done():
			return false
		case <-time.After(3 * time.Second):
			s.unlock.disabled = true
			return false
		}
	}
	// A pending operation must finish before we clear its payload. The SSH
	// channel has no per-request deadline, so abort on an unresponsive peer.
	timeout := 3 * time.Second
	if name == "windows-unlock" {
		timeout = 11 * time.Second
	}
	timer := time.AfterFunc(timeout, func() { s.closeWithError(context.DeadlineExceeded) })
	defer timer.Stop()
	return send()
}

func (u *desktopUnlock) state(locked bool, problem string) UnlockState {
	if u.disabled {
		return UnlockState{}
	}
	return UnlockState{Supported: true, Locked: locked, Saved: u.settings.Account != "", Account: u.settings.Account,
		Auto: u.settings.Auto, Lock: u.settings.Lock, Problem: problem}
}

func (v *Viewer) UnlockStatus(ctx context.Context, id string) UnlockState {
	page, s := v.unlockSession(ctx, id)
	if s == nil {
		return UnlockState{}
	}
	u := s.unlock
	u.mu.Lock()
	defer u.mu.Unlock()
	if !u.initialized {
		if !s.consoleRequest("windows-unlock-supported", nil) {
			return UnlockState{}
		}
		settings, err := page.store.unlockSettings(page.server.ID, u.target, u.fingerprint)
		if err != nil {
			return UnlockState{}
		}
		u.settings = settings
		u.initialized = true
	}
	locked := s.consoleRequest("windows-locked", nil)
	if !locked || !u.settings.Auto {
		u.autoConsumed.Store(true)
	}
	if locked {
		// The console was locked again. A later manual login isn't ours.
		u.owned = false
		u.relock.Store(false)
	}
	return u.state(locked, "")
}

func validUnlockInput(account, password string) bool {
	user := strings.TrimPrefix(account, `.\`)
	return (account == "" && password == "" || user != "" && strings.TrimSpace(user) == user &&
		len(account) <= 1024 && !strings.ContainsAny(user, `\/@`) && strings.IndexFunc(user, unicode.IsControl) < 0) &&
		len(password) <= 1024 && !strings.ContainsRune(password, 0) && utf8.ValidString(account) && utf8.ValidString(password)
}

func (v *Viewer) SaveUnlock(ctx context.Context, id, account, password string, auto, lock bool) UnlockState {
	page, s := v.unlockSession(ctx, id)
	if s == nil {
		return UnlockState{}
	}
	u := s.unlock
	u.mu.Lock()
	defer u.mu.Unlock()
	if !u.initialized {
		return UnlockState{}
	}
	locked := s.consoleRequest("windows-locked", nil)
	account = strings.TrimSpace(account)
	if !validUnlockInput(account, password) || (account != "" && account != u.settings.Account && password == "") {
		return u.state(locked, "invalid")
	}
	if password != "" && !s.consoleRequest("windows-unlock-account", ssh.Marshal(struct{ Account string }{account})) {
		return u.state(locked, "account")
	}
	settings, err := page.store.saveUnlock(page.server.ID, u.target, u.fingerprint, account, password, auto, lock)
	if err != nil {
		return u.state(locked, "storage")
	}
	u.settings = settings
	u.autoConsumed.Store(true)
	u.relock.Store(u.owned && settings.Lock)
	return u.state(locked, "")
}

func (v *Viewer) unlockForeground(ctx context.Context, page *viewerSession) bool {
	v.mu.RLock()
	defer v.mu.RUnlock()
	return ctx.Err() == nil && mygo.CallerPage(ctx) == v.front && v.sessions[v.front] == page
}

func (v *Viewer) UnlockWindows(ctx context.Context, id string, automatic bool) UnlockState {
	page, s := v.unlockSession(ctx, id)
	if s == nil {
		return UnlockState{}
	}
	u := s.unlock
	u.mu.Lock()
	defer u.mu.Unlock()
	if !u.initialized {
		return UnlockState{}
	}
	consumed := u.autoConsumed.Swap(true)
	locked := s.consoleRequest("windows-locked", nil)
	if !locked || (automatic && (consumed || !u.settings.Auto || time.Since(s.started) > 20*time.Second)) {
		return u.state(locked, "")
	}
	if !v.unlockForeground(ctx, page) {
		return u.state(true, "manual")
	}
	account := u.settings.Account
	if account == "" || !s.consoleRequest("windows-unlock-account", ssh.Marshal(struct{ Account string }{account})) {
		return u.state(true, "account")
	}
	password, err := page.store.unlockPassword(page.server.ID, u.target, u.fingerprint, u.settings)
	if err != nil || len(password) == 0 {
		return u.state(true, "storage")
	}
	defer clear(password)
	// A keychain prompt can outlive a tab or a foreground session.
	if _, live := v.unlockSession(ctx, id); live != s || ctx.Err() != nil || !s.consoleRequest("windows-locked", nil) {
		return u.state(false, "unavailable")
	}
	// An explicit close must either cancel this attempt or wait until we
	// know whether it owns the console. Don't wait on a keychain prompt.
	u.submitting.Store(u.settings.Lock)
	defer u.submitting.Store(false)
	if u.closing.Load() || !v.unlockForeground(ctx, page) || (automatic && time.Since(s.started) > 20*time.Second) {
		return u.state(true, "manual")
	}
	payload := ssh.Marshal(struct {
		Account  string
		Password []byte
	}{account, password})
	defer clear(payload)
	if !s.consoleRequest("windows-unlock", payload) {
		return u.state(s.consoleRequest("windows-locked", nil), "manual")
	}
	u.owned = true
	u.relock.Store(u.settings.Lock)
	return u.state(false, "")
}

func (v *Viewer) LockBeforeDisconnect(ctx context.Context, id string) bool {
	if _, s := v.unlockSession(ctx, id); s != nil {
		return s.lockBeforeClose()
	}
	return true
}

// Return false only when a requested lock could not be confirmed.
func (s *session) lockBeforeClose() bool {
	u := s.unlock
	if u == nil {
		return true
	}
	u.closing.Store(true)
	if u.submitting.Load() || u.relock.Load() {
		u.mu.Lock()
		defer u.mu.Unlock()
		if u.relock.Load() {
			confirmed := s.consoleRequest("windows-lock", nil)
			u.relock.Store(false)
			u.owned = false
			return confirmed
		}
	}
	return true
}

// Destroying a WebView can close its local websocket just before the native
// close handler runs. Only that handler may request a lock, never EOF itself.
func (s *session) waitForExplicitLock() {
	if s.unlock == nil {
		return
	}
	timeout := 3500 * time.Millisecond
	if s.unlock.submitting.Load() {
		timeout += 11 * time.Second
	} else if !s.unlock.relock.Load() {
		return
	}
	select {
	case <-s.ctx.Done():
	case <-time.After(timeout):
	}
}
