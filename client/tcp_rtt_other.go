//go:build !linux && !darwin && !windows

package main

import "time"

func tcpRTT(uintptr) time.Duration { return 0 }
