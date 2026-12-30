package main

import (
	"fmt"
	"strconv"
	"time"

	"github.com/egoist/mygo/ui"
)

var (
	tabArrowIcon   = tabIcon("M6 9l6 6 6-6")
	disconnectIcon = tabIcon("M10 3H5q-2 0-2 2v14q0 2 2 2h5M9 12h12m-5-5 5 5-5 5")
	signalIcon     = tabIcon("M4 18v-2M9 18v-6M14 18V8M19 18V4")
	tabPrimary     = ui.Hex("#117863")
	tabInk         = ui.Hex("#233132")
	tabMuted       = ui.Hex("#59676a")
	tabHover       = ui.Hex("#f1f4f4")
	tabSelected    = ui.Hex("#e5f0ee")
)

func (m *Manager) tabText(zh, en string) string {
	if m.locale == "en" {
		return en
	}
	return zh
}

func tabButton(c *ui.Context, key, label string) ui.Element {
	b := ui.ButtonBase(c.Key(key)).Height(30).Gap(4).Radius(6).Label(label).Tooltip(label).
		FocusRingColor(tabPrimary).FocusRingOffset(1)
	if b.Hovered() || b.FocusVisible() {
		b.Background(tabHover)
	}
	return b
}

func (m *Manager) drawTabPicker(c *ui.Context) {
	count := strconv.Itoa(len(m.tabs) - 1)
	label := m.tabText("全部会话", "All sessions") + " · " + count
	b := tabButton(c, "overview", label).Padding(0, 6).Expanded(m.overview)
	ink := tabMuted
	if m.overview {
		b.Background(tabSelected)
		ink = tabPrimary
	}
	b.Children(func() {
		ui.Icon(c, libraryIcon).Size(16, 16).TextColor(ink)
		ui.Text(c, count).FontSize(13).FontWeight(500).TextColor(ink)
	})
	if b.Clicked() {
		m.overview = !m.overview
	}
}

func (m *Manager) drawTabBar(c *ui.Context, bar ui.TitleBar, fullScreen bool) {
	width, _ := c.Size()
	selected := m.selected
	tab := m.tabs[selected]
	center := float32(360)
	if m.locale == "en" {
		center = 422
	}
	if width-center < 2*max(bar.Left+174, bar.Right+204) {
		center = 196
	}
	side := (width - center) / 2
	closed := false
	strip := ui.Row(c).Width(width).Height(tabBarHeight).Shrink(0).AlignItems(ui.Center).
		Background(ui.Hex("#ffffff")).Padding(0, bar.Right+8, 0, bar.Left+8).DragWindow()
	strip.Children(func() {
		left := side - bar.Left - 8
		ui.Row(c).Width(left).AlignItems(ui.Center).Children(func() {
			home := tabButton(c, "library", m.libraryLabel).Width(30)
			home.Children(func() { ui.Icon(c, libraryIcon).Size(16, 16).TextColor(tabMuted) })
			if home.Clicked() {
				m.selected = 0
				m.overview = false
			}
			name := tabButton(c, "current", tab.title).Padding(0, 6).Expanded(m.overview)
			name.Children(func() {
				ui.Icon(c, desktopIcon).Size(16, 16).TextColor(ui.Hex(tab.signalColor()))
				ui.Text(c, tab.title).SingleLine().MaxWidth(left - 88).FontSize(13).FontWeight(600).TextColor(tabInk)
				ui.Icon(c, tabArrowIcon).Size(14, 14).TextColor(tabMuted)
			})
			if name.Clicked() {
				m.overview = !m.overview
			}
		})
		m.drawDesktopTools(c, tab, center, strip)
		right := side - bar.Right - 8
		ui.Row(c).Width(right).Gap(4).Justify(ui.End).AlignItems(ui.Center).Children(func() {
			label, icon := m.closeLabel, closeIcon
			showLabel := true
			if tab.online {
				label, icon = m.tabText("断开", "Disconnect"), disconnectIcon
				room := right
				if !m.overview {
					// Reserve the divider, gaps and button before deciding whether to show latency.
					w, _ := c.MeasureText(0, ui.Span{Text: label, Size: 13, Weight: 500})
					room -= 9 + 32 + w
					showLabel = room >= 160
				}
				status := tabButton(c, "network", m.networkLabel).Padding(0, 6)
				status.Children(func() {
					ui.Icon(c, signalIcon).Size(16, 16).TextColor(ui.Hex(tab.signalColor()))
					if room >= 230 && tab.rttMillis >= 0 {
						text := fmt.Sprintf("%d ms", tab.rttMillis)
						if tab.rttMillis == 0 {
							text = "< 1 ms"
						}
						ui.Text(c, text).FontSize(12).TextColor(tabMuted).SingleLine()
					}
				})
				if status.Clicked() {
					m.returnToDesktop(tab)
					b := status.Bounds()
					networkStatus.EmitPage(tab.view.Page(), b.X+b.W/2)
				}
			}
			m.drawTabPicker(c)
			m.drawWindowActions(c, tab, fullScreen)
			if m.overview {
				return
			}
			ui.Box(c).Size(1, 19).Background(ui.Hex("#dce3e2"))
			end := tabButton(c, "close-"+tab.id, label+" "+tab.title)
			if showLabel {
				end.Padding(0, 6)
			} else {
				end.Width(30)
			}
			ink := tabMuted
			if tab.online && (end.Hovered() || end.FocusVisible()) {
				ink = ui.Hex("#b23d38")
				end.Background(ink.Alpha(.1))
			}
			end.Children(func() {
				ui.Icon(c, icon).Size(16, 16).TextColor(ink)
				if showLabel {
					ui.Text(c, label).FontSize(13).FontWeight(500).TextColor(ink).SingleLine()
				}
			})
			closed = end.Clicked()
		})
		ui.Box(c).Absolute().Left(0).Right(0).Bottom(0).Height(1).Background(ui.Hex("#dce3e2"))
	})
	if closed && m.closeTab(selected) {
		if m.selected == 0 {
			c.CloseToast("disconnect")
		} else if tab.online {
			c.AddToast(ui.Toast{ID: "disconnect", Title: m.tabText("已断开 ", "Disconnected from ") + tab.title, Timeout: 1450 * time.Millisecond})
		}
	}
}
