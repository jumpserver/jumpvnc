package main

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

// Win32 COLORREF values are BGR. Match the Viewer text, accent and dividers.
const (
	panelInk          = 0x3c3b30
	panelMuted        = 0x5c6355
	panelGreen        = 0x758717
	panelMint         = 0xeef5e5
	panelLine         = 0xe8e9e6
	panelSide         = 0xf8f9f7
	panelWhite        = 0xffffff
	serverPrimary     = 0x637811
	serverDanger      = 0x383db2
	serverDivider     = 0xe2e3dc
	serverText        = 0x323123
	serverSecondary   = 0x6a6759
	panelHeaderHeight = 58
	panelSidebarWidth = 232
)

type panelRect struct{ Left, Top, Right, Bottom int32 }
type panelDrawItem struct {
	Type, ID, Item, Action, State uint32
	Window, DC                    uintptr
	Rect                          panelRect
	Data                          uintptr
}

// The window procedure receives a pointer to a DRAWITEMSTRUCT owned by Windows.
func readPanelDrawItem(addr uintptr) (panelDrawItem, bool) {
	var item panelDrawItem
	err := windows.ReadProcessMemory(windows.CurrentProcess(), addr, (*byte)(unsafe.Pointer(&item)), unsafe.Sizeof(item), nil)
	return item, err == nil
}

var (
	panelSetTextColor = gdi32.NewProc("SetTextColor")
	panelSetBrush     = gdi32.NewProc("SetDCBrushColor")
	panelFillRect     = user32.NewProc("FillRect")
	panelDrawText     = user32.NewProc("DrawTextW")
	panelSelect       = gdi32.NewProc("SelectObject")
	panelTextMode     = gdi32.NewProc("SetBkMode")
)

func panelBrush(dc, color uintptr) uintptr {
	panelSetBrush.Call(dc, color)
	b, _, _ := getStockObject.Call(18) // DC_BRUSH
	return b
}
func panelFill(dc uintptr, r panelRect, color uintptr) {
	panelFillRect.Call(dc, uintptr(unsafe.Pointer(&r)), panelBrush(dc, color))
}
func panelButtonSurface(dc uintptr, r panelRect, fill, border uintptr) {
	panelRoundedSurface(dc, r, fill, border, 4)
}
func panelRoundedSurface(dc uintptr, r panelRect, fill, border, radius uintptr) {
	brush := panelBrush(dc, fill)
	pen, _, _ := getStockObject.Call(19) // DC_PEN
	oldPen, _, _ := panelSelect.Call(dc, pen)
	oldBrush, _, _ := panelSelect.Call(dc, brush)
	gdi32.NewProc("SetDCPenColor").Call(dc, border)
	gdi32.NewProc("RoundRect").Call(dc, uintptr(r.Left), uintptr(r.Top), uintptr(r.Right), uintptr(r.Bottom), 2*radius, 2*radius)
	panelSelect.Call(dc, oldBrush)
	panelSelect.Call(dc, oldPen)
}

func drawServerButtonSurface(d *panelDrawItem, primary, focus bool) uintptr {
	bg, border, fg := uintptr(panelWhite), uintptr(serverDivider), uintptr(serverText)
	switch {
	case d.State&4 != 0: // ODS_DISABLED
		fg = 0x858a85
	case primary:
		bg, fg = serverPrimary, panelWhite
		if d.ID == menuStop {
			bg = serverDanger
		} else if d.State&1 != 0 {
			bg = 0x4b5a09
		}
		border = bg
	case d.State&1 != 0: // ODS_SELECTED
		bg = panelMint
	}
	r := d.Rect
	panelFill(d.DC, r, panelWhite)
	if focus && d.State&0x10 != 0 { // ODS_FOCUS
		border = serverPrimary
		if primary {
			border = 0x4b5a09
		}
	}
	panelRoundedSurface(d.DC, r, bg, border, 6)
	if focus && d.State&0x10 != 0 {
		inner := panelRect{r.Left + 1, r.Top + 1, r.Right - 1, r.Bottom - 1}
		panelRoundedSurface(d.DC, inner, bg, border, 5)
	}
	return fg
}

