package sshgateway

import (
	"context"
	"crypto/rand"
	"log/slog"
	"net/netip"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/jumpserver/jumpvnc/internal/config"
	"github.com/jumpserver/jumpvnc/internal/vnc"
	"golang.org/x/crypto/ssh"
)

const watermarkRequest = "watermark-identity@jumpvnc"

// Any authenticated desktop client can supply this channel's policy, including off.
type watermarkIdentity struct {
	Version                                       byte
	Enabled                                       bool
	Text                                          string
	RGB, Opacity, FontSize, Width, Height, Rotate uint32
}

func parseWatermarkIdentity(data []byte) *watermarkIdentity {
	var id watermarkIdentity
	if len(data) > 2+4+2048+6*4 || ssh.Unmarshal(data, &id) != nil || id.Version != 2 {
		return nil
	}
	if !id.Enabled {
		if id != (watermarkIdentity{Version: 2}) {
			return nil
		}
		return &id
	}
	if strings.TrimSpace(id.Text) == "" || strings.Count(id.Text, "\n") >= 8 ||
		id.RGB > 0xffffff || id.Opacity < 1 || id.Opacity > 100 || id.FontSize < 1 || id.FontSize > 100 ||
		id.Width < 1 || id.Width > 8192 || id.Height < 1 || id.Height > 8192 || id.Rotate >= 360 {
		return nil
	}
	for line := range strings.SplitSeq(id.Text, "\n") {
		if !config.ValidWatermarkField(line) {
			return nil
		}
	}
	return &id
}

func (id *watermarkIdentity) frame() vnc.Watermark {
	if !id.Enabled {
		return vnc.Watermark{}
	}
	return vnc.Watermark{
		Position: "core", Text: id.Text, RGB: id.RGB, Opacity: byte(id.Opacity), FontSize: byte(id.FontSize),
		Width: uint16(id.Width), Height: uint16(id.Height), Rotate: uint16(id.Rotate),
	}
}

func watermarkIP(address string) string {
	endpoint, err := netip.ParseAddrPort(address)
	if err != nil {
		return "—"
	}
	return endpoint.Addr().Unmap().WithZone("").String()
}

func watermarkLabel(label, fallback string) string {
	label = strings.TrimSpace(label)
	if label == "" || !config.ValidWatermarkField(label) {
		return fallback
	}
	// Keep the suffix of similarly named machines.
	if r := []rune(label); len(r) > 28 {
		return string(r[:18]) + "…" + string(r[len(r)-9:])
	}
	return label
}

// WatermarkPreviewText formats a direct connection's watermark using sample identities.
func WatermarkPreviewText(w config.Watermark, started, now time.Time) string {
	m := desktopWatermark{
		hostname: "DESKTOP-01", clientIP: "192.0.2.12", serverIP: "192.0.2.31",
		code: "ABCDEF2345", started: started, loginUser: func() string { return "operator" },
	}
	return m.text(w, now)
}

func (m *desktopWatermark) text(w config.Watermark, now time.Time) string {
	var lines []string
	// A Linux desktop may only have Latin fonts, even for a permission-only watermark.
	label := func(zh, en string) string {
		if runtime.GOOS == "linux" {
			return en
		}
		return zh
	}
	add := func(a, b string) {
		switch {
		case a != "" && b != "":
			lines = append(lines, a+" · "+b)
		case a != "" || b != "":
			lines = append(lines, a+b)
		}
	}
	add(watermarkLabel(w.Text, ""), "")
	var host, client string
	if !w.HideHostname {
		name := m.hostname
		if name == "" {
			name, _ = os.Hostname()
		}
		host = watermarkLabel(name, "JumpVNC")
	}
	if !w.HideClientIP {
		client = m.clientIP
	}
	if w.ShowServerIP {
		add(host, m.serverIP)
		add(client, "")
	} else {
		add(host, client)
	}

	var user, permission string
	if w.ShowUser {
		user = watermarkLabel(m.loginUser(), label("用户未知", "Unknown user"))
	}
	if w.ShowPermission {
		permission = label("远程控制", "Control")
		if m.viewOnly {
			permission = label("仅查看", "View only")
		}
	}
	add(user, permission)

	const layout = "2006-01-02 15:04"
	var stamp, code string
	if !w.HideTime {
		stamp = m.started.Format(layout)
	}
	if w.ShowCurrentTime {
		add(stamp, "")
		stamp = now.Format(layout)
	}
	if !w.HideCode {
		code = m.code
	}
	add(stamp, code)
	return strings.Join(lines, "\n")
}

type watermarkPolicy struct {
	config.Watermark
	changed chan struct{}
}

