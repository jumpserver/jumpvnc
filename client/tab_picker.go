package main

import (
	"strconv"

	"github.com/egoist/mygo/ui"
)

var (
	tabStackIcon = tabIcon("M10 7h8a3 3 0 0 1 3 3v8a3 3 0 0 1-3 3h-8a3 3 0 0 1-3-3v-8a3 3 0 0 1 3-3Z M3 16V6a3 3 0 0 1 3-3h10")
	tabArrowIcon = tabIcon("M6 9l6 6 6-6")
)

func (m *Manager) drawTabPicker(c *ui.Context) {
	if len(m.tabs) < 3 { // The first tab is the connection library.
		return
	}
	count := strconv.Itoa(len(m.tabs) - 1)
	label := "全部会话"
	if m.locale == "en" {
		label = "All sessions"
	}
	button := ui.ButtonBase(c.Key("tab-picker")).Height(30).Margin(0, 0, 0, 8).Padding(0, 8).Radius(6).
		Gap(4).Label(label + " · " + count).Tooltip(label).FocusRingColor(ui.Hex("#117863")).FocusRingOffset(1)
	ink := ui.Hex("#59676a")
	if button.Hovered() || button.FocusVisible() {
		button.Background(ui.Hex("#f1f4f4"))
		ink = ui.Hex("#233132")
	}
	button.Children(func() {
		ui.Icon(c, tabStackIcon).Width(16).Height(16).TextColor(ink)
		ui.Text(c, count).FontSize(13).FontWeight(500).TextColor(ink)
		ui.Icon(c, tabArrowIcon).Width(16).Height(16).TextColor(ink)
	})
	button.Menu(func(menu *ui.Menu) {
		for i := 1; i < len(m.tabs); i++ {
			tab := m.tabs[i]
			if menu.Item(tab.title).ID(tab.id).Radio(i == m.selected).Chosen() {
				m.selected = i
				tab.reveal = true
			}
		}
	})
}
