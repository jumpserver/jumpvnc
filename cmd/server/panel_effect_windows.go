package main

import (
	"fmt"
	"strings"
)

func (p *managementWindow) foldSummary(page uintptr) string {
	switch page {
	case idSectionService:
		return strings.TrimPrefix(controlText(p.status), "服务")
	case idSectionAdvanced:
		return "SSH 连接、连接密码"
	}
	if !p.rootEnabled {
		return "不可用"
	}
	switch page {
	case idSectionConfirm:
		if !p.monitorSupported {
			return controlText(p.confirmMode)
		}
		return controlText(p.monitorMode) + " · " + controlText(p.confirmMode)
	case idSectionClipboard:
		c := &p.clipboard
		if c.saved == nil {
			return "不可用"
		}
		policy := c.selected()
		// Confirmation can mask a saved copy permission on a view-only desktop.
		if c.viewOnly && p.confirmMode != 0 {
			policy.ToLocal = (policy.ToLocal || c.maskedCopy) && p.selectedConnection().mode == 0
		}
		switch {
		case policy.ToLocal && policy.ToRemote:
			return "允许复制和粘贴"
		case policy.ToLocal:
			return "仅允许复制"
		case policy.ToRemote:
			return "仅允许粘贴"
		}
		return "禁止复制和粘贴"
	case idSectionFiles:
		return sftpModeLabel(p.selectedSFTPMode())
	case idSectionWatermark:
		w := &p.watermark
		switch {
		case w.saved == nil:
			return "不可用"
		case w.invalid:
			return "请检查设置"
		case !panelChecked(w.enabled):
			return "未启用"
		}
		return controlText(w.position) + " · " + controlText(w.opacity) + "%"
	case idSectionAccess:
		if p.access.multiple {
			return controlText(p.access.choices)
		}
		return controlText(p.access.address.value)
	}
	return ""
}

func (p *managementWindow) drawSettingsEffect(dc uintptr, r panelRect) {
	l, d := &p.layout, &p.layout.directory
	panelFill(dc, r, panelWhite)
	x, right, inset, headerHeight := r.Left, r.Right, int32(0), int32(32)
	font := l.remoteBold
	if d.fixedPreview {
		panelFill(dc, panelRect{0, 0, 1, r.Bottom}, serverDivider)
		x, right, inset, headerHeight = d.left, r.Right-d.left, d.inset, d.foldHeight
		font = l.confirmTitleFont
	}
	panelTextMode.Call(dc, 1)
	prev, _, _ := panelSelect.Call(dc, font)
	defer panelSelect.Call(dc, prev)
	y := r.Top + inset + headerHeight
	header := panelRect{x, r.Top + inset, right, y}
	if !p.rootEnabled {
		panelText(dc, "连接效果预览 · 不可用", header, serverSecondary, 0x24)
		return
	}

	rows := int32(0)
	if d.fixedPreview {
		rows = 3
	}
	var connection connectionSelection
	if p.confirmMode != 0 {
		connection = p.selectedConnection()
		rows += 2
	}
	// Leave room for the summary even on short desktops and when the footer appears.
	width, space := right-x, r.Bottom-inset-y-rows*30
	if l.current == idSectionWatermark && !d.collapsed {
		panelText(dc, controlText(p.watermark.preview), header, serverText, 0x24)
		w := min(width, (space-d.inset)*16/9)
		if w > 0 {
			left := x + (width-w)/2
			p.watermark.sample.paintSample(dc, panelRect{left, y, left + w, y + w*9/16})
			y += w*9/16 + d.inset
		}
	} else {
		panelText(dc, "连接效果预览", header, serverText, 0x24)
		if p.monitorSupported && space >= 80 {
			count, desktop := remoteMonitors(0, true)
			// The chosen RDP session can have a different set of monitors.
			if connection.session != 0 || desktop != "本机桌面" || count < 2 {
				panelSelect.Call(dc, l.captionFont)
				panelText(dc, "双屏示例", header, serverSecondary, 0x26)
				count = 2
			}
			h := min(space, width*3/5)
			p.drawEffectScreens(dc, panelRect{x, y, right, y + h}, count, connection.monitor == 1)
			y += h
		}
	}
	if rows == 0 {
		return
	}
	rowHeight := min(78, (r.Bottom-inset-y)/rows)
	row := func(label, value string, changed bool) {
		panelFill(dc, panelRect{x, y, right, y + 1}, serverDivider)
		panelSelect.Call(dc, l.bodyFont)
		valueX := x + 80
		labelBottom, valueTop := y+rowHeight, y
		if !d.fixedPreview && width < 270 {
			labelBottom = y + rowHeight/2
			valueX, valueTop = x, labelBottom
		}
		panelText(dc, label, panelRect{x, y, x + 76, labelBottom}, serverSecondary, 0x24)
		color := uintptr(serverText)
		if changed {
			panelSelect.Call(dc, l.remoteBold)
			color = serverPrimary
		}
		panelText(dc, value, panelRect{valueX, valueTop, right, y + rowHeight}, color, 0x26)
		y += rowHeight
	}
	if p.confirmMode != 0 {
		saved := p.savedConnection
		row("桌面来源", controlText(p.sessionMode), connection.session != saved.session)
		confirm := controlText(p.confirmMode)
		if connection.mode != 0 {
			confirm += " · " + controlText(p.confirmSeconds)
		}
		row("连接确认", confirm, connection.mode != saved.mode || connection.wait != saved.wait)
	}
	if d.fixedPreview {
		row("文本剪贴板", p.foldSummary(idSectionClipboard), d.modified[idSectionClipboard])
		row("文件传输", p.foldSummary(idSectionFiles), d.modified[idSectionFiles])
		row("画面水印", p.foldSummary(idSectionWatermark), d.modified[idSectionWatermark])
	}
}

func (p *managementWindow) drawEffectScreens(dc uintptr, r panelRect, count int, all bool) {
	width, height := r.Right-r.Left, r.Bottom-r.Top
	w := min(width*42/100, (height-20)*16/9)
	h, gap := w*9/16, width*6/100
	x, y := r.Left+(width-2*w-gap)/2, r.Top+(height-h-h/10)/2
	for i, name := range []string{"主屏", "副屏"} {
		fg, bg, border, state := uintptr(serverPrimary), uintptr(panelMint), uintptr(serverPrimary), "将共享"
		if i == 1 {
			if count > 2 {
				name = fmt.Sprintf("%d 块副屏", count-1)
			}
			if !all {
				fg, bg, border, state = serverSecondary, panelSide, serverDivider, "不共享"
			}
		}
		panelRoundedSurface(dc, panelRect{x, y, x + w, y + h}, bg, border, 6)
		mid, base := x+w/2, y+h+h/10
		panelFill(dc, panelRect{mid - w/25, y + h, mid + w/25, base}, border)
		panelFill(dc, panelRect{mid - w/6, base, mid + w/6, base + 3}, border)
		panelSelect.Call(dc, p.layout.confirmTitleFont)
		panelText(dc, name, panelRect{x, y + h/2 - 24, x + w, y + h/2 + 2}, fg, 0x25)
		panelSelect.Call(dc, p.layout.captionFont)
		panelText(dc, state, panelRect{x, y + h/2 + 4, x + w, y + h/2 + 24}, fg, 0x25)
		x += w + gap
	}
}
