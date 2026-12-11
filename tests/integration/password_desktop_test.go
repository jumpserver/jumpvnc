package integration

import (
	"io"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/jumpserver/jumpvnc/internal/svncpassword"
	"golang.org/x/crypto/ssh"
)

// An opt-in test against a locally installed server and its real desktop backend.
func TestInstalledPasswordDesktop(t *testing.T) {
	dir := os.Getenv("SVNC_TEST_LOCAL_INSTALL")
	if dir == "" {
		t.Skip("requires a local test server on port 5922")
	}
	password, err := svncpassword.Read(filepath.Join(dir, svncpassword.Filename))
	if err != nil {
		t.Fatal(err)
	}
	defer clear(password)
	public, err := os.ReadFile(filepath.Join(dir, "ssh_host_ed25519_key.pub"))
	if err != nil {
		t.Fatal(err)
	}
	key, _, _, _, err := ssh.ParseAuthorizedKey(public)
	if err != nil {
		t.Fatal(err)
	}
	client, err := ssh.Dial("tcp4", "127.0.0.1:5922", &ssh.ClientConfig{User: "vncuser", Auth: []ssh.AuthMethod{ssh.Password(string(password))}, HostKeyCallback: ssh.FixedHostKey(key), Timeout: 4 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	probe := func(secret []byte) (*rfbProbe, error) {
		channel, requests, err := client.OpenChannel("session", nil)
		if err != nil {
			return nil, err
		}
		go ssh.DiscardRequests(requests)
		if ok, err := channel.SendRequest("subsystem", true, ssh.Marshal(struct{ Name string }{"vnc"})); err != nil || !ok {
			channel.Close()
			t.Fatal("VNC subsystem unavailable", err)
		}
		listener, err := net.Listen("tcp4", "127.0.0.1:0")
		if err != nil {
			channel.Close()
			return nil, err
		}
		defer listener.Close()
		go func() {
			conn, err := listener.Accept()
			if err != nil {
				channel.Close()
				return
			}
			go func() { io.Copy(channel, conn); channel.CloseWrite() }()
			io.Copy(conn, channel)
			conn.Close()
			channel.Close()
		}()
		return connectRFB(listener.Addr().String(), secret, false)
	}
	if c, err := probe(password[:8]); err == nil {
		c.Close()
		t.Fatal("RFB accepted the prefix of the SSH password")
	}
	desktop, err := probe([]byte(svncpassword.Desktop(password)))
	if err != nil {
		t.Fatal(err)
	}
	defer desktop.Close()
	if desktop.width == 0 || desktop.height == 0 {
		t.Fatal("empty desktop")
	}
	t.Logf("Authenticated RFB desktop %d x %d through the SVNC subsystem", desktop.width, desktop.height)
}
