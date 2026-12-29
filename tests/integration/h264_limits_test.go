package integration

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"net"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// Explicit isolated-backend acceptance, alongside TestLibVNCH264Backend.
func h264TestEndpoint(t *testing.T) (string, []byte) {
	t.Helper()
	address := os.Getenv("SVNC_RFB_H264_ADDRESS")
	if address == "" {
		t.Skip("set SVNC_RFB_H264_ADDRESS for isolated H.264 acceptance")
	}
	host, _, err := net.SplitHostPort(address)
	if err != nil || host != "127.0.0.1" {
		t.Fatal("acceptance requires loopback")
	}
	password, err := os.ReadFile(os.Getenv("SVNC_RFB_PASSWORD_FILE"))
	if err != nil {
		t.Fatal(err)
	}
	return address, bytes.TrimRight(password, "\r\n")
}

func h264TestFrame(t *testing.T, p *rfbProbe, encodings []uint32, want uint32, target ...uint32) []byte {
	t.Helper()
	return backendFrame(t, p, encodings, want, nil, target...)
}

const qualityV1 = 0x4a565131 // JVQ1

// A non-nil report requires one negotiated pseudo-rectangle before the pixels.
func backendFrame(t *testing.T, p *rfbProbe, encodings []uint32, want uint32, report *[32]byte, target ...uint32) []byte {
	t.Helper()
	p.SetDeadline(time.Now().Add(15 * time.Second))
	if encodings != nil {
		message := []byte{2, 0, 0, byte(len(encodings))}
		for _, encoding := range encodings {
			message = binary.BigEndian.AppendUint32(message, encoding)
		}
		if _, err := p.Write(message); err != nil {
			t.Fatal(err)
		}
	}
	w, h := p.width, p.height
	if want == 7 {
		w, h = 1, 1 // One Tight true-colour pixel is always below the compression threshold.
	}
	request := []byte{3, 0, 0, 0, 0, 0}
	request = binary.BigEndian.AppendUint16(request, w)
	request = binary.BigEndian.AppendUint16(request, h)
	if _, err := p.Write(request); err != nil {
		t.Fatal(err)
	}
	read := func(size int) []byte {
		data := make([]byte, size)
		if _, err := io.ReadFull(p, data); err != nil {
			t.Fatal(err)
		}
		return data
	}
	for {
		kind := read(1)[0]
		if kind == 3 {
			header := read(7)
			length := binary.BigEndian.Uint32(header[3:])
			if length > 1024*1024 {
				t.Fatal("invalid clipboard length")
			}
			read(int(length))
			continue
		}
		header := read(3)
		count := uint16(1)
		if report != nil {
			count++
		}
		if kind != 0 || binary.BigEndian.Uint16(header[1:]) != count {
			t.Fatalf("expected %d rectangles, got message %d header %x", count, kind, header)
		}
		if report != nil {
			rect := read(12)
			if binary.BigEndian.Uint64(rect) != 0 || binary.BigEndian.Uint32(rect[8:]) != qualityV1 {
				t.Fatalf("invalid JVQ1 rectangle %x", rect)
			}
			copy(report[:], read(len(report)))
		}
		rectangle := read(12)
		if binary.BigEndian.Uint32(rectangle[8:]) != want {
			t.Fatalf("expected encoding %d, got %d", want, binary.BigEndian.Uint32(rectangle[8:]))
		}
		if want == 0 {
			return read(int(p.width) * int(p.height) * 4)
		}
		if want == 7 {
			if binary.BigEndian.Uint32(rectangle[4:]) != 0x00010001 {
				t.Fatalf("unexpected Tight dimensions %x", rectangle)
			}
			return read(4) // Control + RGB.
		}
		video := read(8)
		length := binary.BigEndian.Uint32(video)
		flags := uint32(0)
		if encodings != nil {
			flags = 2
		}
		actual := binary.BigEndian.Uint32(video[4:])
		if len(target) != 0 {
			flags |= target[0] | 0x1000 // Also advertises the 1 Mbps tier.
			actual &^= 0xc00            // Capture capability and per-frame budget telemetry.
		}
		if length == 0 || length > 16*1024*1024 || actual != flags {
			t.Fatal("new encoder did not return a bounded reset access unit")
		}
		return read(int(length))
	}
}

func TestLibVNCH264QualityReports(t *testing.T) {
	address, password := h264TestEndpoint(t)
	p, err := connectRFB(address, password, false)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	const unknown = 0xffffffff
	for _, enc := range []uint32{50, 7, 0} {
		// Renegotiation resets the window. Reports must never replace an image.
		h264TestFrame(t, p, []uint32{enc, qualityV1}, enc)
		time.Sleep(1100 * time.Millisecond)
		var report [32]byte
		backendFrame(t, p, nil, enc, &report)
		u32, u16 := binary.BigEndian.Uint32, binary.BigEndian.Uint16
		if report[0] != 1 || u32(report[4:]) < 1000 || u16(report[24:]) != 1 ||
			u32(report[12:]) == unknown || u32(report[16:]) == unknown ||
			(u16(report[30:]) == 0) != (u32(report[8:]) == unknown) {
			t.Fatalf("invalid timing report for encoding %d: %x", enc, report)
		}
		video := enc == 50
		if (report[2] != 0) != video || (report[3] != 0) != video || (u32(report[20:]) != unknown) != video {
			t.Fatalf("wrong video data for encoding %d: %x", enc, report)
		}
		h264TestFrame(t, p, nil, enc) // No duplicate report within the same second.
	}
	h264TestFrame(t, p, []uint32{0}, 0)
	time.Sleep(1100 * time.Millisecond)
	h264TestFrame(t, p, nil, 0) // Withdrawing the extension restores legacy framing.
}

