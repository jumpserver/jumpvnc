package main

import (
	"os"
	"strings"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/jumpserver/jumpvnc/internal/config"
)

func TestDirectoryDraftsPanel(t *testing.T) {
	if os.Getenv("JUMPVNC_WATERMARK_SCREENSHOT") == "" || !windows.GetCurrentProcessToken().IsElevated() {
		t.Skip("requires an interactive Windows administrator desktop")
	}
	tray, service := openSettingsPanel(t, idSectionConfirm)
	p := &tray.panel
	restarts := 0
	service.cancel = func() { restarts++ }
	checkClean := func() {
		t.Helper()
		if p.layout.directory.footer || len(p.layout.directory.modified) != 0 ||
			panelControlVisible(p.settingsSave) || panelControlEnabled(p.settingsSave) ||
			panelControlVisible(p.settingsSummary) || panelControlVisible(p.settingsNotice) {
			t.Fatal("unchanged settings should not offer a save action")
		}
	}
	checkClean()
	root := t.TempDir()
	setControlText(p.rootInput, root)
	clickPanelControl(p.clipboard.copy)
	selectPanelOption(p.layout.directory.sheet, idConfirmMode, 1)
	setControlText(p.watermark.text, "生产环境")
	setControlText(p.watermark.opacity, "0")
	if !p.watermark.invalid || !panelControlVisible(p.settingsSave) || panelControlEnabled(p.settingsSave) {
		t.Fatal("an invalid watermark must block the shared save action")
	}
	tray.saveSettings()
	if data, err := os.ReadFile(tray.configPath); err != nil || string(data) != panelTestBase ||
		service.state != serviceRunning || restarts != 0 {
		t.Fatalf("invalid draft wrote the configuration or restarted the service: %v", err)
	}
	if controlText(p.rootInput) != root || p.clipboard.selected().ToLocal || p.selectedConnection().mode != 1 ||
		controlText(p.watermark.text) != "生产环境" || controlText(p.watermark.opacity) != "0" {
		t.Fatal("validation discarded pending changes")
	}
	setControlText(p.watermark.opacity, "18")
	checkPending := func() {
		t.Helper()
		summary := controlText(p.settingsSummary)
		for id, name := range map[uintptr]string{
			idSectionConfirm: "连接设置", idSectionClipboard: "剪贴板",
			idSectionFiles: "文件传输", idSectionWatermark: "画面水印",
		} {
			if !p.layout.directory.modified[id] || !strings.Contains(summary, name) {
				t.Fatalf("missing mark or summary for %s: %q", name, summary)
			}
		}
		if !panelControlVisible(p.settingsSave) || !panelControlEnabled(p.settingsSave) ||
			controlText(p.settingsSave) != "保存并重启服务" || !strings.Contains(controlText(p.settingsNotice), "断开") {
			t.Fatal("mixed settings need a single save action with a disconnection warning")
		}
	}
	checkPending()
	clickPanelControl(p.clipboard.copy)
	if p.layout.directory.modified[idSectionClipboard] || strings.Contains(controlText(p.settingsSummary), "剪贴板") ||
		len(p.layout.directory.modified) != 3 {
		t.Fatal("reverting one section must clear only that section's pending mark")
	}
	clickPanelControl(p.clipboard.copy)
	service.state = serviceRestarting
	tray.updatePanel()
	if panelControlEnabled(p.settingsSave) {
		t.Fatal("save should be disabled during a restart")
	}
	service.state = serviceRunning
	tray.updatePanel()
	checkPending()
	showWindow.Call(p.window, 3) // SW_MAXIMIZE
	checkPending()
	showWindow.Call(p.window, swRestore)
	checkPending()
	for _, page := range []uintptr{menuConnections, menuAbout} {
		tray.setPanelPage(page)
		if panelControlVisible(p.settingsSave) || panelControlEnabled(p.settingsSave) {
			t.Fatalf("settings save leaked onto page %d", page)
		}
		tray.saveSettings()
		clickPanelControl(installedControl(p.window, idRemoteBack))
		checkPending()
	}
	clickPanelControl(p.settingsSave)
	cfg, err := config.ReadSettings(tray.configPath)
	if err != nil || cfg.SFTP.Root != root || !cfg.VNC.ConfirmationEnabled() ||
		!cfg.VNC.DisableClipboardToLocal || cfg.VNC.Watermark.Text != "生产环境" || cfg.VNC.Watermark.Opacity != 18 ||
		service.state != serviceRestarting || restarts != 1 {
		t.Fatalf("expected all four drafts to apply together with one restart, got %d restarts: %v", restarts, err)
	}
	service.state = serviceRunning
	tray.updatePanel()
	checkClean()

	setControlText(p.watermark.text, "测试环境")
	if controlText(p.settingsSave) != "保存水印" || !panelControlEnabled(p.settingsSave) ||
		strings.Contains(controlText(p.settingsNotice), "断开") {
		t.Fatal("watermark-only edits must offer a live update")
	}
	clickPanelControl(p.settingsSave)
	cfg, err = config.ReadSettings(tray.configPath)
	if err != nil || cfg.VNC.Watermark.Text != "测试环境" || cfg.SFTP.Root != root ||
		service.state != serviceRunning || restarts != 1 {
		t.Fatalf("watermark-only save changed unrelated settings or restarted the service: %v", err)
	}
	checkClean()

	setControlText(p.rootInput, root+"-draft")
	tray.setPanelPage(idSectionSSH)
	if panelControlVisible(p.settingsSave) || panelControlEnabled(p.settingsSave) {
		t.Fatal("SSH must keep its independent save action")
	}
	tray.saveSettings()
	setControlText(p.sshListenInput, "127.0.0.1:5923")
	clickPanelControl(p.sshSave)
	cfg, err = config.ReadSettings(tray.configPath)
	if err != nil || cfg.SSH.Listen != "127.0.0.1:5923" || cfg.SFTP.Root != root ||
		service.state != serviceRestarting || restarts != 2 {
		t.Fatalf("SSH should save independently: %v", err)
	}
	service.state = serviceRunning
	tray.updatePanel()
	tray.setPanelPage(idSectionAccess)
	if controlText(p.access.port.value) != "5923" || controlText(p.rootInput) != root+"-draft" || !panelControlEnabled(p.settingsSave) {
		t.Fatal("SSH save should update connection information and preserve unrelated edits")
	}

	if err := os.WriteFile(tray.configPath, []byte(panelTestBase+"  view_only: true\n"), 0600); err != nil {
		t.Fatal(err)
	}
	tray.refreshPanelSettings(false)
	checkClean()
	tray.setPanelPage(idSectionClipboard)
	choose := func(mode uintptr) {
		selectPanelOption(p.layout.directory.sheet, idConfirmMode, mode)
		if panelControlEnabled(p.clipboard.copy) != (mode == 0) || panelControlEnabled(p.clipboard.paste) {
			t.Fatalf("wrong clipboard controls for confirmation mode %d", mode)
		}
	}
	checkCopy := func(allow bool) {
		t.Helper()
		want := "禁止复制和粘贴"
		if allow {
			want = "仅允许复制"
		}
		if p.clipboard.selected().ToLocal != allow || p.foldSummary(idSectionClipboard) != want {
			t.Fatalf("checkbox and summary must both show %q", want)
		}
	}
	choose(1)
	choose(2)
	checkCopy(false)
	if p.layout.directory.modified[idSectionClipboard] || !strings.Contains(controlText(p.clipboard.hint), "连接确认") {
		t.Fatal("masking copy must explain the restriction without editing the stored permission")
	}
	if path := os.Getenv("JUMPVNC_CLIPBOARD_SCREENSHOT"); path != "" {
		writeInstalledPanelScreenshot(t, p.window, path+".restricted.png")
	}
	choose(0)
	checkCopy(true)
	checkClean()
	if path := os.Getenv("JUMPVNC_CLIPBOARD_SCREENSHOT"); path != "" {
		writeInstalledPanelScreenshot(t, p.window, path+".restored.png")
	}
	clickPanelControl(p.clipboard.copy)
	choose(1)
	if edits, _ := tray.pendingSettings(); edits.clipboard == nil || edits.clipboard.ToLocal {
		t.Fatal("enabling confirmation must retain an explicit copy revocation")
	}
	choose(0)
	checkCopy(false)
	clickPanelControl(p.clipboard.copy)
	checkClean()
	selectPanelOption(p.layout.directory.sheet, idConfirmMode, 1)
	clickPanelControl(p.settingsSave)
	if service.state != serviceRestarting || panelControlEnabled(p.clipboard.copy) || p.clipboard.selected().ToLocal {
		t.Fatal("view-only with confirmation must disable copy")
	}
	service.state = serviceRunning
	tray.updatePanel()
	choose(0)
	checkCopy(true)
	clickPanelControl(p.clipboard.copy)
	clickPanelControl(p.settingsSave)
	cfg, err = config.ReadSettings(tray.configPath)
	if err != nil || cfg.VNC.ConfirmationEnabled() || !cfg.VNC.DisableClipboardToLocal {
		t.Fatalf("failed to save an explicit copy edit when removing confirmation: %v", err)
	}
}