func drawServerAction(d *panelDrawItem, primary, focus bool) {
	fg := drawServerButtonSurface(d, primary, focus)
	r := d.Rect
	font, _, _ := sendMessage.Call(d.Window, 0x0031, 0, 0) // WM_GETFONT
	prev, _, _ := panelSelect.Call(d.DC, font)
	panelTextMode.Call(d.DC, 1)
	if d.ID == idWatermarkPick {
		r.Left += 24
	}
	if d.ID == idRemoteDisconnect && d.State&4 == 0 {
		fg = serverDanger
	}
	panelText(d.DC, controlText(d.Window), r, fg, 0x25)
	panelSelect.Call(d.DC, prev)
}

func (p *managementWindow) paintBackground(dc uintptr) {
	var bounds panelRect
	user32.NewProc("GetClientRect").Call(p.window, uintptr(unsafe.Pointer(&bounds)))
	panelFill(dc, bounds, panelWhite)
	panelFill(dc, panelRect{0, panelHeaderHeight - 1, bounds.Right, panelHeaderHeight}, panelLine)
	if p.layout.current == menuAdmin {
		return
	}
	if p.layout.current == menuAbout {
		panelFill(dc, panelRect{54, 205, bounds.Right - 54, 206}, panelLine)
		return
	}
	d := &p.layout.directory
	sidebar := int32(panelSidebarWidth)
	if d.active && d.width == bounds.Right {
		sidebar = 0
	} else {
		panelFill(dc, panelRect{0, panelHeaderHeight, sidebar, bounds.Bottom}, panelSide)
		panelFill(dc, panelRect{sidebar - 1, panelHeaderHeight, sidebar, bounds.Bottom}, panelLine)
	}
	if d.footer {
		y := panelHeaderHeight + d.height
		panelFill(dc, panelRect{sidebar, y, bounds.Right, y + 1}, serverDivider)
	}
}

func (p *managementWindow) controlBrush(dc, h uintptr) uintptr {
	bg, fg := uintptr(panelWhite), uintptr(panelMuted)
	if p.layout.side[h] {
		bg = panelSide
	}
	if p.layout.headings[h] {
		fg = panelInk
	}
	page := p.layout.current
	if p.layout.directory.active {
		for _, c := range p.layout.controls {
			if c.handle == h {
				page = c.page
				break
			}
		}
	}
	if page == idSectionAccess && !p.layout.side[h] && h != p.status {
		fg = serverSecondary
		if p.layout.headings[h] {
			fg = serverText
		}
	}
	if page == idSectionConfirm && !p.layout.side[h] {
		fg = serverText
		if h == p.sessionHint || h == p.monitorHint || h == p.confirmHint || h == p.confirmWaitHint {
			fg = serverSecondary
		}
	}
	if page == idSectionClipboard && !p.layout.side[h] && h != p.status {
		fg = serverSecondary
		if p.layout.headings[h] || h == p.clipboard.copy || h == p.clipboard.paste {
			fg = serverText
		}
	}
	if page == idSectionWatermark && !p.layout.side[h] && h != p.status {
		fg = serverText
		if h == p.watermark.hint {
			fg = serverSecondary
		}
		if h == p.watermark.hint && p.watermark.invalid {
			fg = serverDanger
		}
	}
	if h == p.settingsNotice && p.layout.directory.warn {
		fg = serverDanger
	}
	if h == p.about.status {
		fg = panelInk
		if p.about.failed {
			fg = 0x383db2
		}
	}
	if h == p.passwordCurrent {
		bg = panelSide
	}
	return serverControlBrush(dc, fg, bg)
}

func serverControlBrush(dc, fg, bg uintptr) uintptr {
	panelSetTextColor.Call(dc, fg)
	gdi32.NewProc("SetBkColor").Call(dc, bg)
	return panelBrush(dc, bg)
}

func panelText(dc uintptr, s string, r panelRect, color, flags uintptr) {
	panelSetTextColor.Call(dc, color)
	panelDrawText.Call(dc, uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(s))), ^uintptr(0), uintptr(unsafe.Pointer(&r)), flags|0x800|0x8000) // NOPREFIX | END_ELLIPSIS
}

// Observe input before IsDialogMessage consumes navigation keys.
func (p *managementWindow) updateFocusCue(msg windowMessage) {
	var keyboard bool
	switch msg.message {
	case 0x0100: // WM_KEYDOWN
		if msg.wParam != 0x09 && (msg.wParam < 0x25 || msg.wParam > 0x28) { // Tab or arrow keys
			return
		}
		keyboard = true
	case 0x0201, 0x0203, 0x0204: // WM_LBUTTONDOWN, WM_LBUTTONDBLCLK, WM_RBUTTONDOWN
	default:
		return
	}
	if p.layout.keyboardFocus == keyboard {
		return
	}
	if msg.window != p.window {
		if child, _, _ := user32.NewProc("IsChild").Call(p.window, msg.window); child == 0 {
			return
		}
	}
	p.layout.keyboardFocus = keyboard
	if focus, _, _ := user32.NewProc("GetFocus").Call(); focus != 0 {
		user32.NewProc("InvalidateRect").Call(focus, 0, 0)
	}
}

