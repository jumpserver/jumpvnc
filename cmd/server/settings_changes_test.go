package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/jumpserver/jumpvnc/internal/config"
)

const settingsChangesBase = `ssh:
  user: desktop
  host_key_file: host
  authorized_keys_file: keys
  allow_vnc: true
vnc:
  engine: libvncserver
  executable: backend
  password_file: password # keep
`

func TestSettingsChanges(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	original := []byte(settingsChangesBase)
	for _, file := range []string{"config.yaml", "host", "keys", "backend", "password"} {
		if err := os.WriteFile(filepath.Join(dir, file), original, 0600); err != nil {
			t.Fatal(err)
		}
	}
	edits := settingsChanges{watermark: &config.Watermark{Enabled: true, Text: "内部资料"}}
	if edits.needsRestart() {
		t.Fatal("watermark-only save must not restart the service")
	}
	edits.connection = &connectionSelection{monitor: 1, session: 1, mode: 2, wait: 2}
	edits.savedClipboard = config.ClipboardPolicy{ToLocal: true, ToRemote: true}
	edits.clipboard = &config.ClipboardPolicy{ToLocal: true}
	edits.files = &config.SFTP{Mode: "read_only", Root: t.TempDir()}
	data, err := edits.apply(path, original)
	if err != nil {
		t.Fatal(err)
	}
	if !edits.needsRestart() || !bytes.Contains(data, []byte("# keep")) {
		t.Fatal("missing restart request or lost YAML comment")
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.ReadSettings(path)
	if err != nil {
		t.Fatal(err)
	}
	v := cfg.VNC
	if !v.ShareAllMonitors || !v.ConnectToRDPSession || v.Confirmation != "interactive" || v.ConfirmSeconds != 60 ||
		*v.ClipboardPolicy() != *edits.clipboard || v.Watermark != *edits.watermark ||
		cfg.SFTP.Mode != edits.files.Mode || cfg.SFTP.Root != edits.files.Root {
		t.Fatalf("incorrect combined settings: %s", data)
	}
}

func TestSettingsChangesRejectPartialSave(t *testing.T) {
	for _, edits := range []settingsChanges{
		{connection: &connectionSelection{mode: 1}, watermark: &config.Watermark{Opacity: 101}},
		{connection: &connectionSelection{mode: 1}, savedWatermark: config.Watermark{Enabled: true}, watermark: &config.Watermark{}},
		{connection: &connectionSelection{mode: 1}, files: &config.SFTP{Mode: "invalid"}},
		{connection: &connectionSelection{wait: ^uintptr(0)}},
		{connection: &connectionSelection{}, savedConnection: connectionSelection{monitor: 1}},
		{connection: &connectionSelection{mode: 1}, clipboard: &config.ClipboardPolicy{ToLocal: true}},
	} {
		original := []byte(settingsChangesBase)
		if data, err := edits.apply("", original); err == nil || data != nil || string(original) != settingsChangesBase {
			t.Fatalf("returned partial or invalid settings for %+v: %s, %v", edits, data, err)
		}
	}
}

func TestSettingsChangesViewOnly(t *testing.T) {
	original := []byte(settingsChangesBase + "  view_only: true\n")
	edits := settingsChanges{
		connection:     &connectionSelection{mode: 1, wait: 1},
		savedClipboard: config.ClipboardPolicy{ToLocal: true},
		clipboard:      &config.ClipboardPolicy{},
	}
	data, err := edits.apply("", original)
	if err != nil || !bytes.Contains(data, []byte("disable_clipboard_to_local: true")) ||
		bytes.Contains(data, []byte("disable_clipboard_to_remote")) {
		t.Fatalf("confirmation masked the copy edit or rewrote paste: %s, %v", data, err)
	}
	original = append(original, "  disable_clipboard_to_local: true\n"...)
	edits.savedClipboard = config.ClipboardPolicy{}
	edits.clipboard.ToLocal = true
	if data, err := edits.apply("", original); err == nil || data != nil {
		t.Fatal("accepted a copy grant masked by the new confirmation setting")
	}
	original = append(original, "  confirmation: always\n"...)
	edits.connection.mode = 0
	data, err = edits.apply("", original)
	if err != nil || !bytes.Contains(data, []byte("disable_clipboard_to_local: false")) {
		t.Fatalf("failed to enable copy while removing confirmation: %s, %v", data, err)
	}
	edits.savedClipboard.ToLocal = true
	edits.clipboard.ToLocal = false
	if _, err := edits.apply("", original); err == nil {
		t.Fatal("removing confirmation must still reject stale copy settings")
	}
}
