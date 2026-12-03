package main

import (
	"context"
	"testing"

	"github.com/egoist/mygo"
)

func TestClosingTabPreservesOtherDesktop(t *testing.T) {
	newSession := func() *session {
		ctx, cancel := context.WithCancel(t.Context())
		t.Cleanup(cancel)
		return &session{ctx: ctx, cancel: cancel}
	}
	first, second := newSession(), newSession()
	tabA, tabB := new(mygo.Page), new(mygo.Page)
	viewer := &Viewer{sessions: map[*mygo.Page]*viewerSession{
		tabA: {desktop: &Desktop{current: first}},
		tabB: {desktop: &Desktop{current: second}},
	}}

	viewer.detach(tabA)
	viewer.detach(tabA)
	viewer.closing.Wait()
	if first.ctx.Err() == nil || viewer.sessions[tabA] != nil {
		t.Fatal("closed tab retained its desktop")
	}
	if second.ctx.Err() != nil || viewer.sessions[tabB].desktop.current != second {
		t.Fatal("closing a tab interrupted its neighbor")
	}
}
