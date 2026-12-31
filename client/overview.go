package main

import (
	"net"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
)

var (
	overviewCheck = tabIcon("M5 12l4 4L19 6")
	overviewBack  = tabIcon("M20 5v9H4m5-5-5 5 5 5")
)

// Identical VNC addresses behind different gateways can refer to different machines.
type desktopTarget struct {
	address, transport, gateway, jump string
}

func (p Profile) desktopTarget() desktopTarget {
	p = p.withDefaults()
	host, port := p.Host, p.Port
	target := desktopTarget{transport: p.Transport}
	if p.Transport != "vnc" {
		target.jump = p.Jump
	}
	if p.Transport == "forward" || p.Transport == "" {
		target.transport = "forward"
		target.gateway = net.JoinHostPort(strings.Trim(host, "[]"), strconv.Itoa(port))
		host, port = p.VNCHost, p.VNCPort
		if host == "" {
			host = "127.0.0.1"
		}
	}
	target.address = net.JoinHostPort(strings.Trim(host, "[]"), strconv.Itoa(port))
	return target
}

// Keep the old session's identity until it actually connects to the new target.
func (tab *workspaceTab) updateDetails(lib Library, folders map[string]string) (renamed bool) {
	server, err := lib.server(tab.serverID)
	if err != nil || tab.desktopTarget != server.Profile.desktopTarget() {
		return false
	}
	tab.folder = folders[server.FolderID]
	if tab.title == server.Name {
		return false
	}
	tab.title = server.Name
	return true
}

func (m *Manager) updateTabDetails(lib Library) {
	if len(m.tabs) < 2 {
		return
	}
	folders := make(map[string]string, len(lib.Folders))
	for _, f := range lib.Folders {
		folders[f.ID] = f.Name
	}
	renamed := false
	for _, tab := range m.tabs[1:] {
		if tab.updateDetails(lib, folders) {
			renamed = true
			page := tab.view.Page()
			desktopTitle.EmitPage(page, tab.title)
			for child, monitor := range m.viewer.monitors {
				if monitor.owner == page {
					child.Window().SetTitle(monitor.title(tab.title))
				}
			}
		}
	}
	if renamed {
		m.window.Invalidate()
	}
}

type overviewCaption struct {
	label, folder string
	width         float32
	twoLines      bool
}

// Return the tab to close after the grid has finished iterating over m.tabs.
func (m *Manager) drawOverview(c *ui.Context, headerHeight float32) (closeIndex int) {
	count := len(m.tabs) - 1
	overview := ui.Column(c.Key("desktop-overview"))
	// A focused grid takes Escape before a tooltip under the pointer.
	if count < 1 || overview.Shortcut(0, ui.KeyEscape) || c.Shortcut(0, ui.KeyEscape) {
		m.overview = false
		return 0
	}
	w, h := c.Size()
	columns := min(count, 4, max(1, int(w/200)))
	gapX, gapY := float32(8), float32(8)
	if count == 4 {
		columns, gapX, gapY = 2, 22, 12
	}
	names := make(map[string]int, count)
	for _, tab := range m.tabs[1:] {
		names[tab.title]++
	}
	twoLines := len(names) < count
	captionHeight := float32(24)
	if twoLines {
		captionHeight += 22
	}
	// Keep up to three rows in view. More sessions scroll under the fixed header.
	rows := float32(min(3, (count+columns-1)/columns))
	width := (w - 32 - gapX*float32(columns-1)) / float32(columns)
	height := max(128, min((width-8)*10/16+8+captionHeight, (h-headerHeight-40-12-gapY*(rows-1))/rows))
	inset := float32(16)
	if count == 4 {
		// Center the grid around the previews, leaving room for long folder names.
		width = min(width, max(332, (height-captionHeight-8)*16/10+8))
		inset = (w - width*2 - gapX) / 2
	}
	overview.Grow(1).AlignItems(ui.Stretch).Background(tabHover).Children(func() {
		ui.Row(c).Height(40).Shrink(0).Padding(0, 16).Gap(8).Children(func() {
			ui.Text(c, m.tabText("全部会话", "All sessions")).FontSize(13).FontWeight(600).TextColor(tabInk)
			ui.Text(c, strconv.Itoa(count)).FontSize(12).TextColor(tabMuted)
			ui.Box(c).Grow(1)
			label := m.tabText("返回桌面", "Return to desktop")
			if m.selected == 0 {
				label = m.tabText("返回连接管理", "Return to connections")
			}
			back := tabButton(c, "back", label).Padding(0, 6)
			if back.Hovered() || back.FocusVisible() {
				back.Background(ui.Hex("#dce3e2"))
			}
			back.Children(func() {
				ui.Icon(c, overviewBack).Size(16, 16).TextColor(tabMuted)
				ui.Text(c, label).FontSize(12).TextColor(tabMuted)
			})
			if back.Clicked() {
				m.overview = false
			}
		})
		ui.Scroll(c).Grow(1).Padding(4, inset, 8).AlignItems(ui.Stretch).Children(func() {
			ui.Grid(c).Columns(columns).GapX(gapX).GapY(gapY).FocusGroup(ui.Horizontal).Children(func() {
				// MyGo's vertical focus group advances one item, not one grid row.
				tiles := make([]ui.Element, count)
				target := -1
				for i, tab := range m.tabs[1:] {
					caption := overviewCaption{label: tab.title, width: width, twoLines: twoLines}
					if names[tab.title] > 1 && tab.address != "" {
						caption.folder = tab.folder
						if caption.folder == "" {
							caption.folder = m.tabText("未分类", "Uncategorized")
						}
						caption.label += " · " + caption.folder + " · " + tab.address
					}
					card := ui.Box(c.Key(tab.id)).Height(height)
					hovered := card.Hovered()
					card.Children(func() {
						tile := tab.drawOverviewTile(c, m.selected == i+1, hovered, caption)
						// The library has no current desktop, but arrow navigation needs a starting point.
						if i+1 == max(1, m.selected) && tile.Bounds().W == 0 {
							tile.Focus().ScrollIntoView()
						}
						tiles[i] = tile
						if tile.Shortcut(0, ui.KeyUp) {
							target = i - columns
						} else if tile.Shortcut(0, ui.KeyDown) {
							target = i + columns
						}
						if overviewClose(c, m.closeLabel+" "+caption.label, hovered) {
							closeIndex = i + 1
						} else if tile.Clicked() {
							m.selected, m.overview = i+1, false
						}
					})
				}
				if target >= 0 && target < count {
					tiles[target].Focus().ScrollIntoView()
				}
			})
		})
	})
	return closeIndex
}

