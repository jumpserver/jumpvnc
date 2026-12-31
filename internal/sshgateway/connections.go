package sshgateway

import (
	"context"
	"crypto/rand"
	"path/filepath"
	"runtime"
	"sort"
	"sync"
	"time"

	"github.com/jumpserver/jumpvnc/internal/vnc"
)

type peerKey struct{}
type desktopPeer struct{ User, Address, LocalAddress, Key string }

// RemoteConnection identifies a desktop channel, independently of SFTP channels.
type RemoteConnection struct {
	ID, User, Address       string
	Started                 time.Time
	ViewOnly, Authenticated bool
	Access                  RemoteAccess
}

// Copy and Paste are from the peer's perspective. Empty modes mean unknown.
type RemoteAccess struct {
	Screens                     string
	SessionID                   uint32
	ClipboardKnown, Copy, Paste bool
	Files, Folder               string
}

func (s *Server) remoteAccess(ctx context.Context, peer desktopPeer) RemoteAccess {
	a := RemoteAccess{Files: "disabled"}
	if runtime.GOOS == "windows" && s.cfg.VNC.Engine == "libvncserver" {
		a.Screens = "primary"
		if s.cfg.VNC.ShareAllMonitors {
			a.Screens = "all"
		}
	}
	if policy := s.clipboardPolicy(ctx); policy != nil {
		a.ClipboardKnown, a.Copy, a.Paste = true, policy.ToLocal, policy.ToRemote
	}
	// Plain VNC has no SSH user or SFTP channel.
	if peer.User != "" && s.files != nil && allowFiles(ctx) {
		a.Files, a.Folder = s.cfg.SFTP.Mode, s.cfg.SFTP.Root
	}
	return a
}

type trackedDesktop struct {
	RemoteConnection
	session func() uint32
	cancel  context.CancelFunc
	proof   *rfbAuthProof
}

type Connections struct {
	Confirm func(context.Context, string, string, string, bool) (Decision, vnc.DesktopSession)
	mu      sync.Mutex
	active  map[string]trackedDesktop
}

func (c *Connections) track(peer desktopPeer, session func() uint32, viewOnly bool, permissions RemoteAccess, proof *rfbAuthProof, cancel context.CancelFunc) func() {
	row := RemoteConnection{ID: rand.Text(), User: peer.User, Address: peer.Address, Started: time.Now(), ViewOnly: viewOnly, Access: permissions}
	entry := trackedDesktop{row, session, cancel, proof}
	c.mu.Lock()
	if c.active == nil {
		c.active = make(map[string]trackedDesktop)
	}
	c.active[entry.ID] = entry
	c.mu.Unlock()
	return func() {
		c.mu.Lock()
		delete(c.active, entry.ID)
		c.mu.Unlock()
	}
}

// Session zero is reserved for the administrator or a standalone tray.
func (c *Connections) List(session uint32) []RemoteConnection {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]RemoteConnection, 0, len(c.active))
	for _, entry := range c.active {
		current := entry.session()
		if session != 0 && current != session {
			continue
		}
		item := entry.RemoteConnection
		item.Authenticated = entry.proof.ok.Load()
		if item.Authenticated {
			item.Access.SessionID = current
			// Only the manager can inspect the service's local directory hierarchy.
			if session != 0 && item.Access.Folder != "" {
				item.Access.Folder = filepath.Base(item.Access.Folder)
			}
		} else {
			item.Access = RemoteAccess{}
		}
		out = append(out, item)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Started.Before(out[j].Started) })
	return out
}

// The caller supplies the exact displayed IDs, including for "disconnect all".
func (c *Connections) Disconnect(session uint32, ids []string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, id := range ids {
		if entry, ok := c.active[id]; ok && (session == 0 || entry.session() == session) {
			entry.cancel()
		}
	}
}
