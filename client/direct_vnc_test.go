package main

import (
	"context"
	"io"
	"net"
	"net/http"
	"runtime"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func TestDirectVNCLifecycle(t *testing.T) {
	for _, tc := range []struct {
		name     string
		security byte
		password string
	}{
		{name: "unclaimed", password: "fixture"},
		{name: "attached without authentication", security: 1},
		{name: "attached before password challenge", security: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			setTestHome(t, t.TempDir())
			t.Setenv("SSH_AUTH_SOCK", "")
			listener, err := net.Listen("tcp4", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer listener.Close()
			done := make(chan struct{})
			go func() {
				defer close(done)
				conn, err := listener.Accept()
				if err != nil {
					return
				}
				defer conn.Close()
				conn.Write([]byte("RFB 003.008\n"))
				var version [12]byte
				if _, err := io.ReadFull(conn, version[:]); err != nil || string(version[:]) != "RFB 003.008\n" {
					return
				}
				conn.Write([]byte{1, tc.security})
				io.Copy(conn, conn)
			}()
			desktop := &Desktop{}
			defer desktop.Disconnect()
			addr := listener.Addr().(*net.TCPAddr)
			connection, err := desktop.Connect(Profile{Transport: "vnc", Host: "127.0.0.1", Port: addr.Port, VNCPassword: tc.password})
			if err != nil {
				t.Fatal(err)
			}
			if connection.Files || connection.HostKey != nil || connection.URL == "" || connection.Password != tc.password {
				t.Fatal("direct VNC unexpectedly needs SSH")
			}
			if _, err := desktop.List("/"); err == nil {
				t.Fatal("direct VNC exposed SFTP")
			}
			if tc.security != 0 {
				ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
				defer cancel()
				ws, _, err := websocket.Dial(ctx, connection.URL, &websocket.DialOptions{HTTPHeader: http.Header{"Origin": {"mygo://localhost"}}})
				if err != nil {
					t.Fatal(err)
				}
				defer ws.CloseNow()
				stream := websocket.NetConn(ctx, ws, websocket.MessageBinary)
				banner := make([]byte, 12)
				if _, err := io.ReadFull(stream, banner); err != nil || string(banner) != "RFB 003.008\n" {
					t.Fatalf("VNC banner: %q, %v", banner, err)
				}
				if _, err := stream.Write(banner); err != nil {
					t.Fatal(err)
				}
				var offer [2]byte
				if _, err := io.ReadFull(stream, offer[:]); err != nil || offer != [2]byte{1, tc.security} {
					t.Fatalf("RFB security offer: %v, %v", offer, err)
				}
				p, err := desktop.Performance(connection.ID)
				if err != nil || p.ReceivedBytes < 12 || p.SentBytes < 12 {
					t.Fatalf("direct VNC metrics: %+v, %v", p, err)
				}
				if runtime.GOOS == "darwin" || runtime.GOOS == "linux" {
					if p.RTTMillis == nil || *p.RTTMillis <= 0 || *p.RTTMillis > 1000 {
						t.Fatalf("expected a TCP RTT in milliseconds: %+v", p)
					}
					s, err := desktop.active()
					if err != nil {
						t.Fatal(err)
					}
					if s.performance(time.Now().Add(16*time.Second)).RTTMillis != nil {
						t.Fatal("idle socket refreshed an expired TCP RTT")
					}
				}
			}
			desktop.Disconnect()
			select {
			case <-done:
			case <-time.After(3 * time.Second):
				t.Fatal("direct desktop stream leaked after disconnect")
			}
		})
	}
}