func overviewClose(c *ui.Context, label string, visible bool) bool {
	// Keep arrow navigation on desktops and expose close separately to assistive technology.
	b := ui.Box(c.Key("close")).Absolute().Top(4).Right(4).Size(30, 30).Center().KeepFocus().
		Role(ui.RoleButton).Label(label).Tooltip(label).IgnoreInput(!visible)
	if !visible {
		b.Opacity(0)
	}
	b.Children(func() {
		bg, ink := ui.Hex("#ffffff"), tabMuted
		if b.Hovered() {
			bg, ink = tabHover, tabInk
		}
		ui.Box(c).Size(24, 24).Center().Radius(12).Background(bg).Border(1, ui.Hex("#dce3e2")).Children(func() {
			ui.Icon(c, closeIcon).Size(16, 16).TextColor(ink)
		})
	})
	return b.Clicked()
}

func (tab *workspaceTab) drawOverviewTile(c *ui.Context, active, hovered bool, caption overviewCaption) ui.Element {
	tile := ui.ButtonBase(c).Column().AlignItems(ui.Stretch).Fill().Radius(8).
		Label(caption.label).FocusRingColor(tabPrimary).FocusRingOffset(1)
	if active {
		tile.Current(ui.CurrentItem)
	}
	tile.Children(func() {
		frame := ui.Box(c).Grow(1).Radius(10).Padding(4)
		ink := tabMuted
		if active {
			ink = tabPrimary
			frame.Border(2, tabPrimary).Padding(2)
		} else if hovered {
			frame.Border(2, tabMuted).Padding(2)
		}
		frame.Children(func() {
			ui.Box(c).Fill().Center().Radius(6).Clip().Background(ui.Hex("#dce3e2")).Children(func() {
				if tab.online && tab.preview != nil {
					ui.Image(c, tab.preview).Fill().Fit(ui.Contain)
				} else {
					ui.Icon(c, desktopIcon).Size(24, 24).TextColor(tabMuted)
				}
			})
		})
		ui.Row(c).Height(24).Gap(8).Padding(0, 6).Children(func() {
			ui.Box(c).Size(6, 6).Radius(3).Background(ui.Hex(tab.signalColor()))
			name := ui.Text(c, tab.title).Grow(1).Tooltip(caption.label).SingleLine().FontSize(12).TextColor(ink)
			if active {
				name.FontWeight(600)
				ui.Icon(c, overviewCheck).Size(14, 14).TextColor(tabPrimary)
			}
		})
		if caption.twoLines {
			ui.Row(c).Height(22).Padding(0, 6, 0, 20).Gap(8).Justify(ui.SpaceBetween).Children(func() {
				if caption.folder != "" {
					ui.Text(c, caption.folder).Tooltip(caption.label).FontSize(12).TextColor(tabMuted).SingleLine().
						Padding(1, 6).Radius(4).Background(ui.Hex("#e4e9e9"))
					overviewAddress(c, tab.address, (caption.width-34)*.55)
				}
			})
		}
	})
	return tile
}

func overviewAddress(c *ui.Context, address string, width float32) {
	// Leave the separator visible even when the host is ellipsized.
	port := strings.LastIndexByte(address, ':')
	ui.Row(c).MaxWidth(width).Shrink(0).Tooltip(address).Children(func() {
		ui.Text(c, address[:port]).SingleLine().FontSize(12).TextColor(tabMuted)
		ui.Text(c, address[port:]).SingleLine().Shrink(0).FontSize(12).FontWeight(600).TextColor(tabInk)
	})
}
