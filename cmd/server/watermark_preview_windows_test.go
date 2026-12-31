package main

import (
	"runtime"
	"strings"
	"testing"

	"github.com/jumpserver/jumpvnc/internal/config"
)

func TestWatermarkPreviewPixels(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	frame := make([]uint32, previewWidth*previewHeight)
	w := config.Watermark{Enabled: true, Color: "#FFFF00", Opacity: 100}
	for i, position := range watermarkPositions {
		w.Position = position
		clear(frame)
		if !drawPreviewWatermark(frame, w, "内部资料 & A") {
			t.Fatalf("failed to render %s", position)
		}
		lit := 0
		for n, pixel := range frame {
			if pixel == 0 {
				continue
			}
			if pixel&255 != 0 || pixel>>16 != (pixel>>8&255) {
				t.Fatalf("unexpected color %x", pixel)
			}
			q := 2*((n/previewWidth)/(previewHeight/2)) + (n%previewWidth)/(previewWidth/2)
			lit |= 1 << q
		}
		if want := []int{15, 1, 2, 4, 8}[i]; lit != want {
			t.Fatalf("position %s affected quadrants %04b, want %04b", position, lit, want)
		}
	}
	for _, size := range []int{1, 16, 100} {
		w.FontSize, w.Opacity, w.Position = size, 25, "tile"
		clear(frame)
		if !drawPreviewWatermark(frame, w, strings.Repeat("文", 28)+"\noperator · 远程控制\n192.0.2.12\n2026-12-29 08:05\nABCDEF2345\nDESKTOP-01") {
			t.Fatalf("failed to render size %d", size)
		}
		var peak uint32
		for _, pixel := range frame {
			peak = max(peak, pixel>>16)
		}
		if peak == 0 || peak > 64 {
			t.Fatalf("peak at 25%% opacity with size %d: %d", size, peak)
		}
	}
}
