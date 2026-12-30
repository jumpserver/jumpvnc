package main

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/jumpserver/jumpvnc/internal/config"
	"github.com/jumpserver/jumpvnc/internal/svncpassword"
)

const panelTestExternal = "ssh:\n  user: desktop\n  host_key_file: host\n  authorized_keys_file: keys\n  allow_vnc: true\n"
const panelTestBase = panelTestExternal + "vnc:\n  engine: libvncserver\n  executable: backend\n  password_file: password\n"

// Exercise native controls and protected config writes without an installed service.
func openSettingsPanel(t *testing.T, section uintptr) (*windowsTray, *trayService) {
	t.Helper()
	runtime.LockOSThread()
	t.Cleanup(runtime.UnlockOSThread)
	name := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(name, []byte(panelTestBase), 0600); err != nil {
		t.Fatal(err)
	}
	service := &trayService{ctx: t.Context(), state: serviceRunning, cancel: func() {}}
	tray := windowsTray{configPath: name, service: service}
	if section == idSectionConfirm {
		tray.registration = &serviceRegistration{configPath: name}
	}
	if err := tray.createWindow(); err != nil {
		t.Fatal(err)
	}
	// Another test in this process may need to register the same window classes.
	closeWindow := func(h uintptr) {
		atom, _, _ := user32.NewProc("GetClassLongW").Call(h, ^uintptr(31)) // GCW_ATOM
		destroyWindow.Call(h)
		user32.NewProc("UnregisterClassW").Call(atom, tray.instance)
	}
	t.Cleanup(func() {
		tray.notify(nimDelete, tray.iconData())
		closeWindow(tray.window)
	})
	if err := tray.createPanel(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closeWindow(tray.panel.window) })
	tray.refreshPanelSettings(false)
	tray.showConnections(false)
	showServerWindow(tray.panel.window)
	clickPanelControl(installedControl(tray.panel.window, section))
	return &tray, service
}

func panelControlEnabled(h uintptr) bool {
	ok, _, _ := user32.NewProc("IsWindowEnabled").Call(h)
	return ok != 0
}

func clickPanelControl(h uintptr) { sendMessage.Call(h, 0x00f5, 0, 0) } // BM_CLICK

func TestMonitorSharingPanel(t *testing.T) {
	path := os.Getenv("JUMPVNC_MONITOR_SCREENSHOT")
	if path == "" || !windows.GetCurrentProcessToken().IsElevated() {
		t.Skip("requires an interactive Windows administrator desktop")
	}
	tray, service := openSettingsPanel(t, idSectionConfirm)
	p := &tray.panel
	selected := func() uintptr {
		i, _, _ := sendMessage.Call(p.monitorMode, cbGetCurSel, 0, 0)
		return i
	}
	if p.layout.current != idSectionConfirm || !panelControlEnabled(p.monitorMode) || selected() != 0 {
		t.Fatal("expected primary monitor only")
	}
	writeInstalledPanelScreenshot(t, p.window, path)
	for _, mode := range []uintptr{1, 0} {
		service.state = serviceRunning
		tray.updatePanel()
		sendMessage.Call(p.monitorMode, cbSetCurSel, mode, 0)
		sendMessage.Call(p.window, wmCommand, idMonitorMode|cbnSelChange<<16, p.monitorMode)
		if strings.Contains(controlText(p.monitorHint), "所有获准连接") != (mode == 1) || controlText(p.monitorNotice) == "" {
			t.Fatal("wrong monitor sharing notice")
		}
		if mode == 1 {
			writeInstalledPanelScreenshot(t, p.window, path+".all.png")
		}
		clickPanelControl(p.confirmSave)
		cfg, err := config.ReadSettings(tray.configPath)
		if err != nil || cfg.VNC.ShareAllMonitors != (mode == 1) || cfg.VNC.ConnectToRDPSession ||
			selected() != mode || service.state != serviceRestarting || controlText(p.monitorNotice) != "" {
			t.Fatalf("failed to apply monitor setting %d: %v", mode, err)
		}
	}
	if err := os.WriteFile(tray.configPath, []byte(panelTestExternal), 0600); err != nil {
		t.Fatal(err)
	}
	tray.refreshPanelSettings(false)
	if panelControlEnabled(p.monitorMode) || !strings.Contains(controlText(p.monitorHint), "仅内置") {
		t.Fatal("external VNC server should not allow selecting shared monitors")
	}
}

