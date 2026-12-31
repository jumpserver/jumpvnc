package main

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"testing"
	"time"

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
				m.drawOverview(c, tabBarHeight)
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

func TestFullScreenOverview(t *testing.T) {
	current := &workspaceTab{id: "one", title: "上海分公司财务报表核对终端 · Production", online: true, windows: true, filesAvailable: true}
	m := Manager{selected: 1, tabs: []*workspaceTab{{}, current, {id: "two", title: "Test", online: true}}}
	for _, locale := range []string{"zh-CN", "en"} {
		m.locale = locale
		m.overview, m.selected = true, 1
		m.filesLabel = m.tabText("文件传输", "File transfer")
		v := ui.NewTester(func(c *ui.Context) {
			if m.overview {
				ui.Column(c).Fill().AlignItems(ui.Stretch).Children(func() {
					m.drawFullScreenBar(c, m.tabs[m.selected])
					m.drawOverview(c, fullScreenBarHeight)
				})
			}
		}, 880, 580)
		count := m.tabText("全部会话", "All sessions") + " · 2"
		right := float32(0)
		for _, name := range []string{m.tabText("工具", "Tools"), m.filesLabel, m.tabText("剪贴板", "Clipboard"), "Ctrl+Alt+Del", count, m.tabText("固定显示", "Pin toolbar")} {
			item, ok := v.AccessByRole(ui.RoleButton, name)
			b := item.Bounds
			if !ok || b.X < right || b.X+b.W > 880 || b.Y+b.H > fullScreenBarHeight || b.W < 30 {
				t.Fatalf("%s clipped or missing: %+v", name, item)
			}
			right = b.X + b.W
		}
		picker, _ := v.AccessByRole(ui.RoleButton, count)
		v.Move(picker.Bounds.X+12, picker.Bounds.Y+15)
		v.Advance(time.Second)
		v.Key(0, ui.KeyRight)
		v.Key(0, ui.KeyEscape)
		if m.overview || m.selected != 1 {
			t.Fatal("Escape should return to the current desktop even with a toolbar tooltip")
		}
		m.overview = true
		v.Frame()
		v.Key(0, ui.KeyRight)
		v.Key(0, ui.KeyEnter)
		if m.overview || m.selected != 2 {
			t.Fatalf("keyboard switch failed: selected %d, overview %t", m.selected, m.overview)
		}
	}
}

func TestOverviewFourDesktopsUseTwoRows(t *testing.T) {
	m, v := overviewFixture(4, 4)
	for _, size := range [][2]int{{880, 580}, {1180, 780}} {
		v.SetSize(size[0], size[1])
		var cards [4]ui.Rect
		for i, tab := range m.tabs[1:] {
			item, ok := v.AccessByRole(ui.RoleButton, tab.title)
			b := item.Bounds
			if !ok || item.Offscreen || b.W < 320 || b.Y+b.H > float32(size[1]) || b.X+b.W > float32(size[0]) {
				t.Fatalf("clipped desktop %d at %v: %+v", i, size, item)
			}
			cards[i] = b
		}
		if cards[0].X != cards[2].X || cards[1].X != cards[3].X || cards[0].Y != cards[1].Y ||
			cards[2].Y != cards[3].Y || cards[2].Y <= cards[0].Y+cards[0].H || cards[1].X <= cards[0].X+cards[0].W {
			t.Fatalf("expected two rows of two at %v: %v", size, cards)
		}
		v.Key(0, ui.KeyUp)
		if !v.Focused("Desktop 02") || m.selected != 4 {
			t.Fatal("up should focus the desktop above without switching sessions")
		}
		v.Key(0, ui.KeyDown)
		if !v.Focused("Desktop 04") {
			t.Fatal("down did not return focus to the same column")
		}
	}
}

