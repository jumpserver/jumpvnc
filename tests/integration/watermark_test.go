package integration

import (
	"encoding/binary"
	"errors"
	"io"
	"net"
	"runtime"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/jumpserver/jumpvnc/internal/config"
	"github.com/jumpserver/jumpvnc/internal/sshgateway"
)

const identityRequest = "watermark-identity@jumpvnc"

type testIdentity struct {
	Version                                       byte
	Enabled                                       bool
	Text                                          string
	RGB, Opacity, FontSize, Width, Height, Rotate uint32
}

func corePolicy(text string) []byte {
	if text == "" {
		return ssh.Marshal(testIdentity{Version: 2})
	}
	return ssh.Marshal(testIdentity{2, true, text, 0x234567, 80, 13, 300, 280, 345})
}

type watermarkFrame struct {
	op, opacity         byte
	key, position, text string
	style               [10]byte
	localStyle          bool
}

func readWatermarkFrame(r io.Reader) (watermarkFrame, error) {
	if runtime.GOOS == "linux" {
		if _, err := io.CopyN(io.Discard, r, 26); err != nil {
			return watermarkFrame{}, err
		}
	}
	var h [33]byte
	if _, err := io.ReadFull(r, h[:]); err != nil {
		return watermarkFrame{}, err
	}
	pos, size := int(h[4]), int(binary.BigEndian.Uint16(h[5:]))
	op := h[2] & 0x7f
	if string(h[:2]) != "WM" || (op != 1 && op != 2) || h[3] > 100 || pos > 12 || size > 2048 ||
		(h[3] == 0) != (pos == 0) || (h[3] == 0) != (size == 0) {
		return watermarkFrame{}, errors.New("invalid watermark preamble")
	}
	frame := watermarkFrame{op: op, opacity: h[3], key: string(h[7:])}
	position := make([]byte, pos)
	if _, err := io.ReadFull(r, position); err != nil {
		return watermarkFrame{}, err
	}
	frame.position = string(position)
	if h[2]&0x80 != 0 {
		frame.localStyle = true
		if frame.position == "" || frame.position == "core" {
			return watermarkFrame{}, errors.New("unexpected local style")
		}
		if _, err := io.ReadFull(r, frame.style[:4]); err != nil {
			return watermarkFrame{}, err
		}
	} else if frame.position == "core" {
		if _, err := io.ReadFull(r, frame.style[:]); err != nil {
			return watermarkFrame{}, err
		}
	}
	body := make([]byte, size)
	if _, err := io.ReadFull(r, body); err != nil {
		return watermarkFrame{}, err
	}
	frame.text = string(body)
	return frame, nil
}

func watermarkGateway(t *testing.T, enabled bool) (*ssh.Client, string, *sshgateway.Server, <-chan watermarkFrame) {
	t.Helper()
	var banner string
	var server *sshgateway.Server
	frames := make(chan watermarkFrame, 16)
	f := gatewayFixture{
		setup:  func(s *sshgateway.Server) { server = s },
		banner: func(message string) error { banner += message; return nil },
		beforeEcho: func(c net.Conn) error {
			frame, err := readWatermarkFrame(c)
			if err != nil {
				return err
			}
			if frame.op == 2 {
				if _, err := c.Write([]byte("Y")); err != nil {
					return err
				}
			}
			frames <- frame
			return nil
		},
	}
	client, _, target := f.start(t, "disabled", func(c *config.Config) {
		c.SSH.Limits.MaxChannelsPerConnection = 4
		c.VNC.Engine = "libvncserver"
		c.VNC.Watermark = config.Watermark{Enabled: enabled, Text: "内部", HideTime: true, HideHostname: true}
	})
	want := "JumpVNC " + identityRequest + " v2"
	if banner != want {
		t.Fatalf("SSH banner = %q, want %q", banner, want)
	}
	return client, target, server, frames
}

func nextFrame(t *testing.T, frames <-chan watermarkFrame) watermarkFrame {
	t.Helper()
	select {
	case f := <-frames:
		return f
	case <-time.After(3 * time.Second):
		t.Fatal("missing watermark update")
		return watermarkFrame{}
	}
}

func pendingDesktop(t *testing.T, client *ssh.Client) ssh.Channel {
	t.Helper()
	ch, requests, err := client.OpenChannel("session", nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ch.Close() })
	go ssh.DiscardRequests(requests)
	return ch
}

func startMarkedDesktop(t *testing.T, ch ssh.Channel) {
	t.Helper()
	if ok, err := ch.SendRequest("subsystem", true, ssh.Marshal(struct{ Name string }{"vnc"})); err != nil || !ok {
		t.Fatalf("VNC subsystem: %v, %v", ok, err)
	}
	checkDesktopStream(t, ch)
}

func checkLocalLabel(t *testing.T, label string) {
	t.Helper()
	if code, ok := strings.CutPrefix(label, "内部\n127.0.0.1\n"); !ok || len(code) != 10 {
		t.Fatalf("expected custom label, source IP and session code: %q", label)
	}
}

