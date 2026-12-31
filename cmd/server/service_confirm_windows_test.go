package main

import (
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

// Exercise the modal loop on a disposable panel, never the installed service.
func TestServiceConfirmationPanel(t *testing.T) {
	out := os.Getenv("JUMPVNC_PANEL_SCREENSHOTS")
	if out == "" {
		t.Skip("requires an interactive Windows desktop")
	}
	tray, service := openSettingsPanel(t, idSectionService)
	p := &tray.panel
	tray.updatePanel()
	answer := func(name string, action uintptr, command uintptr, trigger func()) {
		t.Helper()
		seen := false
		timer := windows.NewCallback(func(_, _, id, _ uintptr) uintptr {
			h, _, _ := user32.NewProc("GetActiveWindow").Call()
			if h == 0 || h == p.window {
				return 0
			}
			killTimer.Call(0, id)
			seen = true
			cancel, confirm := installedControl(h, idCancel), installedControl(h, action)
			focus, _, _ := user32.NewProc("GetFocus").Call()
			if cancel == 0 || confirm == 0 || focus != cancel {
				t.Errorf("%s: missing action or cancel is not focused", name)
				postMessage.Call(h, wmClose, 0, 0)
				return 0
			}
			if name != "" {
				writeInstalledPanelScreenshot(t, h, filepath.Join(out, name+".png"))
			}
			switch command {
			case wmClose:
				postMessage.Call(h, wmClose, 0, 0)
			case 13, 27: // Enter and Esc through the native modal loop.
				postMessage.Call(cancel, 0x100, command, 0)
			default:
				clickPanelControl(installedControl(h, command))
			}
			return 0
		})
		id, _, err := setTimer.Call(0, 0, 150, timer)
		if id == 0 {
			t.Fatal(err)
		}
		defer killTimer.Call(0, id)
		trigger()
		if !seen {
			t.Fatalf("%s: missing confirmation", name)
		}
	}
	answer("service-stop", menuStop, idCancel, func() { clickPanelControl(p.stop) })
	answer("service-restart", menuRestart, 13, func() { clickPanelControl(p.restart) })
	answer("", menuStop, wmClose, func() { tray.handleCommand(menuStop, tray.window) })
	if service.state != serviceRunning {
		t.Fatal("cancelled command changed the service state")
	}
	cfg := "ssh:\n  user: vncuser\n  host_key_file: host\n  password_file: test-password\n  allow_vnc: true\nvnc:\n  engine: libvncserver\n  executable: backend\n"
	if err := os.WriteFile(tray.configPath, []byte(cfg), 0600); err != nil {
		t.Fatal(err)
	}
	tray.refreshPanelSettings(false)
	tray.setPanelPage(idSectionPassword)
	if p.passwordFile == "" || filepath.Dir(p.passwordFile) != filepath.Dir(tray.configPath) {
		t.Fatal("expected a managed test password in the fixture directory")
	}
	if err := os.WriteFile(p.passwordFile, []byte("test-old\n"), 0600); err != nil {
		t.Fatal(err)
	}
	setControlText(p.passwordInput, "test-new")
	service.state = serviceStopped
	tray.updatePanel()
	if controlText(p.passwordSave) != "保存并启动服务" || !panelControlEnabled(p.passwordSave) {
		t.Fatal("stopped service should offer to start")
	}
	writeInstalledPanelScreenshot(t, p.window, filepath.Join(out, "password-stopped.png"))
	service.state = serviceRunning
	tray.updatePanel()
	if controlText(p.passwordSave) != "保存并重启服务" || !panelControlEnabled(p.passwordSave) {
		t.Fatal("running service should offer to restart")
	}
	answer("password-confirm", idPasswordSave, 27, func() {
		if tray.confirmPasswordRestart(2, nil) {
			t.Fatal("Esc accepted a password restart")
		}
	})
	answer("password-unknown", idPasswordSave, idCancel, func() {
		if tray.confirmPasswordRestart(0, os.ErrPermission) {
			t.Fatal("cancel accepted a restart with an unreadable connection count")
		}
	})
	if service.state != serviceRunning || controlText(p.passwordInput) != "test-new" {
		t.Fatal("cancellation should leave the draft and running service intact")
	}
	clickPanelControl(p.passwordSave) // No active desktop connections.
	if data, err := os.ReadFile(p.passwordFile); err != nil || string(data) != "test-new\n" || service.state != serviceRestarting {
		t.Fatal("saving with no desktop connections should apply immediately")
	}
	service.state = serviceRunning
	answer("", menuRestart, menuRestart, func() { tray.handleCommand(menuRestart, tray.window) })
	if service.state != serviceRestarting {
		t.Fatal("accepted tray restart did not restart the service")
	}
}
