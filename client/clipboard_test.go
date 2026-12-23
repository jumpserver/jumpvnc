package main

import (
	"strings"
	"testing"
)

func TestClipboardTextValidation(t *testing.T) {
	for _, text := range []string{"", "中文\n😀", strings.Repeat("x", clipboardTextLimit)} {
		if err := validClipboardText(text); err != nil {
			t.Fatal(err)
		}
	}
	for _, text := range []string{"a\x00b", string([]byte{0xff}), strings.Repeat("x", clipboardTextLimit+1)} {
		if err := validClipboardText(text); err == nil {
			t.Fatal("accepted invalid clipboard text")
		}
	}
}

func TestUnlockClipboardAcrossTabs(t *testing.T) {
	var g unlockClipboardGuard
	if g.withhold([]byte("ordinary")) {
		t.Fatal("blocked ordinary clipboard")
	}
	g.pending = true
	for range 3 {
		if !g.withhold([]byte("sensitive")) {
			t.Fatal("released an unchanged clipboard")
		}
	}
	g.pending = true
	if !g.withhold([]byte("another draft")) || g.withhold([]byte("new copy")) {
		t.Fatal("unexpected clipboard after second edit")
	}
}
