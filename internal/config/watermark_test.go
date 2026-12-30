package config

import (
	"strings"
	"testing"
)

func TestWatermarkContent(t *testing.T) {
	w := Watermark{HideHostname: true, HideClientIP: true, HideCode: true, HideTime: true, Text: " "}
	if w.HasContent() || w.Validate() != nil {
		t.Fatal("disabled empty watermark should be valid")
	}
	w.Enabled = true
	if w.Validate() == nil {
		t.Fatal("enabled watermark requires content")
	}
	w.Text = "内部资料"
	if err := w.Validate(); err != nil {
		t.Fatalf("text alone is valid: %v", err)
	}
}

func TestWatermarkPolicy(t *testing.T) {
	w := Watermark{Enabled: true}
	if err := w.Validate(); err != nil || w.EffectiveOpacity() != 12 || w.EffectivePosition() != "tile" || w.EffectiveColor() != "#FFFFFF" {
		t.Fatalf("invalid default watermark: %v", err)
	}
	for _, tc := range []struct {
		color string
		size  int
		rgb   uint32
	}{{"", 0, 0xffffff}, {"#000000", 1, 0}, {"#Ab12ef", 100, 0xab12ef}} {
		w := Watermark{Color: tc.color, FontSize: tc.size}
		if rgb, err := w.RGB(); err != nil || rgb != tc.rgb || w.Validate() != nil {
			t.Errorf("invalid color or size: %+v, rgb=%x, %v", tc, rgb, err)
		}
	}
	for _, invalid := range []Watermark{
		{Text: strings.Repeat("字", 129)}, {Text: "a\nb"}, {Text: "a\u2028b"},
		{Opacity: -1}, {Opacity: 101}, {Position: "unknown"},
		{Color: "#fff"}, {Color: "123456"}, {Color: "#00GG00"}, {Color: "#ffffff00"},
		{FontSize: -1}, {FontSize: 101},
	} {
		if invalid.Validate() == nil {
			t.Errorf("invalid policy accepted: %+v", invalid)
		}
	}
}
