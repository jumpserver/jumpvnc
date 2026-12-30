//go:build !windows

package vnc

import (
	"os"
	"os/user"
	"testing"
)

func TestLoginUserNeedsDesktop(t *testing.T) {
	t.Setenv("DISPLAY", "")
	t.Setenv("WAYLAND_DISPLAY", "")
	var desktop Desktop
	if desktop.LoginUser() != "" {
		t.Fatal("reported a login without a graphical session")
	}
	var want string
	if account, err := user.Current(); err == nil && os.Geteuid() != 0 {
		want = account.Username
	}
	for _, name := range []string{"DISPLAY", "WAYLAND_DISPLAY"} {
		t.Setenv(name, ":1")
		if desktop.LoginUser() != want {
			t.Fatalf("wrong login with %s", name)
		}
		t.Setenv(name, "")
	}
}