func (s *Server) SetWatermark(next config.Watermark) {
	if old := s.watermark.Load(); old != nil && old.Watermark != next {
		close(s.watermark.Swap(&watermarkPolicy{next, make(chan struct{})}).changed)
	}
}

type desktopConnection struct {
	vnc.Desktop
	mark *desktopWatermark
}

type desktopWatermark struct {
	key, code          string
	hostname           string
	clientIP, serverIP string
	viewOnly           bool
	loginUser          func() string
	refresh            <-chan time.Time
	started            time.Time
	local              <-chan struct{}
	updates            chan vnc.Watermark
	current            vnc.Watermark
}

func (m *desktopWatermark) fromServer(p *watermarkPolicy) vnc.Watermark {
	m.local = p.changed
	m.refresh = nil
	if !p.Enabled {
		return vnc.Watermark{}
	}
	now := time.Now()
	// Only dynamic fields need a wakeup. Unchanged text never triggers a redraw.
	var delay time.Duration
	if p.ShowCurrentTime {
		delay = now.Truncate(time.Minute).Add(time.Minute).Sub(now)
	}
	if p.ShowUser && (delay == 0 || delay > 3*time.Second) {
		delay = 3 * time.Second
	}
	if delay > 0 {
		m.refresh = time.After(delay)
	}
	rgb, _ := p.RGB() // Validated before the policy is published.
	return vnc.Watermark{
		Text:     m.text(p.Watermark, now),
		RGB:      rgb,
		FontSize: byte(p.FontSize),
		Position: p.EffectivePosition(),
		Opacity:  byte(p.EffectiveOpacity()),
	}
}

func (s *Server) dialVNC(ctx context.Context, log *slog.Logger, id *watermarkIdentity) (desktopConnection, error) {
	d, err := s.openBackend(ctx)
	desktop := desktopConnection{Desktop: d}
	p := s.watermark.Load()
	if err != nil || p == nil {
		return desktop, err
	}
	peer, _ := ctx.Value(peerKey{}).(desktopPeer)
	m := &desktopWatermark{
		key: rand.Text()[:26], code: rand.Text()[:10], started: time.Now(), updates: make(chan vnc.Watermark, 1),
		clientIP: watermarkIP(peer.Address), serverIP: watermarkIP(peer.LocalAddress),
		viewOnly: s.viewOnly(ctx), loginUser: d.LoginUser,
	}
	if id != nil {
		m.current = id.frame()
	} else {
		m.current = m.fromServer(p)
	}
	if err := d.StartWatermark(m.key, m.current); err != nil {
		d.Close()
		return desktopConnection{}, err
	}
	if id == nil && p.Enabled {
		log.Info("vnc.watermark", "code", m.code)
	}
	desktop.mark = m
	return desktop, nil
}

// There is one SSH request reader per desktop. Retain only the latest policy.
func (m *desktopWatermark) update(data []byte) bool {
	defer clear(data)
	id := parseWatermarkIdentity(data)
	if id == nil {
		return false
	}
	select {
	case <-m.updates:
	default:
	}
	m.updates <- id.frame()
	return true
}

func (s *Server) followWatermark(ctx context.Context, m *desktopWatermark, log *slog.Logger) {
	var retry <-chan time.Time
	var next vnc.Watermark
	for {
		select {
		case <-ctx.Done():
			return
		case <-m.refresh:
			next = m.fromServer(s.watermark.Load())
		case <-m.local:
			next = m.fromServer(s.watermark.Load())
		case next = <-m.updates:
			// Once the channel has a Core policy, local changes no longer apply.
			m.local, m.refresh = nil, nil
		case <-retry:
		}
		// A failed acknowledgement leaves the actual on-screen state unknown.
		if retry == nil && next == m.current {
			continue
		}
		retry = nil
		// Reuse the PID-checked dialer and the original session's approval.
		dialCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		control, err := s.openBackend(dialCtx)
		cancel()
		if err == nil {
			err = control.UpdateWatermark(m.key, next)
			control.Close()
		}
		// Bound full-screen refreshes even for a noisy SSH client.
		if m.local == nil {
			select {
			case <-ctx.Done():
				return
			case <-time.After(250 * time.Millisecond):
			}
		}
		if err != nil {
			if ctx.Err() == nil {
				log.Warn("vnc.watermark.retry", "error", err)
			}
			retry = time.After(time.Second)
			continue
		}
		if m.local != nil && m.current.Opacity == 0 && next.Opacity != 0 {
			log.Info("vnc.watermark", "code", m.code)
		}
		m.current = next
	}
}
