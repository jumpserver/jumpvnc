package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/jumpserver/jumpvnc/internal/config"
)

var (
	kernel32            = windows.NewLazySystemDLL("kernel32.dll")
	ole32               = windows.NewLazySystemDLL("ole32.dll")
	getWindowText       = user32.NewProc("GetWindowTextW")
	getWindowTextLength = user32.NewProc("GetWindowTextLengthW")
	replaceFile         = kernel32.NewProc("ReplaceFileW")
	browseForFolder     = shell32.NewProc("SHBrowseForFolderW")
	getFolderPath       = shell32.NewProc("SHGetPathFromIDListEx")
	oleInitialize       = ole32.NewProc("OleInitialize")
	oleUninitialize     = ole32.NewProc("OleUninitialize")
	freeShellItem       = ole32.NewProc("CoTaskMemFree")
)

func (t *windowsTray) refreshPanelSettings(keepDraft bool) {
	if !t.canConfigure() {
		return
	}
	p := &t.panel
	if keepDraft && (len(p.layout.directory.modified) != 0 || p.rootEnabled && p.selectedSSH() != p.savedSSH) {
		return
	}
	p.loadingSettings = true
	defer func() {
		p.loadingSettings = false
		t.updateSettingsSave()
	}()
	cfg, err := config.ReadSettings(t.configPath)
	t.refreshClipboardSettings(cfg, err)
	t.refreshWatermarkSettings(cfg, err)
	p.savedSSH = sshSelection{listen: cfg.SSH.Listen, user: cfg.SSH.User}
	p.sshUserLocked = cfg.SSH.PasswordFile != ""
	if err != nil {
		t.setPanelPasswordFile("")
		p.rootEnabled = false
		setControlText(p.fingerprint, "无法读取配置文件")
		setControlText(p.sshListenInput, "")
		setControlText(p.sshUserInput, "")
		setControlText(p.rootLabel, "根目录")
		hint := "请打开 YAML 配置检查文件内容。"
		setControlText(p.rootHint, hint)
		if p.confirmMode != 0 {
			p.monitorSupported = false
			sendMessage.Call(p.monitorMode, cbSetCurSel, ^uintptr(0), 0)
			setControlText(p.monitorHint, "无法读取配置文件，请检查 YAML 配置。")
			setControlText(p.sessionHint, "")
			setControlText(p.confirmHint, "")
			setControlText(p.confirmWaitHint, "")
			setControlEnabled(p.confirmSeconds, false)
			user32.NewProc("InvalidateRect").Call(p.window, 0, 1)
		}
		setControlText(p.passwordHint, hint)
	} else {
		t.setPanelPasswordFile(connectionPasswordFile(t.configPath, cfg))
		setControlText(p.sshListenInput, cfg.SSH.Listen)
		setControlText(p.sshUserInput, cfg.SSH.User)
		t.refreshPanelHostKey(cfg)
		p.rootEnabled = true
		if p.confirmMode != 0 {
			sendMessage.Call(p.sessionMode, cbSetCurSel, map[bool]uintptr{true: 1}[cfg.VNC.ConnectToRDPSession], 0)
			p.monitorSupported = cfg.SSH.AllowVNC && cfg.VNC.Engine == "libvncserver"
			sendMessage.Call(p.monitorMode, cbSetCurSel, map[bool]uintptr{true: 1}[cfg.VNC.ShareAllMonitors], 0)
			sendMessage.Call(p.confirmMode, cbSetCurSel, map[string]uintptr{"always": 1, "interactive": 2}[cfg.VNC.Confirmation], 0)
			sendMessage.Call(p.confirmSeconds, cbSetCurSel, map[int]uintptr{15: 0, 30: 1, 60: 2}[cfg.VNC.ConfirmationSeconds()], 0)
			p.savedConnection = p.selectedConnection()
			t.updateConnectionSettings()
		}
		p.savedMode = cfg.SFTP.Mode
		sendMessage.Call(p.sftpMode, cbSetCurSel, uintptr(sftpModeIndex(cfg.SFTP.Mode)), 0)
		p.savedRoot = cfg.SFTP.Root
		if p.savedRoot == "" && t.registration == nil {
			p.savedRoot = "~"
		}
		setControlText(p.rootInput, p.savedRoot)
		setControlText(p.rootHint, "")
	}
	if p.confirmMode != 0 {
		setControlEnabled(p.sessionMode, err == nil)
		setControlEnabled(p.monitorMode, p.monitorSupported)
		setControlEnabled(p.confirmMode, err == nil)
	}
	p.refreshAccess(cfg, err)
	setControlEnabled(p.rootInput, p.rootEnabled)
	setControlEnabled(p.rootBrowse, p.rootEnabled)
	for _, control := range []uintptr{p.sshListenInput, p.connectionCopy, p.sftpMode} {
		setControlEnabled(control, err == nil)
	}
	setControlEnabled(p.sshUserInput, err == nil && !p.sshUserLocked)
	t.updateSSHSave()
}

