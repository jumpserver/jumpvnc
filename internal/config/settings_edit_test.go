package config

import (
	"bytes"
	"strings"
	"testing"
)

const clipboardPanelBase = `ssh:
  user: desktop
  host_key_file: host
  authorized_keys_file: keys
  allow_vnc: true
sftp:
  mode: read_only
vnc:
  engine: libvncserver
  executable: backend
  password_file: password
`

func TestWithClipboardSettings(t *testing.T) {
	original := []byte(clipboardPanelBase + `  connect_to_rdp_session: true
  disable_clipboard_to_remote: false # paste
  disable_clipboard_to_local: false # copy
`)
	saved := ClipboardPolicy{ToLocal: true, ToRemote: true}
	for _, policy := range []ClipboardPolicy{{}, {ToLocal: true}, {ToRemote: true}, saved} {
		before, err := decodeSettings(bytes.NewReader(original))
		if err != nil {
			t.Fatal(err)
		}
		updated, err := WithClipboardSettings(original, saved, policy)
		if err != nil {
			t.Fatal(err)
		}
		before.VNC.DisableClipboardToLocal = !policy.ToLocal
		before.VNC.DisableClipboardToRemote = !policy.ToRemote
		after, err := decodeSettings(bytes.NewReader(updated))
		if err != nil || after != before || !bytes.Contains(updated, []byte("# copy")) || !bytes.Contains(updated, []byte("# paste")) {
			t.Fatalf("unexpected clipboard settings for %+v: %s, %v", policy, updated, err)
		}
		original, saved = updated, policy
	}
}

func TestClipboardPanelPreservesViewOnlySettings(t *testing.T) {
	copyOnly := ClipboardPolicy{ToLocal: true}
	for _, stored := range []string{"", "  disable_clipboard_to_remote: true\n", "  disable_clipboard_to_remote: false\n"} {
		original := []byte(clipboardPanelBase + "  view_only: true\n" + stored)
		updated, err := WithClipboardSettings(original, copyOnly, ClipboardPolicy{})
		if err != nil || !bytes.Equal(updated, append(original, "  disable_clipboard_to_local: true\n"...)) {
			t.Fatalf("changing copy rewrote a masked paste setting: %s, %v", updated, err)
		}
		if _, err := WithClipboardSettings(original, copyOnly, ClipboardPolicy{ToLocal: true, ToRemote: true}); err == nil {
			t.Fatal("enabled paste while view-only")
		}
	}
	for _, mode := range []string{"always", "interactive"} {
		original := []byte(clipboardPanelBase + "  view_only: true\n  confirmation: " + mode + "\n")
		updated, err := WithClipboardSettings(original, ClipboardPolicy{}, ClipboardPolicy{})
		if err != nil || !bytes.Equal(updated, original) {
			t.Fatalf("changed preferences masked by %s confirmation: %v", mode, err)
		}
		if _, err := WithClipboardSettings(original, ClipboardPolicy{}, copyOnly); err == nil {
			t.Fatal("enabled copy in a view-only confirmation session")
		}
		revoked, err := WithClipboardSettings(original, copyOnly, ClipboardPolicy{})
		if err != nil || !bytes.Contains(revoked, []byte("disable_clipboard_to_local: true")) {
			t.Fatalf("lost explicit copy revocation with %s confirmation: %v", mode, err)
		}
	}
}

func TestClipboardPanelRejectsStaleOrUnsupportedSettings(t *testing.T) {
	both := ClipboardPolicy{ToLocal: true, ToRemote: true}
	changed := []byte(clipboardPanelBase + "  disable_clipboard_to_local: true\n")
	if _, err := WithClipboardSettings(changed, both, ClipboardPolicy{ToLocal: true}); err == nil || !strings.Contains(err.Error(), "重新打开管理窗口") {
		t.Fatal("a stale form could re-enable copy while editing paste")
	}
	shared := []byte(clipboardPanelBase + "  disable_clipboard_to_local: &shared false\naudit: *shared\n")
	if _, err := WithClipboardSettings(shared, both, ClipboardPolicy{ToRemote: true}); err == nil {
		t.Fatal("editing an anchored field could change audit settings")
	}
	ssh, _, _ := strings.Cut(clipboardPanelBase, "vnc:\n")
	for _, original := range []string{
		ssh + "vnc:\n  engine: external\n",
		ssh + "vnc:\n  engine: ultravnc\n  executable: backend\n",
		strings.Replace(clipboardPanelBase, "allow_vnc: true", "allow_vnc: false", 1),
	} {
		if _, err := WithClipboardSettings([]byte(original), both, both); err == nil {
			t.Fatal("allowed clipboard editing for an unmanaged or disabled desktop")
		}
	}
}

