package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInitialRootFolder(t *testing.T) {
	base := t.TempDir()
	configPath := filepath.Join(base, "service.yaml")
	folder := filepath.Join(base, "传输 JumpVNC Files")
	if err := os.Mkdir(folder, 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(folder, "example.txt")
	if err := os.WriteFile(file, nil, 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("USERPROFILE", base)
	for _, test := range []struct{ input, want string }{
		{folder, folder},
		{filepath.Base(folder), folder},
		{filepath.Join(folder, "missing", "nested"), folder},
		{file, folder},
		{"~", base},
		{"", thisPC},
	} {
		if got := initialRootFolder(configPath, test.input); got != test.want {
			t.Errorf("initialRootFolder(%q) = %q, want %q", test.input, got, test.want)
		}
	}
}
