package main

import (
	"testing"

	"github.com/egoist/mygo"
)

func TestMonitorPageBelongsToOneConnection(t *testing.T) {
	a, b, child := new(mygo.Page), new(mygo.Page), new(mygo.Page)
	s, reconnect := new(session), new(session)
	v := Viewer{monitors: map[*mygo.Page]*monitorWindow{child: {a, s, 42, "Screen 2"}}}
	if v.monitorPage(a, s, 42) != child {
		t.Fatal("opening a screen twice should reuse the window")
	}
	if v.monitorPage(a, s, 43) != nil || v.monitorPage(b, s, 42) != nil || v.monitorPage(a, reconnect, 42) != nil {
		t.Fatal("screen, tab and connection must all match before delivering a frame")
	}
}