func TestWithWatermarkSettings(t *testing.T) {
	original := []byte(clipboardPanelBase + "  disable_clipboard_to_remote: true # preserve\n")
	enabled := Watermark{Enabled: true}
	updated, err := WithWatermarkSettings(original, Watermark{}, enabled)
	if err != nil || string(updated) != string(original)+"  watermark:\n    enabled: true\n" {
		t.Fatalf("enabling watermark rewrote unrelated options: %s, %v", updated, err)
	}
	withComments := append(updated, "    opacity: 14 # keep\n    trusted_nec: '192.0.2.10' # internal\n"...)
	saved := Watermark{Enabled: true, Opacity: 14}
	next := Watermark{
		Enabled: true, Text: "测试 #1", Color: "#123AbC", FontSize: 24, Opacity: 22, Position: "bottom-right",
		HideHostname: true, HideClientIP: true, HideCode: true, HideTime: true,
		ShowServerIP: true, ShowCurrentTime: true, ShowUser: true, ShowPermission: true,
	}
	updated, err = WithWatermarkSettings(withComments, saved, next)
	if err != nil {
		t.Fatal(err)
	}
	got, err := decodeSettings(bytes.NewReader(updated))
	if err != nil || got.VNC.Watermark != next || !got.VNC.DisableClipboardToRemote ||
		!bytes.Contains(updated, []byte("22 # keep")) || bytes.Contains(updated, []byte("trusted_nec")) {
		t.Fatalf("unexpected saved configuration: %s, %v", updated, err)
	}
	if _, err := WithWatermarkSettings(updated, saved, enabled); err == nil {
		t.Fatal("stale form could overwrite current watermark")
	}
	updated, err = WithWatermarkSettings(updated, next, enabled)
	if err != nil {
		t.Fatal(err)
	}
	got, err = decodeSettings(bytes.NewReader(updated))
	if err != nil || got.VNC.Watermark != enabled {
		t.Fatalf("failed to reset watermark options: %s, %v", updated, err)
	}
}

func TestWatermarkPanelRejectsUnsafeChanges(t *testing.T) {
	ssh, _, _ := strings.Cut(clipboardPanelBase, "vnc:\n")
	for _, original := range []string{
		ssh + "vnc:\n  engine: external\n",
		strings.Replace(clipboardPanelBase, "allow_vnc: true", "allow_vnc: false", 1),
		clipboardPanelBase + "  watermark:\n    enabled: &flag false\naudit: *flag\n",
	} {
		if _, err := WithWatermarkSettings([]byte(original), Watermark{}, Watermark{Enabled: true}); err == nil {
			t.Fatal("accepted unsupported backend or a change affecting another field")
		}
	}
	if _, err := WithWatermarkSettings([]byte(clipboardPanelBase), Watermark{}, Watermark{Enabled: true, Opacity: 101}); err == nil {
		t.Fatal("accepted invalid watermark opacity")
	}
}

func TestWithVNCCompatibility(t *testing.T) {
	const base = "ssh:\n  user: desktop\n  listen: 127.0.0.1:15922\n  host_key_file: host\n  authorized_keys_file: authorized\n  allow_vnc: true\n"
	for _, tc := range []struct{ section, listener string }{
		{"", "127.0.0.1:15923"},
		{"vnc:\n  compatibility: null\n", "127.0.0.1:15923"},
		{"vnc:\n  compatibility:\n    enabled: false # retain\n    listen: 127.0.0.1:19923\n", "127.0.0.1:19923"},
	} {
		original := []byte(base + tc.section)
		on, err := WithVNCCompatibility(original, true)
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := decodeSettings(bytes.NewReader(on))
		if err != nil || !cfg.VNC.Compatibility.Enabled || cfg.VNC.Compatibility.Listen != tc.listener {
			t.Fatalf("unexpected enabled setting: %+v, %v", cfg.VNC.Compatibility, err)
		}
		off, err := WithVNCCompatibility(on, false)
		if err != nil {
			t.Fatal(err)
		}
		before, _ := parseSettings(bytes.NewReader(original))
		after, err := parseSettings(bytes.NewReader(off))
		if err != nil || before != after {
			t.Fatalf("toggling changed other settings: %v", err)
		}
		if strings.Contains(tc.section, "# retain") && !strings.Contains(string(off), "# retain") {
			t.Fatal("toggling dropped the YAML comment")
		}
	}
	conflict := []byte(base + "vnc:\n  compatibility:\n    listen: 127.0.0.1:5900\n")
	if _, err := WithVNCCompatibility(conflict, true); err == nil {
		t.Fatal("enabled a port that is already assigned to the VNC backend")
	}
}

func TestSSHPanelEditKeepsAuthorizationAndPolicy(t *testing.T) {
	if err := ValidateSSHSettings("0.0.0.0:5922", ""); err == nil {
		t.Fatal("accepted an empty SSH user")
	}
	original := []byte("# keep this comment\nssh:\n  user: original\n  host_key_file: host\n  authorized_keys_file: keys\n  allow_vnc: true\nsftp:\n  mode: disabled\n")
	updated, err := WithSSHSettings(original, "0.0.0.0:15922", "new-user")
	if err != nil {
		t.Fatal(err)
	}
	before, _ := decodeSettings(bytes.NewReader(original))
	after, err := decodeSettings(bytes.NewReader(updated))
	before.SSH.Listen, before.SSH.User = "0.0.0.0:15922", "new-user"
	if err != nil || after != before || !strings.Contains(string(updated), "# keep this comment") {
		t.Fatal("editing connection settings changed authorization or another policy")
	}
	for _, address := range []string{"0.0.0.0", "0.0.0.0:0", "0.0.0.0:65536", "0.0.0.0:abc"} {
		if _, err := WithSSHSettings(original, address, "user"); err == nil {
			t.Fatalf("accepted unusable listener %q", address)
		}
	}
}
