package sshgateway

import (
	"context"
	"runtime"
	"sync/atomic"
	"testing"

	"github.com/jumpserver/jumpvnc/internal/sftpfs"
)

func TestConnectionsFollowCaptureSession(t *testing.T) {
	var connections Connections
	var session atomic.Uint32
	session.Store(9)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	untrack := connections.track(desktopPeer{}, session.Load, false, RemoteAccess{}, &rfbAuthProof{}, cancel)
	defer untrack()
	before := connections.List(9)
	if len(before) != 1 {
		t.Fatal("initial desktop cannot see its connection")
	}
	ids := []string{before[0].ID}
	for _, id := range []uint32{0, 17} {
		session.Store(id)
		connections.Disconnect(9, ids)
		if ctx.Err() != nil || len(connections.List(9)) != 0 || len(connections.List(0)) != 1 {
			t.Fatal("old session retained access to the connection or administrator lost access")
		}
	}
	if after := connections.List(17); len(after) != 1 || after[0].ID != ids[0] {
		t.Fatal("destination desktop did not inherit the live connection")
	}
	connections.Disconnect(17, ids)
	if ctx.Err() == nil {
		t.Fatal("destination desktop could not disconnect its connection")
	}
}

func TestRemoteAccess(t *testing.T) {
	s := Server{files: &sftpfs.Filesystem{}}
	s.cfg.SFTP.Mode, s.cfg.SFTP.Root = "write_only", "private/shared"
	s.cfg.VNC.Engine, s.cfg.VNC.ViewOnly = "libvncserver", true
	peer := desktopPeer{User: "user"}
	want := RemoteAccess{ClipboardKnown: true, Copy: true, Files: "write_only", Folder: s.cfg.SFTP.Root}
	if runtime.GOOS == "windows" {
		want.Screens = "primary"
	}

	var connections Connections
	var proof rfbAuthProof
	untrack := connections.track(peer, func() uint32 { return 9 }, true, s.remoteAccess(t.Context(), peer), &proof, func() {})
	defer untrack()
	if got := connections.List(0)[0].Access; got != (RemoteAccess{}) {
		t.Fatalf("premature permissions before authentication: %+v", got)
	}
	proof.ok.Store(true)
	want.SessionID = 9
	if got := connections.List(9)[0].Access.Folder; got != "shared" {
		t.Fatalf("desktop session should only see the folder name, got %q", got)
	}
	if got := connections.List(0)[0].Access; got != want {
		t.Fatalf("SSH access = %+v, want %+v", got, want)
	}
	want.SessionID = 0
	s.cfg.VNC.ViewOnly = false
	want.Files, want.Folder, want.Paste = "disabled", "", true
	if got := s.remoteAccess(t.Context(), desktopPeer{}); got != want {
		t.Fatalf("plain VNC access = %+v, want %+v", got, want)
	}
	s.cfg.VNC.ShareAllMonitors, s.cfg.VNC.DisableClipboardToLocal = true, true
	if runtime.GOOS == "windows" {
		want.Screens = "all"
	}
	want.Copy = false
	if got := s.remoteAccess(t.Context(), desktopPeer{}); got != want {
		t.Fatalf("configured access = %+v, want %+v", got, want)
	}
	grant := &access{view: true}
	grant.allowed.Store(true)
	ctx := context.WithValue(t.Context(), accessKey{}, grant)
	want.Paste = false
	if got := s.remoteAccess(ctx, peer); got != want {
		t.Fatalf("view-only grant = %+v, want %+v", got, want)
	}
	s.cfg.VNC.Engine = "external"
	if got := s.remoteAccess(t.Context(), desktopPeer{}); got != (RemoteAccess{Files: "disabled"}) {
		t.Fatalf("unknown external server access: %+v", got)
	}
}
