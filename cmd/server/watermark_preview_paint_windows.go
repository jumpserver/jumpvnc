package main

import (
	"math"
	"strings"
	"unsafe"

	"github.com/jumpserver/jumpvnc/internal/config"
	"golang.org/x/sys/windows"
)

// A top-down 32-bit DIB lets GDI draw text and Go blend the resulting mask.
type previewBitmap struct {
	dc, bitmap uintptr
	pixels     []uint32
}

func newPreviewBitmap(width, height int) (b previewBitmap) {
	info := struct {
		size          uint32
		width, height int32
		planes, depth uint16
		reserved      [6]uint32
	}{size: 40, width: int32(width), height: -int32(height), planes: 1, depth: 32}
	b.dc, _, _ = gdi32.NewProc("CreateCompatibleDC").Call(0)
	if b.dc == 0 {
		return b
	}
	var pixels *uint32
	b.bitmap, _, _ = gdi32.NewProc("CreateDIBSection").Call(b.dc, uintptr(unsafe.Pointer(&info)), 0, uintptr(unsafe.Pointer(&pixels)), 0, 0)
	if b.bitmap != 0 && pixels != nil {
		if old, _, _ := panelSelect.Call(b.dc, b.bitmap); old != 0 {
			b.pixels = unsafe.Slice(pixels, width*height)
			panelTextMode.Call(b.dc, 1)
		}
	}
	return b
}

func (b previewBitmap) close() {
	gdi32.NewProc("DeleteDC").Call(b.dc)
	gdi32.NewProc("DeleteObject").Call(b.bitmap)
}

func (s *watermarkPreview) paint(d *panelDrawItem, l *panelLayout) {
	dc, bounds := d.DC, d.Rect
	panelFill(dc, bounds, panelWhite)
	prev, _, _ := panelSelect.Call(dc, l.bodyFont)
	defer panelSelect.Call(dc, prev)
	panelTextMode.Call(dc, 1)
	panelText(dc, controlText(d.Window), panelRect{0, 0, bounds.Right, previewHeader - 4}, serverText, 0x24)
	bounds.Top = previewHeader
	s.paintSample(dc, bounds)
}

func (s *watermarkPreview) paintSample(dc uintptr, bounds panelRect) {
	const gray = 0x808080
	if s.text == "" {
		panelFill(dc, bounds, gray)
		return
	}
	b := newPreviewBitmap(previewWidth, previewHeight)
	defer b.close()
	if b.pixels != nil {
		for i := range b.pixels {
			b.pixels[i] = gray
		}
		if drawPreviewWatermark(b.pixels, s.draft, s.text) {
			gdi32.NewProc("SetStretchBltMode").Call(dc, 4) // HALFTONE
			if ok, _, _ := gdi32.NewProc("StretchBlt").Call(dc, uintptr(bounds.Left), uintptr(bounds.Top), uintptr(bounds.Right-bounds.Left), uintptr(bounds.Bottom-bounds.Top), b.dc, 0, 0, previewWidth, previewHeight, 0xcc0020); ok != 0 {
				return
			}
		}
	}
	panelFill(dc, bounds, panelWhite)
	panelText(dc, "无法预览，请重新打开设置。", bounds, serverDanger, 0x25)
}

// Follow the Windows direct-session layout in desktop/watermark.cpp. Its
// renderer runs in a separate process and requires a live RFB framebuffer.
func drawPreviewWatermark(dst []uint32, w config.Watermark, text string) bool {
	size := w.FontSize
	if size == 0 {
		size = max(16, min(32, min(previewWidth, previewHeight)/62))
	}
	return renderPreviewMask(dst, w, text, size, max(8, 2*size))
}