func (p *managementWindow) drawItem(d *panelDrawItem) bool {
	if d.Type == 5 && d.ID == idPanelStatus {
		dc, r := d.DC, d.Rect
		panelFill(dc, r, panelWhite)
		panelTextMode.Call(dc, 1)
		prev, _, _ := panelSelect.Call(dc, p.layout.bodyFont)
		label := controlText(d.Window)
		panelText(dc, label, r, serverText, 0x26)
		x := r.Right - int32(panelTextWidth(d.Window, p.layout.bodyFont, label)) - 8
		y := (r.Top + r.Bottom) / 2
		panelRoundedSurface(dc, panelRect{x - 8, y - 4, x, y + 4}, p.statusDot, p.statusDot, 4)
		panelSelect.Call(dc, prev)
		return true
	}
	if d.Type == 5 && d.ID == idSettingsEffect {
		p.drawSettingsEffect(d.DC, d.Rect)
		return true
	}
	if d.Type == 4 && d.ID >= idFoldBase {
		page := uintptr(d.ID) - idFoldBase
		if p.layout.directory.folds[page] == d.Window {
			p.drawFold(d, page)
			return true
		}
	}
	if d.Type == 4 && (d.ID == idAccessPassword || d.ID >= idAccessAddress && d.ID <= idAccessUser) {
		fg := drawServerButtonSurface(d, false, p.layout.keyboardFocus)
		icon := "\ue8c8" // Copy
		if p.access.copied == d.Window {
			icon, fg = "\ue73e", serverPrimary
		}
		prev, _, _ := panelSelect.Call(d.DC, p.layout.remoteIcons)
		panelTextMode.Call(d.DC, 1)
		panelText(d.DC, icon, d.Rect, fg, 0x25)
		panelSelect.Call(d.DC, prev)
		return true
	}
	if d.Type == 5 && (d.ID == idRemoteTitle || d.ID == idRemoteSelected) { // ODT_STATIC
		p.drawRemote(d)
		return true
	}
	if d.Type == 5 && d.ID == idWatermarkPreview {
		p.watermark.sample.paint(d, &p.layout)
		return true
	}
	if d.Type == 4 && d.ID == idRemoteDisconnect {
		drawServerAction(d, false, p.layout.keyboardFocus)
		return true
	}
	if d.Type == 4 && d.ID == idWatermarkPick {
		drawServerAction(d, false, p.layout.keyboardFocus)
		panelRoundedSurface(d.DC, panelRect{10, 8, 26, 24}, uintptr(p.watermark.colorRef()), serverDivider, 3)
		return true
	}
	if d.Type == 4 && (d.ID == idSettingsSave || d.ID == idSSHSave || d.ID == menuAdmin) {
		drawServerAction(d, true, p.layout.keyboardFocus)
		return true
	}
	if d.Type != 2 && d.Type != 4 {
		return false
	} // ODT_LISTBOX, ODT_BUTTON
	r := d.Rect
	bg, fg := uintptr(panelWhite), uintptr(panelInk)
	panelTextMode.Call(d.DC, 1) // TRANSPARENT
	prev, _, _ := panelSelect.Call(d.DC, p.layout.bodyFont)
	defer panelSelect.Call(d.DC, prev)
	if d.Type == 2 {
		if d.ID != idRemoteList {
			return false
		}
		if d.Item >= uint32(len(p.remote.rows)) {
			panelFill(d.DC, r, panelSide)
			return true
		}
		row := p.remote.rows[d.Item]
		bg = panelSide
		if d.State&1 != 0 {
			bg = panelMint
			fg = panelGreen
		}
		panelFill(d.DC, r, bg)
		if d.State&1 != 0 {
			panelFill(d.DC, panelRect{r.Left, r.Top + 6, r.Left + 3, r.Bottom - 6}, panelGreen)
		}
		top := r
		top.Left += 13
		top.Right -= 8
		top.Top += 5
		top.Bottom = r.Top + 31
		name := row.User
		if name == "" {
			name = "桌面连接"
		}
		if icon := remoteModeIcon(remoteMode(row)); icon != "" {
			panelSelect.Call(d.DC, p.layout.remoteIcons)
			panelText(d.DC, icon, top, fg, 0x26)
			panelSelect.Call(d.DC, p.layout.bodyFont)
			top.Right -= 22
		}
		panelText(d.DC, name, top, fg, 0x24)
		top.Right = r.Right - 8
		top.Top = r.Top + 30
		top.Bottom = r.Bottom - 4
		panelText(d.DC, row.Address, top, panelMuted, 0x24)
	} else if d.ID == idRemoteAll {
		panelFill(d.DC, r, panelSide)
		if d.State&1 != 0 {
			panelRoundedSurface(d.DC, r, panelMint, panelMint, 6)
		}
		panelSelect.Call(d.DC, p.layout.remoteIcons)
		panelText(d.DC, "\ue712", r, serverSecondary, 0x25) // More
	} else if d.ID == idUpdateVersion || d.ID == idReleaseVersion {
		fg = 0x637811 // #117863
		if d.State&1 != 0 {
			fg = 0x4b5a09
		}
		panelFill(d.DC, r, panelWhite)
		panelText(d.DC, controlText(d.Window), r, fg, 0x25)
		panelFill(d.DC, panelRect{r.Left + 4, r.Bottom - 7, r.Right - 4, r.Bottom - 6}, fg)
	} else {
		id := uintptr(d.ID)
		section := isSettingsPage(id) && !detailPage(id)
		tab := id == menuConnections || id == idRemoteBack || id == menuAbout
		selected := id == p.layout.current || (id == idRemoteBack && p.layout.current != menuConnections && p.layout.current != menuAbout)
		if id == idSectionAdvanced && p.layout.current >= idSectionSSH && p.layout.current <= idSectionPassword {
			selected = true
		}
		if section {
			bg = panelSide
			if p.layout.directory.folded && p.layout.directory.collapsed {
				selected = false
			}
		}
		if selected {
			bg = panelMint
			fg = panelGreen
		}
		if d.State&1 != 0 {
			bg = panelLine
		}
		if d.State&4 != 0 {
			fg = 0x858a85
		}
		border := bg
		if !tab && !section {
			border = panelLine
			if id == idPasswordSave && d.State&4 == 0 {
				bg, border, fg = panelGreen, panelGreen, panelWhite
			}
			if id == idCheckUpdate && p.about.download && d.State&4 == 0 {
				bg, fg = 0x637811, panelWhite
				if d.State&1 != 0 {
					bg = 0x4b5a09
				}
				border = bg
			}
		}
		surface := uintptr(panelWhite)
		if section {
			surface = panelSide
		}
		panelFill(d.DC, r, surface)
		panelButtonSurface(d.DC, r, bg, border)
		if id == menuAbout && p.about.unread {
			panelButtonSurface(d.DC, panelRect{r.Right - 12, r.Top + 6, r.Right - 6, r.Top + 12}, 0x383db2, 0x383db2)
		}
		if selected && tab {
			panelFill(d.DC, panelRect{r.Left + 9, r.Bottom - 2, r.Right - 9, r.Bottom}, panelGreen)
		}
		flags := uintptr(0x25) // SINGLELINE | VCENTER | CENTER
		if section {
			r.Left += 14
			flags = 0x24
			if p.layout.directory.folded && p.layout.directory.active {
				panelSelect.Call(d.DC, p.layout.remoteIcons)
				panelText(d.DC, foldIcon(id), r, fg, flags)
				panelSelect.Call(d.DC, p.layout.bodyFont)
				r.Left += 28
			}
			if p.layout.directory.modified[id] {
				y := (r.Bottom + r.Top) / 2
				panelRoundedSurface(d.DC, panelRect{r.Right - 21, y - 3, r.Right - 15, y + 3}, serverPrimary, serverPrimary, 3)
			}
		}
		panelText(d.DC, controlText(d.Window), r, fg, flags)
	}
	if p.layout.keyboardFocus && d.State&0x10 != 0 { // ODS_FOCUS
		r = d.Rect
		r.Left += 3
		r.Top += 3
		r.Right -= 3
		r.Bottom -= 3
		outline := uintptr(panelGreen)
		if fg == panelWhite {
			outline = panelWhite
		}
		user32.NewProc("FrameRect").Call(d.DC, uintptr(unsafe.Pointer(&r)), panelBrush(d.DC, outline))
	}
	return true
}
