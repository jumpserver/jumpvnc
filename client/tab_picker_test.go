package main

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestTabPickerTogglesOverview(t *testing.T) {
	m := Manager{tabs: []*workspaceTab{{}, {id: "one"}, {id: "two"}}, selected: 2}
	view := ui.NewTester(m.drawTabPicker, 240, tabBarHeight)
	for _, want := range []bool{true, false} {
		if err := view.Click("全部会话 · 2"); err != nil {
			t.Fatal(err)
		}
		if m.overview != want || m.selected != 2 {
			t.Fatalf("overview=%v, selected=%d", m.overview, m.selected)
		}
	}
}

func TestOverviewBarKeepsActionsCentered(t *testing.T) {
	tab := &workspaceTab{online: true, id: "primary", title: strings.Repeat("A long desktop name ", 12), filesAvailable: true, windows: true, rttMillis: 21}
	m := &Manager{selected: 1, tabs: []*workspaceTab{{}, tab}, filesLabel: "文件传输", libraryLabel: "连接管理", networkLabel: "连接状态", closeLabel: "关闭"}
	m.tabs = append(m.tabs, make([]*workspaceTab, 14)...)
	for _, width := range []int{1340, 1180, 880} {
		for _, en := range []bool{false, true} {
			m.locale = "zh-CN"
			if en {
				m.locale = "en"
			}
			m.filesLabel = m.tabText("文件传输", "File transfer")
			clip := m.tabText("剪贴板", "Clipboard")
			settings := m.tabText("显示设置", "Settings")
			view := ui.NewTester(func(c *ui.Context) {
				ui.Column(c).Fill().AlignItems(ui.Stretch).Children(func() {
					m.drawTabBar(c, ui.TitleBar{Left: 74, Right: 138}, false)
					ui.Box(c).Grow(1)
				})
			}, width, 180)
			files, ok := view.Access(m.filesLabel)
			copy, found := view.Access(clip)
			if !ok || !found || files.Disabled || copy.Disabled || files.Bounds.X+files.Bounds.W > copy.Bounds.X ||
				math.Abs(float64(files.Bounds.X+copy.Bounds.X+copy.Bounds.W)-float64(width)) > 1 {
				t.Fatalf("quick actions off center at %d: %+v %+v", width, files, copy)
			}
			disconnect := m.tabText("断开", "Disconnect") + " " + tab.title
			full := m.tabText("进入全屏", "Enter full screen")
			for _, name := range []string{m.libraryLabel, tab.title, m.networkLabel, full, disconnect} {
				b, found := view.Access(name)
				if !found || b.Bounds.X < 74 || b.Bounds.X+b.Bounds.W > float32(width-138) || b.Bounds.Y+b.Bounds.H > 42 {
					t.Fatalf("clipped %q at %d: %+v", name, width, b.Bounds)
				}
			}
			end, _ := view.Access(disconnect)
			screen, _ := view.Access(full)
			wantLabel := width == 1340 || (width == 1180 && !en)
			if end.Bounds.X <= screen.Bounds.X+screen.Bounds.W || (end.Bounds.W > 30) != wantLabel {
				t.Fatalf("disconnect misplaced at %d (%s): %+v, fullscreen %+v", width, m.locale, end.Bounds, screen.Bounds)
			}
			if _, ok := view.Access(m.closeLabel + " " + tab.title); ok {
				t.Fatal("extra close button beside the session name")
			}
			check := func(want bool) {
				t.Helper()
				if _, present := view.Access(settings); present != want {
					t.Fatalf("settings visible=%t want %t", present, want)
				}
				if b, _ := view.Access(clip); b.Bounds != copy.Bounds {
					t.Fatal("clipboard moved when tools expanded")
				}
				if want {
					b, _ := view.Access(settings)
					net, _ := view.Access(m.networkLabel)
					if b.Bounds.X+b.Bounds.W > net.Bounds.X {
						t.Fatal("expanded tools overlap the network indicator")
					}
				}
			}
			check(false)
			view.Move(float32(width)/2+42, 18)
			view.Advance(249 * time.Millisecond)
			check(false)
			view.Advance(time.Millisecond)
			check(true)
			view.Move(500, 92)
			view.Advance(time.Second)
			check(true)
			view.ClickAt(500, 92)
			check(false)
			if _, ok := view.AccessByRole(ui.RoleButton, tab.title); ok {
				t.Fatal("the session name should be a static title")
			}
			if err := view.Click(m.tabText("全部会话", "All sessions") + " · 15"); err != nil || !m.overview {
				t.Fatal("session count did not open overview", err)
			}
			if _, ok := view.Access(disconnect); ok {
				t.Fatal("disconnect still visible in overview")
			}
			if err := view.Click(m.libraryLabel); err != nil || m.overview || m.selected != 0 {
				t.Fatal("home did not return to the library", err)
			}
			m.selected = 1
		}
	}
}

func TestOverviewPinnedToolsAndViewOnly(t *testing.T) {
	tab := &workspaceTab{online: true, id: "first", title: "Desktop", pinned: true, filesOpen: true, filesAvailable: true}
	m := &Manager{tabs: []*workspaceTab{{}, tab}, selected: 1, filesLabel: "文件传输", closeLabel: "关闭"}
	v := ui.NewTester(func(c *ui.Context) { m.drawTabBar(c, ui.TitleBar{}, false) }, 1180, 100)
	v.ClickAt(550, 82)
	if b, ok := v.Access("文件传输"); !ok || b.Disabled || !b.Expanded {
		t.Fatal("pinned file action unavailable")
	}
	if err := v.Click("组合键"); err != nil {
		t.Fatal(err)
	}
	if got := v.Menu(); len(got) != 1 || got[0] != "Alt+Tab" {
		t.Fatal("non-Windows session exposed Windows keys", got)
	}
	v.CloseMenu()
	tab.windows = true
	v.Frame()
	if err := v.Click("组合键"); err != nil {
		t.Fatal(err)
	}
	if got := v.Menu(); len(got) != 3 || got[0] != "Ctrl+Alt+Del" {
		t.Fatal("missing Windows keys", got)
	}
	v.CloseMenu()
	tab.viewOnly = true
	tab.filesOpen = false
	v.Frame()
	for _, name := range []string{"组合键", "剪贴板", "文件传输"} {
		if b, ok := v.Access(name); !ok || !b.Disabled {
			t.Fatalf("%s should be disabled", name)
		}
	}
	tab.online = false
	v.Frame()
	if _, ok := v.Access("文件传输"); ok {
		t.Fatal("offline desktop shows file transfer")
	}
	if b, ok := v.Access("关闭 Desktop"); !ok || b.Bounds.X < 590 || b.Disabled {
		t.Fatal("offline desktop cannot be closed from the right")
	}
}
