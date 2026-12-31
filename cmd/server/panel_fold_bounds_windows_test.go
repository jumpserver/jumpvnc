package main

import (
	"image"
	"os"
	"testing"

	"golang.org/x/sys/windows"
)

func TestDirectoryFoldControlBounds(t *testing.T) {
	if os.Getenv("JUMPVNC_WATERMARK_SCREENSHOT") == "" || !windows.GetCurrentProcessToken().IsElevated() {
		t.Skip("requires an elevated interactive Windows desktop")
	}
	tray, _ := openSettingsPanel(t, idSectionConfirm)
	p := &tray.panel
	d := &p.layout.directory
	d.showWait = true // Exercise all four rows, including the optional timeout.
	for _, fixed := range []bool{true, false} {
		d.fixedPreview = fixed
		for _, width := range []int32{372, 449, 450, 491, 492, 539, 540, 579, 668, 759, 768, 1150, 1200, 1300} {
			if !fixed && width < 540 {
				continue
			}
			d.column = width + 2*foldPadding
			for _, section := range directoryOrder {
				b := d.foldBounds(section.page)
				body := image.Rect(0, 0, int(width), int(b.height))
				var seen []image.Rectangle
				var fontY uintptr
				for _, original := range p.layout.controls {
					if original.page != section.page || original.h == 35 || fixed && original.handle == p.watermark.preview || original.handle == p.access.choices {
						continue // The address combo occupies the address label's slot.
					}
					c := p.foldControl(original, b)
					switch c.handle {
					case p.watermark.text:
						if c.w > 480 {
							t.Fatalf("watermark text too wide: %d", c.w)
						}
					case p.watermark.position:
						if c.w > 240 {
							t.Fatalf("watermark position too wide: %d", c.w)
						}
					case p.watermark.fontSize:
						fontY = c.y
					case p.watermark.opacity:
						if c.w != 128 || (c.y == fontY) != (b.form >= 492) {
							t.Fatalf("unexpected numeric layout at form width %d: %+v", b.form, c)
						}
					}
					if c.h >= 150 && c.handle != p.watermark.preview {
						c.h = 32 // The closed combo excludes its drop-down list.
					}
					r := image.Rect(int(c.x), int(c.y), int(c.x+c.w), int(c.y+c.h))
					if r.Empty() || !r.In(body) {
						t.Fatalf("%s at width %d: %q outside body at %v", section.name, width, controlText(c.handle), r)
					}
					for _, other := range seen {
						if r.Overlaps(other) {
							t.Fatalf("%s at width %d: %q %v overlaps %v", section.name, width, controlText(c.handle), r, other)
						}
					}
					seen = append(seen, r)
				}
			}
		}
	}
}