func TestClipboardPanel(t *testing.T) {
	path := os.Getenv("JUMPVNC_CLIPBOARD_SCREENSHOT")
	if path == "" {
		t.Skip("requires an interactive Windows desktop")
	}
	tray, service := openSettingsPanel(t, idSectionClipboard)
	name := tray.configPath
	load := func(yaml string) {
		t.Helper()
		if err := os.WriteFile(name, []byte(yaml), 0600); err != nil {
			t.Fatal(err)
		}
		tray.refreshPanelSettings(false)
	}
	enabled, click := panelControlEnabled, clickPanelControl
	p := &tray.panel.clipboard
	if tray.panel.layout.current != idSectionClipboard || !p.selected().ToLocal || !p.selected().ToRemote || enabled(p.save) {
		t.Fatal("default clipboard permissions incorrect")
	}
	click(p.copy)
	if !enabled(p.save) || controlText(p.notice) == "" || p.selected() != (config.ClipboardPolicy{ToRemote: true}) {
		t.Fatal("disabling copy should leave paste enabled and warn before restart")
	}
	writeInstalledPanelScreenshot(t, tray.panel.window, path)
	click(p.save)
	cfg, err := config.ReadSettings(name)
	if err != nil || !cfg.VNC.DisableClipboardToLocal || cfg.VNC.DisableClipboardToRemote ||
		service.state != serviceRestarting || enabled(p.save) {
		t.Fatalf("unexpected persisted clipboard settings or missing restart: %v", err)
	}
	service.state = serviceRunning
	load(panelTestBase + "  view_only: true\n")
	if !enabled(p.copy) || enabled(p.paste) || p.selected().ToRemote {
		t.Fatal("view-only must prevent enabling paste")
	}
	load(panelTestBase + "  view_only: true\n  confirmation: always\n")
	if enabled(p.copy) || enabled(p.paste) || p.selected() != (config.ClipboardPolicy{}) {
		t.Fatal("screen-only must disable both directions")
	}
	load("invalid: true")
	if enabled(p.copy) || enabled(p.paste) || enabled(p.save) || controlText(p.hint) == "" {
		t.Fatal("invalid settings must disable editing")
	}
}

