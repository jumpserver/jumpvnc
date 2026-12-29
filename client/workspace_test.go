package main

import (
	"context"
	"strconv"
	"strings"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func TestViewerSuppressesLocalMenuOnFiles(t *testing.T) {
	event := &mygo.ContextMenuEvent{SelectionText: "test.txt"}
	filterViewerContextMenu(event)
	if !event.DefaultPrevented() {
		t.Fatal("viewer offered a web view menu over a file name")
	}
}

func TestViewerContextMenuKeepsOnlyTextEditing(t *testing.T) {
	menu := mygo.NewMenu([]*mygo.MenuItem{
		{ID: mygo.ContextMenuReload, Label: "重新加载"},
		{ID: mygo.ContextMenuSearchWeb},
		{ID: mygo.ContextMenuShare},
		{ID: "WKMenuItemIdentifierTranslate"},
		{ID: mygo.ContextMenuCopy},
		{ID: mygo.ContextMenuPaste},
	})
	event := &mygo.ContextMenuEvent{Menu: menu, Editable: true}
	filterViewerContextMenu(event)
	if event.DefaultPrevented() {
		t.Fatal("viewer blocked the text editing menu")
	}
	for _, item := range menu.Items() {
		want := item.ID == mygo.ContextMenuCopy || item.ID == mygo.ContextMenuPaste
		if item.IsVisible() != want {
			t.Errorf("menu item %q visibility = %t, want %t", item.ID, item.IsVisible(), want)
		}
	}
}

func TestLibraryOwnsSingleTitleBar(t *testing.T) {
	m := Manager{tabs: []*workspaceTab{{}, {serverID: "desktop"}}, selected: 1}
	if !m.nativeTabBarVisible(false) {
		t.Fatal("a selected desktop must show its native tabs")
	}
	m.selected = 0
	if m.nativeTabBarVisible(false) || m.nativeTabBarVisible(true) {
		t.Fatal("the native tabs would add a second row above the library")
	}
	m.tabs = m.tabs[:1]
	if m.nativeTabBarVisible(true) || m.nativeTabBarVisible(false) {
		t.Fatal("the library must keep its own title bar after closing the last tab")
	}
}

func TestFullScreenUsesToolbarOnlyOnConnectedDesktop(t *testing.T) {
	desktop := &workspaceTab{online: true}
	m := Manager{tabs: []*workspaceTab{{}, desktop}, selected: 1}
	if m.nativeTabBarVisible(true) || !m.nativeTabBarVisible(false) {
		t.Fatal("connected desktop should hide the tab bar only in full screen")
	}
	desktop.online = false
	if !m.nativeTabBarVisible(true) {
		t.Fatal("disconnecting should restore the native full-screen exit")
	}
}

func TestLibraryHeaderFollowsOpenDesktops(t *testing.T) {
	one := &workspaceTab{id: "first", serverID: "asset", title: "Desktop", online: true, signal: 3}
	two := &workspaceTab{id: "second", title: "Desktop"}
	m := Manager{tabs: []*workspaceTab{{}, one, two}, libraryBar: ui.TitleBar{Left: 74, Right: 8}}
	header := m.libraryHeader(false)
	if header.Insets != m.libraryBar || header.FullScreen || len(header.Tabs) != 2 {
		t.Fatalf("unexpected library header: %+v", header)
	}
	if header.Tabs[0].ID != one.id || header.Tabs[1].ID != two.id || !header.Tabs[0].Online || header.Tabs[1].Online {
		t.Fatalf("identical titles lost their tab identities: %+v", header.Tabs)
	}
	two.online, two.signal = true, 1
	m.tabs = []*workspaceTab{{}, two}
	header = m.libraryHeader(true)
	if !header.FullScreen || len(header.Tabs) != 1 || header.Tabs[0].ID != two.id || header.Tabs[0].Color != "#b23d38" {
		t.Fatalf("stale tabs or signal in full screen: %+v", header)
	}
	m.tabs = m.tabs[:1]
	if len(m.libraryHeader(false).Tabs) != 0 {
		t.Fatal("the library must hide its tabs after the last desktop closes")
	}
}

func TestToolbarGripFitsBelowTabs(t *testing.T) {
	m := Manager{tabs: []*workspaceTab{{}}, selected: 12, filesLabel: "文件传输", libraryLabel: "连接管理"}
	for i := 1; i <= 12; i++ {
		id := "测试桌面 " + strconv.Itoa(i)
		m.tabs = append(m.tabs, &workspaceTab{id: id, serverID: id, title: id, online: true, filesAvailable: true})
	}
	tab := m.selectedDesktop()
	for _, width := range []float32{880, 1180, 1537} {
		view := ui.NewTester(func(c *ui.Context) {
			tab.reveal = true // Exercise the scroll-to-selected path without a live WebView.
			ui.Column(c).Fill().AlignItems(ui.Stretch).Children(func() {
				m.drawTabBar(c, ui.TitleBar{Left: 70, Right: 104}, false)
			})
		}, int(width), 100)
		for _, open := range []bool{false, true} {
			tab.toolbarOpen = open
			view.Frame()
			button, ok := view.AccessByRole(ui.RoleButton, "桌面工具栏")
			r := button.Bounds
			if !ok || !button.Focusable || button.Expanded != open || r.Y != 34 || r.Y+r.H != 42 ||
				r.W != 120 || r.X*2+r.W < width-1 || r.X*2+r.W > width+1 {
				t.Fatalf("toolbar at width %v: %+v", width, button)
			}
			for _, name := range []string{tab.title, "全部会话 · 12", m.filesLabel} {
				item, found := view.Access(name)
				if !found || item.Bounds.Y+item.Bounds.H > r.Y || item.Bounds.X+item.Bounds.W > width-104 {
					t.Fatalf("%s at width %v: %+v", name, width, item)
				}
			}
			// A monochrome icon tints the white chevron the same color as its background.
			image := view.Image()
			x := int(width / 2)
			above, below := image.RGBAAt(x, 37).R, image.RGBAAt(x, 39).R
			if open && above <= below || !open && below <= above {
				t.Fatalf("missing or inverted arrow, open=%t, red at tip and base: %d, %d", open, above, below)
			}
		}
	}
}

func TestTabFilesFollowsSelectedDesktop(t *testing.T) {
	desktop := &workspaceTab{online: true, filesAvailable: true}
	m := Manager{filesLabel: "File transfer", tabs: []*workspaceTab{{}, desktop, {online: true}}}
	view := ui.NewTester(m.drawTabFiles, 240, tabBarHeight)
	check := func(selected int, visible, open bool) {
		t.Helper()
		m.selected = selected
		view.Frame()
		button, ok := view.AccessByRole(ui.RoleButton, m.filesLabel)
		if ok != visible || ok && (button.Expanded != open || button.Disabled || !button.Focusable) {
			t.Fatalf("tab %d: visible=%t, expanded=%t, disabled=%t, focusable=%t", selected, ok, button.Expanded, button.Disabled, button.Focusable)
		}
	}
	check(0, false, false)
	check(1, true, false)
	desktop.filesOpen, desktop.transferring = true, true
	check(1, true, true)
	check(2, false, false)
	check(1, true, true)
	desktop.online = false
	check(1, false, false)
}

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

func TestExitCountsOnlyConnectedDesktops(t *testing.T) {
	m := Manager{tabs: []*workspaceTab{{}, {serverID: "pending"}, {serverID: "connected", online: true}, {serverID: "connected2", online: true}}}
	if got := m.connectedDesktops(); got != 2 {
		t.Fatalf("counted %d active desktops, want 2", got)
	}
}

func TestTransferCloseRequiresExplicitConfirmationForTheTargetTab(t *testing.T) {
	busy := &workspaceTab{title: "Build server", transferring: true}
	idle := &workspaceTab{online: true}
	m := Manager{tabs: []*workspaceTab{{}, busy, idle}, selected: 2}
	// Disabling the exit prompt does not waive a transferring tab's warning.
	if !m.confirmClose(idle, nil) || !m.confirmClose(nil, nil) {
		t.Fatal("an unrelated tab or an opted-out window asked for confirmation")
	}
	cancel := func(opts mygo.MessageOptions) (mygo.MessageResult, error) {
		if !strings.Contains(opts.Message, busy.title) || !strings.Contains(opts.Detail, "中断") {
			t.Fatalf("missing target or interruption warning: %+v", opts)
		}
		if opts.CancelButton != 0 || opts.DefaultButton != 0 || opts.Buttons[0] != "取消" {
			t.Fatal("closing a transferring tab must default to cancel")
		}
		m.closeTab(1)
		e := new(mygo.CloseEvent)
		m.confirmWindowClose(e)
		if !e.DefaultPrevented() {
			t.Fatal("a second close bypassed the active prompt")
		}
		return mygo.MessageResult{Button: 0}, nil
	}
	if m.confirmClose(busy, cancel) || !busy.transferring || m.tabs[1] != busy || m.selected != 2 {
		t.Fatal("cancel changed the transfer or selected desktop")
	}
	if m.confirmClose(busy, func(mygo.MessageOptions) (mygo.MessageResult, error) {
		return mygo.MessageResult{Button: 1}, context.Canceled
	}) {
		t.Fatal("a failed dialog authorized closing the tab")
	}
	m.locale = "en"
	if !m.confirmClose(busy, func(opts mygo.MessageOptions) (mygo.MessageResult, error) {
		if !strings.Contains(opts.Detail, "interrupt") || opts.Buttons[0] != "Cancel" {
			t.Fatalf("missing English warning: %+v", opts)
		}
		return mygo.MessageResult{Button: 1}, nil
	}) {
		t.Fatal("explicit confirmation did not allow closing")
	}
}

func TestWindowCloseIncludesTransfersInOnePrompt(t *testing.T) {
	m := Manager{confirmExit: true, locale: "en", tabs: []*workspaceTab{{}, {online: true}, {online: true}}}
	for _, busy := range []bool{true, false} {
		m.tabs[2].transferring = busy
		calls := 0
		closed := m.confirmClose(nil, func(opts mygo.MessageOptions) (mygo.MessageResult, error) {
			calls++
			if opts.Message != "Disconnect 2 remote desktops?" || strings.Contains(opts.Detail, "interrupt") != busy {
				t.Fatalf("unexpected exit prompt: %+v", opts)
			}
			return mygo.MessageResult{Button: 0}, nil
		})
		if closed || calls != 1 {
			t.Fatalf("canceling window close: closed=%t, prompts=%d", closed, calls)
		}
	}
}
