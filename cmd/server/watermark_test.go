package main

import (
	"context"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jumpserver/jumpvnc/internal/config"
)

func TestWatchWatermark(t *testing.T) {
	const base = "ssh:\n  user: desktop\n  host_key_file: host\n  authorized_keys_file: keys\n  allow_vnc: true\nvnc:\n  engine: libvncserver\n  executable: backend\n  password_file: pass\n"
	file := filepath.Join(t.TempDir(), "config.yaml")
	write := func(path, extra string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(base+extra), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(file, "")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	got := make(chan config.Watermark, 4)
	go watchWatermark(ctx, file, slog.New(slog.NewTextHandler(io.Discard, nil)), func(w config.Watermark) {
		got <- w
	})
	expect := func(want config.Watermark) {
		t.Helper()
		select {
		case w := <-got:
			if w != want {
				t.Fatalf("got %+v, want %+v", w, want)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("configuration change was not observed")
		}
	}
	expect(config.Watermark{})
	write(file+".tmp", "  watermark: {enabled: true, text: demo}\n")
	if err := os.Rename(file+".tmp", file); err != nil {
		t.Fatal(err)
	}
	expect(config.Watermark{Enabled: true, Text: "demo"})
	write(file, "  watermark: {enabled: true, text: demo, color: '#0182FF', font_size: 30}\n")
	expect(config.Watermark{Enabled: true, Text: "demo", Color: "#0182FF", FontSize: 30})
	write(file, "  watermark: {enabled: true, hide_client_ip: true, show_current_time: true}\n")
	expect(config.Watermark{Enabled: true, HideClientIP: true, ShowCurrentTime: true})
	write(file, "  watermark: {enabled: true, hide_hostname: true, hide_client_ip: true, hide_code: true, hide_time: true}\n")
	select {
	case <-got:
		t.Fatal("invalid config replaced live policy")
	case <-time.After(650 * time.Millisecond):
	}
	write(file, "  watermark: {enabled: false}\n")
	expect(config.Watermark{})
}
