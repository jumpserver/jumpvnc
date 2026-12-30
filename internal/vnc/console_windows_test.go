package vnc

import (
	"context"
	"crypto/rand"
	"errors"
	"io"
	"net"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Microsoft/go-winio"
	"golang.org/x/sys/windows"
)

func TestCaptureWorkerReady(t *testing.T) {
	ready, err := windows.CreateEvent(nil, 0, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(ready)
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	exited := make(chan error, 1)
	exited <- errDesktopChanged
	if err := waitForCapture(ctx, ready, exited); !errors.Is(err, errDesktopChanged) {
		t.Fatalf("missed worker retirement during startup: %v", err)
	}
	if err := windows.SetEvent(ready); err != nil {
		t.Fatal(err)
	}
	if err := waitForCapture(ctx, ready, exited); err != nil {
		t.Fatal(err)
	}
	cancel()
	if err := waitForCapture(ctx, ready, exited); !errors.Is(err, context.Canceled) {
		t.Fatalf("missed service cancellation: %v", err)
	}
}

func TestConsoleAccountRejectsInactiveSession(t *testing.T) {
	for _, session := range []uint32{0, ^uint32(0), windows.WTSGetActiveConsoleSessionId() + 1} {
		if consoleAccount(session) != "" {
			t.Fatal("resolved an account outside the active console session")
		}
	}
}

func TestLoginUserDuringHandoff(t *testing.T) {
	var session uint32
	if windows.ProcessIdToSessionId(windows.GetCurrentProcessId(), &session) != nil || session == 0 {
		t.Skip("no interactive Windows session")
	}
	desktop := Desktop{TCPConn: &net.TCPConn{}}
	user := desktop.LoginUser()
	desktop.currentSession = new(atomic.Uint32)
	for _, unavailable := range []uint32{0, ^uint32(0)} {
		desktop.currentSession.Store(unavailable)
		if desktop.LoginUser() != "" {
			t.Fatal("reported the agent's session during a capture handoff")
		}
	}
	if user == "" {
		t.Skip("no reported interactive login")
	}
	desktop.currentSession.Store(session)
	if desktop.LoginUser() != user {
		t.Fatal("active capture session differs from the standalone desktop")
	}
}

func TestConsoleDialerChecksPeerProcess(t *testing.T) {
	listener, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	address := listener.Addr().String()
	conn, err := dialConsoleProcess(t.Context(), address, uint32(os.Getpid()))
	if err != nil {
		t.Fatalf("rejecting owned console backend: %v", err)
	}
	conn.Close()
	if wrong, err := dialConsoleProcess(t.Context(), address, ^uint32(0)); err == nil {
		wrong.Close()
		t.Fatal("accepted console backend owned by another process")
	}
}

func TestConsoleControlMessagePipe(t *testing.T) {
	// No sign-in is involved. Exercise the go-winio message wrapper, PID
	// check and channel token using only the two read-only operations.
	stem := "JumpVNC-SAS-" + rand.Text()
	pipe, err := winio.ListenPipe("\\\\.\\pipe\\"+stem+"-unlock", &winio.PipeConfig{MessageMode: true})
	if err != nil {
		t.Fatal(err)
	}
	defer pipe.Close()
	control := func(pid uint32) ConsoleControl {
		return newConsoleControl(windows.WTSGetActiveConsoleSessionId(), pid, "Global\\"+stem, false)
	}
	request := func(c ConsoleControl, op ConsoleOperation, trusted bool) [16]byte {
		t.Helper()
		done := make(chan bool, 1)
		go func() { done <- c(t.Context(), op, "", nil) }()
		stop := time.AfterFunc(4*time.Second, func() { pipe.Close() })
		defer stop.Stop()
		conn, err := pipe.Accept()
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		conn.SetDeadline(time.Now().Add(3 * time.Second))
		var frame [17]byte
		n, err := io.ReadFull(conn, frame[:])
		if !trusted {
			if n != 0 || err == nil || <-done {
				t.Fatal("untrusted pipe received data or accepted the operation")
			}
			return [16]byte{}
		}
		if err != nil || frame[0] != byte(op) {
			t.Fatalf("invalid console status packet: %v", err)
		}
		if _, err := conn.Write([]byte{1}); err != nil || !<-done {
			t.Fatalf("status reply failed: %v", err)
		}
		return [16]byte(frame[1:])
	}
	request(control(^uint32(0)), UnlockSupported, false)
	first := control(uint32(os.Getpid()))
	token := request(first, UnlockSupported, true)
	if token == [16]byte{} || token != request(first, ConsoleLocked, true) ||
		token == request(control(uint32(os.Getpid())), UnlockSupported, true) {
		t.Fatal("console token was not scoped to one channel")
	}
}
