package main

import "github.com/jumpserver/jumpvnc/internal/config"

type clipboardPage struct {
	copy, paste, hint, notice, save uintptr
	saved                           *config.ClipboardPolicy
}

func (t *windowsTray) refreshClipboardSettings(cfg config.Config, err error) {
	p := &t.panel.clipboard
	p.saved = nil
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
	set := func(h uintptr, checked, enabled bool) {
		var state uintptr
		if checked {
			state = 1
		}
		sendMessage.Call(h, 0x00f1, state, 0) // BM_SETCHECK
		setControlEnabled(h, enabled)
	}
	set(p.copy, p.saved != nil && p.saved.ToLocal, p.saved != nil && !(cfg.VNC.ViewOnly && cfg.VNC.ConfirmationEnabled()))
	set(p.paste, p.saved != nil && p.saved.ToRemote, p.saved != nil && !cfg.VNC.ViewOnly)
	t.updateClipboardSave()
}

func (p *clipboardPage) selected() config.ClipboardPolicy {
	checked := func(h uintptr) bool {
		state, _, _ := sendMessage.Call(h, 0x00f0, 0, 0) // BM_GETCHECK
		return state == 1
	}
	return config.ClipboardPolicy{ToLocal: checked(p.copy), ToRemote: checked(p.paste)}
}

func (t *windowsTray) updateClipboardSave() {
	p := &t.panel.clipboard
	changed := p.saved != nil && p.selected() != *p.saved
	setControlEnabled(p.save, changed && t.canApplyPanelSettings())
	notice := ""
	if changed && t.service.canStop() {
		notice = "保存后将重启服务，当前连接会断开。"
	}
	setControlText(p.notice, notice)
}

func (t *windowsTray) saveClipboardSettings() {
	p := &t.panel.clipboard
	if p.saved == nil || !t.canApplyPanelSettings() {
		return
	}
	policy := p.selected()
	if policy == *p.saved {
		return
	}
	if err := updateProtectedFile(t.configPath, func(original []byte) ([]byte, error) {
		return config.WithClipboardSettings(original, *p.saved, policy)
	}); err != nil {
		showTrayError(t.panel.window, "无法保存剪贴板权限", err)
		return
	}
	t.refreshPanelSettings(false)
	t.applyPanelSettings()
}
