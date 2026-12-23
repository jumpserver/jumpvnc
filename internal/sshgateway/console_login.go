package sshgateway

import (
	"bytes"
	"context"
	"encoding/binary"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/crypto/ssh"

	"github.com/jumpserver/jumpvnc/internal/vnc"
)

// Count every desktop transport (including forwarding) before relaying any
// bytes. A new peer permanently invalidates an earlier unlock's right to lock.
type desktopAccess struct {
	mu         sync.Mutex
	count      int
	generation uint64
	lastTry    time.Time
}

func (a *desktopAccess) enter() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.count++
	a.generation++
}

func (a *desktopAccess) leave() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.count--
}

// Observe only the trusted backend's prefix: RFB 3.8, one mandatory VNCAuth
// type, its 16-byte challenge and the successful SecurityResult. Other RFB
// variants can still display a desktop but never authorize a Windows login.
type rfbAuthProof struct {
	prefix [34]byte
	n      int
	ok     atomic.Bool
}

func (p *rfbAuthProof) Write(data []byte) (int, error) {
	if p.n < len(p.prefix) {
		p.n += copy(p.prefix[p.n:], data)
		if p.n == len(p.prefix) {
			p.ok.Store(bytes.Equal(p.prefix[:14], []byte("RFB 003.008\n\x01\x02")) && binary.BigEndian.Uint32(p.prefix[30:]) == 0)
			clear(p.prefix[:])
		}
	}
	return len(data), nil
}

// All requests for one subsystem are serialized by its channel reader.
type desktopUnlock struct {
	control    vnc.ConsoleControl
	proof      rfbAuthProof
	prepared   string
	owner      string
	generation uint64
	attempts   int
}

func (u *desktopUnlock) serve(ctx context.Context, access *desktopAccess, requests <-chan *ssh.Request) {
	for {
		select {
		case <-ctx.Done():
			return
		case req, open := <-requests:
			if !open {
				return
			}
			ok := u.handle(ctx, access, req)
			if req.WantReply && req.Reply(ok, nil) != nil {
				return
			}
		}
	}
}

func (u *desktopUnlock) handle(ctx context.Context, access *desktopAccess, req *ssh.Request) bool {
	defer clear(req.Payload)
	if !req.WantReply || !u.proof.ok.Load() || ctx.Err() != nil || u.control == nil {
		return false
	}
	switch req.Type {
	case "windows-unlock-supported@jumpvnc":
		return len(req.Payload) == 0 && u.control(ctx, vnc.UnlockSupported, "", nil)
	case "windows-locked@jumpvnc":
		locked := len(req.Payload) == 0 && u.control(ctx, vnc.ConsoleLocked, "", nil)
		if locked && u.owner != "" {
			// A later lock cycle is not owned by this unlock.
			u.generation, u.owner, u.prepared, u.attempts = 0, "", "", 0
		}
		return locked
	case "windows-unlock-account@jumpvnc":
		u.prepared = ""
		access.mu.Lock()
		alone := access.count == 1
		access.mu.Unlock()
		account, rest, valid := loginField(req.Payload)
		if !alone || !valid || len(rest) != 0 || !validAccount(account) || !u.control(ctx, vnc.UnlockAccount, string(account), nil) {
			return false
		}
		u.prepared = string(account)
		return true
	case "windows-unlock@jumpvnc":
		expected := u.prepared
		u.prepared = ""
		account, rest, valid := loginField(req.Payload)
		if !valid || string(account) != expected || u.attempts >= 2 || u.generation != 0 {
			return false
		}
		password, rest, valid := loginField(rest)
		if !valid || len(rest) != 0 {
			return false
		}
		// Keep admission and the bounded console operation mutually exclusive.
		// This guard never blocks the RFB data path of an existing session.
		access.mu.Lock()
		defer access.mu.Unlock()
		if access.count != 1 || time.Since(access.lastTry) < 5*time.Second || ctx.Err() != nil {
			return false
		}
		u.attempts++
		access.lastTry = time.Now()
		if !u.control(ctx, vnc.Unlock, expected, password) || ctx.Err() != nil {
			return false
		}
		u.generation, u.owner = access.generation, expected
		return true
	case "windows-lock@jumpvnc":
		if len(req.Payload) != 0 || u.owner == "" {
			return false
		}
		owner := u.owner
		u.owner = ""
		access.mu.Lock()
		defer access.mu.Unlock()
		return access.count == 1 && access.generation == u.generation && ctx.Err() == nil &&
			u.control(ctx, vnc.Lock, owner, nil)
	}
	return false
}

func loginField(b []byte) ([]byte, []byte, bool) {
	if len(b) < 4 {
		return nil, nil, false
	}
	n := binary.BigEndian.Uint32(b)
	if n == 0 || n > 1024 || n > uint32(len(b)-4) {
		return nil, nil, false
	}
	value := b[4 : 4+n]
	return value, b[4+n:], utf8.Valid(value) && bytes.IndexByte(value, 0) < 0
}

func validAccount(account []byte) bool {
	name := bytes.TrimPrefix(account, []byte(`.\`))
	return len(name) > 0 && !bytes.ContainsAny(name, `\/@`) && bytes.IndexFunc(name, unicode.IsControl) < 0
}