func TestWatermarkPanel(t *testing.T) {
	path := os.Getenv("JUMPVNC_WATERMARK_SCREENSHOT")
	if path == "" {
		t.Skip("requires an interactive Windows desktop")
	}
	tray, service := openSettingsPanel(t, idSectionWatermark)
	p := &tray.panel.watermark
	enabled, click := panelControlEnabled, clickPanelControl
	position, _, _ := sendMessage.Call(p.position, cbGetCurSel, 0, 0)
	if tray.panel.layout.current != idSectionWatermark || p.saved == nil || panelChecked(p.enabled) ||
		controlText(p.color) != "#FFFFFF" || controlText(p.fontSize) != "自动" ||
		!panelChecked(p.showTime) || position != 0 || controlText(p.opacity) != "12" || enabled(p.save) {
		t.Fatal("unexpected watermark defaults")
	}
	click(p.enabled)
	if hint := controlText(p.hint); !enabled(p.save) || !strings.Contains(hint, "直连") || !strings.Contains(hint, "无需重连") {
		t.Fatalf("expected a live update notice for direct connections, got %q", hint)
	}
	setControlText(p.opacity, "0")
	if enabled(p.save) || !p.invalid {
		t.Fatal("invalid opacity allowed")
	}
	setControlText(p.opacity, "18")
	setControlText(p.text, strings.Repeat("文", 129))
	if enabled(p.save) || !p.invalid {
		t.Fatal("oversize watermark allowed")
	}
	setControlText(p.text, "生产环境")
	if !enabled(p.save) || p.invalid {
		t.Fatal("valid watermark rejected")
	}
	writeInstalledPanelScreenshot(t, tray.panel.window, path)
	save := func(want config.Watermark) {
		t.Helper()
		state := service.state
		click(p.save)
		cfg, err := config.ReadSettings(tray.configPath)
		if err != nil || cfg.VNC.Watermark != want || service.state != state || enabled(p.save) || controlText(p.hint) != "" {
			t.Fatalf("watermark = %+v, service state %d -> %d, err = %v", cfg.VNC.Watermark, state, service.state, err)
		}
	}
	want := config.Watermark{Enabled: true, Text: "生产环境", Opacity: 18}
	save(want)
	setControlText(p.color, "#1234xx")
	if enabled(p.save) || !p.invalid || !strings.Contains(controlText(p.hint), "#RRGGBB") {
		t.Fatal("invalid color allowed")
	}
	setControlText(p.color, "#117a63")
	if !enabled(p.save) || p.colorRef() != 0x637a11 || swapRedBlue(p.colorRef()) != 0x117a63 {
		t.Fatal("incorrect Windows color conversion")
	}
	want.Color = "#117A63"
	save(want)
	size := func(value string) {
		setControlText(p.fontSize, value)
		sendMessage.Call(tray.panel.window, wmCommand, idWatermarkSize|cbnEditChange<<16, p.fontSize)
	}
	for _, bad := range []string{"", "0", "101", "1.5"} {
		size(bad)
		if enabled(p.save) || !p.invalid {
			t.Fatalf("invalid font size allowed: %q", bad)
		}
	}
	size("23")
	want.FontSize = 23
	save(want)
	cfg, err := config.ReadSettings(tray.configPath)
	tray.refreshWatermarkSettings(cfg, err)
	if controlText(p.color) != want.Color || controlText(p.fontSize) != "23" || enabled(p.save) {
		t.Fatal("failed to reload saved watermark style")
	}
	sendMessage.Call(p.fontSize, cbSetCurSel, 0, 0)
	sendMessage.Call(tray.panel.window, wmCommand, idWatermarkSize|cbnEditChange<<16, p.fontSize)
	want.FontSize = 0
	save(want)
	sendMessage.Call(p.position, cbSetCurSel, 4, 0)
	sendMessage.Call(tray.panel.window, wmCommand, idWatermarkPosition|cbnSelChange<<16, p.position)
	if !enabled(p.save) {
		t.Fatal("position change must enable saving")
	}
	want.Position = "bottom-right"
	save(want)

	// The first row starts selected. Each option must change just its own flag.
	fields := []struct {
		control uintptr
		checked bool
		flag    *bool
	}{
		{p.hostname, true, &want.HideHostname}, {p.clientIP, true, &want.HideClientIP},
		{p.code, true, &want.HideCode}, {p.showTime, true, &want.HideTime},
		{p.user, false, &want.ShowUser}, {p.serverIP, false, &want.ShowServerIP},
		{p.permission, false, &want.ShowPermission}, {p.currentTime, false, &want.ShowCurrentTime},
	}
	for _, field := range fields {
		if panelChecked(field.control) != field.checked {
			t.Fatalf("wrong default for %s", controlText(field.control))
		}
		click(field.control)
		*field.flag = true
		if !enabled(p.save) || !strings.Contains(controlText(p.hint), "无需重连") {
			t.Fatalf("missing live update for %s", controlText(field.control))
		}
		save(want)
	}
	cfg, err = config.ReadSettings(tray.configPath)
	tray.refreshWatermarkSettings(cfg, err)
	for _, field := range fields {
		if panelChecked(field.control) == field.checked {
			t.Fatalf("failed to reload %s", controlText(field.control))
		}
		if !field.checked {
			click(field.control)
			*field.flag = false
		}
	}
	save(want) // Only custom text remains.
	setControlText(p.text, "  ")
	if enabled(p.save) || !p.invalid || !strings.Contains(controlText(p.hint), "至少选择一项") {
		t.Fatal("enabled empty watermark allowed")
	}
	setControlText(p.text, "")
	want.Text = ""
	click(p.enabled)
	want.Enabled = false
	save(want)
	service.state = serviceStopped
	click(p.enabled)
	if enabled(p.save) || !p.invalid {
		t.Fatal("re-enabled empty watermark allowed")
	}
	click(p.currentTime)
	want.ShowCurrentTime = true
	want.Enabled = true
	save(want)
	tray.refreshWatermarkSettings(config.Config{}, nil)
	for _, field := range fields {
		if enabled(field.control) {
			t.Fatalf("disabled desktop still allows editing %s", controlText(field.control))
		}
	}
	if enabled(p.enabled) || enabled(p.text) || enabled(p.color) || enabled(p.pick) || enabled(p.fontSize) || enabled(p.save) || controlText(p.hint) == "" {
		t.Fatal("disabled desktop must prevent watermark editing")
	}
}