func TestLibVNCH264ClientLimitAndReconnect(t *testing.T) {
	address, password := h264TestEndpoint(t)
	connect := func() *rfbProbe {
		t.Helper()
		p, err := connectRFB(address, password, false)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { p.Close() })
		return p
	}
	first, second, third := connect(), connect(), connect()
	h264TestFrame(t, first, []uint32{50, 0}, 50)
	h264TestFrame(t, second, []uint32{50, 0}, 50)
	h264TestFrame(t, third, []uint32{50, 0}, 0)
	// Renegotiating to Raw must release the slot without disconnecting.
	h264TestFrame(t, first, []uint32{0}, 0)
	h264TestFrame(t, third, []uint32{50, 0}, 50)
	// EOFs are processed by the event loop before the subsequent handshake and
	// framebuffer round trip; no sleeps or leaked encoder state are needed.
	second.Close()
	third.Close()
	h264TestFrame(t, first, []uint32{0}, 0)
	fresh := connect()
	h264TestFrame(t, fresh, []uint32{50, 0}, 50)
}

func TestLibVNCH264QualityNegotiation(t *testing.T) {
	address, password := h264TestEndpoint(t)
	connect := func() *rfbProbe {
		t.Helper()
		p, err := connectRFB(address, password, false)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { p.Close() })
		return p
	}
	first, second := connect(), connect()
	h264TestFrame(t, first, []uint32{0x4a51060f, 50, 0}, 50, 6<<24|15<<16)
	h264TestFrame(t, second, []uint32{0x4a51081e, 50, 0}, 50, 8<<24|30<<16)
	h264TestFrame(t, first, []uint32{0x4a510e1e, 50, 0}, 50, 14<<24|30<<16)
	h264TestFrame(t, second, nil, 50, 8<<24|30<<16)
	h264TestFrame(t, first, []uint32{0x4a51010f, 50, 0}, 50, 1<<24|15<<16)
	h264TestFrame(t, first, []uint32{0x4a51ffff, 50, 0}, 50)
	h264TestFrame(t, second, []uint32{0}, 0)
}

func TestLibVNCH264RawPreference(t *testing.T) {
	address, password := h264TestEndpoint(t)
	p, err := connectRFB(address, password, false)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	// A supported earlier encoding must win over H.264, and ordinary clients
	// must still obtain a complete framebuffer.
	h264TestFrame(t, p, []uint32{0, 50}, 0)
	h264TestFrame(t, p, []uint32{50, 0}, 50)
	h264TestFrame(t, p, []uint32{0}, 0)
}

// Decode the actual SSH/RFB payload, including inter-frame references. FFmpeg is
// an explicit acceptance dependency; normal unit tests never invoke it.
func TestLibVNCH264PayloadDecodes(t *testing.T) {
	address, password := h264TestEndpoint(t)
	if os.Getenv("SVNC_TEST_H264_DECODE") != "1" {
		t.Skip("set SVNC_TEST_H264_DECODE=1 with FFmpeg installed")
	}
	p, err := connectRFB(address, password, false)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	var stream bytes.Buffer
	stream.Write(h264TestFrame(t, p, []uint32{50, 0}, 50))
	for i := 0; i < 3; i++ {
		stream.Write(h264TestFrame(t, p, nil, 50))
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, "ffmpeg", "-v", "error", "-f", "h264", "-i", "pipe:0", "-f", "framemd5", "pipe:1")
	command.Stdin = &stream
	var errors bytes.Buffer
	command.Stderr = &errors
	output, err := command.Output()
	if err != nil || errors.Len() != 0 {
		t.Fatalf("H.264 decoder: %v %s", err, errors.String())
	}
	count := 0
	for _, line := range strings.Split(string(output), "\n") {
		if line != "" && !strings.HasPrefix(line, "#") {
			count++
		}
	}
	if count != 4 {
		t.Fatalf("decoded %d frames, want 4", count)
	}
}

func TestLibVNCH264UnsupportedGeometry(t *testing.T) {
	if os.Getenv("SVNC_TEST_H264_ODD_GEOMETRY") != "1" {
		t.Skip("requires isolated odd-sized Xvfb")
	}
	address, password := h264TestEndpoint(t)
	p, err := connectRFB(address, password, false)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if p.width%2 == 0 && p.height%2 == 0 {
		t.Fatal("acceptance requires an odd framebuffer size")
	}
	h264TestFrame(t, p, []uint32{50, 0}, 0)
}
