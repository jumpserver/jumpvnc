package main

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"golang.org/x/sys/windows"

	"github.com/jumpserver/jumpvnc/internal/config"
	"github.com/jumpserver/jumpvnc/internal/svncpassword"
)

// Exercise the native controls and protected config write without an installed service.
func TestClipboardPanel(t *testing.T) {
	path := os.Getenv("JUMPVNC_CLIPBOARD_SCREENSHOT")
	if path == "" {
		t.Skip("requires an interactive Windows desktop")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	name := filepath.Join(t.TempDir(), "config.yaml")
	base := "ssh:\n  user: desktop\n  host_key_file: host\n  authorized_keys_file: keys\n  allow_vnc: true\nvnc:\n  engine: libvncserver\n  executable: backend\n  password_file: password\n"
	service := &trayService{ctx: t.Context(), state: serviceRunning, cancel: func() {}}
	tray := windowsTray{configPath: name, service: service}
	if err := tray.createWindow(); err != nil {
		t.Fatal(err)
	}
	defer destroyWindow.Call(tray.window)
	defer tray.notify(nimDelete, tray.iconData())
	if err := tray.createPanel(); err != nil {
		t.Fatal(err)
	}
	defer destroyWindow.Call(tray.panel.window)
	load := func(yaml string) {
		t.Helper()
		if err := os.WriteFile(name, []byte(yaml), 0600); err != nil {
			t.Fatal(err)
		}
		tray.refreshPanelSettings(false)
	}
	enabled := func(h uintptr) bool {
		ok, _, _ := user32.NewProc("IsWindowEnabled").Call(h)
		return ok != 0
	}
	click := func(h uintptr) { sendMessage.Call(h, 0x00f5, 0, 0) } // BM_CLICK
	load(base)
	tray.showConnections(false)
	showServerWindow(tray.panel.window)
	click(installedControl(tray.panel.window, idSectionClipboard))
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
	load(base + "  view_only: true\n")
	if !enabled(p.copy) || enabled(p.paste) || p.selected().ToRemote {
		t.Fatal("view-only must prevent enabling paste")
	}
	load(base + "  view_only: true\n  confirmation: always\n")
	if enabled(p.copy) || enabled(p.paste) || p.selected() != (config.ClipboardPolicy{}) {
		t.Fatal("screen-only must disable both directions")
	}
	load("invalid: true")
	if enabled(p.copy) || enabled(p.paste) || enabled(p.save) || controlText(p.hint) == "" {
		t.Fatal("invalid settings must disable editing")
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
