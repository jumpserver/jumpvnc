package vnc

import (
	"context"
	"errors"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"
)

func TestDesktopSessionSelection(t *testing.T) {
	unavailable := errors.New("session disappeared")
	protocol := func(id uint32) (uint16, error) {
		switch id {
		case 2, 7:
			return 2, nil
		case 5:
			return 1, nil
		default:
			return 0, unavailable
		}
	}
	for _, tc := range []struct {
		active []uint32
		want   DesktopSession
	}{
		{nil, DesktopSession{ID: 3}},
		{[]uint32{0, 3, 5, ^uint32(0)}, DesktopSession{ID: 3}},
		{[]uint32{2, 3}, DesktopSession{ID: 2, RDP: true}},
		{[]uint32{7, 2, 5}, DesktopSession{ID: 2, RDP: true}},
		{[]uint32{2, 7}, DesktopSession{ID: 7, RDP: true}},
	} {
		if got, err := selectDesktopSession(3, tc.active, protocol); err != nil || got != tc.want {
			t.Fatalf("active=%v got %+v, %v, want %+v", tc.active, got, err, tc.want)
		}
	}
	if _, err := selectDesktopSession(3, []uint32{4}, protocol); err != unavailable {
		t.Fatal("unknown session protocol must not grant access to a different desktop")
	}
}

func TestCaptureHandoffKeepsTransportAndRevokesConsoleAccess(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	var current atomic.Uint32
	current.Store(9)
	life, retire := context.WithCancel(ctx)
	defer retire()
	started := make(chan struct{})
	worker := Desktop{
		Session: DesktopSession{ID: 9}, lifetime: life,
		ConsoleAccount: func() string { return "operator" },
		Control: func(ctx context.Context, op ConsoleOperation, _ string, _ []byte) bool {
			if op == Unlock {
				close(started)
				<-ctx.Done()
			}
			return true
		},
	}
	pinned, stop := worker.Context(ctx)
	defer stop()
	host := worker.followSession(&current)
	relay, closeRelay := host.Context(ctx)
	defer closeRelay()
	if host.ConsoleAccount() != "operator" || !host.Control(ctx, UnlockSupported, "", nil) {
		t.Fatal("initial console lost unlock support")
	}
	done := make(chan bool, 1)
	go func() { done <- host.Control(ctx, Unlock, "operator", nil) }()
	<-started
	retire()
	if <-done {
		t.Fatal("accepted a pending unlock after capture switched")
	}
	for _, id := range []uint32{0, 17, 9} {
		current.Store(id)
		if relay.Err() != nil || host.CurrentSessionID() != id || worker.CurrentSessionID() != 9 {
			t.Fatal("RFB relay closed or reported the wrong desktop during handoff")
		}
		if host.ConsoleAccount() != "" || host.Control(ctx, UnlockSupported, "", nil) || host.Control(ctx, Lock, "operator", nil) {
			t.Fatal("an old connection retained console permissions after a switch")
		}
	}
	select {
	case <-pinned.Done():
	case <-ctx.Done():
		t.Fatal("a connection pinned to the original desktop survived its retirement")
	}
}

func TestDialDuringDesktopSwitch(t *testing.T) {
	for _, reason := range []error{errDesktopChanged, errors.New("worker exited while dialing")} {
		t.Run(reason.Error(), func(t *testing.T) {
			t.Parallel()
			testDialDuringSwitch(t, reason)
		})
	}
}

func testDialDuringSwitch(t *testing.T, reason error) {
	ctx, cancel := context.WithTimeout(t.Context(), 4*time.Second)
	defer cancel()
	retired := make(chan error, 1)
	first := true
	manager := SuperviseConsole(ctx, func(context.Context) (Backend, error) {
		worker := Backend{Stop: func() {}}
		if first {
			first = false
			worker.Exited = retired
			stopped := make(chan struct{})
			worker.Stop = func() { close(stopped) }
			worker.Dial = func(ctx context.Context) (Desktop, error) {
				retired <- nil
				if reason != errDesktopChanged {
					select {
					case <-stopped:
					case <-ctx.Done():
					}
				}
				return Desktop{}, reason
			}
		} else {
			worker.Dial = func(context.Context) (Desktop, error) {
				return Desktop{Session: DesktopSession{ID: 2, RDP: true}}, nil
			}
		}
		return worker, nil
	}, slog.Default())
	defer manager.Stop()
	if desktop, err := manager.Dial(ctx); err != nil || !desktop.Session.RDP || desktop.Session.ID != 2 {
		t.Fatalf("new connection did not reach RDP: %+v, %v", desktop.Session, err)
	}
}
