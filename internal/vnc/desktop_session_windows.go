package vnc

import (
	"errors"
	"unsafe"

	"golang.org/x/sys/windows"
)

func ActiveDesktopSession(preferRDP bool) (DesktopSession, error) {
	console := windows.WTSGetActiveConsoleSessionId()
	if !preferRDP {
		return DesktopSession{ID: console}, nil
	}
	var rows *windows.WTS_SESSION_INFO
	var count uint32
	if err := windows.WTSEnumerateSessions(0, 0, 1, &rows, &count); err != nil {
		return DesktopSession{}, err
	}
	defer windows.WTSFreeMemory(uintptr(unsafe.Pointer(rows)))
	var active []uint32
	for _, row := range unsafe.Slice(rows, count) {
		if row.State == windows.WTSActive {
			active = append(active, row.SessionID)
		}
	}
	return selectDesktopSession(console, active, sessionProtocol)
}

func sessionProtocol(id uint32) (uint16, error) {
	const wtsClientProtocolType = 16
	var protocol *uint16
	var size uint32
	ok, _, err := queryWTS.Call(0, uintptr(id), wtsClientProtocolType, uintptr(unsafe.Pointer(&protocol)), uintptr(unsafe.Pointer(&size)))
	if ok == 0 {
		return 0, err
	}
	defer windows.WTSFreeMemory(uintptr(unsafe.Pointer(protocol)))
	if protocol == nil || size < 2 {
		return 0, errors.New("invalid Windows session protocol")
	}
	return *protocol, nil
}
