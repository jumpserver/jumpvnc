package main

import (
	"fmt"
	"math/bits"
	"slices"
	"strconv"
	"strings"
	"unsafe"

	"github.com/jumpserver/jumpvnc/internal/config"
	"golang.org/x/sys/windows"
)

type watermarkPage struct {
	enabled, text, position, opacity        uintptr
	hostname, clientIP, code, showTime      uintptr
	user, serverIP, permission, currentTime uintptr
	color, pick, fontSize                   uintptr
	customColors                            [16]uint32
	hint, save                              uintptr
	saved                                   *config.Watermark
	invalid                                 bool
}

var watermarkPositions = []string{"tile", "top-left", "top-right", "bottom-left", "bottom-right"}

func (t *windowsTray) refreshWatermarkSettings(cfg config.Config, err error) {
	p := &t.panel.watermark
	p.saved, p.invalid = nil, false
	hint := ""
	switch {
	case err != nil:
		hint = "无法读取配置文件。请检查 YAML 配置。"
	case !cfg.SSH.AllowVNC:
		hint = "当前未启用桌面连接。"
	case cfg.VNC.Engine != "libvncserver":
		hint = "画面水印需要使用内置桌面服务。"
	}
	available := hint == ""
	w := cfg.VNC.Watermark
	setPanelCheck(p.enabled, w.Enabled, available)
	setControlText(p.text, w.Text)
	setPanelCheck(p.hostname, !w.HideHostname, available)
	setPanelCheck(p.clientIP, !w.HideClientIP, available)
	setPanelCheck(p.code, !w.HideCode, available)
	setPanelCheck(p.showTime, !w.HideTime, available)
	setPanelCheck(p.user, w.ShowUser, available)
	setPanelCheck(p.serverIP, w.ShowServerIP, available)
	setPanelCheck(p.permission, w.ShowPermission, available)
	setPanelCheck(p.currentTime, w.ShowCurrentTime, available)
	sendMessage.Call(p.position, cbSetCurSel, uintptr(slices.Index(watermarkPositions, w.EffectivePosition())), 0)
	setControlText(p.color, w.EffectiveColor())
	if w.FontSize == 0 {
		sendMessage.Call(p.fontSize, cbSetCurSel, 0, 0)
	} else {
		setControlText(p.fontSize, strconv.Itoa(w.FontSize))
	}
	setControlText(p.opacity, strconv.Itoa(w.EffectiveOpacity()))
	for _, h := range []uintptr{p.text, p.position, p.color, p.pick, p.fontSize, p.opacity} {
		setControlEnabled(h, available)
	}
	if !available {
		setControlText(p.hint, hint)
		setControlEnabled(p.save, false)
		return
	}
	p.saved = &w
	t.updateWatermarkSave()
}

func (p *watermarkPage) selected() (config.Watermark, string) {
	w := *p.saved
	w.Enabled = panelChecked(p.enabled)
	w.Text = controlText(p.text)
	w.HideHostname = !panelChecked(p.hostname)
	w.HideClientIP = !panelChecked(p.clientIP)
	w.HideCode = !panelChecked(p.code)
	w.HideTime = !panelChecked(p.showTime)
	w.ShowUser = panelChecked(p.user)
	w.ShowServerIP = panelChecked(p.serverIP)
	w.ShowPermission = panelChecked(p.permission)
	w.ShowCurrentTime = panelChecked(p.currentTime)
	if w.Enabled && !w.HasContent() {
		return w, "至少选择一项水印内容或填写自定义文字。"
	}
	index, _, _ := sendMessage.Call(p.position, cbGetCurSel, 0, 0)
	if index >= uintptr(len(watermarkPositions)) {
		return w, "请选择水印位置。"
	}
	color := strings.TrimSpace(controlText(p.color))
	if _, err := (config.Watermark{Color: color}).RGB(); color == "" || err != nil {
		return w, "请选择颜色或输入 #RRGGBB 格式的色值。"
	}
	if color := strings.ToUpper(color); color != w.EffectiveColor() {
		w.Color = color
	}
	w.FontSize = 0
	if size := strings.TrimSpace(controlText(p.fontSize)); size != "自动" {
		n, err := strconv.Atoi(size)
		if err != nil || n < 1 || n > 100 {
			return w, "请选择自动或输入 1 到 100 之间的整数字号。"
		}
		w.FontSize = n
	}
	opacity, err := strconv.Atoi(controlText(p.opacity))
	if err != nil || opacity < 1 || opacity > 100 {
		return w, "不透明度应为 1 到 100 之间的整数。"
	}
	// Preserve implicit defaults on unrelated edits.
	if pos := watermarkPositions[index]; pos != w.EffectivePosition() {
		w.Position = pos
	}
	if opacity != w.EffectiveOpacity() {
		w.Opacity = opacity
	}
	if err := w.Validate(); err != nil {
		return w, "水印文字最多 128 个字符，不能包含控制字符。"
	}
	return w, ""
}

