package integration

import (
	"bytes"
	"context"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"

	"github.com/jumpserver/jumpvnc/internal/config"
	"github.com/jumpserver/jumpvnc/internal/sshgateway"
	"github.com/jumpserver/jumpvnc/internal/vnc"
)

// Use the real SSH subsystem and a simulated Windows console. No Windows
// credentials are required and the tests perform no operating system login.
func unlockGateway(t *testing.T, mode string, control vnc.ConsoleControl) (*ssh.Client, *sshgateway.Connections) {
	t.Helper()
	address := rfbLoginFixture(t, mode)
	dial := dialFixture(address, nil)
	var connections *sshgateway.Connections
	client, _, _ := startGatewayWithSetup(t, "disabled", func(s *sshgateway.Server) {
		connections = s.Connections
		s.SetVNCDialer(func(ctx context.Context) (vnc.Desktop, error) {
			d, err := dial(ctx)
			d.Control = control
			return d, err
		})
	}, func(c *config.Config) {
		c.VNC.Engine = "libvncserver"
		c.VNC.ViewOnly = mode == "view-only"
		c.VNC.Compatibility.Enabled = mode == "compatibility"
		if mode == "external" {
			c.VNC.Engine = "external"
		}
	})
	return client, connections
}

func expectUnlockRequest(t *testing.T, channel ssh.Channel, operation string, payload []byte, want bool) {
	t.Helper()
	ok, err := channel.SendRequest("windows-"+operation+"@jumpvnc", true, payload)
	if err != nil || ok != want {
		t.Fatalf("%s response %t, want %t, err=%v", operation, ok, want, err)
	}
}

func TestUnlockRequiresWritableAuthenticatedConsole(t *testing.T) {
	for _, mode := range []string{"view-only", "compatibility", "external", "none", "rfb33", "bad-password", "legacy"} {
		t.Run(mode, func(t *testing.T) {
			var control vnc.ConsoleControl
			if mode != "legacy" {
				control = func(context.Context, vnc.ConsoleOperation, string, []byte) bool {
					t.Error("unexpected console access")
					return true
				}
			}
			client, _ := unlockGateway(t, mode, control)
			ch := openDesktopChannel(t, client)
			expectUnlockRequest(t, ch, "unlock-supported", nil, false)
			authenticateFixture(t, ch, mode)
			expectUnlockRequest(t, ch, "unlock-supported", nil, false)
			expectUnlockRequest(t, ch, "locked", nil, false)
		})
	}
}

func TestUnlockAndExplicitRelock(t *testing.T) {
	for _, mode := range []string{"exclusive", "shared", "relocked", "failed"} {
		t.Run(mode, func(t *testing.T) {
			var submissions, locks atomic.Int32
			client, conns := unlockGateway(t, mode, func(ctx context.Context, op vnc.ConsoleOperation, account string, password []byte) bool {
				switch op {
				case vnc.UnlockSupported:
					return true
				case vnc.ConsoleLocked:
					return submissions.Load() == 0 || mode == "relocked"
				case vnc.UnlockAccount:
					return account == loginAccount
				case vnc.Unlock:
					submissions.Add(1)
					return account == loginAccount && bytes.Equal(password, []byte(samplePassword)) && mode != "failed"
				case vnc.Lock:
					locks.Add(1)
					return account == loginAccount && len(password) == 0
				}
				return false
			})
			ch := openDesktopChannel(t, client)
			expectUnlockRequest(t, ch, "unlock-supported", nil, false)
			authenticateFixture(t, ch, mode)
			expectUnlockRequest(t, ch, "unlock-supported", nil, true)
			expectUnlockRequest(t, ch, "locked", nil, true)
			expectUnlockRequest(t, ch, "lock", nil, false)
			expectLoginRequest(t, ch, "-supported", nil, false)
			check := ssh.Marshal(struct{ Account string }{loginAccount})
			unlock := ssh.Marshal(struct{ Account, Password string }{loginAccount, samplePassword})
			expectUnlockRequest(t, ch, "unlock", unlock, false)
			expectUnlockRequest(t, ch, "unlock-account", check, true)
			expectUnlockRequest(t, ch, "unlock", unlock, mode != "failed")
			expectUnlockRequest(t, ch, "unlock-account", check, true)
			expectUnlockRequest(t, ch, "unlock", unlock, false)
			switch mode {
			case "shared":
				other := openDesktopChannel(t, client)
				authenticateFixture(t, other, mode)
				expectUnlockRequest(t, other, "lock", nil, false)
				other.Close()
				deadline := time.Now().Add(time.Second)
				for len(conns.List()) != 1 {
					if time.Now().After(deadline) {
						t.Fatal("second desktop did not close")
					}
					time.Sleep(time.Millisecond)
				}
			case "relocked":
				expectUnlockRequest(t, ch, "locked", nil, true)
			}
			expectUnlockRequest(t, ch, "lock", nil, mode == "exclusive")
			expectUnlockRequest(t, ch, "lock", nil, false)
			var wantLocks int32
			if mode == "exclusive" {
				wantLocks = 1
			}
			if submissions.Load() != 1 || locks.Load() != wantLocks {
				t.Fatalf("submissions=%d locks=%d", submissions.Load(), locks.Load())
			}
		})
	}
}
