package main

import (
	"strconv"

	"github.com/egoist/mygo/ui"
)

var (
	overviewCheck = tabIcon("M5 12l4 4L19 6")
	overviewBack  = tabIcon("M20 5v9H4m5-5-5 5 5 5")
)

// Return the tab to close after the grid has finished iterating over m.tabs.
func (m *Manager) drawOverview(c *ui.Context) (closeIndex int) {
	count := len(m.tabs) - 1
	if count < 1 || c.Shortcut(0, ui.KeyEscape) {
		m.overview = false
		return 0
	}
	w, h := c.Size()
	columns := min(count, 4, max(1, int(w/200)))
	// Keep up to three rows in view. More sessions scroll under the fixed header.
	rows := float32(min(3, (count+columns-1)/columns))
	width := (w - 32 - 8*float32(columns-1)) / float32(columns)
	height := max(128, min(width*10/16+28, (h-tabBarHeight-40-12-8*(rows-1))/rows))
	ui.Column(c.Key("desktop-overview")).Grow(1).AlignItems(ui.Stretch).Background(tabHover).Children(func() {
		ui.Row(c).Height(40).Shrink(0).Padding(0, 16).Gap(8).Children(func() {
			ui.Text(c, m.tabText("全部会话", "All sessions")).FontSize(13).FontWeight(600).TextColor(tabInk)
			ui.Text(c, strconv.Itoa(count)).FontSize(12).TextColor(tabMuted)
			ui.Box(c).Grow(1)
			label := m.tabText("返回桌面", "Return to desktop")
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
		ui.Scroll(c).Grow(1).Padding(0, 16, 12).AlignItems(ui.Stretch).Children(func() {
			ui.Grid(c).Columns(columns).Gap(8).FocusGroup(ui.Horizontal).Children(func() {
				for i, tab := range m.tabs[1:] {
					card := ui.Box(c.Key(tab.id)).Height(height)
					hovered := card.Hovered()
					card.Children(func() {
						open := tab.drawOverviewTile(c, m.selected == i+1, hovered)
						if overviewClose(c, m.closeLabel+" "+tab.title, hovered) {
							closeIndex = i + 1
						} else if open {
							m.selected, m.overview = i+1, false
						}
					})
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

func (tab *workspaceTab) drawOverviewTile(c *ui.Context, active, hovered bool) bool {
	tile := ui.ButtonBase(c).Column().AlignItems(ui.Stretch).Fill().Radius(8).
		Label(tab.title).FocusRingColor(tabPrimary).FocusRingOffset(1)
	if active {
		tile.Current(ui.CurrentItem)
		// Focus may already be on this tile when the grid reopens at the top.
		if tile.Bounds().W == 0 {
			tile.Focus().ScrollIntoView()
		}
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
		ui.Row(c).Height(20).Gap(8).Padding(0, 6).Children(func() {
			ui.Box(c).Size(6, 6).Radius(3).Background(ui.Hex(tab.signalColor()))
			label := ui.Text(c, tab.title).Tooltip(tab.title).Grow(1).SingleLine().FontSize(12).TextColor(ink)
			if active {
				label.FontWeight(600)
				ui.Icon(c, overviewCheck).Size(14, 14).TextColor(tabPrimary)
			}
		})
	})
	return tile.Clicked()
}