func (t *windowsTray) updateWatermarkSave() {
	p := &t.panel.watermark
	if p.saved == nil {
		return
	}
	next, hint := p.selected()
	p.invalid = hint != ""
	changed := !p.invalid && next != *p.saved
	setControlEnabled(p.save, changed && t.canApplyPanelSettings())
	if changed && t.service.canStop() {
		hint = "保存后直连水印自动更新，无需重连。"
	} else if changed && t.service.canStart() {
		hint = "下次启动服务时生效。"
	}
	setControlText(p.hint, hint)
}

func (t *windowsTray) saveWatermarkSettings() {
	p := &t.panel.watermark
	if p.saved == nil || !t.canApplyPanelSettings() {
		return
	}
	next, hint := p.selected()
	if hint != "" || next == *p.saved {
		return
	}
	if err := updateProtectedFile(t.configPath, func(original []byte) ([]byte, error) {
		return config.WithWatermarkSettings(original, *p.saved, next)
	}); err != nil {
		showTrayError(t.panel.window, "无法保存水印设置", err)
		return
	}
	// The running gateway reloads just this section. Preserve drafts on other pages.
	p.saved = &next
	t.updateWatermarkSave()
}

// Win32 COLORREF and the stored #RRGGBB value have opposite byte order.
func swapRedBlue(rgb uint32) uint32 { return bits.ReverseBytes32(rgb) >> 8 }

func (p *watermarkPage) colorRef() uint32 {
	rgb, err := (config.Watermark{Color: strings.TrimSpace(controlText(p.color))}).RGB()
	if err != nil {
		return panelWhite
	}
	return swapRedBlue(rgb)
}

func (t *windowsTray) chooseWatermarkColor() {
	p := &t.panel.watermark
	if p.saved == nil {
		return
	}
	// CHOOSECOLORW
	var choice struct {
		size                 uint32
		owner, instance      uintptr
		color                uint32
		custom               *[16]uint32
		flags                uint32
		data, hook, template uintptr
	}
	choice.size = uint32(unsafe.Sizeof(choice))
	choice.owner, choice.color, choice.custom = t.panel.window, p.colorRef(), &p.customColors
	choice.flags = 0x01 | 0x02 // CC_RGBINIT | CC_FULLOPEN
	dialog := windows.NewLazySystemDLL("comdlg32.dll")
	if ok, _, _ := dialog.NewProc("ChooseColorW").Call(uintptr(unsafe.Pointer(&choice))); ok != 0 {
		setControlText(p.color, fmt.Sprintf("#%06X", swapRedBlue(choice.color)))
	} else if code, _, _ := dialog.NewProc("CommDlgExtendedError").Call(); code != 0 {
		showTrayError(t.panel.window, "无法打开颜色选择器", fmt.Errorf("请手动填写色值（错误代码 %d）", code))
	}
}
