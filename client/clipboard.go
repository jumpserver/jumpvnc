package main

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
)

const clipboardTextLimit = 1024 * 1024

type ClipboardText struct {
	Focused bool   `json:"focused"`
	HasText bool   `json:"hasText"`
	Text    string `json:"text"`
}

// Keep native clipboard access scoped to the current connection and foreground
// tab. A hidden desktop must never synchronize with the foreground desktop.
func (v *Viewer) clipboardCaller(ctx context.Context, id string) (*mygo.Window, error) {
	state, err := v.caller(ctx)
	if err != nil {
		return nil, err
	}
	if mygo.CallerPage(ctx) != v.front {
		return nil, nil
	}
	s, err := state.desktop.active()
	if err != nil {
		return nil, err
	}
	if s.id != id {
		return nil, errors.New("剪贴板连接已过期")
	}
	return mygo.CallerWindow(ctx), nil
}

func validClipboardText(text string) error {
	if len(text) > clipboardTextLimit {
		return errors.New("剪贴板文本超过 1 MiB")
	}
	if !utf8.ValidString(text) || strings.ContainsRune(text, 0) {
		return errors.New("剪贴板包含无效文本")
	}
	return nil
}

func (v *Viewer) ReadClipboard(ctx context.Context, id string) (ClipboardText, error) {
	var result ClipboardText
	var err error
	mygo.RunOnMain(func() {
		var win *mygo.Window
		win, err = v.clipboardCaller(ctx, id)
		if err != nil || win == nil || !win.IsFocused() {
			return
		}
		result.Focused = true
		var data []byte
		data, err = mygo.Clipboard.ReadFormat(transfer.Text)
		if errors.Is(err, transfer.ErrFormat) {
			err = nil // Files/images are not an empty text clipboard.
			return
		}
		if err == nil {
			result.Text = string(data)
			err = validClipboardText(result.Text)
			result.HasText = err == nil
		}
	})
	return result, err
}

func (v *Viewer) WriteClipboard(ctx context.Context, id, text string) (bool, error) {
	return v.PrepareClipboardText(ctx, id, text, true)
}

// Manual sends still require a valid, focused session when local sync is off.
func (v *Viewer) PrepareClipboardText(ctx context.Context, id, text string, copyToLocal bool) (bool, error) {
	if err := validClipboardText(text); err != nil {
		return false, err
	}
	var ready bool
	var err error
	mygo.RunOnMain(func() {
		var win *mygo.Window
		win, err = v.clipboardCaller(ctx, id)
		if err != nil || win == nil || !win.IsFocused() {
			return
		}
		if copyToLocal {
			err = mygo.Clipboard.Write(transfer.TextData(text))
		}
		ready = err == nil
	})
	return ready, err
}
