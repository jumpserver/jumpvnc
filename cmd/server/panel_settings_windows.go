package main

import (
	"path/filepath"
	"strings"

	"github.com/jumpserver/jumpvnc/internal/config"
)

func (t *windowsTray) pendingSettings() (settingsChanges, string) {
	p := &t.panel
	var changes settingsChanges
	var problem string
	if p.rootEnabled && p.confirmMode != 0 {
		if next := p.selectedConnection(); next != p.savedConnection {
			changes.connection, changes.savedConnection = &next, p.savedConnection
			if next.mode > 2 || next.wait > 2 || next.session > 1 || next.monitor > 1 ||
				!p.monitorSupported && next.monitor != p.savedConnection.monitor {
				problem = "请检查连接设置。"
			}
		}
	}
	// Keep an explicit revocation, but never persist a grant hidden by confirmation.
	if c := &p.clipboard; c.saved != nil && (c.maskedCopy == nil || !*c.maskedCopy) {
		if next := c.selected(); next != *c.saved {
			changes.clipboard, changes.savedClipboard = &next, *c.saved
		}
	}
	if p.rootEnabled {
		root, mode := controlText(p.rootInput), p.selectedSFTPMode()
		if root != p.savedRoot || mode != p.savedMode {
			changes.files = &config.SFTP{Root: root, Mode: mode}
			if mode != "disabled" && (strings.TrimSpace(root) == "" || t.registration != nil && !filepath.IsAbs(root)) {
				problem = "请输入完整的文件夹路径。"
			}
		}
	}
	if w := &p.watermark; w.saved != nil {
		next, hint := w.selected()
		w.invalid = hint != ""
		w.updatePreview(next)
		if controlText(w.hint) != hint {
			setControlText(w.hint, hint)
		}
		// Invalid text can leave the parsed value equal to the saved value.
		if w.invalid || next != *w.saved {
			changes.watermark, changes.savedWatermark = &next, *w.saved
		}
		if w.invalid && problem == "" {
			problem = "请检查画面水印设置。"
		}
	} else {
		w.updatePreview(config.Watermark{})
	}
	return changes, problem
}

func (t *windowsTray) updateSettingsSave() {
	p := &t.panel
	if p.loadingSettings || p.settingsSave == 0 {
		return
	}
	d := &p.layout.directory
	changes, problem := t.pendingSettings()
	modified := map[uintptr]bool{
		idSectionConfirm:   changes.connection != nil,
		idSectionClipboard: changes.clipboard != nil,
		idSectionFiles:     changes.files != nil,
		idSectionWatermark: changes.watermark != nil,
	}
	var names []string
	for _, item := range directoryOrder {
		dirty := modified[item.page]
		if dirty {
			names = append(names, item.name)
		}
		if d.modified[item.page] == dirty {
			continue
		}
		if dirty {
			d.modified[item.page] = true
		} else {
			delete(d.modified, item.page)
		}
		if h, _, _ := user32.NewProc("GetDlgItem").Call(p.window, item.page); h != 0 {
			user32.NewProc("InvalidateRect").Call(h, 0, 0)
		}
	}
	pending := len(names) != 0
	summary, notice, action := "", "", ""
	d.warn = false
	if pending {
		summary = strings.Join(names, "、") + " 未保存"
		switch {
		case !changes.needsRestart():
			action, notice = "保存水印", "立即生效，无需重连。"
			if t.service.canStart() {
				notice = "下次启动服务时生效。"
			}
		case t.service.canStart():
			action = "保存并启动服务"
		default:
			action, notice, d.warn = "保存并重启服务", "重启会断开当前连接。", true
		}
		if problem != "" {
			notice, d.warn = problem, true
		}
	}
	if controlText(p.settingsSummary) != summary {
		setControlText(p.settingsSummary, summary)
	}
	if controlText(p.settingsNotice) != notice {
		setControlText(p.settingsNotice, notice)
	}
	if controlText(p.settingsSave) != action {
		setControlText(p.settingsSave, action)
	}
	show := pending && d.active && !detailPage(p.layout.current)
	setControlEnabled(p.settingsSave, show && problem == "" && t.canApplyPanelSettings())
	mode := p.savedConnection.mode
	if changes.connection != nil {
		mode = changes.connection.mode
	}
	p.updateDirectoryLayout(show, p.rootEnabled && mode != 0)
	p.refreshFoldPreview()
}

func (t *windowsTray) saveSettings() {
	p := &t.panel
	d := &p.layout.directory
	if p.loadingSettings || p.settingsSave == 0 || !d.footer || !d.active || detailPage(p.layout.current) || !t.canApplyPanelSettings() {
		return
	}
	changes, problem := t.pendingSettings()
	if problem != "" || !changes.needsRestart() && changes.watermark == nil {
		return
	}
	err := updateProtectedFile(t.configPath, func(original []byte) ([]byte, error) {
		return changes.apply(t.configPath, original)
	})
	if err != nil {
		showTrayError(p.window, "无法保存设置", err)
		return
	}
	// Refresh only the saved sections so edits on the SSH detail page survive.
	if files := changes.files; files != nil {
		p.savedMode, p.savedRoot = files.Mode, files.Root
	}
	if changes.watermark != nil {
		p.watermark.saved = changes.watermark
	}
	if changes.connection != nil {
		p.savedConnection = *changes.connection
		// Confirmation also affects the clipboard permissions of view-only users.
		cfg, err := config.ReadSettings(t.configPath)
		t.refreshClipboardSettings(cfg, err)
	} else if changes.clipboard != nil {
		p.clipboard.saved = changes.clipboard
	}
	t.updateSettingsSave()
	p.invalidateSettings()
	if changes.needsRestart() {
		t.applyPanelSettings()
	}
}
