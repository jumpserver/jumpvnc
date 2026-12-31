package main

import (
	"fmt"
	"strings"
)

// Segoe MDL2 Assets, shared by the connection list and the selected row.
func remoteModeIcon(mode string) string {
	switch mode {
	case "可控制键盘和鼠标":
		return "\ue962"
	case "仅查看画面":
		return "\ue7b3"
	}
	return ""
}

func (p *managementWindow) drawRemote(item *panelDrawItem) {
	l, d := &p.layout, p.remote.summary
	dc, width := item.DC, item.Rect.Right
	panelFill(dc, item.Rect, panelWhite)
	panelTextMode.Call(dc, 1)
	prev, _, _ := panelSelect.Call(dc, l.bodyFont)
	defer panelSelect.Call(dc, prev)
	text := func(s string, left, y, right int32, font, color uintptr) {
		panelSelect.Call(dc, font)
		panelText(dc, s, panelRect{left, y - 12, right, y + 12}, color, 0x24)
	}
	if item.ID == idRemoteTitle {
		if d.name == "" {
			text(controlText(item.Window), 0, 16, width, l.confirmTitleFont, serverText)
			return
		}
		x := min(int32(panelTextWidth(item.Window, l.confirmTitleFont, d.name)), width-172)
		text(d.name, 0, 16, x+3, l.confirmTitleFont, serverText)
		x += 18
		color := uintptr(serverSecondary)
		if d.mode == "可控制键盘和鼠标" {
			color = serverPrimary
		}
		if icon := remoteModeIcon(d.mode); icon != "" {
			text(icon, x, 17, x+20, l.remoteIcons, color)
			x += 22
		}
		text(d.mode, x, 17, width, l.bodyFont, color)
		return
	}
	if d.scope == "" {
		// A service error can wrap beyond the two-line connection detail.
		if d.name == "" {
			panelText(dc, controlText(item.Window), item.Rect, serverSecondary, 0x10) // DT_WORDBREAK
		}
		return
	}
	for _, y := range []int32{0, 85} {
		panelFill(dc, panelRect{0, y, width, y + 1}, serverDivider)
	}
	x := p.drawScreens(dc, 15, d.screens, d.all)
	if d.desktop == "" {
		text(d.scope, x, 42, width, l.remoteBold, serverText)
	} else {
		text(d.scope, x, 30, width, l.remoteBold, serverText)
		text(d.desktop, x, 55, width, l.captionFont, serverSecondary)
	}
	mid := width / 2
	panelFill(dc, panelRect{mid, 99, mid + 1, 174}, serverDivider)
	direction := func(left, right int32, header string, rows [2]string) {
		text(header, left, 109, right, l.remoteBold, serverText)
		for j, s := range rows {
			y := int32(135 + j*26)
			icon, color, fg := "", uintptr(serverSecondary), uintptr(serverSecondary)
			if strings.HasPrefix(s, "可") {
				icon, color, fg = "\ue73e", serverPrimary, serverText
			} else if strings.HasPrefix(s, "不可") {
				icon = "\ue711"
			}
			text(icon, left, y, left+20, l.remoteIcons, color)
			text(s, left+24, y, right, l.bodyFont, fg)
		}
	}
	direction(0, mid-12, "本机  →  对方", d.outgoing)
	direction(mid+24, width, "对方  →  本机", d.incoming)
	if d.fileOps == "" {
		return
	}
	const folderY = 174 + 12 + 12 // 12px gap below permissions, then half the line height.
	text("\ue8b7", 0, folderY, 20, l.remoteIcons, serverSecondary)
	x = 23
	if d.folder != "" {
		end := min(x+int32(panelTextWidth(item.Window, l.captionFont, d.folder))+3, width-212)
		text(d.folder, x, folderY, end, l.captionFont, serverSecondary)
		panelFill(dc, panelRect{end + 11, folderY - 7, end + 12, folderY + 7}, serverDivider)
		x = end + 24
	}
	text(d.fileOps, x, folderY, width, l.captionFont, serverSecondary)
}

func (p *managementWindow) drawScreens(dc uintptr, top int32, count int, all bool) int32 {
	x := int32(0)
	for i := 0; i < min(count, 2); i++ {
		name := "1 主屏"
		if i == 1 {
			name = "2 副屏"
			if count > 2 {
				name = fmt.Sprintf("%d 块副屏", count-1)
			}
		}
		fg, bg, border := uintptr(serverPrimary), uintptr(panelMint), uintptr(serverPrimary)
		if i == 1 && !all {
			fg, bg, border = serverSecondary, panelSide, serverDivider
		}
		screen := panelRect{x, top, x + 78, top + 45}
		panelButtonSurface(dc, screen, bg, border)
		panelFill(dc, panelRect{x + 37, top + 45, x + 41, top + 53}, border)
		panelFill(dc, panelRect{x + 25, top + 52, x + 53, top + 54}, border)
		panelSelect.Call(dc, p.layout.bodyFont)
		panelText(dc, name, screen, fg, 0x25)
		x += 90
	}
	if x > 0 {
		x += 12
	}
	return x
}