func TestWatermarkCompatibility(t *testing.T) {
	frames := make(chan watermarkFrame, 1)
	var server *sshgateway.Server
	f := gatewayFixture{
		setup: func(s *sshgateway.Server) { server = s },
		beforeEcho: func(c net.Conn) error {
			frame, err := readWatermarkFrame(c)
			frames <- frame
			return err
		},
	}
	f.start(t, "disabled", func(c *config.Config) {
		c.VNC.Engine, c.VNC.Compatibility.Enabled, c.VNC.ViewOnly = "libvncserver", true, true
		c.VNC.Watermark = config.Watermark{Enabled: true, HideHostname: true, HideTime: true, HideCode: true, ShowPermission: true}
	})
	listener := listen(t)
	done := make(chan error, 1)
	go func() { done <- server.ServeVNC(t.Context(), listener) }()
	t.Cleanup(func() {
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
	conn, err := net.Dial("tcp", listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if got := nextFrame(t, frames).text; got != "127.0.0.1\n仅查看" && got != "127.0.0.1\nView only" {
		t.Fatalf("unexpected VNC client and permission: %q", got)
	}
}

func TestWatermarkChannelIdentity(t *testing.T) {
	client, target, server, frames := watermarkGateway(t, true)
	first, second := pendingDesktop(t, client), pendingDesktop(t, client)
	off, alice := corePolicy(""), corePolicy("张三 (alice)\n测试机")
	if ok, _, err := client.SendRequest(identityRequest, true, alice); err != nil || ok {
		t.Fatal("accepted global watermark identity", err)
	}
	if _, err := first.SendRequest(identityRequest, false, off); err != nil {
		t.Fatal(err)
	}
	if ok, err := first.SendRequest(identityRequest, true, alice); err != nil || ok {
		t.Fatal("duplicate before subsystem", err)
	}
	startMarkedDesktop(t, first)
	one := nextFrame(t, frames)
	if one.opacity != 0 || one.text != "" {
		t.Fatal("local policy overrode Core off")
	}
	if ok, err := second.SendRequest(identityRequest, true, corePolicy("bob")); err != nil || !ok {
		t.Fatal("second channel rejected", err)
	}
	startMarkedDesktop(t, second)
	two := nextFrame(t, frames)
	if two.text != "bob" || two.key == one.key {
		t.Fatalf("unexpected second desktop %+v", two)
	}
	// Old NEC and legacy direct forwarding still use independent local settings.
	checkDesktopStream(t, openDesktopChannel(t, client))
	checkLocalLabel(t, nextFrame(t, frames).text)
	tunnel, err := client.Dial("tcp", target)
	if err != nil {
		t.Fatal(err)
	}
	defer tunnel.Close()
	checkDesktopStream(t, tunnel)
	checkLocalLabel(t, nextFrame(t, frames).text)
	server.SetWatermark(config.Watermark{})
	for range 2 {
		f := nextFrame(t, frames)
		if f.key == one.key || f.key == two.key || f.opacity != 0 {
			t.Fatal("local changes affected a Core desktop")
		}
	}
	if _, err := first.SendRequest(identityRequest, false, alice); err != nil {
		t.Fatal(err)
	}
	f := nextFrame(t, frames)
	if f.op != 2 || f.key != one.key || f.position != "core" || f.text != "张三 (alice)\n测试机" || f.opacity != 80 ||
		f.style != ([10]byte{0x23, 0x45, 0x67, 13, 1, 44, 1, 24, 1, 89}) {
		t.Fatalf("wrong channel, text or style %+v", f)
	}
	if ok, err := second.SendRequest(identityRequest, true, off); err != nil || !ok {
		t.Fatal("failed to switch off", err)
	}
	if f := nextFrame(t, frames); f.key != two.key || f.opacity != 0 {
		t.Fatal("wrong desktop switched off")
	}
}

func TestWatermarkRejectedIdentity(t *testing.T) {
	client, _, _, frames := watermarkGateway(t, true)
	ch := pendingDesktop(t, client)
	valid := corePolicy("alice")
	for _, payload := range [][]byte{valid[:len(valid)-1], corePolicy("x\u202e"), ssh.Marshal(struct{ User, Name, Asset string }{"old", "name", "asset"})} {
		if ok, err := ch.SendRequest(identityRequest, true, payload); err != nil || ok {
			t.Fatal("accepted invalid identity request", err)
		}
	}
	startMarkedDesktop(t, ch)
	checkLocalLabel(t, nextFrame(t, frames).text)
}

func TestWatermarkLiveUpdate(t *testing.T) {
	client, _, server, frames := watermarkGateway(t, false)
	ch := openDesktopChannel(t, client)
	checkDesktopStream(t, ch)
	initial := nextFrame(t, frames)
	if initial.op != 1 || initial.opacity != 0 || initial.text != "" {
		t.Fatal("expected unmarked desktop")
	}
	apply := func(policy config.Watermark) watermarkFrame {
		t.Helper()
		server.SetWatermark(policy)
		frame := nextFrame(t, frames)
		if frame.key != initial.key || frame.op != 2 {
			t.Fatal("update targeted a different desktop")
		}
		// No preamble, control bytes or second handshake on the viewer stream.
		if _, err := ch.Write([]byte("test")); err != nil {
			t.Fatal(err)
		}
		var reply [4]byte
		if _, err := io.ReadFull(ch, reply[:]); err != nil || string(reply[:]) != "test" {
			t.Fatalf("interrupted viewer stream: %q, %v", reply, err)
		}
		return frame
	}
	p := config.Watermark{Enabled: true, Text: "内部", HideHostname: true, HideClientIP: true}
	first := apply(p)
	label, suffix, ok := strings.Cut(first.text, "\n")
	start, code, _ := strings.Cut(suffix, " · ")
	if first.opacity != 12 || first.position != "tile" || first.localStyle || !ok || start == "" || label != "内部" || len(code) != 10 {
		t.Fatal("unexpected initial watermark")
	}
	for _, tc := range []struct {
		color string
		size  int
		style [10]byte
	}{
		{"#1200ab", 0, [10]byte{0x12, 0, 0xab, 0}},
		{"#1200ab", 32, [10]byte{0x12, 0, 0xab, 32}},
		{"#000000", 32, [10]byte{0, 0, 0, 32}},
		{"#000000", 0, [10]byte{}},
		{"", 32, [10]byte{255, 255, 255, 32}},
		{"", 0, [10]byte{}},
	} {
		p.Color, p.FontSize = tc.color, tc.size
		custom := tc.color != "" || tc.size != 0
		if got := apply(p); got.text != first.text || got.style != tc.style || got.localStyle != custom || got.position != first.position {
			t.Fatalf("incorrect live style for %+v: %+v", tc, got)
		}
	}
	p.Text, p.Position, p.Opacity, p.HideTime = "测试", "top-right", 42, true
	second := apply(p)
	if second.position != "top-right" || second.opacity != 42 || second.text != "测试\n"+code {
		t.Fatalf("incorrect new watermark: %q", second.text)
	}
	if off := apply(config.Watermark{}); off.text != "" || off.opacity != 0 || off.position != "" {
		t.Fatal("watermark still enabled")
	}
	p.HideTime = false
	if got := apply(p); got.text != "测试\n"+suffix {
		t.Fatal("session code or start time changed after re-enabling")
	}
	p.Text, p.HideCode, p.HideClientIP, p.HideTime = "", true, false, true
	if got := apply(p); got.text != "127.0.0.1" {
		t.Fatalf("client IP alone: %q", got.text)
	}
	p.HideClientIP, p.ShowServerIP = true, true
	p.ShowPermission = true
	if got := apply(p); !strings.HasPrefix(got.text, "127.0.0.1\n") || strings.Contains(got.text, code) {
		t.Fatalf("server IP and permission: %q", got.text)
	}
	if got := apply(config.Watermark{Enabled: true}); !strings.HasSuffix(got.text, " · 127.0.0.1\n"+suffix) {
		t.Fatalf("restored default: %q", got.text)
	}
}

func TestWatermarkInitialDirectStyle(t *testing.T) {
	client, _, server, frames := watermarkGateway(t, true)
	server.SetWatermark(config.Watermark{Enabled: true, Color: "#00aaff", FontSize: 26, Position: "bottom-left"})
	checkDesktopStream(t, openDesktopChannel(t, client))
	if f := nextFrame(t, frames); f.op != 1 || f.position != "bottom-left" || f.style != ([10]byte{0, 0xaa, 0xff, 26}) {
		t.Fatalf("incorrect initial style: %+v", f)
	}
}

func TestWatermarkCoreBecomesAvailable(t *testing.T) {
	client, _, server, frames := watermarkGateway(t, false)
	ch := pendingDesktop(t, client)
	startMarkedDesktop(t, ch)
	initial := nextFrame(t, frames)
	if initial.opacity != 0 {
		t.Fatal("local watermark enabled")
	}
	for _, text := range []string{"alice", "张三", ""} {
		if ok, err := ch.SendRequest(identityRequest, true, corePolicy(text)); err != nil || !ok {
			t.Fatal("rejected valid update", err)
		}
		f := nextFrame(t, frames)
		if f.op != 2 || f.key != initial.key || f.text != text {
			t.Fatalf("incorrect live Core update %+v", f)
		}
		if ok, err := ch.SendRequest(identityRequest, true, corePolicy("x\u202e")); err != nil || ok {
			t.Fatal("accepted malformed live update", err)
		}
		server.SetWatermark(config.Watermark{Enabled: true, Text: "local"})
	}
	if _, err := ch.Write([]byte("ping")); err != nil {
		t.Fatal(err)
	}
	var reply [4]byte
	if _, err := io.ReadFull(ch, reply[:]); err != nil || string(reply[:]) != "ping" {
		t.Fatal("Core updates interrupted viewer stream", err)
	}
}