func sftpModeLabel(mode string) string {
	switch mode {
	case "read_write":
		return "读写"
	case "read_only":
		return "只读"
	case "write_only":
		return "只写"
	default:
		return "关闭"
	}
}

func setControlText(control uintptr, value string) {
	text := windows.StringToUTF16Ptr(strings.ReplaceAll(value, "\x00", `\0`))
	setWindowText.Call(control, uintptr(unsafe.Pointer(text)))
}

func controlText(control uintptr) string {
	length, _, _ := getWindowTextLength.Call(control)
	buffer := make([]uint16, length+1)
	getWindowText.Call(control, uintptr(unsafe.Pointer(&buffer[0])), uintptr(len(buffer)))
	return windows.UTF16ToString(buffer)
}

var sftpModes = []string{"disabled", "read_write", "read_only", "write_only"}

func sftpModeIndex(mode string) int {
	for i, value := range sftpModes {
		if mode == value {
			return i
		}
	}
	return 0
}

func (p *managementWindow) selectedSFTPMode() string {
	index, _, _ := sendMessage.Call(p.sftpMode, cbGetCurSel, 0, 0)
	if index >= uintptr(len(sftpModes)) {
		return "disabled"
	}
	return sftpModes[index]
}

func writeSFTPRoot(name, root string) error {
	return updateProtectedFile(name, func(original []byte) ([]byte, error) {
		return config.WithSFTPRoot(name, original, root)
	})
}

func updateProtectedFile(name string, edit func([]byte) ([]byte, error)) error {
	target, err := filepath.EvalSymlinks(name)
	if err != nil {
		return err
	}
	info, err := os.Stat(target)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("必须使用普通文件")
	}
	original, err := os.ReadFile(target)
	if err != nil {
		return err
	}
	defer clear(original)
	updated, err := edit(original)
	if err != nil {
		return err
	}
	defer clear(updated)
	if bytes.Equal(original, updated) {
		return nil
	}
	security, err := windows.GetNamedSecurityInfo(target, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
	if err != nil {
		return err
	}
	acl, _, err := security.DACL()
	if err != nil {
		return err
	}
	stage, err := os.CreateTemp(filepath.Dir(target), ".jumpvnc-config-*")
	if err != nil {
		return err
	}
	defer os.Remove(stage.Name())
	defer stage.Close()
	// The original may have a more restrictive ACL than the containing directory.
	if err := windows.SetNamedSecurityInfo(stage.Name(), windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION, nil, nil, acl, nil); err != nil {
		return err
	}
	if _, err := stage.Write(updated); err != nil {
		return err
	}
	if err := stage.Sync(); err != nil {
		return err
	}
	if err := stage.Close(); err != nil {
		return err
	}
	currentTarget, err := filepath.EvalSymlinks(name)
	if err != nil {
		return err
	}
	current, err := os.ReadFile(currentTarget)
	if err != nil {
		return err
	}
	defer clear(current)
	if !strings.EqualFold(target, currentTarget) || !bytes.Equal(original, current) {
		return errors.New("文件已被其他程序修改，请重新打开管理窗口后再保存")
	}
	return replaceConfiguration(target, stage.Name())
}

func windowsRunUser() string {
	buffer := make([]uint16, 256)
	size := uint32(len(buffer))
	err := windows.GetUserNameEx(windows.NameSamCompatible, &buffer[0], &size)
	if errors.Is(err, windows.ERROR_MORE_DATA) && size > uint32(len(buffer)) {
		buffer = make([]uint16, size)
		err = windows.GetUserNameEx(windows.NameSamCompatible, &buffer[0], &size)
	}
	if err != nil {
		return "无法读取"
	}
	return windows.UTF16ToString(buffer)
}

