package main

const (
	foldMargin  = 16
	foldPadding = 20
	minForm     = 336
	previewGap  = 24
	minPreview  = 300
	waitRowY    = 330

	watermarkNumber = 128
	opacityLabel    = 98
	opacityOffset   = watermarkNumber + 16 + opacityLabel + 8
)

func foldFieldX(width uintptr) uintptr {
	return min(174, max(114, width*15/100))
}

func (d *settingsDirectory) connectionRows(width uintptr) []int32 {
	rows := []int32{16, 96, 194, 274}
	// Allow a third line for the remote desktop explanation on small displays.
	if width < 540 {
		rows[2], rows[3] = 212, 292
	}
	if !d.showWait {
		return rows[:3]
	}
	return rows
}

// The normal window keeps the preview in the scrolling group. Maximized
// windows already have a fixed preview, so the form gets the entire column.
type foldBounds struct {
	form, height uintptr
	preview      panelRect
	pairNumbers  bool
}

func (d *settingsDirectory) foldBounds(page uintptr) foldBounds {
	width := uintptr(d.column - 2*foldPadding)
	b := foldBounds{form: width}
	if !d.fixedPreview && (page == idSectionConfirm || page == idSectionWatermark) {
		b.form = max(minForm, (width-previewGap)*45/100)
		b.preview = panelRect{int32(b.form + previewGap), 12, int32(width), 0}
	}
	switch page {
	case idSectionConfirm:
		rows := d.connectionRows(b.form)
		b.height = uintptr(rows[len(rows)-1]) + 70
		if !d.fixedPreview {
			b.preview.Bottom = int32(b.height) - 12
		}
	case idSectionClipboard, idSectionFiles:
		b.height = 144
	case idSectionWatermark:
		b.height = 458
		b.pairNumbers = b.form-foldFieldX(b.form) >= opacityOffset+watermarkNumber
		if b.pairNumbers {
			b.height -= 48
		}
		if !d.fixedPreview {
			h := previewHeader + (b.preview.Right-b.preview.Left)*9/16
			b.height = max(362, uintptr(h)+24)
			b.preview.Top = max(12, (int32(b.height)-24-h)/2)
			b.preview.Bottom = b.preview.Top + h
		}
	case idSectionAccess:
		b.height = 296
	case idSectionService:
		b.height = 212
	case idSectionAdvanced:
		b.height = 64
	}
	return b
}

