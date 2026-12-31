package main

import (
	"time"

	"github.com/jumpserver/jumpvnc/internal/config"
	"github.com/jumpserver/jumpvnc/internal/sshgateway"
)

const (
	previewWidth   = 768
	previewHeight  = 432
	previewHeader  = 30
	watermarkTimer = 6
)

type watermarkPreview struct {
	started time.Time
	draft   config.Watermark
	text    string
	invalid bool
}

func (t *windowsTray) enterWatermark() {
	p := &t.panel
	p.watermark.sample.started = time.Now()
	t.updateSettingsSave()
	if t.registration == nil { // The installed manager already refreshes every second.
		setTimer.Call(p.window, watermarkTimer, 1000, 0)
	}
}

func (p *managementWindow) leaveWatermark() {
	if p.watermark.sample.started.IsZero() {
		return
	}
	killTimer.Call(p.window, watermarkTimer)
	p.watermark.sample = watermarkPreview{}
}

func (p *watermarkPage) updatePreview(w config.Watermark) {
	s := &p.sample
	if s.started.IsZero() {
		return
	}
	title, text := "直连预览", ""
	switch {
	case p.saved == nil:
		title = "直连预览 · 不可用"
	case p.invalid:
		title = "直连预览 · 请检查设置"
	case !w.Enabled:
		title = "直连预览 · 未启用"
	default:
		text = sshgateway.WatermarkPreviewText(w, s.started, time.Now())
	}
	if w == s.draft && text == s.text && p.invalid == s.invalid && controlText(p.preview) == title {
		return
	}
	s.draft, s.text, s.invalid = w, text, p.invalid
	setControlText(p.preview, title)
	user32.NewProc("InvalidateRect").Call(p.preview, 0, 0)
}
