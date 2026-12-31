package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

func TestServiceLogCollapsed(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var instance windows.Handle
	if err := windows.GetModuleHandleEx(windows.GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT, nil, &instance); err != nil {
		t.Fatal(err)
	}
	tray := windowsTray{instance: uintptr(instance), configPath: filepath.Join(t.TempDir(), "config.yaml")}
	records := strings.Repeat(`{"msg":"ssh.auth","result":"denied"}`+"\n", logPageSize+1)
	if err := os.WriteFile(tray.configPath+".service.log", []byte(records), 0600); err != nil {
		t.Fatal(err)
	}
	if err := tray.openServiceLog(); err != nil {
		t.Fatal(err)
	}
	w := &tray.logs
	atom, _, _ := user32.NewProc("GetClassLongW").Call(w.window, ^uintptr(31))
	defer user32.NewProc("UnregisterClassW").Call(atom, tray.instance)
	defer destroyWindow.Call(w.window)
	check := func(row int) {
		t.Helper()
		visible, _, _ := isWindowVisible.Call(w.detail)
		if w.selected != row || (visible != 0) != (row >= 0) {
			t.Fatalf("want row %d, got %d, detail visible %v", row, w.selected, visible != 0)
		}
	}
	check(-1)
	clickPanelControl(w.rows[logPageSize-1])
	check(logPageSize - 1)
	clickPanelControl(w.rows[0])
	check(0)
	clickPanelControl(w.rows[0])
	check(-1)
	for _, id := range []uintptr{idLogNext, idLogPrevious, idLogAbnormal, idLogAll, idLogRefresh} {
		clickPanelControl(w.rows[0])
		check(0)
		clickPanelControl(installedControl(w.window, id))
		check(-1)
	}
}
