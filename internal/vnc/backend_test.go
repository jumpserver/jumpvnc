package vnc

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"testing"

	"github.com/jumpserver/jumpvnc/internal/config"
)

func TestLibVNCCommand(t *testing.T) {
	password := filepath.Join(t.TempDir(), "password")
	if err := os.WriteFile(password, []byte("svnctest\n"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg := config.VNC{Engine: "libvncserver", Listen: "127.0.0.1:5900", Executable: "svnc-desktop", PasswordFile: password, ViewOnly: true, DisableClipboardToLocal: true, DisableClipboardToRemote: true}
	cmd, err := command(context.Background(), cfg)
	if runtime.GOOS != "linux" && runtime.GOOS != "windows" {
		if err == nil {
			t.Fatal("accepted an unsupported native desktop platform")
		}
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"svnc-desktop", "--listen", cfg.Listen, "--password-file", password, "--parent-pid", strconv.Itoa(os.Getpid()), "--view-only", "--disable-clipboard-to-remote", "--disable-clipboard-to-local", "--watermark"}
	if !reflect.DeepEqual(cmd.Args, want) {
		t.Fatalf("backend arguments = %q, want %q", cmd.Args, want)
	}
	cfg.Watermark = config.Watermark{Enabled: true, Text: "private label"}
	cmd, err = command(context.Background(), cfg)
	if err != nil || !slices.Equal(cmd.Args, want) {
		t.Fatalf("expected watermark switch without label in process arguments: %v", err)
	}
	if runtime.GOOS == "linux" && !slices.Contains(cmd.Env, "JUMPVNC_WATERMARK_TOKEN="+watermarkToken()) {
		t.Fatal("missing loopback token")
	}
	cfg.ShareAllMonitors = true
	cmd, err = command(context.Background(), cfg)
	if runtime.GOOS == "windows" {
		want = append(want, "--share-all-monitors")
	}
	if err != nil || !slices.Equal(cmd.Args, want) {
		t.Fatalf("unexpected monitor sharing arguments: %v, %v", cmd, err)
	}
}

func TestDesktopPassword(t *testing.T) {
	for _, tc := range []struct {
		name, text string
		valid      bool
	}{
		{"plain", "test1234", true}, {"lf", "test1234\n", true},
		{"crlf", "test1234\r\n", true}, {"spaces", " pass ", true},
		{"empty", "", false}, {"long", "test12345", false},
		{"nul", "abc\x00", false}, {"unicode", "中文", false},
		{"extra_line", "abc\ndef", false}, {"extra_newline", "abc\n\n", false},
		{"oversize", "12345678901\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			name := filepath.Join(t.TempDir(), "password")
			if err := os.WriteFile(name, []byte(tc.text), 0600); err != nil {
				t.Fatal(err)
			}
			if err := checkDesktopPassword(name); (err == nil) != tc.valid {
				t.Fatalf("valid=%v, got %v", tc.valid, err)
			}
		})
	}
}

func TestTigerVNCClipboardDirectionArguments(t *testing.T) {
	password := filepath.Join(t.TempDir(), "password")
	if err := os.WriteFile(password, []byte("12345678"), 0600); err != nil {
		t.Fatal(err)
	}
	cfg := config.VNC{Engine: "tigervnc", Listen: "127.0.0.1:5900", Executable: "X0tigervnc", PasswordFile: password, DisableClipboardToRemote: true, DisableClipboardToLocal: true}
	cmd, err := command(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	for _, arg := range []string{"-AcceptCutText=0", "-SendCutText=0"} {
		if !slices.Contains(cmd.Args, arg) {
			t.Fatalf("missing %s", arg)
		}
	}
	cfg.DisableClipboardToRemote = false
	cfg.DisableClipboardToLocal = false
	cfg.ViewOnly = true
	cmd, err = command(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(cmd.Args, "-AcceptCutText=0") || slices.Contains(cmd.Args, "-SendCutText=0") {
		t.Fatal("view-only changed historical copy permissions")
	}
}
