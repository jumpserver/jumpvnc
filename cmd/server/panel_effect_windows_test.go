package main

import (
	"os"
	"testing"

	"golang.org/x/sys/windows"
)

func TestServiceStatusPanel(t *testing.T) {
	if os.Getenv("SVNC_TEST_SERVICE_TRAY_UI") != "1" || !windows.GetCurrentProcessToken().IsElevated() {
		t.Skip("requires an interactive Windows administrator desktop")
	}
	tray, service := openSettingsPanel(t, idSectionConfirm)
	p := &tray.panel
	const ssNotify = 0x100
	style, _, _ := getWindowLong.Call(p.status, ^uintptr(15)) // GWL_STYLE
	if style&(wsTabStop|ssNotify) != 0 {
		t.Fatal("service status should not be interactive")
	}
	clickPanelControl(p.layout.directory.folds[idSectionService])
	logButton := installedControl(p.window, menuServiceLog)
	for _, tc := range []struct {
		state          serviceState
		err            error
		label, summary string
		dot            uintptr
	}{
		{serviceRestarting, nil, "服务正在重启", "正在重启", serverSecondary},
		{serviceStopped, nil, "服务已停止", "已停止", serverSecondary},
		{serviceStopped, os.ErrPermission, "服务已停止（服务出错）", "已停止（服务出错）", serverDanger},
		{serviceUnavailable, os.ErrPermission, "无法读取服务状态", "无法读取服务状态", serverDanger},
		{serviceRunning, nil, "服务运行中", "运行中", serverPrimary},
	} {
		service.state, service.lastErr = tc.state, tc.err
		tray.updatePanel()
		label, summary := controlText(p.status), p.foldSummary(idSectionService)
		if label != tc.label || summary != tc.summary || p.statusDot != tc.dot {
			t.Fatalf("state %v: header %q, summary %q, dot %#x", tc.state, label, summary, p.statusDot)
		}
		if !panelControlVisible(logButton) || !panelControlEnabled(logButton) || controlText(logButton) != "查看日志" ||
			!panelControlVisible(p.lastError) || panelControlEnabled(p.lastError) != (tc.err != nil) || controlText(p.lastError) != "查看错误" {
			t.Fatalf("state %v: log access must remain available independently of the current error", tc.state)
		}
	}
}

func TestDirectoryEffectPanel(t *testing.T) {
	if os.Getenv("JUMPVNC_WATERMARK_SCREENSHOT") == "" || !windows.GetCurrentProcessToken().IsElevated() {
		t.Skip("requires an interactive Windows administrator desktop")
	}
	tray, _ := openSettingsPanel(t, idSectionConfirm)
	p := &tray.panel
	showWindow.Call(p.window, 3)
	check := func(page uintptr, want string) {
		t.Helper()
		if got := p.foldSummary(page); got != want {
			t.Fatalf("section %d preview = %q, want %q", page, got, want)
		}
	}
	check(idSectionConfirm, "仅主屏 · 无需确认")
	selectPanelOption(p.layout.directory.sheet, idMonitorMode, 1)
	check(idSectionConfirm, "全部屏幕 · 无需确认")
	if p.savedConnection.monitor != 0 {
		t.Fatal("preview must not apply draft changes")
	}
	for _, mode := range []string{"never", "always"} {
		data := panelTestBase + "  view_only: true\n  confirmation: " + mode + "\n"
		if err := os.WriteFile(tray.configPath, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		tray.refreshPanelSettings(false)
		selectPanelOption(p.layout.directory.sheet, idConfirmMode, 1)
		check(idSectionClipboard, "禁止复制和粘贴")
		selectPanelOption(p.layout.directory.sheet, idConfirmMode, 0)
		check(idSectionClipboard, "仅允许复制")
	}
}
