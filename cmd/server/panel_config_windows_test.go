package main

import (
	"bytes"
	"image"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
	"unsafe"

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
	tray.icon, _, _ = loadIcon.Call(tray.instance, jumpVNCIconID)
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
	tray.updatePanel()
	tray.refreshPanelSettings(false)
	tray.showConnections(false)
	showServerWindow(tray.panel.window)
	first := uintptr(idSectionClipboard)
	if tray.registration != nil {
		first = idSectionConfirm
	}
	if tray.panel.layout.current != first {
		t.Fatalf("default settings section = %d, want %d", tray.panel.layout.current, first)
	}
	if section != first {
		clickPanelControl(tray.panel.layout.directory.folds[section])
	}
	return &tray, service
}

func panelControlEnabled(h uintptr) bool {
	ok, _, _ := user32.NewProc("IsWindowEnabled").Call(h)
	return ok != 0
}

func panelControlVisible(h uintptr) bool {
	ok, _, _ := isWindowVisible.Call(h)
	return ok != 0
}

func clickPanelControl(h uintptr) { sendMessage.Call(h, 0x00f5, 0, 0) } // BM_CLICK

func TestAccessCopyPanel(t *testing.T) {
	if os.Getenv("JUMPVNC_TEST_ACCESS_COPY") != "1" {
		t.Skip("requires an interactive Windows desktop and clipboard")
	}
	tray, _ := openSettingsPanel(t, idSectionAccess)
	p := &tray.panel
	a := &p.access
	defer setWindowsClipboard(p.window, "")
	// Hold the real clipboard on another thread, as the desktop sync process can.
	opened := make(chan error)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		err := openPanelClipboard(0)
		opened <- err
		if err == nil {
			time.Sleep(20 * time.Millisecond)
			user32.NewProc("CloseClipboard").Call()
		}
	}()
	if err := <-opened; err != nil {
		t.Fatal(err)
	}
	if err := setWindowsClipboard(p.window, "clipboard-test"); err != nil || readInstalledClipboard(t) != "clipboard-test" {
		t.Fatalf("copy after short clipboard contention failed: %v", err)
	}
	if panelControlEnabled(a.password.copy) {
		t.Fatal("unmanaged password copy should be disabled")
	}
	if _, err := ensureInstallationKey(filepath.Join(filepath.Dir(tray.configPath), "host")); err != nil {
		t.Fatal(err)
	}
	const password = "test-only-access-copy"
	if err := os.WriteFile(filepath.Join(filepath.Dir(tray.configPath), "test-password"), []byte(password), 0600); err != nil {
		t.Fatal(err)
	}
	load := func(yaml string) {
		t.Helper()
		if err := os.WriteFile(tray.configPath, []byte(yaml), 0600); err != nil {
			t.Fatal(err)
		}
		tray.refreshPanelSettings(false)
	}
	load("ssh:\n  listen: '[2001:db8::31]:15922'\n  user: vncuser\n  host_key_file: host\n  password_file: test-password\n  allow_vnc: true\nvnc:\n  engine: libvncserver\n  executable: backend\n")
	check := func(field accessField, want string) {
		t.Helper()
		if !panelControlEnabled(field.copy) {
			t.Fatalf("disabled %s", controlText(field.copy))
		}
		clickPanelControl(field.copy)
		if readInstalledClipboard(t) != want || a.copied != field.copy {
			t.Fatalf("incorrect clipboard or feedback for %s", controlText(field.copy))
		}
	}
	check(a.address, "2001:db8::31")
	check(a.protocol, "SVNC")
	check(a.port, "15922")
	check(a.user, "vncuser")
	check(a.password, password)
	if controlText(a.password.value) != "••••••••" {
		t.Fatal("expected a fixed password mask")
	}
	sendMessage.Call(p.window, wmTimer, accessCopyTimer, 0)
	if a.copied != 0 {
		t.Fatal("copy feedback did not expire")
	}
	p.setAccessAddresses([]string{"192.0.2.1", "192.0.2.2"})
	sendMessage.Call(a.choices, cbSetCurSel, 1, 0)
	check(a.address, "192.0.2.2")
	tray.setPanelPage(idSectionSSH)
	if a.copied != 0 {
		t.Fatal("copy feedback persisted after leaving the page")
	}
	clickPanelControl(p.connectionCopy)
	if info := readInstalledClipboard(t); !strings.Contains(info, "15922") || strings.Contains(info, password) {
		t.Fatal("SSH copy must include connection details without the password")
	}
	setControlText(p.sshListenInput, "[2001:db8::42]:15923")
	clickPanelControl(p.connectionCopy)
	if info := readInstalledClipboard(t); !strings.Contains(info, "端口: 15923\r\n服务器: 2001:db8::42\r\n用户名: vncuser") || strings.Contains(info, password) {
		t.Fatal("SSH copy ignored the edited IPv6 endpoint or exposed a password")
	}
	load(panelTestBase)
	setControlText(p.sshListenInput, "192.0.2.31:5923")
	setControlText(p.sshUserInput, "ops")
	clickPanelControl(p.connectionCopy)
	if info := readInstalledClipboard(t); !strings.Contains(info, "端口: 5923\r\n服务器: 192.0.2.31\r\n用户名: ops\r\n主机指纹: SHA256:") {
		t.Fatal("SSH copy must use the unsaved address and user")
	}
	if data, err := os.ReadFile(tray.configPath); err != nil || string(data) != panelTestBase || !panelControlEnabled(p.sshSave) {
		t.Fatal("SSH copy must leave the edit pending")
	}
	if path := os.Getenv("JUMPVNC_CLIPBOARD_SCREENSHOT"); path != "" {
		writeInstalledPanelScreenshot(t, p.window, path+".ssh-copy.png")
	}
	tray.setPanelPage(idSectionAccess)
	longUser := strings.Repeat("test", 24)
	load(strings.Replace(panelTestBase, "user: desktop", "user: "+longUser, 1))
	check(a.user, longUser)
	load("invalid: [")
	for _, field := range []accessField{a.address, a.protocol, a.port, a.user, a.password} {
		if panelControlEnabled(field.copy) || controlText(field.value) != "" {
			t.Fatal("configuration error left a field available for copying")
		}
	}
}