func renderPreviewMask(dst []uint32, w config.Watermark, text string, size, sample int) bool {
	font, _, _ := gdi32.NewProc("CreateFontW").Call(uintptr(-sample), 0, 0, 0, 600, 0, 0, 0, 1, 0, 0, 4, 0, uintptr(unsafe.Pointer(windows.StringToUTF16Ptr("Segoe UI"))))
	if font == 0 {
		return false
	}
	defer gdi32.NewProc("DeleteObject").Call(font)
	str := windows.StringToUTF16Ptr(text)
	var box panelRect
	dc, _, _ := gdi32.NewProc("CreateCompatibleDC").Call(0)
	if dc == 0 {
		return false
	}
	panelSelect.Call(dc, font)
	panelDrawText.Call(dc, uintptr(unsafe.Pointer(str)), ^uintptr(0), uintptr(unsafe.Pointer(&box)), 0xc00) // NOPREFIX | CALCRECT
	gdi32.NewProc("DeleteDC").Call(dc)
	mw, mh := (int(box.Right)+7)&^3, int(box.Bottom)+4
	if mw*mh > 8<<20 && sample > 1 {
		return renderPreviewMask(dst, w, text, size, sample/2)
	}
	if mw <= 4 || mh <= 4 || mw*mh > 8<<20 {
		return false
	}
	mask := newPreviewBitmap(mw, mh)
	defer mask.close()
	if mask.pixels == nil {
		return false
	}
	clear(mask.pixels)
	panelSelect.Call(mask.dc, font)
	panelSetTextColor.Call(mask.dc, panelWhite)
	box = panelRect{2, 2, int32(mw - 2), int32(mh - 2)}
	if ok, _, _ := panelDrawText.Call(mask.dc, uintptr(unsafe.Pointer(str)), ^uintptr(0), uintptr(unsafe.Pointer(&box)), 0x801); ok == 0 {
		return false
	}
	gdi32.NewProc("GdiFlush").Call()
	blendPreviewMask(dst, w, size, sample, mask.pixels, mw, mh)
	return true
}

func blendPreviewMask(dst []uint32, w config.Watermark, size, sample int, mask []uint32, mw, mh int) {
	const width, height = previewWidth, previewHeight
	position := w.EffectivePosition()
	c, s := 1., 0.
	if position == "tile" {
		s, c = math.Sincos(0.38)
	}
	bw, bh := float64(mw)*c+float64(mh)*s, float64(mh)*c+float64(mw)*s
	margin := min(size, width/12, height/12)
	scale := min(float64(size)/float64(sample), float64(width-2*margin-2)/bw, float64(height-2*margin-2)/bh)
	badgeW, badgeH := min(width-2*margin, int(math.Ceil(bw*scale))+2), min(height-2*margin, int(math.Ceil(bh*scale))+2)
	fill := make([]uint8, badgeW*badgeH)
	for y := 1; y < badgeH-1; y++ {
		for x := 1; x < badgeW-1; x++ {
			sum := 0
			for _, dy := range [2]float64{.25, .75} {
				for _, dx := range [2]float64{.25, .75} {
					u, v := (float64(x-1)+dx)/scale, (float64(y-1)+dy)/scale-float64(mw)*s
					sx, sy := int(u*c-v*s), int(u*s+v*c)
					if sx >= 0 && sx < mw && sy >= 0 && sy < mh {
						sum += int(mask[sy*mw+sx] >> 8 & 255)
					}
				}
			}
			fill[y*badgeW+x] = uint8((sum + 2) / 4)
		}
	}
	cols, rows := 1, 1
	left, top := margin, margin
	if position == "tile" {
		spacing := max(16, size)
		cols = max(1, width/max(spacing*22, badgeW+3*spacing))
		rows = max(1, height/max(spacing*12, badgeH+3*spacing))
	} else {
		if strings.HasSuffix(position, "right") {
			left = width - margin - badgeW
		}
		if strings.HasPrefix(position, "bottom") {
			top = height - margin - badgeH
		}
	}
	rgb, _ := w.RGB()
	lightEdge := 299*(rgb>>16)+587*(rgb>>8&255)+114*(rgb&255) < 128000
	opacity := uint32(w.EffectiveOpacity())
	for i, a := range fill {
		x, y := i%badgeW, i/badgeW
		edge := a
		for v := max(0, y-1); v <= min(y+1, badgeH-1); v++ {
			for u := max(0, x-1); u <= min(x+1, badgeW-1); u++ {
				edge = max(edge, fill[v*badgeW+u])
			}
		}
		alpha := (uint32(edge)*opacity + 50) / 100
		if alpha == 0 {
			continue
		}
		ink := (uint32(a)*opacity + 50) / 100
		outline := uint32(0)
		if lightEdge {
			outline = alpha - ink
		}
		for row := range rows {
			for col := range cols {
				if position == "tile" {
					left, top = ((2*col+1)*width/cols-badgeW)/2, ((2*row+1)*height/rows-badgeH)/2
				}
				p := (top+y)*width + left + x
				var mixed uint32
				for _, shift := range [3]uint{0, 8, 16} {
					channel := ((dst[p]>>shift&255)*(255-alpha)+127)/255 + ((rgb>>shift&255)*ink+127)/255 + outline
					mixed |= channel << shift
				}
				dst[p] = mixed
			}
		}
	}
}
