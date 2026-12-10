package main

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	wmSetFont         = 0x0030
	wmActivate        = 0x0006
	wmCommand         = 0x0111
	wsCaption         = 0x00c00000
	wsSysMenu         = 0x00080000
	wsMinimizeBox     = 0x00020000
	wsClipChildren    = 0x02000000
	wsChild           = 0x40000000
	wsVisible         = 0x10000000
	wsTabStop         = 0x00010000
	wsExClientEdge    = 0x00000200
	esAutoHScroll     = 0x0080
	esReadOnly        = 0x0800
	esPassword        = 0x0020
	ssNoPrefix        = 0x0080
	idcArrow          = 32512
	idCancel          = 2
	idPanelStatus     = 1000
	idPanelConfig     = 1001
	idPanelSSH        = 1002
	idPanelVNC        = 1003
	idRootInput       = 1005
	idRootBrowse      = 1006
	idRootSave        = 1007
	idRootHint        = 1008
	idPanelSSHUser    = 1009
	idPanelRunUser    = 1010
	idPasswordCurrent = 1011
	idPasswordShow    = 1012
	idPasswordInput   = 1013
	idPasswordSave    = 1014
	idPasswordHint    = 1015
	idSSHListenInput  = 1016
	idSSHUserInput    = 1017
	idSSHSave         = 1018
	idAuthorizedKeys  = 1019
	idKeysSave        = 1020
	idKeyCopy         = 1021
	idPublicCopy      = 1022
	idConnectionCopy  = 1023
	idSFTPMode        = 1024
	idServerVersion   = 1025
	idAccessCopy      = 1026
	idAccessPassword  = 1027
	esMultiline       = 0x0004
	esWantReturn      = 0x1000
	wsVScroll         = 0x00200000
	cbsDropDownList   = 0x0003
	cbAddString       = 0x0143
	cbGetCurSel       = 0x0147
	cbSetCurSel       = 0x014e
	enChange          = 0x0300
	swHide            = 0
	swRestore         = 9
	cwUseDefault      = 0x80000000
	managementWidth   = 760
	managementHeight  = 454
)

var (
	gdi32              = windows.NewLazySystemDLL("gdi32.dll")
	getStockObject     = gdi32.NewProc("GetStockObject")
	adjustWindowRectEx = user32.NewProc("AdjustWindowRectEx")
	loadCursor         = user32.NewProc("LoadCursorW")
	showWindow         = user32.NewProc("ShowWindow")
	isWindowVisible    = user32.NewProc("IsWindowVisible")
	enableWindow       = user32.NewProc("EnableWindow")
	setWindowText      = user32.NewProc("SetWindowTextW")
	sendMessage        = user32.NewProc("SendMessageW")
	translateMessage   = user32.NewProc("TranslateMessage")
	isDialogMessage    = user32.NewProc("IsDialogMessageW")
)

type managementWindow struct {
	window, status, start, stop, restart, lastError                             uintptr
	admin, configEdit, version                                                  uintptr
	sshListenInput, sshUserInput, sshSave, fingerprint                          uintptr
	authorizedKeys, keysSave, keyCopy, publicCopy, keysHint                     uintptr
	accessInfo, accessUser, accessCopy, accessPassword, accessGrant, accessHint uintptr
	connectionCopy, sshHint, sftpMode                                           uintptr
	authorizedFile, savedMode                                                   string
	rootLabel, rootInput, rootBrowse, rootSave, rootHint                        uintptr
	passwordCurrent, passwordShow, passwordInput                                uintptr
	passwordSave, passwordHint                                                  uintptr
	savedRoot                                                                   string
	passwordFile                                                                string
	rootEnabled                                                                 bool
	passwordRevealed                                                            bool
	classRegistered                                                             bool
	layout                                                                      panelLayout
	remote                                                                      remotePage
}

