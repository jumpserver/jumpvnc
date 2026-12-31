package main

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The viewport clips the existing native controls below the fixed header.
// Moving the sheet scrolls them together, including partially visible children.
type settingsDirectory struct {
	active, footer, warn bool
	showWait             bool
	folded, collapsed    bool
	fixedPreview         bool
	foldHeight           int32
	folds                map[uintptr]uintptr
	effect               uintptr
	modified             map[uintptr]bool
	inset                int32
	viewport, sheet      uintptr
	width, height        int32
	left, column         int32
	offset, limit        int32
	wheel                int32
	sections             []directorySection
}

type directorySection struct {
	page uintptr
	top  int32
}

var directoryOrder = [...]struct {
	page uintptr
	name string
}{
	{idSectionConfirm, "连接设置"},
	{idSectionClipboard, "剪贴板"},
	{idSectionFiles, "文件传输"},
	{idSectionWatermark, "画面水印"},
	{idSectionAccess, "JumpServer 接入"},
	{idSectionService, "服务"},
	{idSectionAdvanced, "高级设置"},
}

func detailPage(page uintptr) bool {
	return page == idSectionSSH || page == idSectionPassword
}

func isSettingsPage(page uintptr) bool {
	return page >= idSectionService && page <= idSectionConfirm || page == idSectionWatermark || page == idSectionClipboard
}

func (l *panelLayout) shows(page uintptr) bool {
	return l.current == page || l.directory.active && !detailPage(l.current) && isSettingsPage(page) && !detailPage(page)
}

func (t *windowsTray) createDirectory() error {
	d := &t.panel.layout.directory
	d.modified = make(map[uintptr]bool)
	class := windows.StringToUTF16Ptr("JumpVNC.Server.Management")
	child := func(parent, id, style uintptr) (uintptr, error) {
		const wsExControlParent = 0x10000
		h, _, err := createWindow.Call(wsExControlParent, uintptr(unsafe.Pointer(class)), 0,
			wsChild|wsClipChildren|style, 0, 0, 0, 0, parent, id, t.instance, 0)
		if h == 0 {
			return 0, fmt.Errorf("create settings viewport: %w", err)
		}
		return h, nil
	}
	var err error
	d.viewport, err = child(t.panel.window, idSettingsViewport, wsVScroll)
	if err == nil {
		d.sheet, err = child(d.viewport, idSettingsSheet, wsVisible)
	}
	return err
}

func (p *managementWindow) updateDirectoryLayout(footer, showWait bool) {
	d := &p.layout.directory
	if d.footer == footer && d.showWait == showWait {
		return
	}
	d.footer, d.showWait = footer, showWait
	// Keep the edited field stationary when the footer or timeout row changes.
	if visible, _, _ := isWindowVisible.Call(d.viewport); visible != 0 {
		offset := d.offset
		var bounds panelRect
		user32.NewProc("GetClientRect").Call(p.window, uintptr(unsafe.Pointer(&bounds)))
		p.layoutDirectory(bounds.Right, bounds.Bottom)
		p.scrollDirectory(offset)
	}
	for _, h := range p.layout.pages[settingsFooter] {
		showPanelControl(h, footer)
	}
	user32.NewProc("InvalidateRect").Call(p.window, 0, 1)
}

type directoryScrollInfo struct {
	size, mask uint32
	min, max   int32
	page       uint32
	pos, track int32
}