func selectPanelOption(window, id, index uintptr) {
	h := installedControl(window, id)
	sendMessage.Call(h, cbSetCurSel, index, 0)
	sendMessage.Call(window, wmCommand, id|cbnSelChange<<16, h)
}

func TestMonitorSharingPanel(t *testing.T) {
	path := os.Getenv("JUMPVNC_MONITOR_SCREENSHOT")
	if path == "" || !windows.GetCurrentProcessToken().IsElevated() {
		t.Skip("requires an interactive Windows administrator desktop")
	}
	tray, service := openSettingsPanel(t, idSectionConfirm)
	p := &tray.panel
	if p.layout.current != idSectionConfirm || !panelControlEnabled(p.monitorMode) ||
		p.selectedConnection().monitor != 0 || controlText(p.monitorHint) != "" {
		t.Fatal("expected primary monitor only")
	}
	writeInstalledPanelScreenshot(t, p.window, path)
	for _, index := range []uintptr{1, 0} {
		all := index == 1
		service.state = serviceRunning
		tray.updatePanel()
		selectPanelOption(p.layout.directory.sheet, idMonitorMode, index)
		wantHint := []string{"", "之后接入的屏幕也会共享。"}[index]
		if controlText(p.monitorHint) != wantHint || controlText(p.settingsNotice) == "" || p.selectedConnection().monitor != index {
			t.Fatal("wrong monitor sharing notice")
		}
		cfg, err := config.ReadSettings(tray.configPath)
		if err != nil || cfg.VNC.ShareAllMonitors == all || service.state != serviceRunning {
			t.Fatal("selection changed the saved setting or restarted the service before applying")
		}
		if all {
			writeInstalledPanelScreenshot(t, p.window, path+".all.png")
		}
		clickPanelControl(p.settingsSave)
		cfg, err = config.ReadSettings(tray.configPath)
		if err != nil || cfg.VNC.ShareAllMonitors != all || cfg.VNC.ConnectToRDPSession ||
			p.selectedConnection().monitor != index || service.state != serviceRestarting || controlText(p.settingsNotice) != "" || panelControlEnabled(p.settingsSave) {
			t.Fatalf("failed to apply share_all_monitors=%t: %v", all, err)
		}
	}
	if err := os.WriteFile(tray.configPath, []byte(panelTestExternal), 0600); err != nil {
		t.Fatal(err)
	}
	tray.refreshPanelSettings(false)
	if panelControlEnabled(p.monitorMode) || !strings.Contains(controlText(p.monitorHint), "仅内置") {
		t.Fatal("external VNC server should not allow selecting shared monitors")
	}
	if err := os.WriteFile(tray.configPath, []byte("vnc: ["), 0600); err != nil {
		t.Fatal(err)
	}
	tray.refreshPanelSettings(false)
	if p.selectedConnection().monitor <= 1 || panelControlEnabled(p.monitorMode) ||
		panelControlEnabled(p.settingsSave) || panelControlEnabled(p.sshSave) ||
		!strings.Contains(controlText(p.monitorHint), "无法读取") {
		t.Fatal("invalid config should clear the monitor selection")
	}
}