// Position the existing native fields relative to the padded area below a
// fold header. Always use their initial rectangles, including combo list height.
func (p *managementWindow) foldControl(c panelControl, b foldBounds) panelControl {
	width := b.form
	field := foldFieldX(width)
	switch c.page {
	case idSectionConfirm:
		rows := p.layout.directory.connectionRows(width)
		row := 0
		switch {
		case c.y >= waitRowY:
			row = 3
		case c.y >= 266:
			row = 2
		case c.y >= 184:
			row = 1
		}
		c.x, c.y, c.w = field, uintptr(rows[row]), width-field
		switch c.handle {
		case p.monitorHint, p.sessionHint, p.confirmHint, p.confirmWaitHint:
			c.y += 36
			if width < 540 {
				c.x, c.w = 0, width
				if c.handle == p.sessionHint {
					c.h = 54
				}
			}
		case p.monitorMode, p.sessionMode, p.confirmMode, p.confirmSeconds:
		default:
			c.x, c.y, c.w = 0, c.y+6, field-8
		}
	case idSectionClipboard:
		y := uintptr(16)
		if c.y >= 216 {
			y = 72
		}
		switch c.handle {
		case p.clipboard.copy, p.clipboard.paste:
			c.x, c.y, c.w = 0, y, field-8
		case p.clipboard.hint:
			c.x, c.y, c.w, c.h = 0, 112, width, 22
		default:
			c.x, c.y, c.w = field, y+8, width-field
		}
	case idSectionFiles:
		switch c.handle {
		case p.sftpMode:
			c.x, c.y, c.w = field, 20, width-field
		case p.rootLabel:
			c.x, c.y, c.w = 0, 78, field-8
		case p.rootInput:
			c.x, c.y, c.w = field, 73, width-field-103
		case p.rootBrowse:
			c.x, c.y = width-c.w, 72
		case p.rootHint:
			c.x, c.y, c.w, c.h = field, 112, width-field, 24
		default:
			c.x, c.y, c.w = 0, 22, field-8
		}
	case idSectionWatermark:
		w := &p.watermark
		inline := !p.layout.directory.fixedPreview
		space := width - field
		position := min(240, space)
		// The original compact rows already include the native checkbox heights.
		compactY := c.y - 68
		switch c.handle {
		case w.preview:
			r := b.preview
			c.x, c.y, c.w, c.h = uintptr(r.Left), uintptr(r.Top), uintptr(r.Right-r.Left), uintptr(r.Bottom-r.Top)
			return c
		case w.enabled:
			c.x, c.y, c.w = 0, 16, field+13 // BS_LEFTTEXT puts the checkbox at the right edge.
		case w.hostname, w.clientIP, w.code, w.showTime, w.user, w.serverIP, w.permission, w.currentTime:
			c.x = field + (c.x-268)/130*min(200, space/2)
			c.y = 110 + (c.y-146)/26*30
		case w.hint:
			c.x, c.y, c.w, c.h = 0, 424, width, 24
			compactY = 332
			if b.pairNumbers {
				c.y -= 48
				compactY -= 34
			}
		default:
			// Each label was created 6 px below its input.
			pairedOpacity := b.pairNumbers && (c.y == 366 || c.y == 372)
			switch c.y {
			case 112, 118:
				c.y = 64
			case 262, 268:
				c.y = 240
			case 296, 302:
				c.y = 288
			case 332, 338:
				c.y = 336
			case 366, 372:
				c.y = 384
				if pairedOpacity {
					c.y -= 48
					compactY -= 34
				}
			}
			switch {
			case pairedOpacity && c.handle == w.opacity:
				c.x, c.w = field+opacityOffset, watermarkNumber
			case pairedOpacity:
				c.x, c.y, c.w = field+watermarkNumber+16, c.y+6, opacityLabel
			case c.x == 268:
				c.x, c.y, c.w = 0, c.y+6, field-8
			case c.handle == w.pick:
				c.x = field + position - c.w
			case c.handle == w.color:
				c.x, c.w = field, position-76
			case b.pairNumbers && c.handle == w.fontSize:
				c.x, c.w = field, watermarkNumber
			case c.handle == w.position || c.handle == w.fontSize || c.handle == w.opacity:
				c.x, c.w = field, position
			default:
				c.x, c.w = field, min(480, space)
			}
		}
		if inline {
			c.y = compactY
		}
	case idSectionAccess:
		c.y -= 110
		a := &p.access
		switch c.handle {
		case a.address.copy, a.protocol.copy, a.port.copy, a.user.copy, a.password.copy:
			c.x = width - c.w
		case a.address.value, a.protocol.value, a.port.value, a.user.value, a.password.value, a.choices:
			c.x, c.w = field, width-field-40
		case a.hint:
			c.x, c.y, c.w, c.h = field, 264, width-field, 24
		default:
			c.x, c.w = 0, field-8
		}
	case idSectionService:
		if c.y < 218 {
			c.y = 22 + (c.y-132)/34*48
			if c.handle == p.version || c.handle == p.layout.runUser {
				c.x, c.w = field, width-field
			} else {
				c.x, c.w = 0, field-8
			}
		} else {
			c.x -= 268
			if width >= 450 {
				c.x += field
			}
			c.y = 112 + (c.y-218)/49*52
		}
	case idSectionAdvanced:
		c.x, c.y = (c.y-140)/50*172, 16
	}
	return c
}
