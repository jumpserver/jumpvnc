package main

import (
	"encoding/binary"
	"time"

	"golang.org/x/sys/windows"
)

func tcpRTT(fd uintptr) time.Duration {
	const sioTCPInfo = windows.IOC_INOUT | windows.IOC_VENDOR | 39
	// mstcpip.h defines TCP_INFO_v0 as 88 bytes with RttUs at offset 20.
	var version [4]byte
	var info [88]byte
	var n uint32
	err := windows.WSAIoctl(windows.Handle(fd), sioTCPInfo, &version[0], uint32(len(version)),
		&info[0], uint32(len(info)), &n, nil, 0)
	if err != nil || n != uint32(len(info)) {
		return 0
	}
	us := binary.LittleEndian.Uint32(info[20:24])
	if us == ^uint32(0) {
		return 0
	}
	return time.Duration(us) * time.Microsecond
}
