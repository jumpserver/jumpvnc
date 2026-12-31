package main

import (
	"bytes"
	"context"
	"debug/buildinfo"
	"image"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/jumpserver/jumpvnc/internal/svncpassword"
)

// The installer job runs this on its disposable Windows runner after installing
// the real setup executable. Normal unit tests never touch an installed service.
func TestInstalledManagementWindow(t *testing.T) {
	if os.Getenv("JUMPVNC_TEST_INSTALLED_PANEL") != "1" {
		t.Skip("requires the installer acceptance environment")
	}
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	root := filepath.Join(os.Getenv("ProgramFiles"), "JumpVNC")
	// Bound synchronous cross-process window calls even if the panel stops responding.
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	command := exec.CommandContext(ctx, filepath.Join(root, "bin", "jumpvnc-server.exe"), "-manage-service", "-open-panel")
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	defer command.Wait()
	defer command.Process.Kill()
	find := user32.NewProc("FindWindowW")
	class := windows.StringToUTF16Ptr("JumpVNC.Server.Management")
	var hwnd uintptr
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		hwnd, _, _ = find.Call(uintptr(unsafe.Pointer(class)), 0)
		if hwnd != 0 {
			user := installedControl(hwnd, idSSHUserInput)
			visible, _, _ := isWindowVisible.Call(installedControl(hwnd, idRemoteList))
			if visible != 0 && installedControlText(user) == "vncuser" {
				break
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	if hwnd == 0 || installedControlText(installedControl(hwnd, idSSHUserInput)) != "vncuser" {
		t.Fatal("the installed management window did not display the connection account")
	}
	if got := installedControlText(installedControl(hwnd, idSSHListenInput)); got != "0.0.0.0:5922" {
		t.Fatalf("unexpected default listener %q", got)
	}
	if got := installedControlText(installedControl(hwnd, idSSHUserInput)); got != "vncuser" {
		t.Fatalf("unexpected default user %q", got)
	}
	expectVisible := func(id uintptr, want bool) {
		t.Helper()
		control := installedControl(hwnd, id)
		v, _, _ := isWindowVisible.Call(control)
		if control == 0 || (v != 0) != want {
			t.Fatalf("control %d visible=%t, want %t", id, v != 0, want)
		}
	}
	click := func(id uintptr) {
		t.Helper()
		expectVisible(id, true)
		if ok, _, err := user32.NewProc("SendMessageTimeoutW").Call(installedControl(hwnd, id), 0x00f5, 0, 0, 2, 5000, 0); ok == 0 {
			t.Fatal(err)
		} // BM_CLICK
	}
	expectVisible(idRemoteList, true)
	expectVisible(idPasswordInput, false)
	bounds := func(proc string, window uintptr) image.Rectangle {
		t.Helper()
		var r panelRect
		if ok, _, err := user32.NewProc(proc).Call(window, uintptr(unsafe.Pointer(&r))); ok == 0 {
			t.Fatalf("%s: %v", proc, err)
		}
		return image.Rect(int(r.Left), int(r.Top), int(r.Right), int(r.Bottom))
	}
	clientSize := func() image.Point { return bounds("GetClientRect", hwnd).Size() }
	control := func(id uintptr) image.Rectangle { return bounds("GetWindowRect", installedControl(hwnd, id)) }
	initial, list := clientSize(), control(idRemoteList).Size()
	want := image.Pt(1080, 650)
	var work panelRect
	if ok, _, _ := user32.NewProc("SystemParametersInfoW").Call(0x30, 0, uintptr(unsafe.Pointer(&work)), 0); ok != 0 {
		frame := bounds("GetWindowRect", hwnd).Size().Sub(initial)
		want.X = max(managementWidth, min(want.X, int(work.Right-work.Left)-frame.X))
		want.Y = max(managementHeight, min(want.Y, int(work.Bottom-work.Top)-frame.Y))
	}
	if initial != want {
		t.Fatalf("default client area = %v, want %v", initial, want)
	}
	style, _, _ := getWindowLong.Call(hwnd, ^uintptr(15)) // GWL_STYLE
	const resizable = wsThickFrame | wsMaximizeBox
	if style&resizable != resizable {
		t.Fatalf("panel must allow resizing and maximizing, style = %#x", style)
	}
	click(idRemoteBack)
	expectVisible(idRemoteList, false)
	expectVisible(idSettingsViewport, true)
	expectVisible(idSettingsSave, false)
	// A scrollable child can be visible to Win32 but outside the viewport.
	expectInView := func(id uintptr) {
		t.Helper()
		expectVisible(id, true)
		if !control(id).In(control(idSettingsViewport)) {
			t.Fatalf("control %d at %v is outside viewport %v", id, control(id), control(idSettingsViewport))
		}
	}
	expectInView(idMonitorMode)
	expectVisible(idSettingsEffect, false)
	expectVisible(idAccessPassword, false)
	expectVisible(idSectionPassword, false)
	click(idFoldBase + idSectionAccess)
	expectVisible(idMonitorMode, false)
	for _, id := range []uintptr{idAccessAddress, idAccessProtocol, idAccessPort, idAccessUser, idAccessPassword} {
		expectVisible(id, true)
	}
	click(idFoldBase + idSectionAdvanced)
	expectVisible(idSectionPassword, true)
	expectVisible(idPasswordInput, false)
	click(idFoldBase + idSectionClipboard)
	expectInView(idClipboardCopy)
	expectInView(idClipboardPaste)
	click(idClipboardCopy)
	expectVisible(idSettingsSave, true)
	click(idClipboardCopy)
	expectVisible(idSettingsSave, false)
	click(idFoldBase + idSectionWatermark)
	expectVisible(idClipboardCopy, false)
	expectInView(idWatermarkEnabled)
	expectVisible(idWatermarkText, true)
	expectVisible(idWatermarkPosition, true)
	expectVisible(idWatermarkColor, true)
	expectVisible(idWatermarkPick, true)
	expectVisible(idWatermarkSize, true)
	expectVisible(idWatermarkOpacity, true)
	for _, id := range []uintptr{idWatermarkHostname, idWatermarkClientIP, idWatermarkCode, idWatermarkTime,
		idWatermarkUser, idWatermarkServerIP, idWatermarkPermission, idWatermarkCurrentTime} {
		expectVisible(id, true)
	}
	expectVisible(idWatermarkPreview, true)
	if control(idWatermarkPreview).Min.X <= control(idWatermarkText).Max.X {
		t.Fatal("the ordinary window should preview the watermark beside the form")
	}
	expectVisible(idSettingsSave, false)
	click(idFoldBase + idSectionConfirm)
	expectVisible(idWatermarkEnabled, false)
	expectVisible(idWatermarkPreview, false)
	expectInView(idSessionMode)
	expectInView(idMonitorMode)
	if mode, _, _ := sendMessage.Call(installedControl(hwnd, idMonitorMode), cbGetCurSel, 0, 0); mode != 0 {
		t.Fatal("installed server did not default to sharing only the primary monitor")
	}
	if mode, _, _ := sendMessage.Call(installedControl(hwnd, idSessionMode), cbGetCurSel, 0, 0); mode != 0 {
		t.Fatal("installed server did not default to the physical console")
	}
	click(idFoldBase + idSectionService)
	expectVisible(menuStart, true)
	expectVisible(idServerVersion, true)
	build, err := buildinfo.ReadFile(command.Path)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := installedControlText(installedControl(hwnd, idServerVersion)), formatServerVersion(build); got != want {
		t.Fatalf("installed server version = %q, want %q", got, want)
	}
	click(idFoldBase + idSectionAdvanced)
	click(idSectionPassword)
	click(idPasswordShow)
	if installedControlText(installedControl(hwnd, idPasswordShow)) != "隐藏密码" {
		t.Fatal("password was not revealed")
	}
	click(idSectionAdvanced)
	click(idSectionSSH)
	if installedControlText(installedControl(hwnd, idPasswordShow)) != "显示密码" {
		t.Fatal("leaving the password page did not mask it")
	}
	click(idConnectionCopy)
	info := readInstalledClipboard(t)
	if !strings.Contains(info, "SVNC") || !strings.Contains(info, "vncuser") || !strings.Contains(info, "SHA256:") {
		t.Fatal("incomplete connection information")
	}
	click(idSectionAccess)
	click(idAccessPassword)
	password, err := svncpassword.Read(filepath.Join(root, svncpassword.Filename))
	if err != nil || !bytes.Equal([]byte(readInstalledClipboard(t)), password) || strings.Contains(info, string(password)) {
		t.Fatal("unexpected copied connection credentials")
	}
	clear(password)
	if err := setWindowsClipboard(hwnd, ""); err != nil {
		t.Fatal(err)
	}
	// Capture only the management window; credentials remain masked in this image.
	if name := os.Getenv("JUMPVNC_PANEL_SCREENSHOT"); name != "" {
		writeInstalledPanelScreenshot(t, hwnd, name)
	}
	click(idFoldBase + idSectionFiles)
	expectInView(idRootInput)
	rootInput, outer := control(idRootInput), bounds("GetWindowRect", hwnd).Size()
	browseGap := control(idRootBrowse).Min.X - rootInput.Max.X
	// Resize the real frame so Windows delivers WM_SIZE with the new client area.
	if ok, _, err := setWindowPos.Call(hwnd, 0, 0, 0, uintptr(outer.X+64), uintptr(outer.Y+48), 0x16); ok == 0 {
		t.Fatal(err)
	}
	enlarged := clientSize()
	delta := enlarged.Sub(initial)
	if got := control(idRootInput); delta.X <= 0 || delta.Y <= 0 || got.Max.X <= rootInput.Max.X ||
		browseGap <= 0 || got.Max.X+browseGap != control(idRootBrowse).Min.X {
		t.Fatalf("resize: client %v -> %v, root input %v -> %v", initial, enlarged, rootInput, got)
	}
	click(idFoldBase + idSectionConfirm)
	if got, want := control(idSessionMode).Max.X, control(idConfirmMode).Max.X; got != want {
		t.Fatalf("shared desktop selector right edge = %d, want %d", got, want)
	}
	if got, want := control(idMonitorMode).Max.X, control(idConfirmMode).Max.X; got != want {
		t.Fatalf("shared monitor selector right edge = %d, want %d", got, want)
	}
	if control(idMonitorMode).Min.X != control(idSessionMode).Min.X {
		t.Fatal("screen selector shifted after resize")
	}
	click(menuConnections)
	expectVisible(idRemoteList, true)
	expectVisible(idRootInput, false)
	if got := control(idRemoteList).Size(); got.Y-list.Y != delta.Y {
		t.Fatalf("connection list did not grow after switching pages: %v -> %v", list, got)
	}
	for _, cmd := range []uintptr{0xf030, 0xf120} { // SC_MAXIMIZE, SC_RESTORE
		if ok, _, err := user32.NewProc("SendMessageTimeoutW").Call(hwnd, 0x0112, cmd, 0, 2, 5000, 0); ok == 0 {
			t.Fatalf("WM_SYSCOMMAND %#x: %v", cmd, err)
		}
		if zoomed, _, _ := user32.NewProc("IsZoomed").Call(hwnd); (zoomed != 0) != (cmd == 0xf030) {
			t.Fatalf("unexpected maximize state after command %#x", cmd)
		}
		if got := control(idRemoteList).Size(); got.Y-list.Y != clientSize().Y-initial.Y {
			t.Fatalf("connection list height out of sync after command %#x: %v", cmd, got)
		}
	}
	if got := clientSize(); got != enlarged {
		t.Fatalf("restored client area = %v, want %v", got, enlarged)
	}
}

func installedControl(hwnd, id uintptr) uintptr {
	get := user32.NewProc("GetDlgItem")
	control, _, _ := get.Call(hwnd, id)
	if control == 0 {
		viewport, _, _ := get.Call(hwnd, idSettingsViewport)
		if viewport != 0 {
			sheet, _, _ := get.Call(viewport, idSettingsSheet)
			if id == idSettingsSheet {
				return sheet
			}
			control, _, _ = get.Call(sheet, id)
		}
	}
	return control
}

func readInstalledClipboard(t *testing.T) string {
	t.Helper()
	if err := openPanelClipboard(0); err != nil {
		t.Fatal(err)
	}
	defer user32.NewProc("CloseClipboard").Call()
	handle, _, err := user32.NewProc("GetClipboardData").Call(13)
	if handle == 0 {
		t.Fatal(err)
	}
	pointer, _, err := kernel32.NewProc("GlobalLock").Call(handle)
	if pointer == 0 {
		t.Fatal(err)
	}
	defer kernel32.NewProc("GlobalUnlock").Call(handle)
	size, _, err := kernel32.NewProc("GlobalSize").Call(handle)
	if size < 2 || size > 1<<20 || size%2 != 0 {
		t.Fatalf("invalid clipboard buffer size: %d (%v)", size, err)
	}
	content := make([]uint16, size/2)
	defer clear(content)
	if err := windows.ReadProcessMemory(windows.CurrentProcess(), pointer, (*byte)(unsafe.Pointer(&content[0])), size, nil); err != nil {
		t.Fatal(err)
	}
	return windows.UTF16ToString(content)
}

func writeInstalledPanelScreenshot(t *testing.T, hwnd uintptr, name string) {
	t.Helper()
	// Flush queued paints for owner-drawn children before capturing the window.
	user32.NewProc("RedrawWindow").Call(hwnd, 0, 0, 0x185) // INVALIDATE | ERASE | ALLCHILDREN | UPDATENOW
	var rect struct{ left, top, right, bottom int32 }
	if ok, _, err := user32.NewProc("GetWindowRect").Call(hwnd, uintptr(unsafe.Pointer(&rect))); ok == 0 {
		t.Fatal(err)
	}
	width, height := int(rect.right-rect.left), int(rect.bottom-rect.top)
	dc, _, _ := user32.NewProc("GetDC").Call(hwnd)
	defer user32.NewProc("ReleaseDC").Call(hwnd, dc)
	memory, _, _ := gdi32.NewProc("CreateCompatibleDC").Call(dc)
	defer gdi32.NewProc("DeleteDC").Call(memory)
	info := struct {
		size                   uint32
		width, height          int32
		planes, depth          uint16
		compression, imageSize uint32
		x, y                   int32
		used, important        uint32
	}{size: 40, width: int32(width), height: -int32(height), planes: 1, depth: 32}
	var pixels uintptr
	bitmap, _, err := gdi32.NewProc("CreateDIBSection").Call(dc, uintptr(unsafe.Pointer(&info)), 0, uintptr(unsafe.Pointer(&pixels)), 0, 0)
	if bitmap == 0 || pixels == 0 {
		t.Fatal(err)
	}
	defer gdi32.NewProc("DeleteObject").Call(bitmap)
	previous, _, _ := gdi32.NewProc("SelectObject").Call(memory, bitmap)
	defer gdi32.NewProc("SelectObject").Call(memory, previous)
	if ok, _, err := user32.NewProc("PrintWindow").Call(hwnd, memory, 2); ok == 0 {
		t.Fatal(err)
	}
	data := make([]byte, width*height*4)
	if err := windows.ReadProcessMemory(windows.CurrentProcess(), pixels, &data[0], uintptr(len(data)), nil); err != nil {
		t.Fatal(err)
	}
	picture := image.NewNRGBA(image.Rect(0, 0, width, height))
	for offset := 0; offset < len(data); offset += 4 {
		picture.Pix[offset], picture.Pix[offset+1], picture.Pix[offset+2], picture.Pix[offset+3] = data[offset+2], data[offset+1], data[offset], 255
	}
	file, err := os.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := png.Encode(file, picture); err != nil {
		t.Fatal(err)
	}
}

func installedControlText(control uintptr) string {
	length, _, _ := sendMessage.Call(control, 0x000e, 0, 0)
	buffer := make([]uint16, length+1)
	sendMessage.Call(control, 0x000d, uintptr(len(buffer)), uintptr(unsafe.Pointer(&buffer[0])))
	return windows.UTF16ToString(buffer)
}