func TestSettingsChangesPanel(t *testing.T) {
	if os.Getenv("JUMPVNC_MONITOR_SCREENSHOT") == "" || !windows.GetCurrentProcessToken().IsElevated() {
		t.Skip("requires an interactive Windows administrator desktop")
	}
	tray, service := openSettingsPanel(t, idSectionConfirm)
	p := &tray.panel
	check := func(save, notice uintptr, changed bool) {
		t.Helper()
		if save == p.settingsSave && (panelControlVisible(save) != changed || panelControlVisible(p.settingsSummary) != changed || panelControlVisible(notice) != changed) {
			t.Fatalf("expected pending settings bar visible=%t", changed)
		}
		if panelControlEnabled(save) != changed || (controlText(notice) != "") != changed {
			t.Fatalf("save control %d: expected changed=%t, notice=%q", save, changed, controlText(notice))
		}
		tray.updatePanel()
		if panelControlEnabled(save) != changed {
			t.Fatalf("service refresh changed save button %d", save)
		}
	}
	check(p.settingsSave, p.settingsNotice, false)
	selectPanelOption(p.layout.directory.sheet, idMonitorMode, 1)
	check(p.settingsSave, p.settingsNotice, true)
	selectPanelOption(p.layout.directory.sheet, idSessionMode, 1)
	selectPanelOption(p.layout.directory.sheet, idMonitorMode, 0)
	check(p.settingsSave, p.settingsNotice, true)
	selectPanelOption(p.layout.directory.sheet, idSessionMode, 0)
	check(p.settingsSave, p.settingsNotice, false)
	selectPanelOption(p.layout.directory.sheet, idConfirmMode, 1)
	selectPanelOption(p.layout.directory.sheet, idConfirmSeconds, 2)
	selectPanelOption(p.layout.directory.sheet, idConfirmMode, 0)
	check(p.settingsSave, p.settingsNotice, false)
	if panelControlEnabled(p.confirmSeconds) || p.selectedConnection().wait != 1 {
		t.Fatal("disabled timeout did not revert to the saved default")
	}
	tray.saveSettings()
	tray.setPanelPage(idSectionSSH)
	check(p.sshSave, p.sshNotice, false)
	setControlText(p.sshUserInput, "other")
	check(p.sshSave, p.sshNotice, true)
	setControlText(p.sshUserInput, " desktop ")
	check(p.sshSave, p.sshNotice, false)
	tray.savePanelSSH()
	if data, err := os.ReadFile(tray.configPath); err != nil || string(data) != panelTestBase || service.state != serviceRunning {
		t.Fatal("unchanged settings rewrote the file or restarted the service")
	}
	setControlText(p.sshListenInput, "127.0.0.1:5923")
	check(p.sshSave, p.sshNotice, true)
	service.state = serviceRestarting
	tray.updatePanel()
	if panelControlEnabled(p.sshSave) {
		t.Fatal("SSH save enabled during a restart")
	}
	service.state = serviceRunning
	tray.updatePanel()
	clickPanelControl(p.sshSave)
	cfg, err := config.ReadSettings(tray.configPath)
	if err != nil || cfg.SSH.Listen != "127.0.0.1:5923" || service.state != serviceRestarting {
		t.Fatalf("SSH change was not applied: %v", err)
	}
	service.state = serviceRunning
	check(p.sshSave, p.sshNotice, false)
	tray.setPanelPage(idSectionConfirm)
	selectPanelOption(p.layout.directory.sheet, idConfirmMode, 1)
	check(p.settingsSave, p.settingsNotice, true)
	clickPanelControl(p.settingsSave)
	service.state = serviceRunning
	check(p.settingsSave, p.settingsNotice, false)
	selectPanelOption(p.layout.directory.sheet, idConfirmSeconds, 0)
	check(p.settingsSave, p.settingsNotice, true)
	selectPanelOption(p.layout.directory.sheet, idConfirmSeconds, 1)
	check(p.settingsSave, p.settingsNotice, false)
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
	saveControl := tray.panel.settingsSave
	if tray.panel.layout.current != idSectionClipboard || !p.selected().ToLocal || !p.selected().ToRemote || enabled(saveControl) {
		t.Fatal("default clipboard permissions incorrect")
	}
	click(p.copy)
	if !enabled(saveControl) || controlText(tray.panel.settingsNotice) == "" || p.selected() != (config.ClipboardPolicy{ToRemote: true}) {
		t.Fatal("disabling copy should leave paste enabled and warn before restart")
	}
	writeInstalledPanelScreenshot(t, tray.panel.window, path)
	click(saveControl)
	cfg, err := config.ReadSettings(name)
	if err != nil || !cfg.VNC.DisableClipboardToLocal || cfg.VNC.DisableClipboardToRemote ||
		service.state != serviceRestarting || enabled(saveControl) {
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
	if enabled(p.copy) || enabled(p.paste) || enabled(saveControl) || controlText(p.hint) == "" {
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
	saveControl := tray.panel.settingsSave
	enabled, click := panelControlEnabled, clickPanelControl
	position, _, _ := sendMessage.Call(p.position, cbGetCurSel, 0, 0)
	if tray.panel.layout.current != idSectionWatermark || p.saved == nil || panelChecked(p.enabled) ||
		controlText(p.color) != "#FFFFFF" || controlText(p.fontSize) != "自动" ||
		!panelChecked(p.showTime) || position != 0 || controlText(p.opacity) != "12" || !enabled(p.preview) || enabled(saveControl) {
		t.Fatal("unexpected watermark defaults")
	}
	panel := tray.panel.window
	bounds := func(h uintptr) image.Rectangle {
		t.Helper()
		var r panelRect
		proc := "GetWindowRect"
		if h == panel {
			proc = "GetClientRect"
		}
		if ok, _, err := user32.NewProc(proc).Call(h, uintptr(unsafe.Pointer(&r))); ok == 0 {
			t.Fatal(err)
		}
		if h != panel {
			user32.NewProc("MapWindowPoints").Call(0, panel, uintptr(unsafe.Pointer(&r)), 2)
		}
		return image.Rect(int(r.Left), int(r.Top), int(r.Right), int(r.Bottom))
	}
	dir := &tray.panel.layout.directory
	started := p.sample.started
	checkPreview := func(want bool) {
		t.Helper()
		if !dir.active || !dir.folded || dir.fixedPreview || panelControlVisible(dir.effect) ||
			panelControlVisible(p.preview) != want || started.IsZero() || p.sample.started != started {
			t.Fatalf("expected inline preview visible=%t and its original sample still active", want)
		}
		if !want {
			return
		}
		controls := tray.panel.layout.pages[idSectionWatermark]
		if !panelControlVisible(dir.folds[idSectionWatermark]) || panelControlVisible(controls[0]) {
			t.Fatal("watermark should use the fold header instead of the original title")
		}
		area, preview := bounds(dir.sheet), bounds(p.preview)
		for _, h := range controls[1:] {
			r := bounds(h)
			if !panelControlVisible(h) || r.Empty() || !r.In(area) || h != p.preview && r.Overlaps(preview) {
				t.Fatalf("watermark control %q at %v, preview %v, sheet %v", controlText(h), r, preview, area)
			}
		}
		if preview.Dy() != previewHeader+preview.Dx()*9/16 {
			t.Fatalf("expected 16:9 watermark preview: %v", preview)
		}
		field := bounds(p.text)
		if bounds(p.enabled).Max.X != field.Min.X+13 || bounds(p.hostname).Min.X != field.Min.X {
			t.Fatal("watermark checkboxes should align with the input column")
		}
		header := bounds(dir.folds[idSectionWatermark])
		if preview.Min.X <= field.Max.X || preview.Max.X > header.Max.X || preview.Min.Y < header.Max.Y ||
			preview.Min.Y >= bounds(p.opacity).Max.Y || preview.Max.Y > bounds(dir.folds[idSectionAccess]).Min.Y {
			t.Fatalf("watermark preview %v should sit beside the form inside the expanded group %v", preview, header)
		}
	}
	checkPreview(true)
	if p.sample.text != "" || !strings.Contains(controlText(p.preview), "未启用") || enabled(saveControl) {
		t.Fatal("opening preview should show the disabled state without editing settings")
	}
	checkBackground := func(expectInk bool) {
		t.Helper()
		r := bounds(p.preview)
		b := newPreviewBitmap(r.Dx(), r.Dy())
		defer b.close()
		item := panelDrawItem{Type: 5, ID: idWatermarkPreview, Window: p.preview, DC: b.dc,
			Rect: panelRect{Right: int32(r.Dx()), Bottom: int32(r.Dy())}}
		if b.pixels == nil || !tray.panel.drawItem(&item) {
			t.Fatal("could not paint inline preview")
		}
		gdi32.NewProc("GdiFlush").Call()
		canvas := b.pixels[previewHeader*r.Dx():]
		ink := 0
		for _, pixel := range canvas {
			if pixel&0xffffff != 0x808080 {
				ink++
			}
		}
		if (ink > 0) != expectInk || ink == len(canvas) {
			t.Fatalf("expected ink=%t on solid gray, got %d/%d non-gray pixels", expectInk, ink, len(canvas))
		}
	}
	checkBackground(false)
	click(p.enabled)
	if hint := controlText(tray.panel.settingsNotice); !enabled(saveControl) || controlText(saveControl) != "保存水印" || !strings.Contains(hint, "无需重连") {
		t.Fatalf("expected a live update notice for direct connections, got %q", hint)
	}
	setControlText(p.opacity, "0")
	if enabled(saveControl) || !p.invalid || p.sample.text != "" || !strings.Contains(controlText(p.preview), "请检查") {
		t.Fatal("invalid opacity should clear the preview and show a warning")
	}
	setControlText(p.opacity, "18")
	setControlText(p.text, strings.Repeat("文", 129))
	if enabled(saveControl) || !p.invalid {
		t.Fatal("oversize watermark allowed")
	}
	setControlText(p.text, "生产环境")
	if !enabled(saveControl) || p.invalid {
		t.Fatal("valid watermark rejected")
	}
	if !strings.Contains(p.sample.text, "生产环境") || !strings.Contains(controlText(p.preview), "直连") {
		t.Fatal("preview did not recover after correcting the draft")
	}
	checkBackground(true)
	normal := bounds(panel).Size()
	showWindow.Call(panel, 3) // SW_MAXIMIZE
	if dir.fixedPreview {
		if !panelControlVisible(dir.effect) || panelControlVisible(p.preview) || bounds(dir.effect).Overlaps(bounds(p.text)) ||
			!panelControlVisible(p.text) || !strings.Contains(p.sample.text, "生产环境") {
			t.Fatal("maximized watermark must use the shared preview and retain its draft")
		}
	} else {
		checkPreview(true)
	}
	writeInstalledPanelScreenshot(t, panel, path+".maximized.png")
	showWindow.Call(panel, swRestore)
	checkPreview(true)
	if got := bounds(panel).Size(); got != normal {
		t.Fatalf("restoring watermark page changed size: %v -> %v", normal, got)
	}
	tray.setPanelPage(idSectionClipboard)
	checkPreview(false)
	if got := bounds(panel).Size(); got != normal {
		t.Fatalf("switching sections changed the panel size: %v", got)
	}
	tray.setPanelPage(idSectionWatermark)
	checkPreview(true)
	if got := bounds(panel).Size(); got != normal || !strings.Contains(p.sample.text, "生产环境") {
		t.Fatalf("returning to watermark page lost the draft or changed size: %v -> %v", normal, got)
	}
	if data, err := os.ReadFile(tray.configPath); err != nil || string(data) != panelTestBase || service.state != serviceRunning {
		t.Fatalf("preview changed the configuration or service before applying: %v", err)
	}
	writeInstalledPanelScreenshot(t, tray.panel.window, path)
	save := func(want config.Watermark) {
		t.Helper()
		if p.sample.invalid || p.sample.draft != want {
			t.Fatalf("preview before saving = %+v, want %+v", p.sample.draft, want)
		}
		state := service.state
		click(saveControl)
		cfg, err := config.ReadSettings(tray.configPath)
		if err != nil || cfg.VNC.Watermark != want || service.state != state || enabled(saveControl) || panelControlVisible(saveControl) || controlText(p.hint) != "" {
			t.Fatalf("watermark = %+v, service state %d -> %d, err = %v", cfg.VNC.Watermark, state, service.state, err)
		}
	}
	want := config.Watermark{Enabled: true, Text: "生产环境", Opacity: 18}
	save(want)
	setControlText(p.color, "#1234xx")
	if enabled(saveControl) || !p.invalid || !strings.Contains(controlText(p.hint), "#RRGGBB") {
		t.Fatal("invalid color allowed")
	}
	setControlText(p.color, "#117a63")
	if !enabled(saveControl) || p.colorRef() != 0x637a11 || swapRedBlue(p.colorRef()) != 0x117a63 {
		t.Fatal("incorrect Windows color conversion")
	}
	want.Color = "#117A63"
	save(want)
	size := func(value string) {
		setControlText(p.fontSize, value)
		sendMessage.Call(tray.panel.layout.directory.sheet, wmCommand, idWatermarkSize|cbnEditChange<<16, p.fontSize)
	}
	for _, bad := range []string{"", "0", "101", "1.5"} {
		size(bad)
		if enabled(saveControl) || !p.invalid {
			t.Fatalf("invalid font size allowed: %q", bad)
		}
	}
	size("23")
	want.FontSize = 23
	save(want)
	cfg, err := config.ReadSettings(tray.configPath)
	tray.refreshWatermarkSettings(cfg, err)
	if controlText(p.color) != want.Color || controlText(p.fontSize) != "23" || enabled(saveControl) {
		t.Fatal("failed to reload saved watermark style")
	}
	sendMessage.Call(p.fontSize, cbSetCurSel, 0, 0)
	sendMessage.Call(tray.panel.layout.directory.sheet, wmCommand, idWatermarkSize|cbnEditChange<<16, p.fontSize)
	want.FontSize = 0
	save(want)
	sendMessage.Call(p.position, cbSetCurSel, 4, 0)
	sendMessage.Call(tray.panel.layout.directory.sheet, wmCommand, idWatermarkPosition|cbnSelChange<<16, p.position)
	if !enabled(saveControl) {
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
		if !enabled(saveControl) || !strings.Contains(controlText(tray.panel.settingsNotice), "无需重连") {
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
	if enabled(saveControl) || !p.invalid || !strings.Contains(controlText(p.hint), "至少选择一项") {
		t.Fatal("enabled empty watermark allowed")
	}
	setControlText(p.text, "")
	want.Text = ""
	click(p.enabled)
	want.Enabled = false
	save(want)
	service.state = serviceStopped
	click(p.enabled)
	if enabled(saveControl) || !p.invalid {
		t.Fatal("re-enabled empty watermark allowed")
	}
	click(p.currentTime)
	want.ShowCurrentTime = true
	want.Enabled = true
	save(want)
	bar, _, _ := getSystemMetrics.Call(2) // SM_CXVSCROLL
	withSidebar := int32(panelSidebarWidth+2*(16+20)+336+24+300) + int32(bar)
	for _, extra := range []int32{900 - managementWidth, withSidebar - managementWidth - 1, withSidebar - managementWidth, 0, 48} {
		if ok, _, err := setWindowPos.Call(panel, 0, 0, 0, uintptr(tray.panel.minTrack[0]+extra), uintptr(tray.panel.minTrack[1]), 0x16); ok == 0 {
			t.Fatal(err)
		}
		if got := bounds(panel).Dx(); got != managementWidth+int(extra) {
			t.Fatalf("manual resize: width %d, want %d", got, managementWidth+extra)
		}
		if panelControlVisible(installedControl(panel, idSectionWatermark)) != (bounds(panel).Dx() >= int(withSidebar)) {
			t.Fatalf("unexpected directory visibility at width %d", bounds(panel).Dx())
		}
		if bounds(panel).Dx() >= 900 && bounds(p.preview).Dx() < 300 {
			t.Fatalf("directory squeezed preview at width %d", bounds(panel).Dx())
		}
		checkPreview(true)
	}
	click(dir.folds[idSectionClipboard])
	checkPreview(false)
	if got := bounds(panel).Dx(); got != managementWidth+48 {
		t.Fatalf("leaving watermark page overwrote the user's width: %d", got)
	}
	click(dir.folds[idSectionWatermark])
	checkPreview(true)
	tray.refreshWatermarkSettings(config.Config{}, nil)
	if visible, _, _ := isWindowVisible.Call(p.preview); visible == 0 || p.sample.text != "" {
		t.Fatal("unavailable configuration must leave the inline preview visible without watermark text")
	}
	for _, field := range fields {
		if enabled(field.control) {
			t.Fatalf("disabled desktop still allows editing %s", controlText(field.control))
		}
	}
	if enabled(p.enabled) || enabled(p.text) || enabled(p.color) || enabled(p.pick) || enabled(p.fontSize) || enabled(p.preview) || enabled(saveControl) || controlText(p.hint) == "" {
		t.Fatal("disabled desktop must prevent watermark editing")
	}
	tray.closePanel()
	if panelControlVisible(p.preview) || !p.sample.started.IsZero() {
		t.Fatal("closing the panel should hide and stop the watermark preview")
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
