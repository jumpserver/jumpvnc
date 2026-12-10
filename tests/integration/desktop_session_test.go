package integration

import (
	"bytes"
	"crypto/des"
	"io"
	"math/bits"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jumpserver/jumpvnc/internal/config"
	"golang.org/x/crypto/ssh"
)

func desktopChallengeReply(password string, challenge []byte) []byte {
	var key [8]byte
	for i := range min(len(password), len(key)) {
		key[i] = bits.Reverse8(password[i])
	}
	cipher, _ := des.NewCipher(key[:])
	reply := make([]byte, 16)
	cipher.Encrypt(reply[:8], challenge[:8])
	cipher.Encrypt(reply[8:], challenge[8:])
	return reply
}

func TestDesktopSessionCredentialsBoundToEnrolledSSHConnection(t *testing.T) {
	const subsystem = "desktop-session@jumpvnc"
	address := rfbLoginFixture(t, "managed-session")
	signer, err := ssh.NewSignerFromKey(newKey(t))
	if err != nil {
		t.Fatal(err)
	}
	var host ssh.PublicKey
	ordinary, _, _ := startGateway(t, "disabled", func(cfg *config.Config) {
		cfg.VNC.Listen, cfg.VNC.Engine = address, "libvncserver"
		cfg.VNC.PasswordFile = filepath.Join(t.TempDir(), "password")
		if err := os.WriteFile(cfg.VNC.PasswordFile, []byte("localpwd"), 0600); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(cfg.SSH.HostKeyFile)
		if err != nil {
			t.Fatal(err)
		}
		hostSigner, err := ssh.ParsePrivateKey(data)
		if err != nil {
			t.Fatal(err)
		}
		host = hostSigner.PublicKey()
		f, err := os.OpenFile(cfg.SSH.AuthorizedKeysFile, os.O_APPEND|os.O_WRONLY, 0)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if _, err = f.Write(append([]byte("jumpvnc-desktop "), ssh.MarshalAuthorizedKey(signer.PublicKey())...)); err != nil {
			t.Fatal(err)
		}
	})
	if ok, b, err := ordinary.SendRequest(subsystem, true, nil); err != nil || ok || len(b) != 0 {
		t.Fatal("ordinary key unexpectedly allowed desktop credentials", err)
	}
	legacy, err := ordinary.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	if err = legacy.RequestSubsystem(subsystem); err == nil {
		t.Fatal("ordinary key opened managed desktop")
	}
	legacy.Close()
	connect := func() (*ssh.Client, string) {
		t.Helper()
		c, err := ssh.Dial("tcp", ordinary.RemoteAddr().String(), &ssh.ClientConfig{User: "desktop", Auth: []ssh.AuthMethod{ssh.PublicKeys(signer)}, HostKeyCallback: ssh.FixedHostKey(host), Timeout: 3 * time.Second})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.Close() })
		ok, secret, err := c.SendRequest(subsystem, true, nil)
		if err != nil || !ok || len(secret) != 8 || string(secret) == "localpwd" {
			t.Fatal("missing isolated session credential", err)
		}
		return c, string(secret)
	}
	first, secret := connect()
	_, another := connect()
	if another == secret {
		t.Fatal("different SSH connections share a session credential")
	}
	for _, tc := range []struct {
		name, password string
		want           bool
	}{{"another connection", another, false}, {"local password", "localpwd", false}, {"own connection", secret, true}} {
		t.Run(tc.name, func(t *testing.T) {
			ch, requests, err := first.OpenChannel("session", nil)
			if err != nil {
				t.Fatal(err)
			}
			defer ch.Close()
			go ssh.DiscardRequests(requests)
			if ok, err := ch.SendRequest("subsystem", true, ssh.Marshal(struct{ Name string }{subsystem})); err != nil || !ok {
				t.Fatal("desktop channel refused", err)
			}
			read := func(n int) []byte {
				t.Helper()
				b := make([]byte, n)
				if _, err := io.ReadFull(ch, b); err != nil {
					t.Fatal(err)
				}
				return b
			}
			if version := read(12); string(version) != "RFB 003.008\n" {
				t.Fatal("unexpected RFB version")
			} else {
				ch.Write(version)
			}
			if !bytes.Equal(read(2), []byte{1, 2}) {
				t.Fatal("desktop must require VNCAuth")
			}
			ch.Write([]byte{2})
			ch.Write(desktopChallengeReply(tc.password, read(16)))
			var result [4]byte
			_, err = io.ReadFull(ch, result[:])
			if success := err == nil && result == [4]byte{}; success != tc.want {
				t.Fatalf("desktop authenticated=%t", success)
			}
		})
	}
}
