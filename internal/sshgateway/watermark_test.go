package sshgateway

import (
	"os"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/jumpserver/jumpvnc/internal/config"
	"golang.org/x/crypto/ssh"
)

func TestWatermarkText(t *testing.T) {
	start := time.Date(2026, 12, 29, 8, 5, 45, 0, time.UTC)
	m := desktopWatermark{
		code: "ABCDEF2345", started: start, clientIP: "192.0.2.12", serverIP: "2001:db8::1",
		loginUser: func() string { return "operator" },
	}
	host, _ := os.Hostname()
	host = watermarkLabel(host, "JumpVNC")
	w := config.Watermark{Enabled: true}
	if got := m.text(w, start); got != host+" · 192.0.2.12\n2026-12-29 08:05 · ABCDEF2345" {
		t.Fatalf("default: %q", got)
	}
	w.Text, w.ShowUser, w.ShowServerIP, w.ShowCurrentTime = "办公室", true, true, true
	want := "办公室\n" + host + " · 2001:db8::1\n192.0.2.12\noperator\n" +
		"2026-12-29 08:05\n2026-12-29 08:06 · ABCDEF2345"
	if got := m.text(w, start.Add(time.Minute)); got != want {
		t.Fatalf("combined fields: %q", got)
	}
	only := config.Watermark{Enabled: true, HideHostname: true, HideClientIP: true, HideTime: true, HideCode: true}
	for _, tc := range []struct {
		field *bool
		want  string
	}{{&only.ShowUser, "operator"}, {&only.ShowServerIP, m.serverIP}, {&only.ShowCurrentTime, "2026-12-29 08:06"}} {
		*tc.field = true
		if got := m.text(only, start.Add(time.Minute)); got != tc.want {
			t.Fatalf("single field: %q", got)
		}
		*tc.field = false
	}
	only.ShowPermission = true
	control := m.text(only, start)
	m.viewOnly = true
	if view := m.text(only, start); view == control || view == "" || control == "" {
		t.Fatal("missing or identical access modes")
	}
	only.ShowPermission, only.Text = false, "  内部资料  "
	if got := m.text(only, start); got != "内部资料" {
		t.Fatalf("custom text only: %q", got)
	}
}

func TestWatermarkPreviewText(t *testing.T) {
	start := time.Date(2026, 12, 29, 8, 5, 0, 0, time.UTC)
	w := config.Watermark{Text: " 内部资料 ", ShowUser: true, ShowServerIP: true, ShowCurrentTime: true}
	want := "内部资料\nDESKTOP-01 · 192.0.2.31\n192.0.2.12\noperator\n2026-12-29 08:05\n2026-12-29 08:06 · ABCDEF2345"
	if got := WatermarkPreviewText(w, start, start.Add(time.Minute)); got != want {
		t.Fatalf("preview: %q", got)
	}
	w = config.Watermark{HideHostname: true, HideClientIP: true, HideTime: true, HideCode: true, Text: strings.Repeat("甲", 29)}
	if got := WatermarkPreviewText(w, start, start); got != strings.Repeat("甲", 18)+"…"+strings.Repeat("甲", 9) {
		t.Fatalf("custom text only: %q", got)
	}
}

func TestWatermarkRefresh(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		user := "alice"
		m := desktopWatermark{started: time.Now(), code: "SAMPLE", loginUser: func() string { return user }}
		p := &watermarkPolicy{Watermark: config.Watermark{Enabled: true, HideHostname: true, HideClientIP: true}}
		original := m.fromServer(p)
		if m.refresh != nil {
			t.Fatal("static watermark should not poll")
		}
		p.ShowCurrentTime = true
		time.Sleep(59 * time.Second)
		first := m.fromServer(p)
		<-m.refresh
		second := m.fromServer(p)
		if time.Since(m.started) != time.Minute || first == second || !strings.Contains(second.Text, m.started.Format("2006-01-02 15:04")) {
			t.Fatal("expected only the current time to advance at the minute boundary")
		}
		p.ShowUser = true
		_ = m.fromServer(p)
		user = "bob"
		<-m.refresh
		if got := m.fromServer(p); !strings.Contains(got.Text, "bob") || strings.Contains(got.Text, "alice") {
			t.Fatal("stale desktop user")
		}
		p.ShowUser, p.ShowCurrentTime = false, false
		if got := m.fromServer(p); got != original || m.refresh != nil {
			t.Fatal("dynamic fields still active")
		}
	})
}

func TestWatermarkIP(t *testing.T) {
	for addr, want := range map[string]string{
		"192.0.2.1:60123": "192.0.2.1", "[::ffff:192.0.2.5]:42": "192.0.2.5",
		"[fe80::123%en0]:2222": "fe80::123", "bad\naddr:4": "—",
	} {
		if got := watermarkIP(addr); got != want {
			t.Fatalf("watermarkIP(%q) = %q", addr, got)
		}
	}
}

func TestWatermarkIdentity(t *testing.T) {
	on := watermarkIdentity{2, true, "张三\n财务机", 0x123456, 80, 16, 240, 200, 345}
	for _, id := range []watermarkIdentity{on, {Version: 2}} {
		if got := parseWatermarkIdentity(ssh.Marshal(id)); got == nil || *got != id {
			t.Fatalf("rejected %v", id)
		}
	}
	for _, change := range []func(*watermarkIdentity){
		func(w *watermarkIdentity) { w.Version = 1 },
		func(w *watermarkIdentity) { w.Enabled = false },
		func(w *watermarkIdentity) { w.Text = " " },
		func(w *watermarkIdentity) { w.Text = "alice\xff" },
		func(w *watermarkIdentity) { w.Text = "x\ny\u202e" },
		func(w *watermarkIdentity) { w.Text = strings.Repeat("x", 2049) },
		func(w *watermarkIdentity) { w.Text = strings.Repeat("x\n", 8) + "x" },
		func(w *watermarkIdentity) { w.RGB = 0x1000000 },
		func(w *watermarkIdentity) { w.Opacity = 0 },
		func(w *watermarkIdentity) { w.Opacity = 101 },
		func(w *watermarkIdentity) { w.FontSize = 101 },
		func(w *watermarkIdentity) { w.Width = 8193 },
		func(w *watermarkIdentity) { w.Height = 0 },
		func(w *watermarkIdentity) { w.Rotate = 360 },
	} {
		id := on
		change(&id)
		if parseWatermarkIdentity(ssh.Marshal(id)) != nil {
			t.Errorf("accepted invalid policy %+v", id)
		}
	}
}
