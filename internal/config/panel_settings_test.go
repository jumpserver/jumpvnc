package config

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestFilePanelCannotExposeConfigurationOrCredentials(t *testing.T) {
	dir := t.TempDir()
	name := filepath.Join(dir, "config.yaml")
	original := []byte("ssh:\n  user: user\n  host_key_file: host\n  authorized_keys_file: keys\n  allow_vnc: true\nsftp:\n  mode: disabled\n")
	for _, file := range []string{"host", "keys"} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte("fixture"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(name, original, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := WithSFTPSettings(name, original, "read_write", dir); err == nil {
		t.Fatal("enabled file access to the configuration and credential directory")
	}
	root := t.TempDir()
	for _, mode := range []string{"read_write", "read_only", "write_only", "disabled"} {
		updated, err := WithSFTPSettings(name, original, mode, root)
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := decodeSettings(bytes.NewReader(updated))
		if err != nil || cfg.SFTP.Mode != mode || cfg.SFTP.Root != root || cfg.SSH.User != "user" || !cfg.SSH.AllowVNC {
			t.Fatalf("unexpected file-access edit for %s", mode)
		}
	}
}

func TestConnectionSettings(t *testing.T) {
	original := []byte("ssh:\n  user: vncuser\n  host_key_file: host\n  password_file: password\n  allow_vnc: true\nvnc:\n  engine: libvncserver\n  executable: backend\n  disable_clipboard_to_local: true\n")
	if cfg, err := decodeSettings(bytes.NewReader(original)); err != nil || cfg.VNC.ConnectToRDPSession || cfg.VNC.ShareAllMonitors {
		t.Fatalf("existing installations must default to the physical console: %v", err)
	}
	for _, mode := range []string{"never", "always", "interactive"} {
		for _, seconds := range []int{15, 30, 60} {
			for _, rdp := range []bool{true, false} {
				data, err := WithConnectionSettings(original, mode, seconds, rdp, false, false)
				if err != nil {
					t.Fatal(err)
				}
				cfg, err := decodeSettings(bytes.NewReader(data))
				if err != nil || !cfg.VNC.DisableClipboardToLocal || cfg.VNC.ConnectToRDPSession != rdp || cfg.VNC.Confirmation != mode || cfg.VNC.ConfirmSeconds != seconds || cfg.SSH.PasswordFile != "password" {
					t.Fatalf("settings round trip: %s %v", data, err)
				}
				original = data
			}
		}
	}
	if bytes.Contains(original, []byte("share_all_monitors")) {
		t.Fatal("unrelated settings wrote a monitor sharing override")
	}
	if _, err := WithConnectionSettings(original, "sometimes", 30, false, false, false); err == nil {
		t.Fatal("accepted unknown mode")
	}
	if _, err := WithConnectionSettings(original, "always", 10, false, false, false); err == nil {
		t.Fatal("accepted unsupported duration")
	}
	if _, err := WithVNCCompatibility(original, true); err == nil {
		t.Fatal("raw VNC bypassed confirmation")
	}
	external := []byte("ssh:\n  user: desktop\n  host_key_file: host\n  authorized_keys_file: keys\n  allow_vnc: true\n")
	if _, err := WithConnectionSettings(external, "never", 30, true, false, false); err == nil {
		t.Fatal("enabled RDP sharing with an external VNC server")
	}
	if _, err := WithConnectionSettings(external, "never", 30, false, false, true); err == nil {
		t.Fatal("enabled monitor sharing with an external VNC server")
	}
	builtin := append(external, "vnc:\n  engine: libvncserver\n  executable: backend\n  password_file: password\n"...)
	rdp, err := WithConnectionSettings(builtin, "never", 30, true, false, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := WithVNCCompatibility(rdp, true); err == nil {
		t.Fatal("enabled plain VNC access to RDP sessions")
	}
	for _, all := range []bool{true, false} {
		rdp, err = WithConnectionSettings(rdp, "never", 30, true, !all, all)
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := decodeSettings(bytes.NewReader(rdp))
		if err != nil || cfg.VNC.ShareAllMonitors != all || !cfg.VNC.ConnectToRDPSession {
			t.Fatalf("incorrect shared screens: %s, %v", rdp, err)
		}
	}
	if _, err := WithConnectionSettings(rdp, "always", 30, true, true, true); err == nil {
		t.Fatal("stale panel restored previously revoked multi-monitor access")
	}
}
