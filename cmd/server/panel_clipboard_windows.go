package main

import "github.com/jumpserver/jumpvnc/internal/config"

type clipboardPage struct {
	copy, paste, hint    uintptr
	saved                *config.ClipboardPolicy
	viewOnly, maskedCopy bool
}

func (t *windowsTray) refreshClipboardSettings(cfg config.Config, err error) {
	p := &t.panel.clipboard
	p.saved = nil
	p.viewOnly = cfg.VNC.ViewOnly
	p.maskedCopy = p.viewOnly && cfg.VNC.ConfirmationEnabled() && !cfg.VNC.DisableClipboardToLocal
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
		case cfg.VNC.ViewOnly && cfg.VNC.ConfirmationEnabled():
			hint = "只读模式下启用了连接确认，仅允许查看画面。"
		case cfg.VNC.ViewOnly:
			hint = "只读模式下不允许粘贴。"
		}
	}
	setControlText(p.hint, hint)
	setPanelCheck(p.copy, p.saved != nil && p.saved.ToLocal, p.saved != nil && !(cfg.VNC.ViewOnly && cfg.VNC.ConfirmationEnabled()))
	setPanelCheck(p.paste, p.saved != nil && p.saved.ToRemote, p.saved != nil && !cfg.VNC.ViewOnly)
}

func (p *clipboardPage) selected() config.ClipboardPolicy {
	return config.ClipboardPolicy{ToLocal: panelChecked(p.copy), ToRemote: panelChecked(p.paste)}
}