func replaceConfiguration(target, staged string) error {
	backup := staged + ".bak"
	to, err := windows.UTF16PtrFromString(windowsFilePath(target))
	if err != nil {
		return err
	}
	from, err := windows.UTF16PtrFromString(windowsFilePath(staged))
	if err != nil {
		return err
	}
	previous, err := windows.UTF16PtrFromString(windowsFilePath(backup))
	if err != nil {
		return err
	}
	if ok, _, err := replaceFile.Call(uintptr(unsafe.Pointer(to)), uintptr(unsafe.Pointer(from)), uintptr(unsafe.Pointer(previous)), 0, 0, 0); ok == 0 {
		if errors.Is(err, windows.ERROR_UNABLE_TO_MOVE_REPLACEMENT_2) {
			if restoreErr := windows.MoveFile(previous, to); restoreErr != nil {
				return fmt.Errorf("保存失败，原文件备份位于 %s: %w", backup, err)
			}
		}
		return err
	}
	_ = os.Remove(backup)
	return nil
}

func windowsFilePath(path string) string {
	if strings.HasPrefix(path, `\\?\`) {
		return path
	}
	if strings.HasPrefix(path, `\\`) {
		return `\\?\UNC\` + path[2:]
	}
	return `\\?\` + path
}

func (t *windowsTray) browsePanelRoot() {
	if status, _, _ := oleInitialize.Call(0); int32(status) < 0 {
		showTrayError(t.panel.window, "无法打开目录选择窗口", fmt.Errorf("OleInitialize: 0x%08x", uint32(status)))
		return
	}
	defer oleUninitialize.Call()
	var name [windows.MAX_PATH]uint16
	info := struct {
		window, root       uintptr
		displayName, title *uint16
		flags              uint32
		callback, param    uintptr
		image              int32
	}{
		window: t.panel.window, displayName: &name[0],
		title: windows.StringToUTF16Ptr("选择 SFTP 根目录"), flags: 0x51, // BIF_RETURNONLYFSDIRS | BIF_USENEWUI
	}
	item, _, _ := browseForFolder.Call(uintptr(unsafe.Pointer(&info)))
	if item == 0 {
		return
	}
	defer freeShellItem.Call(item)
	var path [32768]uint16
	ok, _, _ := getFolderPath.Call(item, uintptr(unsafe.Pointer(&path[0])), uintptr(len(path)), 0)
	if ok == 0 {
		showTrayError(t.panel.window, "无法选择该目录", errors.New("请选择具体的文件系统目录"))
		return
	}
	setControlText(t.panel.rootInput, windows.UTF16ToString(path[:]))
}

func (p *managementWindow) selectedConnection() connectionSelection {
	monitor, _, _ := sendMessage.Call(p.monitorMode, cbGetCurSel, 0, 0)
	session, _, _ := sendMessage.Call(p.sessionMode, cbGetCurSel, 0, 0)
	mode, _, _ := sendMessage.Call(p.confirmMode, cbGetCurSel, 0, 0)
	wait, _, _ := sendMessage.Call(p.confirmSeconds, cbGetCurSel, 0, 0)
	return connectionSelection{monitor: monitor, session: session, mode: mode, wait: wait}
}

func (t *windowsTray) updateConnectionSettings() {
	p := &t.panel
	next := p.selectedConnection()
	hint := ""
	if !p.monitorSupported {
		hint = "仅内置桌面服务支持此设置。"
	} else if next.monitor == 1 {
		hint = "之后接入的屏幕也会共享。"
	}
	setControlText(p.monitorHint, hint)
	if next.session == 1 {
		setControlText(p.sessionHint, "优先共享 Windows 列出的最后一个活动远程桌面，否则共享本机桌面。\r\n所有获准连接都可访问所选桌面，包括管理员桌面。")
	} else {
		setControlText(p.sessionHint, "始终共享本机桌面，不切换到远程桌面。")
	}
	hints := []string{
		"通过身份验证后可直接连接，无需桌面用户确认。",
		"每次连接都需桌面用户确认。锁屏或未登录时拒绝连接。",
		"桌面解锁时需用户确认。锁屏或未登录时可直接连接。",
	}
	if i := next.mode; i < uintptr(len(hints)) {
		setControlText(p.confirmHint, hints[i])
		waitHint := "超过等待时间未响应，自动拒绝本次连接。"
		if i == 0 {
			waitHint = "仅在需要用户确认时生效。"
			sendMessage.Call(p.confirmSeconds, cbSetCurSel, p.savedConnection.wait, 0)
		}
		setControlText(p.confirmWaitHint, waitHint)
		setControlEnabled(p.confirmSeconds, i != 0)
	}
	t.updateSettingsSave()
	if p.layout.shows(idSectionConfirm) {
		p.invalidateSettings()
	}
}
