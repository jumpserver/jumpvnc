package main

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"testing"

	"github.com/egoist/mygo/ui"
)

func overviewFixture(count, selected int) (*Manager, *ui.Tester) {
	m := &Manager{tabs: []*workspaceTab{{}}, selected: selected, overview: true}
	for i := 1; i <= count; i++ {
		name := fmt.Sprintf("Desktop %02d", i)
		m.tabs = append(m.tabs, &workspaceTab{id: name, title: name, online: true})
	}
	view := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().AlignItems(ui.Stretch).Children(func() {
			ui.Box(c).Height(tabBarHeight)
			if m.overview {
				m.drawOverview(c)
			}
		})
	}, 1180, 780)
	return m, view
}

func TestOverviewShowsTwelveSessions(t *testing.T) {
	m, v := overviewFixture(12, 3)
	for _, size := range [][2]int{{1180, 780}, {880, 580}} {
		v.SetSize(size[0], size[1])
		for i, tab := range m.tabs[1:] {
			item, ok := v.AccessByRole(ui.RoleButton, tab.title)
			b := item.Bounds
			if !ok || !item.Focusable || (item.Current == ui.CurrentItem) != (i+1 == m.selected) || b.W < 180 || b.H < 128 ||
				b.Y < tabBarHeight+40 || b.Y+b.H > float32(size[1]) || b.X+b.W > float32(size[0]) {
				t.Fatalf("session %d at %v: %+v", i+1, size, item)
			}
		}
	}
	if err := v.Click("Desktop 08"); err != nil {
		t.Fatal(err)
	}
	if m.overview || m.selected != 8 {
		t.Fatalf("click selected %d, overview=%v", m.selected, m.overview)
	}
	m.overview = true
	v.Frame()
	if !v.Focused("Desktop 08") {
		t.Fatal("reopen did not focus the clicked desktop")
	}
}

func TestOverviewKeyboardAndBack(t *testing.T) {
	m, v := overviewFixture(24, 22)
	checkFocus := func(name string) {
		t.Helper()
		item, ok := v.AccessByRole(ui.RoleButton, name)
		if !ok || !item.Focused || item.Offscreen || item.Current != ui.CurrentItem || item.Bounds.Y < tabBarHeight+40 || item.Bounds.Y+item.Bounds.H > 780 || item.Bounds.H < 128 {
			t.Fatalf("current desktop not visible or focused: %+v", item)
		}
	}
	checkFocus("Desktop 22")
	v.Key(0, ui.KeyRight)
	v.Key(0, ui.KeyEnter)
	if m.overview || m.selected != 23 {
		t.Fatalf("keyboard selected %d, overview=%v", m.selected, m.overview)
	}
	m.overview = true
	v.Frame()
	checkFocus("Desktop 23")
	v.Key(0, ui.KeyHome)
	v.Key(0, ui.KeyEscape)
	if m.overview || m.selected != 23 {
		t.Fatalf("after Escape selected %d overview=%v", m.selected, m.overview)
	}
	m.overview = true
	m.locale = "en"
	v.Frame()
	checkFocus("Desktop 23")
	if err := v.Click("Return to desktop"); err != nil {
		t.Fatal(err)
	}
	if m.overview || m.selected != 23 {
		t.Fatal("close did not return to the same desktop")
	}
}

func TestOverviewCloseTargetsHoveredDesktopOnly(t *testing.T) {
	m := Manager{overview: true, selected: 2, closeLabel: "关闭", tabs: []*workspaceTab{
		{}, {id: "one", title: "同名桌面"}, {id: "two", title: "同名桌面", online: true},
	}}
	var closed []int
	v := ui.NewTester(func(c *ui.Context) {
		if i := m.drawOverview(c); i != 0 {
			closed = append(closed, i)
		}
	}, 880, 580)
	close, ok := v.AccessByRole(ui.RoleButton, "关闭 同名桌面")
	if !ok || close.Bounds.W != 30 || close.Bounds.H != 30 {
		t.Fatalf("missing close target: %+v", close)
	}
	x, y := close.Bounds.X+15, close.Bounds.Y+15
	before := v.Image().RGBAAt(int(x)-6, int(y))
	v.Move(x, y)
	if before == v.Image().RGBAAt(int(x)-6, int(y)) {
		t.Fatal("hover did not reveal close")
	}
	v.ClickAt(x, y)
	if len(closed) != 1 || closed[0] != 1 || !m.overview || m.selected != 2 {
		t.Fatalf("closed %v, selected %d, overview %v", closed, m.selected, m.overview)
	}
	v.Key(0, ui.KeyLeft)
	v.Key(0, ui.KeyEnter)
	if m.overview || m.selected != 1 || len(closed) != 1 {
		t.Fatal("close interfered with keyboard navigation")
	}
}

func TestOverviewHidesOfflinePreview(t *testing.T) {
	m, v := overviewFixture(1, 1)
	sample := image.NewRGBA(image.Rect(0, 0, 32, 20))
	draw.Draw(sample, sample.Bounds(), image.NewUniform(color.RGBA{255, 0, 0, 255}), image.Point{}, draw.Src)
	m.tabs[1].preview = ui.NewBitmap(sample)
	for _, online := range []bool{true, false} {
		m.tabs[1].online = online
		v.Frame()
		pixel := v.Image().RGBAAt(590, 390)
		if (pixel.R > 240 && pixel.G < 16) != online {
			t.Fatalf("online=%v, preview color=%v", online, pixel)
		}
	}
}
