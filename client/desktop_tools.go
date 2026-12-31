package main

import (
	"runtime"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

var (
	transferIcon       = tabIcon("M7 20V4m-4 4 4-4 4 4m6-4v16m-4-4 4 4 4-4")
	clipboardIcon      = tabIcon("M9 5H6a2 2 0 0 0-2 2v13a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V7a2 2 0 0 0-2-2h-3M9 3h6v4H9z")
	keyboardIcon       = tabIcon("M4 5h16a2 2 0 0 1 2 2v10a2 2 0 0 1-2 2H4a2 2 0 0 1-2-2V7a2 2 0 0 1 2-2ZM6 9h.1M10 9h.1M14 9h.1M18 9h.1M6 12h.1M10 12h.1M14 12h.1M18 12h.1M8 15.5h8")
	settingsIcon       = tabIcon("M4 7h7m4 0h5M4 17h2m4 0h10 M11 4v6 M7 14v6")
	pinIcon            = tabIcon("m16 3 5 5m-6-4-5 5H6l-2 2 9 9 2-2v-4l5-5M3 21l5.5-5.5")
	unpinIcon          = tabIcon("m3 3 18 18M3 21l5-5m0-7H6l-2 2 9 9 2-2v-3M12 7l3-3m1-1 5 5m-1 1-3 3")
	fullScreenIcon     = tabIcon("M9 3H3v6 M15 3h6v6 M21 15v6h-6 M9 21H3v-6")
	exitFullScreenIcon = tabIcon("M3 9h6V3 M15 3v6h6 M21 15h-6v6 M9 21v-6H3")
)

func (m *Manager) returnToDesktop(tab *workspaceTab) {
	if m.overview {
		m.overview = false
		m.setFront(tab.view.Page())
	}
}

func (m *Manager) runTool(tab *workspaceTab, action string) {
	m.returnToDesktop(tab)
	tab.view.Focus()
	desktopTool.EmitPage(tab.view.Page(), action)
}

func (m *Manager) drawPin(c *ui.Context, tab *workspaceTab) {
	icon, label, action := pinIcon, m.tabText("固定显示", "Pin toolbar"), "pin"
	if tab.pinned {
		icon, label, action = unpinIcon, m.tabText("取消固定", "Unpin"), "unpin"
	}
	pin := tabButton(c, "pin", label).Width(30).Checked(tab.pinned)
	ink := tabMuted
	if tab.pinned {
		pin.Background(tabSelected)
		ink = tabPrimary
	}
	pin.Children(func() { ui.Icon(c, icon).Size(16, 16).TextColor(ink) })
	if pin.Clicked() {
		m.runTool(tab, action)
	}
}

func (m *Manager) drawWindowActions(c *ui.Context, tab *workspaceTab, fullScreen bool) {
	if tab.online {
		m.drawPin(c, tab)
	}
	if tab.online || fullScreen {
		label, icon := m.tabText("进入全屏", "Enter full screen"), fullScreenIcon
		if fullScreen {
			label, icon = m.tabText("退出全屏", "Exit full screen"), exitFullScreenIcon
		}
		full := tabButton(c, "full-screen", label).Width(30)
		full.Children(func() { ui.Icon(c, icon).Size(16, 16).TextColor(tabMuted) })
		if full.Clicked() {
			m.window.SetFullScreen(!fullScreen)
		}
	}
}

func (tab *workspaceTab) toolButton(c *ui.Context, key, label string, icon *ui.SVG, enabled, compact bool) ui.Element {
	b := tabButton(c, key, label).Disabled(!enabled)
	if !enabled {
		b.Opacity(.42)
	}
	b.Children(func() {
		ui.Icon(c, icon).Size(16, 16).TextColor(tabPrimary)
		if !compact {
			ui.Text(c, label).FontSize(13).FontWeight(500).TextColor(tabInk).SingleLine()
		}
		if key == "files" && tab.transferring {
			ui.Box(c).Absolute().Right(2).Top(2).Size(6, 6).Radius(3).Background(tabPrimary)
		}
	})
	return b
}

const fullScreenBarHeight = 56

// The desktop WebView is hidden while the native overview owns keyboard focus.
func (m *Manager) drawFullScreenBar(c *ui.Context, tab *workspaceTab) {
	divider := func() { ui.Box(c).Size(1, 18).Background(ui.Hex("#dce3e2")) }
	button := func(action, label string, icon *ui.SVG) {
		b := tab.toolButton(c, action, label, icon, action == "settings" || !tab.viewOnly, false).
			Height(32).Gap(8).Padding(0, 10)
		if b.Clicked() {
			m.runTool(tab, action)
		}
	}
	ui.Row(c).Height(fullScreenBarHeight).Center().Shrink(0).Background(tabHover).Children(func() {
		ui.Row(c).Gap(3).Padding(4).AlignItems(ui.Center).Radius(12).Background(ui.Hex("#ffffff")).
			Border(1, ui.Hex("#dce3e2")).Shadow(0, 2, 6, 0, ui.Hex("#07152320")).Children(func() {
			ui.Row(c).Gap(6).Padding(0, 7).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, desktopIcon).Size(16, 16).TextColor(tabPrimary)
				ui.Text(c, tab.title).Tooltip(tab.title).SingleLine().MaxWidth(162).FontSize(13).FontWeight(600).TextColor(tabInk)
			})
			divider()
			button("settings", m.tabText("工具", "Tools"), settingsIcon)
			divider()
			if tab.filesAvailable {
				button("files", m.filesLabel, transferIcon)
			}
			button("clipboard", m.tabText("剪贴板", "Clipboard"), clipboardIcon)
			if tab.windows {
				button("cad", "Ctrl+Alt+Del", keyboardIcon)
			}
			divider()
			m.drawTabPicker(c)
			m.drawPin(c, tab)
		})
	})
}