func (p *managementWindow) layoutDirectory(width, height int32) {
	l, d := &p.layout, &p.layout.directory
	d.folded = !detailPage(l.current)
	bar, _, _ := getSystemMetrics.Call(2) // SM_CXVSCROLL
	sidebar := int32(panelSidebarWidth)
	if d.folded && width-sidebar-int32(bar) < 2*(foldMargin+foldPadding)+minForm+previewGap+minPreview {
		sidebar = 0
	}
	d.width, d.height = width-sidebar, height-panelHeaderHeight
	d.left = min(68, max(24, width*7/100-30))
	d.inset = min(38, max(16, width/45))
	zoomed, _, _ := user32.NewProc("IsZoomed").Call(p.window)
	d.fixedPreview = d.folded && zoomed != 0 && width >= 1024 && height >= 540
	if d.fixedPreview {
		d.left = min(56, width*215/10000)
		d.inset = min(38, max(16, height/36))
		d.foldHeight = 56
		// Leave space for the form and the native scrollbar on small displays.
		d.width = max(d.width*56/100, 372+2*foldPadding+2*d.left+int32(bar))
	} else if d.folded {
		d.left, d.inset, d.foldHeight = foldMargin, 12, 46
		if height < 540 {
			d.inset, d.foldHeight = 8, 40
		}
	}
	d.column = d.width - 2*d.left - int32(bar)
	if !d.fixedPreview {
		d.column = min(1240, max(452, d.column))
	}
	if d.footer {
		footer := int32(72)
		if width < 1030 {
			footer = 60
		}
		d.height -= footer
		footerWidth := d.column
		if d.fixedPreview {
			footerWidth = width - sidebar - 2*d.left
		}
		x, y, w := uintptr(sidebar+d.left), uintptr(height-footer/2), uintptr(footerWidth)
		setWindowPos.Call(p.settingsSummary, 0, x, y-21, w-156, 22, 0x14)
		setWindowPos.Call(p.settingsNotice, 0, x, y+2, w-156, 20, 0x14)
		setWindowPos.Call(p.settingsSave, 0, x+w-144, y-16, 144, 32, 0x14)
	}
	d.sections = d.sections[:0]
	setWindowPos.Call(d.viewport, 0, uintptr(sidebar), panelHeaderHeight, uintptr(d.width), uintptr(d.height), 0x14)
	for _, h := range l.pages[settingsSidebar] {
		showPanelControl(h, sidebar != 0)
	}
	if d.folded {
		p.layoutFolds(width)
	} else {
		// SSH and password keep their standalone pages and save actions.
		d.sections = append(d.sections, directorySection{page: l.current, top: d.inset})
		d.limit = max(0, 326+2*d.inset-d.height)
		for _, c := range l.controls {
			if c.page != l.current {
				continue
			}
			c = p.detailControl(c, uintptr(d.column))
			setWindowPos.Call(c.handle, 0, c.x+uintptr(d.left), c.y+uintptr(d.inset), c.w, c.h, 0x14)
		}
		d.wheel = 0
		p.scrollDirectory(0)
	}
	p.showDirectoryControls()
}

func (p *managementWindow) scrollDirectory(offset int32) {
	d := &p.layout.directory
	offset = min(d.limit, max(0, offset))
	d.offset = offset
	info := directoryScrollInfo{mask: 7, max: d.limit + d.height - 1, page: uint32(d.height), pos: offset}
	info.size = uint32(unsafe.Sizeof(info))
	user32.NewProc("SetScrollInfo").Call(d.viewport, 1, uintptr(unsafe.Pointer(&info)), 1)
	setWindowPos.Call(d.sheet, 0, 0, uintptr(-offset), uintptr(d.width), uintptr(d.limit+d.height), 0x14)
}

func (p *managementWindow) scrollCommand(command uintptr) {
	d := &p.layout.directory
	pos := d.offset
	switch uint16(command) {
	case 0, 1: // SB_LINEUP, SB_LINEDOWN
		pos += (2*int32(command&1) - 1) * 36
	case 2, 3: // SB_PAGEUP, SB_PAGEDOWN
		pos += (2*int32(command&1) - 1) * (d.height - 64)
	case 4, 5: // SB_THUMBPOSITION, SB_THUMBTRACK
		pos = int32(uint16(command >> 16))
	case 6:
		pos = 0
	case 7:
		pos = d.limit
	}
	p.scrollDirectory(pos)
}

