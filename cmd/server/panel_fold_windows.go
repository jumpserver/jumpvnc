package main

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

const foldPadding = 20

// Keep one set of native fields. Only their bounds and visibility change on
// maximize, so unfinished edits and validation survive both layout transitions.
func (p *managementWindow) showDirectoryControls() {
	l, d := &p.layout, &p.layout.directory
	show := func(h uintptr, visible bool) {
		cmd := uintptr(swHide)
		if visible {
			cmd = windows.SW_SHOWNA
		}
		showWindow.Call(h, cmd)
	}
	for _, h := range l.pages[settingsFolds] {
		show(h, d.folded && (h != d.effect || d.fixedPreview))
	}
	for page, handles := range l.pages {
		if !isSettingsPage(page) {
			continue
		}
		visible := l.shows(page) && (!d.folded || !d.collapsed && page == l.current)
		for i, h := range handles {
			// The first control in each section is its ordinary title.
			on := visible && (!d.folded || i != 0 && (!d.fixedPreview || h != p.watermark.preview))
			if h == p.access.choices || h == p.access.address.value {
				on = on && (h == p.access.choices) == p.access.multiple
			}
			show(h, on)
		}
	}
}

func (p *managementWindow) selectFold(page uintptr, toggle bool) {
	l, d := &p.layout, &p.layout.directory
	if !d.active || !d.folded || d.folds[page] == 0 {
		return
	}
	d.collapsed = toggle && l.current == page && !d.collapsed
	l.section, l.current = page, page
	var bounds panelRect
	user32.NewProc("GetClientRect").Call(p.window, uintptr(unsafe.Pointer(&bounds)))
	p.layoutDirectory(bounds.Right, bounds.Bottom)
	user32.NewProc("RedrawWindow").Call(p.window, 0, 0, 0x85) // INVALIDATE | ERASE | ALLCHILDREN
}

func (p *managementWindow) layoutFolds(width int32) {
	l, d := &p.layout, &p.layout.directory
	gap := int32(8)
	if d.fixedPreview {
		x := panelSidebarWidth + d.width
		setWindowPos.Call(d.effect, 0, uintptr(x), panelHeaderHeight, uintptr(width-x), uintptr(d.height), 0x14)
		gap = min(16, max(10, width/100))
	}
	top, target := d.inset, int32(0)
	for _, item := range directoryOrder {
		h := d.folds[item.page]
		if h == 0 {
			continue
		}
		s := directorySection{page: item.page, top: top}
		setWindowPos.Call(h, 0, uintptr(d.left), uintptr(top), uintptr(d.column), uintptr(d.foldHeight), 0x14)
		top += d.foldHeight
		if item.page == l.current && !d.collapsed {
			b := d.foldBounds(item.page)
			for _, c := range l.controls {
				if c.page != item.page || c.handle == l.pages[c.page][0] || d.fixedPreview && c.handle == p.watermark.preview {
					continue
				}
				c = p.foldControl(c, b)
				setWindowPos.Call(c.handle, 0, uintptr(d.left+foldPadding)+c.x, uintptr(top)+c.y, c.w, c.h, 0x14)
			}
			top += int32(b.height)
			if top+d.inset > d.height {
				target = s.top - d.inset
				if !d.fixedPreview && d.height >= top-target+d.inset+d.foldHeight+gap {
					target = max(0, target-d.foldHeight-gap)
				}
			}
		}
		d.sections = append(d.sections, s)
		top += gap
	}
	d.limit = max(0, top-gap+d.inset-d.height)
	d.wheel = 0
	p.scrollDirectory(target)
	p.invalidateSettings()
	p.refreshFoldPreview()
}

func (p *managementWindow) refreshFoldPreview() {
	d := &p.layout.directory
	if !d.active || !d.folded {
		return
	}
	for _, h := range p.layout.pages[settingsFolds] {
		user32.NewProc("InvalidateRect").Call(h, 0, 0)
	}
}

func foldIcon(page uintptr) string {
	switch page {
	case idSectionConfirm:
		return "\ue7f4"
	case idSectionClipboard:
		return "\ue77f"
	case idSectionFiles:
		return "\ue8b7"
	case idSectionWatermark:
		return "\ue8a9"
	case idSectionAccess:
		return "\ue71b"
	case idSectionService:
		return "\ue950"
	case idSectionAdvanced:
		return "\ue713"
	}
	return ""
}

