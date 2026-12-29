package main

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestTabPickerTracksDesktopIdentity(t *testing.T) {
	one := &workspaceTab{id: "one", title: "Web-01"}
	two := &workspaceTab{id: "two", title: "DB-02"}
	m := Manager{tabs: []*workspaceTab{{}, one}, selected: 1}
	view := ui.NewTester(m.drawTabPicker, 240, tabBarHeight)
	if _, ok := view.AccessByRole(ui.RoleMenuButton, ""); ok {
		t.Fatal("a single desktop should not need a picker")
	}

	m.tabs = append(m.tabs, two)
	view.Frame()
	if err := view.Click("全部会话 · 2"); err != nil {
		t.Fatal(err)
	}
	if got := view.Menu(); !slices.Equal(got, []string{one.title, two.title}) {
		t.Fatalf("unexpected session menu %q", got)
	}
	// A new tab can occupy the same slot while the system menu is open.
	m.tabs = slices.Insert(m.tabs, 2, &workspaceTab{id: "three", title: two.title})
	if err := view.ChooseMenuItem(two.title); err != nil {
		t.Fatal(err)
	}
	if m.selected != 3 || !two.reveal {
		t.Fatalf("selected tab %d, reveal %t", m.selected, two.reveal)
	}
}
