package main

import "github.com/jumpserver/jumpvnc/internal/config"

type clipboardPage struct {
	copy, paste, hint uintptr
	saved             *config.ClipboardPolicy
	viewOnly          bool
	maskedCopy        *bool // The copy draft while confirmation forces the checkbox off.
}

func (t *windowsTray) refreshClipboardSettings(cfg config.Config, err error) {
	p := &t.panel.clipboard
	p.saved = nil
	p.viewOnly = cfg.VNC.ViewOnly
	p.maskedCopy = nil
	hint := ""
	switch {
	case err != nil:
		hint = "无法读取配置文件。请检查 YAML 配置。"
	case !cfg.SSH.AllowVNC:
		hint = "当前未启用桌面连接。"
	default:
		p.saved = cfg.VNC.ClipboardPolicy()
		switch {
		case p.saved == nil:
			hint = "请在外部 VNC 服务中设置剪贴板权限。"
		case p.viewOnly:
			// Compare edits with the stored preference, even when initially masked.
			p.saved.ToLocal = !cfg.VNC.DisableClipboardToLocal
			hint = "只读模式下不允许粘贴。"
		}
	}
	setControlText(p.hint, hint)
	setPanelCheck(p.copy, p.saved != nil && p.saved.ToLocal, p.saved != nil)
	setPanelCheck(p.paste, p.saved != nil && p.saved.ToRemote, p.saved != nil && !cfg.VNC.ViewOnly)
	p.setConfirmation(cfg.VNC.ConfirmationEnabled())
}

func (p *clipboardPage) setConfirmation(enabled bool) {
	if p.saved == nil || !p.viewOnly || enabled == (p.maskedCopy != nil) {
		return
	}
	if enabled {
		allow := panelChecked(p.copy)
		p.maskedCopy = &allow
		setPanelCheck(p.copy, false, false)
		setControlText(p.hint, "只读模式下启用了连接确认，仅允许查看画面。")
	} else {
		setPanelCheck(p.copy, *p.maskedCopy, true)
		p.maskedCopy = nil
		setControlText(p.hint, "只读模式下不允许粘贴。")
	}
}

func (p *clipboardPage) selected() config.ClipboardPolicy {
	return config.ClipboardPolicy{ToLocal: panelChecked(p.copy), ToRemote: panelChecked(p.paste)}
}
