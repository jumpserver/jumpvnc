package main

import (
	"context"
	"crypto/rand"
	"fmt"
	"log"
	"slices"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const (
	tabBarHeight       = 42
	managerWindowTitle = "JumpVNC · 连接管理"
)

var networkStatus = mygo.NewEvent[float32]("tab-network-status")
var desktopTool = mygo.NewEvent[string]("desktop-tool")
var desktopForeground = mygo.NewEvent[bool]("desktop-foreground")
var desktopTitle = mygo.NewEvent[string]("desktop-title")
var desktopFullScreen = mygo.NewEvent[bool]("desktop-fullscreen")
var desktopSessionCount = mygo.NewEvent[int]("desktop-session-count")
var viewerFileDrop = mygo.NewEvent[mygo.FileDropEvent]("viewer-file-drop")
var libraryTitleBar = mygo.NewEvent[libraryHeader]("library-titlebar")
var libraryRefresh = mygo.NewEvent[bool]("library-refresh")
var librarySearch = mygo.NewEvent[bool]("library-search")

type libraryHeader struct {
	Insets     ui.TitleBar
	FullScreen bool
	Count      int
	Overview   bool
}

var (
	libraryIcon = tabIcon("M3 10 12 3l9 7v10H14v-6h-4v6H3z")
	desktopIcon = tabIcon("M5 4h14q2 0 2 2v9q0 2-2 2H5q-2 0-2-2V6q0-2 2-2z M12 17v4 M8 21h8")
	closeIcon   = tabIcon("M6 6l12 12 M18 6L6 18")
)

func tabIcon(path string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.75" stroke-linecap="round" stroke-linejoin="round"><path d="` + path + `"/></svg>`))
}

type pageState uint8

const (
	pageReady pageState = iota
	pageLoading
	pageFailed
)

type workspaceTab struct {
	id       string // Identifies this open tab, not the asset or its launch ticket.
	serverID string
	title    string
	folder   string
	desktopTarget
	view           *mygo.WebView
	pageState      pageState
	online         bool
	signal         int
	rttMillis      int
	preview        *ui.Bitmap
	previewRequest string
	filesAvailable bool
	filesOpen      bool
	transferring   bool
	pinned         bool
	viewOnly       bool
	windows        bool
}

func (m *Manager) showWindow() {
	if m.window != nil && !m.window.IsDestroyed() {
		return
	}
	m.libraryLabel, m.closeLabel, m.networkLabel = "连接管理", "关闭", "连接状态"
	m.filesLabel = "文件传输"
	win := mygo.NewWindow(mygo.WindowOptions{
		Title: managerWindowTitle, Width: 1180, Height: 780, MinWidth: 880, MinHeight: 580,
		TitleBarStyle: mygo.TitleBarHidden, TitleBarHeight: tabBarHeight,
		TrafficLightPosition: &mygo.Point{X: 14, Y: 14},
		StateKey:             "connection-manager", Content: ui.View(m.drawWorkspace),
	})
	m.window = win
	win.OnClose(m.confirmWindowClose)
	fullScreenChanged := func() {
		desktopFullScreen.Emit(win, win.IsFullScreen())
		m.syncLibraryBar()
		win.Invalidate()
	}
	win.OnEnterFullScreen(fullScreenChanged)
	win.OnLeaveFullScreen(fullScreenChanged)
	win.OnFileDrop(func(event *mygo.FileDropEvent) {
		tab := m.selectedDesktop()
		if m.overview || tab == nil || !tab.filesOpen || !tab.filesAvailable || tab.transferring {
			return
		}
		// MyGo reports both native and WebView drops relative to the window.
		drop := *event
		if m.nativeTabBarVisible(win.IsFullScreen()) {
			drop.Y -= tabBarHeight
			if drop.Y < 0 {
				return
			}
		}
		viewerFileDrop.EmitPage(tab.view.Page(), drop)
	})
	win.OnClosed(func() {
		for _, tab := range m.tabs {
			m.viewer.detach(tab.view.Page())
		}
		m.tabs, m.selected, m.overview = nil, 0, false
		m.viewer.mu.Lock()
		m.viewer.front = nil
		m.viewer.mu.Unlock()
	})
	home, err := win.NewWebView(mygo.WebViewOptions{URL: "/"})
	if err != nil {
		log.Printf("打开连接管理页: %v", err)
		win.Close()
		return
	}
	// The manager page lives in a web view, whose page title does not update
	// the native window title on its own.
	home.Page().OnPageTitleUpdated(func(e *mygo.TitleEvent) {
		win.SetTitle(e.Title)
	})
	m.tabs = []*workspaceTab{{view: home}}
	win.Invalidate()
}

func (m *Manager) SetExitPreference(ctx context.Context, confirm bool, locale string) {
	mygo.RunOnMain(func() {
		if len(m.tabs) > 0 && mygo.CallerPage(ctx) == m.tabs[0].view.Page() {
			m.confirmExit, m.locale = confirm, locale
			m.window.Invalidate()
		}
	})
}

func (m *Manager) connectedDesktops() int {
	count := 0
	for _, tab := range m.tabs {
		if tab.online {
			count++
		}
	}
	return count
}

func (m *Manager) confirmWindowClose(e *mygo.CloseEvent) {
	if !m.confirmClose(nil, mygo.Dialog.Message) {
		e.PreventDefault()
	}
}

// A nil tab means the whole window. A native dialog can dispatch more close
// events while it waits, so both paths share the same guard.
func (m *Manager) confirmClose(tab *workspaceTab, ask func(mygo.MessageOptions) (mygo.MessageResult, error)) bool {
	if m.confirmingExit {
		return false
	}
	opts := mygo.MessageOptions{
		Parent: m.window, Type: mygo.MessageQuestion,
		DefaultButton: 0, CancelButton: 0, DestructiveButtons: []int{1},
	}
	if tab != nil {
		if !tab.transferring {
			return true
		}
		opts.Message = fmt.Sprintf("关闭会话“%s”？", tab.title)
		opts.Buttons = []string{"取消", "中断并关闭"}
		if m.locale == "en" {
			opts.Message = fmt.Sprintf("Close the “%s” session?", tab.title)
			opts.Buttons = []string{"Cancel", "Stop transfer and close"}
		}
	} else {
		count := m.connectedDesktops()
		if !m.confirmExit || count == 0 {
			return true
		}
		opts.Message = fmt.Sprintf("断开 %d 个远程桌面连接？", count)
		opts.Buttons = []string{"取消", "断开并关闭"}
		if m.locale == "en" {
			opts.Message = fmt.Sprintf("Disconnect %d remote desktops?", count)
			if count == 1 {
				opts.Message = "Disconnect 1 remote desktop?"
			}
			opts.Buttons = []string{"Cancel", "Disconnect and close"}
		}
	}
	if tab != nil || slices.ContainsFunc(m.tabs, func(t *workspaceTab) bool { return t.transferring }) {
		opts.Detail = "关闭将中断正在进行的文件传输。"
		if m.locale == "en" {
			opts.Detail = "Closing will interrupt file transfers in progress."
		}
	}
	m.confirmingExit = true
	result, err := ask(opts)
	m.confirmingExit = false
	return err == nil && result.Button == 1
}

func (m *Manager) SetTabLabels(ctx context.Context, library, close, network, files string) {
	mygo.RunOnMain(func() {
		if len(m.tabs) > 0 && m.tabs[0].view.Page() == mygo.CallerPage(ctx) {
			m.libraryLabel, m.closeLabel, m.networkLabel = library, close, network
			m.filesLabel = files
			m.syncLibraryBar()
			m.window.Invalidate()
		}
	})
}

func (m *Manager) ToggleFullScreen(ctx context.Context) {
	page := mygo.CallerPage(ctx)
	mygo.RunOnMain(func() {
		// A pending IPC request may arrive after the user switched or closed tabs.
		if ctx.Err() != nil || len(m.tabs) == 0 || page != m.tabs[m.selected].view.Page() {
			return
		}
		if m.selected == 0 {
			m.window.SetFullScreen(false)
		} else if !m.overview && m.selectedDesktop() != nil {
			m.window.ToggleFullScreen()
		}
	})
}

func (m *Manager) OpenFullScreenOverview(ctx context.Context) {
	page := mygo.CallerPage(ctx)
	mygo.RunOnMain(func() {
		tab := m.selectedDesktop()
		if ctx.Err() != nil || tab == nil || m.overview || page != m.viewer.front || page != tab.view.Page() || !m.window.IsFullScreen() {
			return
		}
		m.overview = true
		m.window.Invalidate()
	})
}

func (m *Manager) SetTabSignal(ctx context.Context, online bool, signal, rttMillis int) {
	if signal < 0 || signal > 4 {
		return
	}
	page := mygo.CallerPage(ctx)
	mygo.RunOnMain(func() {
		for i, tab := range m.tabs {
			if i == 0 || tab.view.Page() != page {
				continue
			}
			changed := tab.online != online || tab.signal != signal
			latencyChanged := tab.rttMillis != rttMillis
			tab.online, tab.signal, tab.rttMillis = online, signal, rttMillis
			if changed {
				tab.syncPreview(m.overview)
			}
			if changed || (latencyChanged && i == m.selected) {
				m.window.Invalidate()
			}
			return
		}
	})
}

func (m *Manager) SetToolbarState(ctx context.Context, pinned, viewOnly, windows bool) {
	page := mygo.CallerPage(ctx)
	mygo.RunOnMain(func() {
		for i, tab := range m.tabs {
			if i > 0 && tab.view.Page() == page {
				tab.pinned, tab.viewOnly, tab.windows = pinned, viewOnly, windows
				if i == m.selected {
					m.window.Invalidate()
				}
				return
			}
		}
	})
}

func (m *Manager) SetTabFiles(ctx context.Context, available, open, transferring bool) {
	page := mygo.CallerPage(ctx)
	mygo.RunOnMain(func() {
		for _, tab := range m.tabs {
			if tab.view.Page() == page {
				if tab.filesAvailable != available || tab.filesOpen != open || tab.transferring != transferring {
					tab.filesAvailable, tab.filesOpen, tab.transferring = available, open, transferring
					if tab == m.selectedDesktop() {
						m.window.Invalidate()
					}
				}
				return
			}
		}
	})
}

func (m *Manager) openTab(server Server) error { return m.openViewerTab(server, nil) }

func filterViewerContextMenu(e *mygo.ContextMenuEvent) {
	// Reload would start a second connection while this tab still owns the first.
	// Only text fields need a local menu. The remote desktop handles its own clicks.
	if !e.Editable {
		e.PreventDefault()
		return
	}
	for _, item := range e.Menu.Items() {
		switch item.ID {
		case mygo.ContextMenuUndo, mygo.ContextMenuRedo, mygo.ContextMenuCut, mygo.ContextMenuCopy,
			mygo.ContextMenuPaste, mygo.ContextMenuPasteAndMatchStyle, mygo.ContextMenuDelete, mygo.ContextMenuSelectAll:
			continue
		}
		item.SetVisible(false)
	}
}

func (m *Manager) openViewerTab(server Server, launch *jumpServerLaunch) error {
	for i, tab := range m.tabs {
		if tab.serverID == server.ID {
			m.selected, m.overview = i, false
			m.window.Invalidate()
			return nil
		}
	}
	view, err := m.window.NewWebView(mygo.WebViewOptions{BackgroundColor: "#f3f4f6"})
	if err != nil {
		return err
	}
	page := view.Page()
	page.OnContextMenu(filterViewerContextMenu)
	tab := &workspaceTab{id: rand.Text(), serverID: server.ID, title: server.Name, view: view, pageState: pageLoading}
	if launch == nil {
		tab.desktopTarget = server.Profile.desktopTarget()
	}
	// LoadURL only starts navigation. A late completion belongs to this tab,
	// even if the user opened another desktop or returned to the library.
	finish := func(state pageState) {
		if view.IsDestroyed() || tab.pageState != pageLoading {
			return
		}
		tab.pageState = state
		m.window.Invalidate()
	}
	page.OnDOMReady(func() { finish(pageReady) })
	page.OnDidFailLoad(func(*mygo.LoadError) { finish(pageFailed) })
	m.viewer.mu.Lock()
	m.viewer.sessions[page] = &viewerSession{tab: tab, launch: launch, desktop: &Desktop{}, server: server, store: m.store}
	m.viewer.mu.Unlock()
	if err := page.LoadURL("/viewer.html"); err != nil {
		m.viewer.detach(page)
		view.Destroy()
		return err
	}
	m.tabs = append(m.tabs, tab)
	m.selected, m.overview = len(m.tabs)-1, false
	desktopSessionCount.Emit(m.window, len(m.tabs)-1)
	m.window.Invalidate()
	return nil
}

func (m *Manager) CloseCurrentTab(ctx context.Context) {
	page := mygo.CallerPage(ctx)
	mygo.RunOnMain(func() {
		for i, tab := range m.tabs {
			if i > 0 && tab.view.Page() == page {
				m.closeTab(i)
				return
			}
		}
	})
}

func (m *Manager) closeTab(i int) bool {
	if i <= 0 || i >= len(m.tabs) || !m.confirmClose(m.tabs[i], mygo.Dialog.Message) {
		return false
	}
	view := m.tabs[i].view
	m.viewer.detach(view.Page())
	m.tabs = slices.Delete(m.tabs, i, i+1)
	if len(m.tabs) == 1 {
		m.overview = false
	}
	if i < m.selected || m.selected == len(m.tabs) {
		m.selected--
	}
	view.Destroy()
	desktopSessionCount.Emit(m.window, len(m.tabs)-1)
	m.syncLibraryBar()
	m.window.Invalidate()
	return true
}

func (tab *workspaceTab) signalColor() string {
	if !tab.online {
		return "#59676a"
	}
	switch tab.signal {
	case 1:
		return "#b23d38"
	case 2:
		return "#90651e"
	default:
		return "#117863"
	}
}

// The library keeps its search field and controls above the native overview.
func (m *Manager) syncLibraryBar() {
	if len(m.tabs) == 0 || m.selected != 0 {
		return
	}
	libraryTitleBar.EmitPage(m.tabs[0].view.Page(), m.libraryHeader(m.window.IsFullScreen()))
}

func (m *Manager) libraryHeader(fullScreen bool) libraryHeader {
	return libraryHeader{Insets: m.libraryBar, FullScreen: fullScreen, Count: len(m.tabs) - 1, Overview: m.overview}
}

func (m *Manager) SetLibraryOverview(ctx context.Context, open bool) {
	page := mygo.CallerPage(ctx)
	mygo.RunOnMain(func() {
		if ctx.Err() != nil || len(m.tabs) < 2 || m.selected != 0 || m.tabs[0].view.Page() != page {
			return
		}
		m.overview = open
		if !open && m.viewer.front != nil {
			m.syncLibraryBar()
		}
		m.window.Invalidate()
	})
}

func (m *Manager) selectedDesktop() *workspaceTab {
	if m.selected <= 0 || m.selected >= len(m.tabs) || !m.tabs[m.selected].online {
		return nil
	}
	return m.tabs[m.selected]
}

func (m *Manager) nativeTabBarVisible(fullScreen bool) bool {
	return m.selected > 0 && (!fullScreen || m.selectedDesktop() == nil)
}

func (m *Manager) setFront(page *mygo.Page) {
	previous := m.viewer.front
	if previous == page {
		return
	}
	m.viewer.mu.Lock()
	m.viewer.front = page
	m.viewer.mu.Unlock()
	if previous != nil {
		networkStatus.EmitPage(previous, -1)
		desktopForeground.EmitPage(previous, false)
	}
	if page == nil {
		return
	}
	if previous == nil {
		for _, tab := range m.tabs[1:] {
			tab.syncPreview(false)
		}
	}
	if m.selected == 0 {
		m.tabs[0].view.Focus()
		m.syncLibraryBar()
		libraryRefresh.EmitPage(page, true)
	} else {
		desktopForeground.EmitPage(page, true)
	}
}

func (m *Manager) drawWorkspace(c *ui.Context) {
	if len(m.tabs) == 0 {
		return
	}
	ui.Column(c).Fill().AlignItems(ui.Stretch).Children(func() {
		bar := c.TitleBar()
		fullScreen := m.window.IsFullScreen()
		headerHeight := float32(tabBarHeight)
		if m.nativeTabBarVisible(fullScreen) {
			m.drawTabBar(c, bar, fullScreen)
		} else if m.overview && m.selected > 0 {
			headerHeight = fullScreenBarHeight
			m.drawFullScreenBar(c, m.tabs[m.selected])
		}
		if m.libraryBar != bar {
			m.libraryBar = bar
			m.syncLibraryBar()
		}
		search := m.selected == 0 && m.overview && c.Shortcut(ui.Cmd, ui.KeyK)
		if search {
			m.overview = false
		}
		if m.overview {
			if m.selected == 0 {
				if m.viewer.front != nil {
					// MyGo returns the keyboard to the native grid when the WebView leaves the frame.
					ui.Box(c).Height(tabBarHeight).Shrink(0).Background(ui.Hex("#ffffff"))
					// Only announce the overview once we are drawing its first frame.
					m.syncLibraryBar()
					c.AnimationFrame()
				} else {
					ui.WebView(c, m.tabs[0].view).Height(tabBarHeight).Shrink(0)
				}
			}
			// No desktop may receive remote input, clipboard or file drops in the grid.
			if m.viewer.front != nil {
				m.setFront(nil)
				for _, tab := range m.tabs[1:] {
					tab.syncPreview(true)
				}
			}
			if i := m.drawOverview(c, headerHeight); i != 0 {
				m.closeTab(i)
			}
			return
		}
		tab := m.tabs[m.selected]
		if m.drawPageStatus(c, tab.pageState) {
			m.setFront(nil)
			return
		}
		m.setFront(tab.view.Page())
		ui.WebView(c, tab.view).Grow(1)
		if search {
			librarySearch.EmitPage(tab.view.Page(), true)
		}
	})
}

func (m *Manager) drawPageStatus(c *ui.Context, state pageState) bool {
	if state == pageReady {
		return false
	}
	label, color := m.tabText("正在连接", "Connecting"), tabMuted
	if state == pageFailed {
		label, color = m.tabText("连接页加载失败，请关闭后重新打开", "Could not load the desktop. Close and reopen this session."), ui.Hex("#b23d38")
	}
	ui.Box(c).Grow(1).Center().Background(tabHover).Children(func() {
		ui.Text(c, label).FontSize(15).FontWeight(600).TextColor(color)
	})
	return true
}
