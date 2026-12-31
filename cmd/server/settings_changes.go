package main

import (
	"errors"

	"github.com/jumpserver/jumpvnc/internal/config"
)

type connectionSelection struct {
	monitor, session, mode, wait uintptr
}

// A nil section has no edits. Validate every edited section before the
// caller replaces the protected configuration file.
type settingsChanges struct {
	connection      *connectionSelection
	savedConnection connectionSelection
	clipboard       *config.ClipboardPolicy
	savedClipboard  config.ClipboardPolicy
	files           *config.SFTP
	watermark       *config.Watermark
	savedWatermark  config.Watermark
}

func (s settingsChanges) needsRestart() bool {
	return s.connection != nil || s.clipboard != nil || s.files != nil
}

func (s settingsChanges) apply(path string, original []byte) ([]byte, error) {
	data := original
	var err error
	// Apply copy edits on the side of the change where confirmation is off.
	disableConfirmation := s.connection != nil && s.connection.mode == 0
	if s.clipboard != nil && !disableConfirmation {
		data, err = config.WithClipboardSettings(data, s.savedClipboard, *s.clipboard)
		if err != nil {
			return nil, err
		}
	}
	if c := s.connection; c != nil {
		if c.mode > 2 || c.wait > 2 || c.session > 1 || c.monitor > 1 {
			return nil, errors.New("请重新选择有效的连接设置")
		}
		data, err = config.WithConnectionSettings(data, []string{"never", "always", "interactive"}[c.mode],
			[]int{15, 30, 60}[c.wait], c.session == 1, s.savedConnection.monitor == 1, c.monitor == 1)
		if err != nil {
			return nil, err
		}
		if s.clipboard != nil && disableConfirmation {
			data, err = config.WithClipboardSettings(data, s.savedClipboard, *s.clipboard)
			if err != nil {
				return nil, err
			}
		} else if s.clipboard != nil && s.clipboard.ToLocal {
			// Do not report success for a grant the combined policy masks.
			if _, err := config.WithClipboardSettings(data, *s.clipboard, *s.clipboard); err != nil {
				return nil, errors.New("只读模式下启用连接确认后无法复制，请取消「允许复制」或选择「无需确认」")
			}
		}
	}
	if s.files != nil {
		data, err = config.WithSFTPSettings(path, data, s.files.Mode, s.files.Root)
		if err != nil {
			return nil, err
		}
	}
	if s.watermark != nil {
		return config.WithWatermarkSettings(data, s.savedWatermark, *s.watermark)
	}
	return data, nil
}