func (t *windowsTray) openPanel() {
	if t.panel.window == 0 {
		if err := t.createPanel(); err != nil {
			showTrayError(t.window, "无法打开管理窗口", err)
			return
		}
	}
	t.service.update()
	t.updatePanel()
	t.refreshPanelSettings(true)
	t.showConnections(true)
	showWindow.Call(t.panel.window, swRestore)
	// The launcher can override the process's first ShowWindow call with SW_HIDE.
	if visible, _, _ := isWindowVisible.Call(t.panel.window); visible == 0 {
		showWindow.Call(t.panel.window, swRestore)
	}
	setForegroundWindow.Call(t.panel.window)
}

func (t *windowsTray) createPanel() error {
	className := windows.StringToUTF16Ptr("JumpVNC.Server.Management")
	if !t.panel.classRegistered {
		cursor, _, _ := loadCursor.Call(0, idcArrow)
		class := windowClass{
			instance: t.instance, className: className, callback: windows.NewCallback(t.panelProc),
			cursor: cursor, icon: t.icon, smallIcon: t.icon,
		}
		class.size = uint32(unsafe.Sizeof(class))
		if atom, _, err := registerClass.Call(uintptr(unsafe.Pointer(&class))); atom == 0 {
			return fmt.Errorf("register management window class: %w", err)
		}
		t.panel.classRegistered = true
	}
	const style = wsCaption | wsSysMenu | wsMinimizeBox | wsClipChildren
	rect := struct{ left, top, right, bottom int32 }{right: managementWidth, bottom: managementHeight}
	if ok, _, err := adjustWindowRectEx.Call(uintptr(unsafe.Pointer(&rect)), style, 0, 0); ok == 0 {
		return fmt.Errorf("size management window: %w", err)
	}
	title := windows.StringToUTF16Ptr(productName)
	hwnd, _, err := createWindow.Call(0, uintptr(unsafe.Pointer(className)), uintptr(unsafe.Pointer(title)), style,
		cwUseDefault, cwUseDefault, uintptr(rect.right-rect.left), uintptr(rect.bottom-rect.top), 0, 0, t.instance, 0)
	if hwnd == 0 {
		return fmt.Errorf("create management window: %w", err)
	}

	t.panel.window = hwnd
	if err := t.createPanelControls(); err != nil {
		destroyWindow.Call(hwnd)
		t.panel.window = 0
		return err
	}
	for _, label := range []string{"关闭", "读写", "只读", "只写"} {
		text := windows.StringToUTF16Ptr(label)
		sendMessage.Call(t.panel.sftpMode, cbAddString, 0, uintptr(unsafe.Pointer(text)))
	}
	sendMessage.Call(t.panel.authorizedKeys, 0x00c5, 1<<20, 0) // EM_SETLIMITTEXT
	return nil
}

func (t *windowsTray) updatePanel() {
	if t.panel.window == 0 {
		return
	}
	setControlText(t.panel.status, "服务 · "+t.status())
	setControlEnabled(t.panel.start, t.canConfigure() && t.service.canStart())
	setControlEnabled(t.panel.stop, t.canConfigure() && t.service.canStop())
	setControlEnabled(t.panel.restart, t.canConfigure() && t.service.canStop())
	setControlEnabled(t.panel.lastError, t.service.currentError() != nil || (t.registration != nil && t.canConfigure()))
	setControlEnabled(t.panel.configEdit, t.canConfigure())
	canApply := t.canApplyPanelSettings()
	setControlEnabled(t.panel.sshSave, canApply && t.panel.rootEnabled)
	setControlEnabled(t.panel.keysSave, canApply && t.panel.rootEnabled)
	if canApply {
		t.panel.updateRootSave()
		t.panel.updatePasswordSave()
	} else {
		setControlEnabled(t.panel.rootSave, false)
		setControlEnabled(t.panel.passwordSave, false)
	}
	if t.registration == nil || t.canConfigure() {
		showWindow.Call(t.panel.admin, swHide)
	}
	if t.registration != nil && t.service.currentError() == nil {
		setControlText(t.panel.lastError, "查看日志")
	} else {
		setControlText(t.panel.lastError, "查看错误")
	}
}