type toolHover struct {
	inside, open bool
	entered      time.Time
}

func (m *Manager) drawDesktopTools(c *ui.Context, tab *workspaceTab, width float32, strip ui.Element) {
	if !tab.online {
		ui.Box(c).Size(width, tabBarHeight)
		return
	}
	zone := ui.Row(c.Key("tools-"+tab.id)).Size(width, tabBarHeight).Gap(4).Center()
	state := ui.Local(zone, "hover", func() toolHover { return toolHover{} })
	hover := zone.Hovered() && c.WindowActive()
	if hover && runtime.GOOS == "darwin" && m.window != nil {
		// WKWebView can take over mouse movement without a native leave.
		zone.PointerPosition()
		cursor, bounds := mygo.Screen.CursorScreenPoint(), m.window.ContentBounds()
		x, y := cursor.X-bounds.X-bounds.Width/2, cursor.Y-bounds.Y
		hover = x >= -int(width)/2 && x < int(width)/2 && y >= 0 && y < tabBarHeight
	}
	if hover && !state.inside {
		state.entered = c.Now()
	}
	state.inside = hover
	if !hover {
		state.entered = time.Time{}
	}
	outside := zone.PressedOutside()
	if outside && strip.PressedInside() && m.window != nil && !m.overview {
		desktopTool.EmitPage(tab.view.Page(), "dismiss")
	}
	if outside || zone.Shortcut(0, ui.KeyEscape) || !c.WindowActive() || tab.pinned {
		state.open = false
		state.entered = time.Time{}
	} else if zone.PressedInside() {
		state.open = true
	} else if !state.open && !state.entered.IsZero() {
		if left := 250*time.Millisecond - c.Now().Sub(state.entered); left > 0 {
			c.After(left)
		} else {
			state.open = true
		}
	}
	show := state.open || tab.pinned
	compact := width == 196
	inner := (width-12)/4 + 5
	outer := (width-12)/2 - inner
	button := func(key, label string, icon *ui.SVG, w float32, enabled bool) ui.Element {
		return tab.toolButton(c, key, label, icon, enabled, compact).Width(w)
	}
	zone.Children(func() {
		if show {
			keys := button("keyboard", m.tabText("组合键", "Send keys"), keyboardIcon, outer, !tab.viewOnly)
			keys.Menu(func(menu *ui.Menu) {
				if tab.windows && menu.Item("Ctrl+Alt+Del").Chosen() {
					m.runTool(tab, "cad")
				}
				if menu.Item("Alt+Tab").Chosen() {
					m.runTool(tab, "alt-tab")
				}
				if tab.windows && menu.Item(m.tabText("Windows 键", "Windows key")).Chosen() {
					m.runTool(tab, "win-key")
				}
			})
		} else {
			ui.Box(c).Width(outer)
		}
		files := button("files", m.filesLabel, transferIcon, inner, tab.filesAvailable && !tab.viewOnly).Expanded(tab.filesOpen)
		if tab.filesOpen {
			files.Background(tabSelected)
		}
		if files.Clicked() {
			m.runTool(tab, "files")
		}
		clip := button("clipboard", m.tabText("剪贴板", "Clipboard"), clipboardIcon, inner, !tab.viewOnly)
		if clip.Clicked() {
			m.runTool(tab, "clipboard")
		}
		if files.FocusVisible() || clip.FocusVisible() {
			state.open = true
		}
		if show {
			if button("settings", m.tabText("显示设置", "Settings"), settingsIcon, outer, true).Clicked() {
				m.runTool(tab, "settings")
			}
		} else {
			ui.Box(c).Width(outer)
		}
	})
}
