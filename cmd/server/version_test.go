package main

import (
	"runtime/debug"
	"testing"
)

func TestFormatServerVersion(t *testing.T) {
	for _, tc := range []struct{ raw, revision, modified, want string }{
		{"v0.1.3", "1234567890abcdef", "false", "v0.1.3"},
		{"v0.2.0-rc.1", "", "", "v0.2.0-rc.1"},
		{"v0.1.4-0.20261203102336-af1f31e04a59+dirty", "", "", "开发版 · af1f31e04a59（本地修改）"},
		{"(devel)", "abcdef0123456789", "true", "开发版 · abcdef012345（本地修改）"},
		{"(devel)", "", "", "开发版"},
	} {
		info := &debug.BuildInfo{Main: debug.Module{Version: tc.raw}, Settings: []debug.BuildSetting{
			{Key: "vcs.revision", Value: tc.revision}, {Key: "vcs.modified", Value: tc.modified},
		}}
		if got := formatServerVersion(info); got != tc.want {
			t.Errorf("%q: got %q, want %q", tc.raw, got, tc.want)
		}
	}
	if got := formatServerVersion(nil); got != "未知" {
		t.Errorf("missing build info: got %q", got)
	}
}