func (p *managementWindow) drawFold(item *panelDrawItem, page uintptr) {
	l, d := &p.layout, &p.layout.directory
	dc, r := item.DC, item.Rect
	active := page == l.current && !d.collapsed
	bg, fg, arrow := uintptr(panelWhite), uintptr(serverText), "\ue70d"
	if active {
		bg, fg, arrow = 0xf4f9ef, serverPrimary, "\ue70e"
	}
	if item.State&1 != 0 {
		bg = panelMint
	}
	panelFill(dc, r, panelSide)
	panelRoundedSurface(dc, r, bg, serverDivider, 8)
	if active {
		panelFill(dc, panelRect{1, r.Bottom - 8, r.Right - 1, r.Bottom}, bg)
	}
	panelTextMode.Call(dc, 1)
	old, _, _ := panelSelect.Call(dc, l.remoteIcons)
	defer panelSelect.Call(dc, old)
	r.Left += foldPadding
	r.Right -= foldPadding
	panelText(dc, foldIcon(page), r, serverPrimary, 0x24)
	panelText(dc, arrow, r, fg, 0x26)
	r.Left += 32
	r.Right -= 32
	panelSelect.Call(dc, l.remoteBold)
	title := controlText(item.Window)
	panelText(dc, title, r, fg, 0x24)
	r.Left += int32(panelTextWidth(item.Window, l.remoteBold, title)) + 10
	if d.modified[page] {
		y := r.Bottom / 2
		panelRoundedSurface(dc, panelRect{r.Left, y - 3, r.Left + 6, y + 3}, serverPrimary, serverPrimary, 3)
	}
	r.Left += 18
	panelSelect.Call(dc, l.bodyFont)
	panelText(dc, p.foldSummary(page), r, serverSecondary, 0x26)
	if l.keyboardFocus && item.State&0x10 != 0 {
		r = panelRect{3, 3, item.Rect.Right - 3, item.Rect.Bottom - 3}
		user32.NewProc("FrameRect").Call(dc, uintptr(unsafe.Pointer(&r)), panelBrush(dc, serverPrimary))
	}
}

func (p *managementWindow) paintFolds(dc uintptr) {
	l, d := &p.layout, &p.layout.directory
	panelFill(dc, panelRect{0, 0, d.width, d.limit + d.height}, panelSide)
	if d.collapsed {
		return
	}
	for _, s := range d.sections {
		if s.page != l.current {
			continue
		}
		top := s.top + d.foldHeight
		b := d.foldBounds(s.page)
		x := d.left + foldPadding
		right := x + int32(b.form)
		r := panelRect{d.left, top - 10, d.left + d.column, top + int32(b.height)}
		panelRoundedSurface(dc, r, panelWhite, serverDivider, 8)
		line := func(y int32) { panelFill(dc, panelRect{x, top + y, right, top + y + 1}, serverDivider) }
		label := func(text string, y int32) {
			prev, _, _ := panelSelect.Call(dc, l.bodyFont)
			panelTextMode.Call(dc, 1)
			panelText(dc, text, panelRect{x, top + y, right, top + y + 32}, serverText, 0x24)
			panelSelect.Call(dc, prev)
		}
		switch s.page {
		case idSectionConfirm:
			next, saved := p.selectedConnection(), p.savedConnection
			changed := [4]bool{next.monitor != saved.monitor, next.session != saved.session, next.mode != saved.mode, next.wait != saved.wait}
			for i, y := range foldConnectionRows(b.form) {
				if i > 0 {
					line(y - 14)
				}
				if p.rootEnabled && changed[i] {
					panelRoundedSurface(dc, panelRect{x - 13, top + y + 13, x - 7, top + y + 19}, serverPrimary, serverPrimary, 3)
				}
			}
			if !d.fixedPreview {
				r := b.preview
				p.drawSettingsEffect(dc, panelRect{x + r.Left, top + r.Top, x + r.Right, top + r.Bottom})
			}
		case idSectionWatermark:
			y := int32(107)
			if !d.fixedPreview {
				y = 75
			}
			label("水印内容", y)
		case idSectionFiles, idSectionClipboard:
			line(58)
		case idSectionService:
			if b.form >= 450 {
				label("服务管理", 112)
				label("诊断与配置", 164)
			}
		}
		return
	}
}
