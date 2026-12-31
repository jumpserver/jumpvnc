package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestReadServiceLog(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.service.log")
	if _, err := readServiceLog(path); !os.IsNotExist(err) {
		t.Fatalf("missing log: %v", err)
	}
	read := func(contents string) []serviceLogEvent {
		t.Helper()
		if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
		events, err := readServiceLog(path)
		if err != nil {
			t.Fatal(err)
		}
		return events
	}
	if len(read("")) != 0 {
		t.Fatal("empty log returned records")
	}
	first, last := `{"msg":"ssh.ready"}`, `{"msg":"vnc.ready"}`
	long := `{"msg":"vnc.backend","message":"` + strings.Repeat("a", 70000) + `"}`
	events := read(strings.Repeat("x", serviceLogMaxBytes) + "\r\n" + long + "\n \r\n" + last)
	if len(events) != 2 || events[0].Title != "远程桌面已就绪" || events[1].Detail != strings.Repeat("a", 128) {
		t.Fatal("expected newest first, skipping partial and blank lines")
	}
	exact := first + "\n" + strings.Repeat(" ", serviceLogMaxBytes-len(first)-1)
	if got := read("old\n" + exact); len(got) != 1 || got[0].Title != "连接服务已就绪" {
		t.Fatal("lost a complete line at the byte limit")
	}
	events = read(strings.Repeat(first+"\n", serviceLogMaxEvents+1) + last + "\n")
	if len(events) != serviceLogMaxEvents || events[0].Title != "远程桌面已就绪" {
		t.Fatal("event limit did not retain the most recent records")
	}
}
