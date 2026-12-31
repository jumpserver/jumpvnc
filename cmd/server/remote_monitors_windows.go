package main

import (
	"fmt"

	"golang.org/x/sys/windows"
)

var getSystemMetrics = user32.NewProc("GetSystemMetrics")

func remoteMonitors(sessionID uint32, standalone bool) (count int, desktop string) {
	var local uint32
	if windows.ProcessIdToSessionId(windows.GetCurrentProcessId(), &local) != nil || local == 0 {
		return 0, ""
	}
	if sessionID == 0 && standalone {
		sessionID = local
	}
	if sessionID == 0 || sessionID == ^uint32(0) {
		return 0, ""
	}
	// An administrator can inspect other sessions, but display metrics belong to this tray.
	desktop = fmt.Sprintf("会话 %d", sessionID)
	if sessionID != local {
		return 0, desktop
	}
	monitors, _, _ := getSystemMetrics.Call(80) // SM_CMONITORS
	if windows.WTSGetActiveConsoleSessionId() == local {
		desktop = "本机桌面"
	} else if remote, _, _ := getSystemMetrics.Call(0x1000); remote != 0 { // SM_REMOTESESSION
		desktop = "远程桌面 (RDP)"
	}
	return int(monitors), desktop
}