func (p *managementWindow) wheelDirectory(wParam uintptr) {
	d := &p.layout.directory
	d.wheel += int32(int16(wParam >> 16))
	p.scrollDirectory(d.offset - (d.wheel/120)*108)
	d.wheel %= 120
}

// Do not let a closed combo box change a setting while scrolling the page.
func (p *managementWindow) directoryInput(msg windowMessage) bool {
	if !p.layout.directory.active || (msg.message != 0x020a && msg.message != 0x0100) {
		return false
	}
	if msg.message == 0x0100 && msg.wParam != 0x21 && msg.wParam != 0x22 {
		return false
	}
	if child, _, _ := user32.NewProc("IsChild").Call(p.window, msg.window); msg.window != p.window && child == 0 {
		return false
	}
	for _, h := range []uintptr{p.sessionMode, p.monitorMode, p.confirmMode, p.confirmSeconds, p.sftpMode, p.watermark.position, p.watermark.fontSize, p.access.choices} {
		if h != 0 {
			if open, _, _ := sendMessage.Call(h, 0x0157, 0, 0); open != 0 { // CB_GETDROPPEDSTATE
				return false
			}
		}
	}
	if msg.message == 0x020a {
		p.wheelDirectory(msg.wParam)
	} else {
		p.scrollCommand(msg.wParam - 0x21 + 2) // Page Up / Page Down
	}
	return true
}

func (p *managementWindow) revealDirectoryFocus() {
	d := &p.layout.directory
	focus, _, _ := user32.NewProc("GetFocus").Call()
	if inside, _, _ := user32.NewProc("IsChild").Call(d.sheet, focus); inside == 0 {
		return
	}
	var r panelRect
	user32.NewProc("GetWindowRect").Call(focus, uintptr(unsafe.Pointer(&r)))
	user32.NewProc("MapWindowPoints").Call(0, d.viewport, uintptr(unsafe.Pointer(&r)), 2)
	if r.Top < 0 {
		p.scrollDirectory(d.offset + r.Top - 24)
	} else if r.Bottom > d.height {
		p.scrollDirectory(d.offset + r.Bottom - d.height + 24)
	}
}

func (p *managementWindow) paintDirectory(dc uintptr) {
	d := &p.layout.directory
	if d.folded {
		p.paintFolds(dc)
		return
	}
	panelFill(dc, panelRect{0, 0, d.width, d.height + d.limit}, panelWhite)
	if p.layout.current == idSectionSSH {
		mark := func(x int32, changed bool) {
			if p.rootEnabled && changed {
				x, y := d.left+x, d.inset+59
				panelRoundedSurface(dc, panelRect{x - 14, y + 6, x - 8, y + 12}, serverPrimary, serverPrimary, 3)
			}
		}
		next, saved := p.selectedSSH(), p.savedSSH
		mark(0, next.listen != saved.listen)
		mark(266+(min(804, d.column)-452)/2, next.user != saved.user)
	}
}

func (p *managementWindow) invalidateSettings() {
	h := p.window
	if p.layout.directory.active {
		h = p.layout.directory.sheet
	}
	user32.NewProc("InvalidateRect").Call(h, 0, 1)
}

func (p *managementWindow) directoryProc(hwnd uintptr, msg uint32, wp, lp uintptr) uintptr {
	d := &p.layout.directory
	switch msg {
	case wmCommand, 0x002b, 0x0138, 0x0134, 0x0135:
		v, _, _ := sendMessage.Call(p.window, uintptr(msg), wp, lp)
		return v
	case 0x0014: // WM_ERASEBKGND
		if hwnd == d.sheet {
			p.paintDirectory(wp)
		}
		return 1
	case 0x0115: // WM_VSCROLL
		p.scrollCommand(wp)
		return 0
	case 0x020a: // WM_MOUSEWHEEL
		p.wheelDirectory(wp)
		return 0
	}
	v, _, _ := defWindowProc.Call(hwnd, uintptr(msg), wp, lp)
	return v
}
