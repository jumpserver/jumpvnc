package config

import (
	"errors"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

type Watermark struct {
	Enabled  bool   `yaml:"enabled,omitempty"`
	Text     string `yaml:"text,omitempty"`
	Color    string `yaml:"color,omitempty"`
	FontSize int    `yaml:"font_size,omitempty"`
	Opacity  int    `yaml:"opacity,omitempty"`
	Position string `yaml:"position,omitempty"`

	HideHostname    bool `yaml:"hide_hostname,omitempty"`
	HideClientIP    bool `yaml:"hide_client_ip,omitempty"`
	HideCode        bool `yaml:"hide_code,omitempty"`
	HideTime        bool `yaml:"hide_time,omitempty"`
	ShowServerIP    bool `yaml:"show_server_ip,omitempty"`
	ShowCurrentTime bool `yaml:"show_current_time,omitempty"`
	ShowUser        bool `yaml:"show_user,omitempty"`
	ShowPermission  bool `yaml:"show_permission,omitempty"`

	// Accept the retired field in pre-release configurations only.
	LegacyNEC string `yaml:"trusted_nec,omitempty"`
}

func (w Watermark) EffectiveColor() string {
	if w.Color == "" {
		return "#FFFFFF"
	}
	return strings.ToUpper(w.Color)
}

func (w Watermark) RGB() (uint32, error) {
	color := w.EffectiveColor()
	if len(color) == 7 && color[0] == '#' {
		if rgb, err := strconv.ParseUint(color[1:], 16, 24); err == nil {
			return uint32(rgb), nil
		}
	}
	return 0, errors.New("vnc.watermark.color must be #RRGGBB")
}

func (w Watermark) EffectiveOpacity() int {
	if w.Opacity == 0 {
		return 12
	}
	return w.Opacity
}

func (w Watermark) EffectivePosition() string {
	if w.Position == "" {
		return "tile"
	}
	return w.Position
}

// Validate each line separately, including rejection of bidi overrides.
func ValidWatermarkField(text string) bool {
	if !utf8.ValidString(text) {
		return false
	}
	for _, c := range text {
		if unicode.IsControl(c) || unicode.In(c, unicode.Cf, unicode.Zl, unicode.Zp) {
			return false
		}
	}
	return true
}

func (w Watermark) HasContent() bool {
	return strings.TrimSpace(w.Text) != "" || !w.HideHostname || !w.HideClientIP || !w.HideCode || !w.HideTime ||
		w.ShowServerIP || w.ShowCurrentTime || w.ShowUser || w.ShowPermission
}

func (w Watermark) Validate() error {
	if w.Enabled && !w.HasContent() {
		return errors.New("vnc.watermark requires text or at least one visible field")
	}
	if !ValidWatermarkField(w.Text) || utf8.RuneCountInString(w.Text) > 128 {
		return errors.New("vnc.watermark.text must be one line of up to 128 characters")
	}
	if _, err := w.RGB(); err != nil {
		return err
	}
	if w.FontSize < 0 || w.FontSize > 100 {
		return errors.New("vnc.watermark.font_size must be 1–100 px or 0 for automatic sizing")
	}
	if w.Opacity < 0 || w.Opacity > 100 {
		return errors.New("vnc.watermark.opacity must be 1–100 or 0 for the default")
	}
	switch w.EffectivePosition() {
	case "tile", "top-left", "top-right", "bottom-left", "bottom-right":
	default:
		return errors.New("invalid vnc.watermark.position")
	}
	return nil
}