func setControlEnabled(control uintptr, enabled bool) {
	var value uintptr
	if enabled {
		value = 1
	}
	enableWindow.Call(control, value)
}

func (t *windowsTray) panelProc(hwnd uintptr, message uint32, wParam, lParam uintptr) uintptr {
	switch message {
	case wmTimer:
		if wParam == remoteTimer && t.panel.remote.visible {
			t.refreshRemote(nil)
			return 0
		}
	case 0x0014: // WM_ERASEBKGND
		t.panel.paintBackground(wParam)
		return 1
	case 0x0138, 0x0134: // WM_CTLCOLORSTATIC, WM_CTLCOLORLISTBOX
		return t.panel.controlBrush(wParam, lParam)
	case 0x002b: // WM_DRAWITEM
		// Windows owns the DRAWITEMSTRUCT for the duration of this callback.
		var item panelDrawItem
		err := windows.ReadProcessMemory(windows.CurrentProcess(), lParam, (*byte)(unsafe.Pointer(&item)), unsafe.Sizeof(item), nil)
		if err == nil && t.panel.drawItem(&item) {
			return 1
		}
	case 0x0002: // WM_DESTROY
		t.panel.layout.dispose()
	case wmClose:
		t.closePanel()
		return 0
	case wmActivate:
		if t.panel.window == hwnd && uint16(wParam) == 0 && t.panel.passwordRevealed {
			t.panel.hidePassword()
		}
	case wmCommand:
		if t.panel.window != hwnd || t.closing {
			return 0
		}
		command, notification := uintptr(uint16(wParam)), uint16(wParam>>16)
		if command == idRootInput && notification == enChange {
			t.panel.updateRootSave()
			return 0
		}
		if command == idPasswordInput && notification == enChange {
			t.panel.updatePasswordSave()
			return 0
		}
		if command == idSFTPMode && notification == 1 {
			t.panel.updateRootSave()
			return 0
		}
		if t.panel.remote.visible && command == idRemoteList && notification == 1 {
			t.updateRemoteSelection()
			return 0
		}
		if notification != 0 {
			return 0
		}
		switch command {
		case menuConnections:
			t.showConnections(true)
		case idRemoteBack:
			t.showConnections(false)
		case idSectionService, idSectionSSH, idSectionKeys, idSectionPassword, idSectionFiles, idSectionAccess, idSectionAdvanced:
			if !t.panel.remote.visible {
				t.setPanelPage(command)
			}
		case idRemoteDisconnect, idRemoteAll:
			if t.panel.remote.visible {
				t.disconnectRemote(command == idRemoteAll)
			}
		case idCancel:
			t.closePanel()
		case idRootBrowse:
			if t.panel.rootEnabled {
				t.browsePanelRoot()
			}
		case idSSHSave:
			t.savePanelSSH()
		case idKeysSave:
			t.savePanelKeys()
		case idKeyCopy, idPublicCopy, idConnectionCopy, idAccessCopy, idAccessPassword:
			t.copyPanelSettings(command)
		case idRootSave:
			t.savePanelRoot()
		case idPasswordShow:
			t.togglePanelPassword()
		case idPasswordSave:
			t.savePanelPassword()
		case menuStart, menuStop, menuRestart, menuConfig, menuError, menuAdmin:
			if lParam != 0 {
				t.handleCommand(command, hwnd)
			}
		}
		return 0
	}
	result, _, _ := defWindowProc.Call(hwnd, uintptr(message), wParam, lParam)
	return result
}

func (t *windowsTray) backendRunUser() string {
	if t.registration != nil {
		return t.registration.runUser + "（系统服务）"
	}
	return windowsRunUser()
}
