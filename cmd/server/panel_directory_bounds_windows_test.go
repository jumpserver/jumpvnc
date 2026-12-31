package main

import (
	"image"
	"os"
	"testing"

	"golang.org/x/sys/windows"
)

func TestDirectoryInlinePreviewBounds(t *testing.T) {
	for column := int32(580); column <= 1240; column++ {
		d := settingsDirectory{column: column}
		for _, page := range []uintptr{idSectionConfirm, idSectionWatermark} {
			b := d.foldBounds(page)
			r := b.preview
			if b.form < 336 || r.Left != int32(b.form)+24 || r.Right != column-foldPadding*2 ||
				r.Right-r.Left < 180 || r.Top < 0 || r.Bottom <= r.Top || r.Bottom > int32(b.height) {
				t.Fatalf("column %d, page %d: invalid inline preview %+v", column, page, b)
			}
			if page == idSectionWatermark && r.Bottom-r.Top != previewHeader+(r.Right-r.Left)*9/16 {
				t.Fatalf("column %d: expected 16:9 watermark, got %+v", column, r)
			}
		}
	}
}

func TestDirectoryControlBounds(t *testing.T) {
	if os.Getenv("JUMPVNC_WATERMARK_SCREENSHOT") == "" || !windows.GetCurrentProcessToken().IsElevated() {
		t.Skip("requires an elevated interactive Windows desktop")
	}
	tray, _ := openSettingsPanel(t, idSectionConfirm)
	p := &tray.panel
	for _, width := range []uintptr{452, 639, 719, 720, 804, 840, 960, 1080, 1240} {
		seen := make(map[uintptr]map[uintptr]image.Rectangle)
		for _, original := range p.layout.controls {
			if !detailPage(original.page) {
				continue
			}
			c := p.detailControl(original, width)
			rect := image.Rect(int(c.x), int(c.y), int(c.x+c.w), int(c.y+c.h))
			if rect.Empty() || !rect.In(image.Rect(0, 0, int(min(width, 840)), 326)) {
				t.Fatalf("width %d, page %d: %q outside section at %v", width, c.page, controlText(c.handle), rect)
			}
			if seen[c.page] == nil {
				seen[c.page] = make(map[uintptr]image.Rectangle)
			}
			for h, prev := range seen[c.page] {
				if rect.Overlaps(prev) {
					t.Fatalf("width %d, page %d: %q %v overlaps %q %v", width, c.page, controlText(c.handle), rect, controlText(h), prev)
				}
			}
			seen[c.page][c.handle] = rect
		}
	}
}