func TestOverviewOnlyDisambiguatesOpenNames(t *testing.T) {
	m, v := overviewFixture(3, 2)
	m.closeLabel = "关闭"
	one, two, other := m.tabs[1], m.tabs[2], m.tabs[3]
	prod := Profile{Transport: "vnc", Host: "127.0.0.1", Port: 59803}
	test := Profile{Transport: "vnc", Host: "2001:db8::1", Port: 59804}
	one.title, one.serverID, one.desktopTarget = "财务报表", "prod", prod.desktopTarget()
	two.title, two.serverID, two.desktopTarget = one.title, "test", test.desktopTarget()
	other.address = "10.0.0.1:5900"
	lib := Library{
		Folders: []Folder{{ID: "a", Name: "生产环境"}, {ID: "b", Name: "测试环境"}},
		Servers: []Server{
			{ID: "prod", Name: one.title, FolderID: "a", Profile: prod},
			{ID: "test", Name: two.title, FolderID: "b", Profile: test},
		},
	}
	m.updateTabDetails(lib)
	for _, width := range []int{1180, 880} {
		v.SetSize(width, 580)
		label := "财务报表 · 测试环境 · [2001:db8::1]:59804"
		card, found := v.AccessByRole(ui.RoleButton, label)
		_, closeFound := v.AccessByRole(ui.RoleButton, "关闭 "+label)
		port, shown := v.Find(":59804")
		if !found || !closeFound || !shown || port.W < 25 || port.X+port.W > card.Bounds.X+card.Bounds.W ||
			!v.HasText("生产环境") || v.HasText("5900") || two.title != "财务报表" {
			t.Fatalf("incorrect overview at %d: %v, port=%v", width, v.Texts(), port)
		}
		name, ok := v.Find("财务报表")
		folder, hasFolder := v.Find("测试环境")
		if !ok || !hasFolder || folder.Y < name.Y+name.H || port.Y < name.Y+name.H || folder.X+folder.W >= port.X {
			t.Fatalf("unexpected caption at %d: name %v, folder %v, port %v", width, name, folder, port)
		}
	}
	lib.Servers[1].FolderID = "a"
	m.updateTabDetails(lib)
	v.Frame()
	if _, ok := v.AccessByRole(ui.RoleButton, "财务报表 · 生产环境 · [2001:db8::1]:59804"); !ok {
		t.Fatal("moving into the same folder lost the endpoint")
	}
	m.tabs = m.tabs[:2]
	m.selected = 1
	v.Frame()
	if v.HasText("生产环境") || v.HasText("59803") {
		t.Fatal("closing the other desktop left redundant details")
	}
}

func TestRenameOpenDesktop(t *testing.T) {
	m, v := overviewFixture(2, 2)
	p := Profile{Transport: "forward", Host: "gateway", Port: 22, VNCPort: 5900}
	one, two := m.tabs[1], m.tabs[2]
	one.title, one.serverID, one.desktopTarget = "财务报表", "prod", p.desktopTarget()
	two.title, two.serverID, two.desktopTarget = one.title, "test", p.desktopTarget()
	saved := Server{ID: "test", Name: "财务报表 · 测试", Profile: p}
	lib := Library{Servers: []Server{saved}}
	if one.updateDetails(lib, nil) || !two.updateDetails(lib, nil) || two.updateDetails(lib, nil) {
		t.Fatal("only the edited ID should change, once")
	}
	v.Frame()
	if one.title != "财务报表" || two.title != saved.Name ||
		!v.HasText(saved.Name) || v.HasText("5900") || !two.online || m.selected != 2 {
		t.Fatalf("unexpected tabs after rename: %v", v.Texts())
	}
	for _, changed := range []Profile{
		{Transport: "forward", Host: "other", Port: 22, VNCPort: 5900},
		{Transport: "forward", Host: "gateway", Port: 22, VNCPort: 5901},
		{Transport: "forward", Host: "gateway", Port: 22, VNCPort: 5900, Jump: "other"},
		{Transport: "vnc", Host: "127.0.0.1", Port: 5900},
	} {
		lib.Servers[0].Name, lib.Servers[0].Profile = "新机器", changed
		if two.updateDetails(lib, nil) || two.title != saved.Name || two.desktopTarget != p.desktopTarget() {
			t.Fatal("editing the target relabeled a running desktop")
		}
	}
}

func TestOverviewDesktopAddress(t *testing.T) {
	for _, tc := range []struct {
		profile Profile
		want    string
	}{
		{Profile{Transport: "vnc", Host: "[::1]"}, "[::1]:5900"},
		{Profile{Transport: "subsystem", Host: "desktop"}, "desktop:5922"},
		{Profile{Transport: "forward", Host: "gateway", Port: 22, VNCHost: "2001:db8::1", VNCPort: 5901}, "[2001:db8::1]:5901"},
		{Profile{Transport: "forward", Host: "gateway", VNCPort: 5902}, "127.0.0.1:5902"},
	} {
		if got := tc.profile.desktopTarget().address; got != tc.want {
			t.Errorf("desktop address = %q, want %q", got, tc.want)
		}
	}
}

func TestOverviewFromLibrary(t *testing.T) {
	m, v := overviewFixture(2, 0)
	first, found := v.AccessByRole(ui.RoleButton, "Desktop 01")
	if !found || !first.Focused || first.Current == ui.CurrentItem {
		t.Fatalf("expected keyboard focus without a current desktop: %+v", first)
	}
	if first.Bounds.Y < tabBarHeight+40+3 {
		t.Fatal("first row has no room for its focus ring")
	}
	if err := v.Click("返回连接管理"); err != nil || m.overview || m.selected != 0 {
		t.Fatal("back did not return to the library", err)
	}
	m.overview = true
	v.Frame()
	v.Key(0, ui.KeyEscape)
	if m.overview || m.selected != 0 {
		t.Fatal("escape did not return to the library")
	}
	m.overview = true
	v.Frame()
	v.Key(0, ui.KeyRight)
	v.Key(0, ui.KeyEnter)
	if m.overview || m.selected != 2 {
		t.Fatal("could not open a desktop from the library overview")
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
		if i := m.drawOverview(c, tabBarHeight); i != 0 {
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
