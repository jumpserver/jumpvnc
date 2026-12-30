//go:build !windows

package vnc

import (
	"os"
	"os/user"
)

// LoginUser uses the desktop account running both the user service and its capture process.
func (Desktop) LoginUser() string {
	if os.Geteuid() == 0 || (os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "") {
		return ""
	}
	account, err := user.Current()
	if err != nil {
		return ""
	}
	return account.Username
}
