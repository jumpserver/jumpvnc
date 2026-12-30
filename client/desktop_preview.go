package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"image/jpeg"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

var desktopPreview = mygo.NewEvent[string]("desktop-preview")

// Request one thumbnail per visible overview. Leaving the grid releases the
// image and invalidates outstanding replies, including across reconnects.
func (tab *workspaceTab) syncPreview(overview bool) {
	if !overview || !tab.online {
		tab.previewRequest, tab.preview = "", nil
	} else if tab.previewRequest == "" {
		tab.previewRequest = rand.Text()
		desktopPreview.EmitPage(tab.view.Page(), tab.previewRequest)
	}
}

func decodePreview(encoded string) *ui.Bitmap {
	if len(encoded) > 512*1024 {
		return nil
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width > 512 || cfg.Height > 512 {
		return nil
	}
	bitmap, err := ui.DecodeBitmap(data)
	if err != nil {
		return nil
	}
	return bitmap
}

func (m *Manager) SetDesktopPreview(ctx context.Context, request, encoded string) {
	page := mygo.CallerPage(ctx)
	preview := decodePreview(encoded)
	if preview == nil || request == "" {
		return
	}
	mygo.RunOnMain(func() {
		if !m.overview || ctx.Err() != nil {
			return
		}
		for i, tab := range m.tabs {
			if i > 0 && tab.view.Page() == page && tab.online && tab.previewRequest == request && tab.preview == nil {
				tab.preview = preview
				m.window.Invalidate()
				return
			}
		}
	})
}
