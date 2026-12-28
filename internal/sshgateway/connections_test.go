package sshgateway

import (
	"context"
	"sync/atomic"
	"testing"
)

func TestConnectionsFollowCaptureSession(t *testing.T) {
	var connections Connections
	var session atomic.Uint32
	session.Store(9)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	untrack := connections.track(desktopPeer{}, session.Load, false, &rfbAuthProof{}, cancel)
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
