package main

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/jpeg"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestDesktopPreviewLifecycle(t *testing.T) {
	encode := func(w, h int) string {
		var buffer bytes.Buffer
		if err := jpeg.Encode(&buffer, image.NewRGBA(image.Rect(0, 0, w, h)), nil); err != nil {
			t.Fatal(err)
		}
		return base64.StdEncoding.EncodeToString(buffer.Bytes())
	}
	for _, invalid := range []string{"not jpeg", strings.Repeat("a", 512*1024+1), encode(513, 20), encode(30, 600)} {
		if decodePreview(invalid) != nil {
			t.Fatal("accepted malformed or oversized desktop image")
		}
	}
	preview := decodePreview(encode(512, 320))
	if preview == nil {
		t.Fatal("valid thumbnail missing")
	}
	if w, h := ui.ImageSize(preview); w != 512 || h != 320 {
		t.Fatal(w, h)
	}
	for _, disconnected := range []bool{true, false} {
		tab := workspaceTab{online: true, previewRequest: "pending", preview: preview}
		tab.syncPreview(true)
		if tab.preview != preview {
			t.Fatal("redraw replaced active snapshot")
		}
		tab.online = !disconnected
		tab.syncPreview(disconnected)
		if tab.preview != nil || tab.previewRequest != "" {
			t.Fatal("image or stale request survived exit or disconnect")
		}
	}
}