func TestWriteSFTPRootPreservesConfigACL(t *testing.T) {
	dir := t.TempDir()
	for _, file := range []string{"host", "authorized"} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte("fixture"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "exchange"), 0700); err != nil {
		t.Fatal(err)
	}
	name := filepath.Join(dir, "config.yaml")
	original := []byte("ssh:\n  user: desktop\n  host_key_file: host\n  authorized_keys_file: authorized\nsftp:\n  mode: read_only\n  root: old\n")
	if err := os.WriteFile(name, original, 0600); err != nil {
		t.Fatal(err)
	}
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	sd, err := windows.SecurityDescriptorFromString("D:P(A;;FA;;;" + user.User.Sid.String() + ")(A;;FA;;;SY)")
	if err != nil {
		t.Fatal(err)
	}
	acl, _, err := sd.DACL()
	if err != nil {
		t.Fatal(err)
	}
	if err := windows.SetNamedSecurityInfo(name, windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, acl, nil); err != nil {
		t.Fatal(err)
	}
	readACL := func() string {
		t.Helper()
		sd, err := windows.GetNamedSecurityInfo(name, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
		if err != nil {
			t.Fatal(err)
		}
		return sd.String()
	}
	before := readACL()
	if err := writeSFTPRoot(name, "exchange"); err != nil {
		t.Fatal(err)
	}
	if after := readACL(); after != before {
		t.Fatalf("config ACL changed from %q to %q", before, after)
	}
	cfg, err := config.ReadSettings(name)
	if err != nil || cfg.SFTP.Root != "exchange" || cfg.SFTP.Mode != "read_only" {
		t.Fatalf("unexpected saved settings: %+v, %v", cfg.SFTP, err)
	}
}

func TestWriteDesktopPassword(t *testing.T) {
	name := filepath.Join(t.TempDir(), svncpassword.Filename)
	original := []byte("oldpass\r\n")
	if err := os.WriteFile(name, original, 0600); err != nil {
		t.Fatal(err)
	}
	if err := writeDesktopPassword(name, "1234567"); err == nil {
		t.Fatal("accepted an invalid password")
	}
	if current, err := os.ReadFile(name); err != nil || !bytes.Equal(current, original) {
		t.Fatalf("invalid edit changed the file, read error: %v", err)
	}
	if err := writeDesktopPassword(name, "12345678"); err != nil {
		t.Fatal(err)
	}
	password, err := svncpassword.Read(name)
	if err != nil || string(password) != "12345678" {
		t.Fatalf("backend cannot read the saved password, read error: %v", err)
	}
}
