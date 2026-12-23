package main

import (
	"context"
	"fmt"
	"log"
	"slices"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

const (
	tabBarHeight       = 32
	managerWindowTitle = "JumpVNC · 连接管理"
)

var networkStatus = mygo.NewEvent[float32]("tab-network-status")
var desktopForeground = mygo.NewEvent[bool]("desktop-foreground")
var toggleControls = mygo.NewEvent[bool]("toggle-desktop-controls")
var toggleFiles = mygo.NewEvent[bool]("toggle-file-transfer")
var viewerFileDrop = mygo.NewEvent[mygo.FileDropEvent]("viewer-file-drop")
var libraryTitleBar = mygo.NewEvent[ui.TitleBar]("library-titlebar")
var libraryShown = mygo.NewEvent[bool]("library-shown")

// Match the connection library's grid and monitor symbols.
var (
	libraryIcon        = tabIcon("M3 3h7v7H3z M14 3h7v7h-7z M3 14h7v7H3z M14 14h7v7h-7z")
	desktopIcon        = tabIcon("M5 4h14q2 0 2 2v9q0 2-2 2H5q-2 0-2-2V6q0-2 2-2z M12 17v4 M8 21h8")
	controlsIcon       = tabIcon("M4 7h7m4 0h5M4 17h2m4 0h10 M11 4v6 M7 14v6")
	fullScreenIcon     = tabIcon("M9 3H3v6 M15 3h6v6 M21 15v6h-6 M9 21H3v-6")
	exitFullScreenIcon = tabIcon("M3 9h6V3 M15 3v6h6 M21 15h-6v6 M9 21v-6H3")
	filesIcon          = tabIcon("M7 20V4m-4 4 4-4 4 4 M17 4v16m-4-4 4 4 4-4")
	closeIcon          = tabIcon("M6 6l12 12 M18 6L6 18")
)

func tabIcon(path string) *ui.SVG {
	return ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="` + path + `"/></svg>`))
}

type workspaceTab struct {
	serverID       string
	title          string
	view           *mygo.WebView
	online         bool
	signal         int
	filesAvailable bool
	filesOpen      bool
	transferring   bool
}

func (m *Manager) showWindow() {
	if m.window != nil && !m.window.IsDestroyed() {
		return
	}
	m.libraryLabel, m.closeLabel, m.controlLabel, m.networkLabel = "连接管理", "关闭", "工具", "网络状态"
	m.filesLabel = "文件传输"
	win := mygo.NewWindow(mygo.WindowOptions{
		Title: managerWindowTitle, Width: 1180, Height: 780, MinWidth: 880, MinHeight: 580,
		TitleBarStyle: mygo.TitleBarHidden, TitleBarHeight: tabBarHeight,
		TrafficLightPosition: &mygo.Point{X: 14, Y: 9},
		StateKey:             "connection-manager", Content: ui.View(m.drawWorkspace),
	})
	m.window = win
	win.OnClose(m.confirmWindowClose)
	win.OnEnterFullScreen(win.Invalidate)
	win.OnLeaveFullScreen(win.Invalidate)
	win.OnFileDrop(func(event *mygo.FileDropEvent) {
		if m.selected <= 0 || m.selected >= len(m.tabs) || event.Y < tabBarHeight {
			return
		}
		tab := m.tabs[m.selected]
		if !tab.filesOpen || !tab.filesAvailable || tab.transferring {
			return
		}
		// MyGo reports both native and WebView drops relative to the window.
		drop := *event
		drop.Y -= tabBarHeight
		viewerFileDrop.EmitPage(tab.view.Page(), drop)
	})
	win.OnClosed(func() {
		for _, tab := range m.tabs {
			m.viewer.detach(tab.view.Page())
		}
		m.tabs, m.selected = nil, 0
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
		opts.Message = fmt.Sprintf("关闭标签页“%s”？", tab.title)
		opts.Buttons = []string{"取消", "中断并关闭"}
		if m.locale == "en" {
			opts.Message = fmt.Sprintf("Close the “%s” tab?", tab.title)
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

func (m *Manager) SetTabLabels(ctx context.Context, library, close, controls, network, files string) {
	mygo.RunOnMain(func() {
		if len(m.tabs) > 0 && m.tabs[0].view.Page() == mygo.CallerPage(ctx) {
			m.libraryLabel, m.closeLabel, m.controlLabel, m.networkLabel = library, close, controls, network
			m.filesLabel = files
			libraryTitleBar.EmitPage(m.tabs[0].view.Page(), m.libraryBar)
			m.window.Invalidate()
		}
	})
}

func (m *Manager) SetTabSignal(ctx context.Context, online bool, signal int) {
	if signal < 0 || signal > 4 {
		return
	}
	page := mygo.CallerPage(ctx)
	mygo.RunOnMain(func() {
		for i, tab := range m.tabs {
			if i == 0 || tab.view.Page() != page {
				continue
			}
			if tab.online != online || tab.signal != signal {
				tab.online, tab.signal = online, signal
				m.window.Invalidate()
			}
			return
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
					m.window.Invalidate()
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
			tab.title = server.Name
			m.selected = i
			m.window.Invalidate()
			return nil
		}
	}
	view, err := m.window.NewWebView(mygo.WebViewOptions{BackgroundColor: "#e5e7eb"})
	if err != nil {
		return err
	}
	page := view.Page()
	page.OnContextMenu(filterViewerContextMenu)
	// A tab can finish loading after another desktop has already been selected.
	page.OnDOMReady(func() { desktopForeground.EmitPage(page, m.viewer.front == page) })
	m.viewer.mu.Lock()
	m.viewer.sessions[page] = &viewerSession{launch: launch, desktop: &Desktop{}, server: server, store: m.store}
	m.viewer.mu.Unlock()
	if err := page.LoadURL("/viewer.html"); err != nil {
		m.viewer.detach(page)
		view.Destroy()
		return err
	}
	m.tabs = append(m.tabs, &workspaceTab{serverID: server.ID, title: server.Name, view: view})
	m.selected = len(m.tabs) - 1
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

func (m *Manager) closeTab(i int) {
	if i <= 0 || i >= len(m.tabs) || !m.confirmClose(m.tabs[i], mygo.Dialog.Message) {
		return
	}
	view := m.tabs[i].view
	m.viewer.detach(view.Page())
	m.tabs = slices.Delete(m.tabs, i, i+1)
	if i < m.selected || m.selected == len(m.tabs) {
		m.selected--
	}
	view.Destroy()
	m.window.Invalidate()
}

func (m *Manager) drawTab(c *ui.Context, tabs ui.TabsParts, i int, item *workspaceTab) bool {
	name := item.title
	if i == 0 {
		name = m.libraryLabel
	}
	active := i == m.selected
	ink := ui.Hex("#52616a")
	closed := false
	group := ui.Row(c.Key(item.serverID)).Height(24).Padding(0, 4).Gap(1).Radius(5).AlignItems(ui.Center)
	if active {
		ink = ui.Hex("#25323a")
		group.Background(ui.Hex("#fafbfc"))
		if m.viewer.front != item.view.Page() {
			group.ScrollIntoView()
		}
	} else if group.Hovered() {
		group.Background(ui.Hex("#e5e9ec"))
	}
	group.Children(func() {
		if i > 0 {
			icon := ui.ButtonBase(c.Key("network")).Width(24).Height(24).Radius(4).
				Label(m.networkLabel + " · " + name).Tooltip(m.networkLabel).Disabled(!item.online)
			if icon.Hovered() || icon.FocusVisible() {
				icon.Background(ui.Hex("#dce4e5"))
			}
			color := ink
			if item.online {
				color = ui.Hex("#287b63")
				switch item.signal {
				case 1:
					color = ui.Hex("#a34735")
				case 2:
					color = ui.Hex("#90651e")
				}
			}
			icon.Children(func() { ui.Icon(c, desktopIcon).Width(14).Height(14).TextColor(color) })
			if icon.Clicked() {
				m.selected = i
				bounds := icon.Bounds()
				networkStatus.EmitPage(item.view.Page(), bounds.X+bounds.W/2)
			}
		}
		tab := tabs.Tab(i).Height(24).Padding(0, 4).Gap(5).AlignItems(ui.Center).Label(name).Tooltip(name)
		tab.Children(func() {
			if i == 0 {
				ui.Icon(c, libraryIcon).Width(13).Height(13).TextColor(ink)
			}
			label := ui.Text(c, name).FontSize(12).TextColor(ink).MaxWidth(180).SingleLine()
			if active {
				label.FontWeight(550)
			}
		})
		if i == 0 {
			return
		}
		action := m.closeLabel + " " + name
		close := ui.ButtonBase(c.Key("close")).Width(21).Height(24).Radius(4).Label(action).Tooltip(action)
		if close.Hovered() || close.FocusVisible() {
			close.Background(ui.Hex("#dce3e0"))
		}
		close.Children(func() {
			glyph := ui.Icon(c, closeIcon).Width(11).Height(11).TextColor(ink)
			if !active && !group.Hovered() && !close.Hovered() && !close.Focused() {
				glyph.Opacity(0)
			}
		})
		closed = close.Clicked()
	})
	return closed
}

func (m *Manager) drawFullScreenAction(c *ui.Context, fullScreen bool) {
	enter, exit := "全屏", "退出全屏"
	if m.locale == "en" {
		enter, exit = "Full screen", "Exit full screen"
	}
	label, icon := enter, fullScreenIcon
	if fullScreen {
		label, icon = exit, exitFullScreenIcon
	}
	if drawTabAction(c, "full-screen", label, icon, fullScreen, false) {
		m.window.SetFullScreen(!fullScreen)
	}
}

func (m *Manager) drawTabBar(c *ui.Context, bar ui.TitleBar, fullScreen bool) {
	toClose := -1
	ui.Row(c).Height(tabBarHeight).Shrink(0).Padding(0, bar.Right+6, 0, bar.Left+6).
		AlignItems(ui.Center).Background(ui.Hex("#dce1e5")).DragWindow().Children(func() {
		ui.ScrollHorizontal(c).Grow(1).Height(24).Children(func() {
			tabs := ui.TabsBase(c, &m.selected, len(m.tabs))
			tabs.List.Gap(3).Children(func() {
				for i, item := range m.tabs {
					if m.drawTab(c, tabs, i, item) {
						toClose = i
					}
				}
			})
		})
		if m.selected > 0 {
			tab := m.tabs[m.selected]
			if tab.filesAvailable && drawTabAction(c, "files", m.filesLabel, filesIcon, tab.filesOpen, tab.transferring) {
				toggleFiles.EmitPage(tab.view.Page(), true)
			}
		}
		if m.selected > 0 || fullScreen {
			m.drawFullScreenAction(c, fullScreen)
		}
		if m.selected > 0 && drawTabAction(c, "tools", m.controlLabel, controlsIcon, false, false) {
			toggleControls.EmitPage(m.tabs[m.selected].view.Page(), true)
		}
	})
	if toClose != -1 {
		m.closeTab(toClose)
	}
}

func drawTabAction(c *ui.Context, key, label string, icon *ui.SVG, active, busy bool) bool {
	button := ui.ButtonBase(c.Key(key)).Height(24).Margin(0, 0, 0, 4).Padding(0, 8).Radius(6).
		AlignItems(ui.Center).Gap(6).Label(label)
	ink := ui.Hex("#37454f")
	if active {
		button.Background(ui.Hex("#c9ddd6"))
		ink = ui.Hex("#205c49")
	} else if button.Hovered() || button.FocusVisible() {
		button.Background(ui.Hex("#cbd3d9"))
	}
	if key == "files" {
		button.Expanded(active)
	}
	button.Children(func() {
		ui.Icon(c, icon).Width(15).Height(15).TextColor(ink)
		ui.Text(c, label).FontSize(12).TextColor(ink).SingleLine()
		if busy {
			ui.Box(c).Width(5).Height(5).Radius(3).Background(ui.Hex("#158567"))
		}
	})
	return button.Clicked()
}

func (m *Manager) tabBarVisible(fullScreen bool) bool {
	// Keep the exit action available after the last desktop closes.
	return len(m.tabs) > 1 || fullScreen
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
	if m.selected == 0 {
		libraryShown.EmitPage(page, true)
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
		if m.tabBarVisible(fullScreen) {
			m.drawTabBar(c, bar, fullScreen)
			bar = ui.TitleBar{}
		}
		if m.libraryBar != bar {
			m.libraryBar = bar
			libraryTitleBar.EmitPage(m.tabs[0].view.Page(), bar)
		}
		current := m.tabs[m.selected].view
		m.setFront(current.Page())
		ui.WebView(c, current).Grow(1)
	})
}
