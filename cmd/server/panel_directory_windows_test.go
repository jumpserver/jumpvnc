package main

import (
	"os"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

func TestDirectoryNavigationPanel(t *testing.T) {
	if os.Getenv("JUMPVNC_WATERMARK_SCREENSHOT") == "" || !windows.GetCurrentProcessToken().IsElevated() {
		t.Skip("requires an interactive Windows administrator desktop")
	}
	tray, _ := openSettingsPanel(t, idSectionConfirm)
	p := &tray.panel
	d := &p.layout.directory
	rect := func(h uintptr) panelRect {
		var r panelRect
		user32.NewProc("GetWindowRect").Call(h, uintptr(unsafe.Pointer(&r)))
		user32.NewProc("MapWindowPoints").Call(0, p.window, uintptr(unsafe.Pointer(&r)), 2)
		return r
	}
	side := func(id uintptr) uintptr { return installedControl(p.window, id) }
	open := func(page uintptr) {
		if panelControlVisible(side(page)) {
			clickPanelControl(side(page))
		} else if p.layout.current != page || d.collapsed {
			clickPanelControl(d.folds[page])
		}
	}
	checkDirectory := func() {
		t.Helper()
		if !d.active || !d.folded || len(d.sections) != len(directoryOrder) || d.offset != 0 ||
			rect(side(idSectionConfirm)).Top >= rect(side(idSectionClipboard)).Top {
			t.Fatalf("unexpected settings directory: %+v", d)
		}
		if r := rect(p.monitorMode); !panelControlVisible(p.monitorMode) || r.Right > rect(d.viewport).Left+d.left+d.column ||
			r.Top < panelHeaderHeight || r.Bottom > panelHeaderHeight+450 {
			t.Fatalf("connection controls are anchored to the window instead of the section: %+v", r)
		}
		if !panelControlVisible(p.settingsSave) || rect(p.settingsSave).Top < rect(d.viewport).Bottom {
			t.Fatal("pending settings bar should sit below the scrollable directory")
		}
		if panelControlVisible(d.effect) != d.fixedPreview {
			t.Fatal("fixed preview should only appear in the maximized layout")
		}
	}
	setControlText(p.watermark.text, "draft")
	checkDirectory()
	compact := rect(d.folds[idSectionClipboard]).Top
	for _, mode := range []uintptr{0, 1, 2, 0} {
		selectPanelOption(d.sheet, idConfirmMode, mode)
		want := mode != 0
		if panelControlVisible(p.confirmSeconds) != want || panelControlVisible(p.confirmWaitHint) != want ||
			(rect(d.folds[idSectionClipboard]).Top > compact) != want {
			t.Fatalf("timeout row did not follow confirmation mode %d with footer visible", mode)
		}
	}
	original, originalSide := rect(p.monitorMode), rect(side(idSectionConfirm))
	before := p.selectedConnection()
	showWindow.Call(p.window, 3)
	checkDirectory()
	var client panelRect
	user32.NewProc("GetClientRect").Call(p.window, uintptr(unsafe.Pointer(&client)))
	if d.fixedPreview != (client.Right >= 1024 && client.Bottom >= 540) {
		t.Fatalf("unexpected maximized preview layout for %+v", client)
	}
	if d.fixedPreview {
		if rect(d.effect).Left != rect(d.viewport).Right ||
			rect(p.settingsSave).Right != rect(d.effect).Right-d.left || rect(p.settingsSummary).Left != panelSidebarWidth+d.left {
			t.Fatal("fixed preview or two-ended action bar misaligned")
		}
	}
	checkGroups := func() {
		t.Helper()
		saveRect := rect(p.settingsSave)
		// The address picker is hidden when the server has a single address.
		fields := map[uintptr]uintptr{
			idSectionConfirm: p.monitorMode, idSectionClipboard: p.clipboard.copy,
			idSectionFiles: p.rootInput, idSectionWatermark: p.watermark.text,
			idSectionAccess: p.access.protocol.value, idSectionService: p.version,
			idSectionAdvanced: installedControl(d.sheet, idSectionPassword),
		}
		for i, section := range directoryOrder {
			open(section.page)
			if p.layout.current != section.page || d.collapsed || rect(p.settingsSave) != saveRect ||
				!panelControlVisible(d.folds[section.page]) || !panelControlVisible(fields[section.page]) ||
				panelControlVisible(p.layout.pages[section.page][0]) {
				t.Fatalf("failed to expand %s", section.name)
			}
			if y := d.sections[i].top - d.offset; y < 0 || y+d.foldHeight > d.height {
				t.Fatalf("%s header is outside the viewport at %d", section.name, y)
			}
			if panelControlVisible(side(section.page)) && i+1 < len(d.sections) {
				next, _, _ := user32.NewProc("GetNextDlgTabItem").Call(p.window, side(section.page), 0)
				if next != side(d.sections[i+1].page) {
					t.Fatalf("sidebar tab order differs from display order after %d", section.page)
				}
			}
			for other, h := range d.folds {
				if other != section.page && (!panelControlVisible(h) || panelControlVisible(fields[other])) {
					t.Fatalf("expected only the header for section %d", other)
				}
			}
			access := section.page == idSectionAccess
			if panelControlVisible(p.access.choices) != (access && p.access.multiple) ||
				panelControlVisible(p.access.address.value) != (access && !p.access.multiple) {
				t.Fatal("unexpected address control visibility")
			}
			if panelControlVisible(p.watermark.preview) != (section.page == idSectionWatermark && !d.fixedPreview) {
				t.Fatalf("unexpected inline preview visibility in %s", section.name)
			}
		}
		clickPanelControl(d.folds[idSectionAdvanced])
		if !d.collapsed || panelControlVisible(installedControl(d.sheet, idSectionPassword)) {
			t.Fatal("clicking the open group should collapse it")
		}
		clickPanelControl(d.folds[idSectionWatermark])
		p.scrollDirectory(d.limit)
		if p.layout.current != idSectionWatermark || !panelControlVisible(p.watermark.text) || panelControlVisible(p.watermark.preview) == d.fixedPreview {
			t.Fatal("scroll changed the open group or duplicated the watermark preview")
		}
		open(idSectionConfirm)
	}
	checkGroups()
	if d.limit > 0 {
		scroll := windowMessage{window: p.monitorMode, message: 0x020a, wParam: 0xff880000}
		if !p.directoryInput(scroll) || d.offset == 0 || p.selectedConnection() != before {
			t.Fatal("wheel must move the directory without changing a combo")
		}
	}
	showWindow.Call(p.window, swRestore)
	checkDirectory()
	if d.fixedPreview || !panelControlVisible(d.folds[idSectionConfirm]) || rect(p.monitorMode) != original {
		t.Fatal("ordinary settings did not return on restore")
	}
	checkGroups()
	clickPanelControl(d.folds[idSectionAdvanced])
	clickPanelControl(installedControl(d.sheet, idSectionPassword))
	if p.layout.current != idSectionPassword || d.folded || !panelControlVisible(side(idSectionAdvanced)) ||
		p.layout.shows(idSectionAccess) || panelControlVisible(p.settingsSave) {
		t.Fatal("password must stay on a separate page")
	}
	setControlText(p.passwordInput, "test")
	showWindow.Call(p.window, swRestore)
	showWindow.Call(p.window, 3)
	if controlText(p.passwordInput) != "test" {
		t.Fatal("resizing discarded an edit on the same page")
	}
	clickPanelControl(side(idSectionAdvanced))
	if controlText(p.passwordInput) != "" || !p.layout.shows(idSectionAccess) || !panelControlVisible(p.settingsSave) {
		t.Fatal("returning from password failed")
	}
	showWindow.Call(p.window, swRestore)
	clickPanelControl(d.folds[idSectionFiles])
	user32.NewProc("SetFocus").Call(p.rootInput)
	p.revealDirectoryFocus()
	if r := rect(p.rootInput); r.Top < panelHeaderHeight || r.Bottom > d.height+panelHeaderHeight {
		t.Fatalf("focused input is clipped: %+v", r)
	}
	sendMessage.Call(d.viewport, 0x0115, 6, 0)
	if d.offset != 0 || p.layout.current != idSectionFiles || !panelControlVisible(p.rootInput) {
		t.Fatal("scrolling to the top changed the expanded group")
	}
	clickPanelControl(d.folds[idSectionClipboard])
	showWindow.Call(p.window, 3)
	showWindow.Call(p.window, swRestore)
	if !d.active || p.layout.current != idSectionClipboard || rect(side(idSectionConfirm)) != originalSide || controlText(p.watermark.text) != "draft" {
		t.Fatal("restoring lost the section, sidebar or draft")
	}
	open(idSectionConfirm)
	checkDirectory()
	if rect(p.monitorMode) != original || installedControl(d.sheet, idMonitorMode) != p.monitorMode {
		t.Fatal("normal window position or control changed")
	}
	showWindow.Call(p.window, 3)
	clickPanelControl(d.folds[idSectionWatermark])
	showWindow.Call(p.window, swRestore)
	if !d.active || p.layout.current != idSectionWatermark || p.watermark.sample.started.IsZero() || controlText(p.watermark.text) != "draft" ||
		!panelControlVisible(p.watermark.preview) || panelControlVisible(d.effect) {
		t.Fatal("restored watermark is not active")
	}
}
