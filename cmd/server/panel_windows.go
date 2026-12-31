package main

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	wmSetFont          = 0x0030
	wmActivate         = 0x0006
	wmCommand          = 0x0111
	wsCaption          = 0x00c00000
	wsSysMenu          = 0x00080000
	wsThickFrame       = 0x00040000
	wsMinimizeBox      = 0x00020000
	wsMaximizeBox      = 0x00010000
	wsClipChildren     = 0x02000000
	wsChild            = 0x40000000
	wsVisible          = 0x10000000
	wsTabStop          = 0x00010000
	wsExClientEdge     = 0x00000200
	esAutoHScroll      = 0x0080
	esReadOnly         = 0x0800
	esPassword         = 0x0020
	ssNoPrefix         = 0x0080
	idcArrow           = 32512
	idCancel           = 2
	idPanelStatus      = 1000
	idPanelConfig      = 1001
	idPanelSSH         = 1002
	idPanelVNC         = 1003
	idRootInput        = 1005
	idRootBrowse       = 1006
	idSettingsSave     = 1007
	idRootHint         = 1008
	idPanelSSHUser     = 1009
	idPanelRunUser     = 1010
	idPasswordCurrent  = 1011
	idPasswordShow     = 1012
	idPasswordInput    = 1013
	idPasswordSave     = 1014
	idPasswordHint     = 1015
	idSSHListenInput   = 1016
	idSSHUserInput     = 1017
	idSSHSave          = 1018
	idConnectionCopy   = 1023
	idSFTPMode         = 1024
	idServerVersion    = 1025
	idAccessPassword   = 1027
	idUpdateVersion    = 1028
	idCheckUpdate      = 1029
	idAutomaticUpdate  = 1030
	idUpdateStatus     = 1031
	idUpdateNotes      = 1032
	idReleaseVersion   = 1033
	idAccessAddress    = 1034
	idAccessProtocol   = 1035
	idAccessPort       = 1036
	idAccessUser       = 1037
	idAccessChoices    = 1038
	idSettingsViewport = 1039
	idSettingsSheet    = 1040
	esMultiline        = 0x0004
	esWantReturn       = 0x1000
	wsVScroll          = 0x00200000
	cbsDropDownList    = 0x0003
	cbAddString        = 0x0143
	cbGetCurSel        = 0x0147
	cbSetCurSel        = 0x014e
	cbnSelChange       = 1
	cbnEditChange      = 5
	enChange           = 0x0300
	swHide             = 0
	swRestore          = 9
	cwUseDefault       = 0x80000000
	managementWidth    = 760
	managementHeight   = 454
)

var (
	gdi32              = windows.NewLazySystemDLL("gdi32.dll")
	getStockObject     = gdi32.NewProc("GetStockObject")
	adjustWindowRectEx = user32.NewProc("AdjustWindowRectEx")
	loadCursor         = user32.NewProc("LoadCursorW")
	showWindow         = user32.NewProc("ShowWindow")
	setWindowPos       = user32.NewProc("SetWindowPos")
	isWindowVisible    = user32.NewProc("IsWindowVisible")
	enableWindow       = user32.NewProc("EnableWindow")
	setWindowText      = user32.NewProc("SetWindowTextW")
	sendMessage        = user32.NewProc("SendMessageW")
	translateMessage   = user32.NewProc("TranslateMessage")
	isDialogMessage    = user32.NewProc("IsDialogMessageW")
)

type managementWindow struct {
	minTrack                                                 [2]int32
	settingsSave, settingsSummary, settingsNotice            uintptr
	loadingSettings                                          bool
	sessionMode, sessionHint                                 uintptr
	monitorMode, monitorHint                                 uintptr
	monitorSupported                                         bool
	savedConnection                                          connectionSelection
	confirmMode, confirmSeconds, confirmHint                 uintptr
	confirmWaitHint                                          uintptr
	window, status, start, stop, restart, lastError, version uintptr
	statusDot                                                uintptr
	sshListenInput, sshUserInput, sshSave, fingerprint       uintptr
	savedSSH                                                 sshSelection
	sshUserLocked                                            bool
	access                                                   accessPage
	connectionCopy, sshHint, sshNotice, sftpMode             uintptr
	savedMode                                                string
	rootLabel, rootInput, rootBrowse, rootHint               uintptr
	passwordCurrent, passwordShow, passwordInput             uintptr
	passwordSave, passwordHint                               uintptr
	savedRoot                                                string
	passwordFile                                             string
	rootEnabled                                              bool
	passwordRevealed                                         bool
	classRegistered                                          bool
	layout                                                   panelLayout
	clipboard                                                clipboardPage
	watermark                                                watermarkPage
	remote                                                   remotePage
	about                                                    aboutPage
}

func (t *windowsTray) openPanel() {
	t.openPanelPage(false)
}

func (t *windowsTray) openPanelPage(about bool) {
	if t.panel.window == 0 {
		if err := t.createPanel(); err != nil {
			showTrayError(t.window, "无法打开管理窗口", err)
			return
		}
	}
	t.service.update()
	t.updatePanel()
	if about {
		t.showAbout()
	} else {
		t.refreshPanelSettings(true)
		t.showConnections(true)
		t.refreshAbout()
	}
	showServerWindow(t.panel.window)
}

func showServerWindow(hwnd uintptr) {
	cmd := uintptr(windows.SW_SHOW)
	if minimized, _, _ := user32.NewProc("IsIconic").Call(hwnd); minimized != 0 {
		cmd = swRestore
	}
	showWindow.Call(hwnd, cmd)
	// The launcher can override the process's first ShowWindow call with SW_HIDE.
	if visible, _, _ := isWindowVisible.Call(hwnd); visible == 0 {
		showWindow.Call(hwnd, cmd)
	}
	setForegroundWindow.Call(hwnd)
}

func (t *windowsTray) createPanel() error {
	className := windows.StringToUTF16Ptr("JumpVNC.Server.Management")
	if !t.panel.classRegistered {
		cursor, _, _ := loadCursor.Call(0, idcArrow)
		class := windowClass{
			style:    0x0003, // CS_HREDRAW | CS_VREDRAW
			instance: t.instance, className: className, callback: windows.NewCallback(t.panelProc),
			cursor: cursor, icon: t.icon, smallIcon: t.icon,
		}
		class.size = uint32(unsafe.Sizeof(class))
		if atom, _, err := registerClass.Call(uintptr(unsafe.Pointer(&class))); atom == 0 {
			return fmt.Errorf("register management window class: %w", err)
		}
		t.panel.classRegistered = true
	}
	const style = wsCaption | wsSysMenu | wsThickFrame | wsMinimizeBox | wsMaximizeBox | wsClipChildren
	rect := panelRect{Right: managementWidth, Bottom: managementHeight}
	// Match the frame to the controls' 96-DPI logical coordinates at any display scale.
	var ok uintptr
	var err error
	if adjust := user32.NewProc("AdjustWindowRectExForDpi"); adjust.Find() == nil {
		ok, _, err = adjust.Call(uintptr(unsafe.Pointer(&rect)), style, 0, 0, 96)
	} else {
		ok, _, err = adjustWindowRectEx.Call(uintptr(unsafe.Pointer(&rect)), style, 0, 0)
	}
	if ok == 0 {
		return fmt.Errorf("size management window: %w", err)
	}
	// CreateWindowEx already asks for the minimum outer size during creation.
	width, height := rect.Right-rect.Left, rect.Bottom-rect.Top
	t.panel.minTrack = [2]int32{width, height}
	width += 1080 - managementWidth
	height += 650 - managementHeight
	var work panelRect
	if ok, _, _ := user32.NewProc("SystemParametersInfoW").Call(0x30, 0, uintptr(unsafe.Pointer(&work)), 0); ok != 0 { // SPI_GETWORKAREA
		width = max(t.panel.minTrack[0], min(width, work.Right-work.Left))
		height = max(t.panel.minTrack[1], min(height, work.Bottom-work.Top))
	}
	title := windows.StringToUTF16Ptr(productName)
	hwnd, _, err := createWindow.Call(0, uintptr(unsafe.Pointer(className)), uintptr(unsafe.Pointer(title)), style,
		cwUseDefault, cwUseDefault, uintptr(width), uintptr(height), 0, 0, t.instance, 0)
	if hwnd == 0 {
		return fmt.Errorf("create management window: %w", err)
	}

	t.panel.window = hwnd
	if err := t.createPanelControls(); err != nil {
		destroyWindow.Call(hwnd)
		t.panel.window = 0
		return err
	}
	var bounds panelRect
	user32.NewProc("GetClientRect").Call(hwnd, uintptr(unsafe.Pointer(&bounds)))
	t.panel.resize(uintptr(bounds.Right), uintptr(bounds.Bottom))
	return nil
}

func (t *windowsTray) updatePanel() {
	if t.panel.window == 0 {
		return
	}
	state, label := t.service.currentState(), t.status()
	if state != serviceUnavailable {
		label = "服务" + label
	}
	switch {
	case state == serviceRunning:
		t.panel.statusDot = serverPrimary
	case state == serviceUnavailable || state == serviceStopped && t.service.currentError() != nil:
		t.panel.statusDot = serverDanger
	default:
		t.panel.statusDot = serverSecondary
	}
	setControlText(t.panel.status, label)
	if !t.canConfigure() {
		return
	}
	setControlEnabled(t.panel.start, t.service.canStart())
	setControlEnabled(t.panel.stop, t.service.canStop())
	setControlEnabled(t.panel.restart, t.service.canStop())
	setControlEnabled(t.panel.lastError, t.service.currentError() != nil || t.registration != nil)
	t.updateSettingsSave()
	t.updateSSHSave()
	if t.canApplyPanelSettings() {
		t.panel.updatePasswordSave()
	} else {
		setControlEnabled(t.panel.passwordSave, false)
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

func setPanelCheck(control uintptr, checked, enabled bool) {
	var state uintptr
	if checked {
		state = 1
	}
	sendMessage.Call(control, 0x00f1, state, 0) // BM_SETCHECK
	setControlEnabled(control, enabled)
}

func panelChecked(control uintptr) bool {
	state, _, _ := sendMessage.Call(control, 0x00f0, 0, 0) // BM_GETCHECK
	return state == 1
}

func (t *windowsTray) panelProc(hwnd uintptr, message uint32, wParam, lParam uintptr) uintptr {
	p := &t.panel
	if p.window != 0 && p.window != hwnd {
		return p.directoryProc(hwnd, message, wParam, lParam)
	}
	d := &p.layout.directory
	switch message {
	case 0x0024: // WM_GETMINMAXINFO
		type minMaxInfo struct{ reserved, maxSize, maxPosition, minTrack, maxTrack [2]int32 }
		info := *(**minMaxInfo)(unsafe.Pointer(&lParam))
		info.minTrack = t.panel.minTrack
		return 0
	case 0x0005: // WM_SIZE
		if wParam != 1 { // SIZE_MINIMIZED
			w, h := lParam&0xffff, lParam>>16&0xffff
			p.resize(w, h)
			if d.active {
				p.layoutDirectory(int32(w), int32(h))
			}
		}
		return 0
	case 0x020a: // WM_MOUSEWHEEL
		if d.active {
			p.wheelDirectory(wParam)
			return 0
		}
	case wmTimer:
		if wParam == watermarkTimer && p.layout.shows(idSectionWatermark) {
			t.updateSettingsSave()
			return 0
		}
		if wParam == accessCopyTimer {
			t.panel.clearAccessCopy()
			return 0
		}
		if wParam == remoteTimer && t.panel.remote.visible {
			t.refreshRemote(nil)
			return 0
		}
	case 0x0014: // WM_ERASEBKGND
		t.panel.paintBackground(wParam)
		return 1
	case 0x0020: // WM_SETCURSOR
		if wParam != 0 && (wParam == t.panel.about.version || wParam == t.panel.about.release) {
			hand, _, _ := loadCursor.Call(0, 32649) // IDC_HAND
			user32.NewProc("SetCursor").Call(hand)
			return 1
		}
	case 0x0138, 0x0134: // WM_CTLCOLORSTATIC, WM_CTLCOLORLISTBOX
		return t.panel.controlBrush(wParam, lParam)
	case 0x0135: // WM_CTLCOLORBTN
		if lParam == t.panel.about.automatic || lParam == t.panel.clipboard.copy || lParam == t.panel.clipboard.paste ||
			t.panel.layout.shows(idSectionWatermark) {
			return t.panel.controlBrush(wParam, lParam)
		}
	case 0x002b: // WM_DRAWITEM
		if item, ok := readPanelDrawItem(lParam); ok && t.panel.drawItem(&item) {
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
		if !t.canConfigure() {
			switch command {
			case menuConnections, idRemoteList, idRemoteDisconnect, idRemoteAll, idCancel,
				menuAbout, idCheckUpdate, idAutomaticUpdate, idUpdateVersion, idReleaseVersion:
			default:
				return 0
			}
		}
		if command == idRootInput && notification == enChange {
			t.updateSettingsSave()
			return 0
		}
		if (command == idSSHListenInput || command == idSSHUserInput) && notification == enChange {
			t.updateSSHSave()
			if t.panel.layout.current == idSectionSSH {
				p.invalidateSettings()
			}
			return 0
		}
		if command == idPasswordInput && notification == enChange {
			t.panel.updatePasswordSave()
			return 0
		}
		if command == idSFTPMode && notification == cbnSelChange {
			t.updateSettingsSave()
			return 0
		}
		if command == idAccessChoices && notification == cbnSelChange {
			t.panel.clearAccessCopy()
			p.refreshFoldPreview()
			return 0
		}
		if command == idWatermarkSize && notification == cbnSelChange {
			// An editable combo updates its text after CBN_SELCHANGE returns.
			postMessage.Call(hwnd, wmCommand, idWatermarkSize|cbnEditChange<<16, lParam)
			return 0
		}
		if command == idWatermarkColor && notification == enChange {
			user32.NewProc("InvalidateRect").Call(t.panel.watermark.pick, 0, 0)
		}
		if (command == idWatermarkPosition && notification == cbnSelChange) ||
			(command == idWatermarkSize && notification == cbnEditChange) ||
			((command == idWatermarkText || command == idWatermarkColor || command == idWatermarkOpacity) && notification == enChange) {
			t.updateSettingsSave()
			return 0
		}
		if notification == cbnSelChange && t.panel.rootEnabled && t.panel.confirmMode != 0 {
			switch command {
			case idMonitorMode, idSessionMode, idConfirmMode, idConfirmSeconds:
				t.updateConnectionSettings()
				return 0
			}
		}
		if t.panel.remote.visible && command == idRemoteList && notification == 1 {
			t.updateRemoteSelection()
			return 0
		}
		if notification != 0 {
			return 0
		}
		if command >= idFoldBase && lParam != 0 && d.folds[command-idFoldBase] == lParam {
			p.selectFold(command-idFoldBase, true)
			return 0
		}
		switch command {
		case menuConnections:
			t.showConnections(true)
		case menuAbout:
			t.showAbout()
		case idCheckUpdate, idAutomaticUpdate, idUpdateVersion, idReleaseVersion:
			if t.panel.layout.current == menuAbout {
				t.handleUpdateCommand(command)
			}
		case idRemoteBack:
			if t.panel.layout.current == menuAbout {
				t.refreshPanelSettings(true)
			}
			t.showConnections(false)
		case idSectionService, idSectionSSH, idSectionPassword, idSectionFiles, idSectionAccess, idSectionAdvanced, idSectionConfirm, idSectionClipboard, idSectionWatermark:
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
		case idClipboardCopy, idClipboardPaste:
			t.updateSettingsSave()
		case idWatermarkEnabled, idWatermarkHostname, idWatermarkClientIP, idWatermarkCode, idWatermarkTime,
			idWatermarkUser, idWatermarkServerIP, idWatermarkPermission, idWatermarkCurrentTime:
			t.updateSettingsSave()
		case idWatermarkPick:
			t.chooseWatermarkColor()
		case idSSHSave:
			t.savePanelSSH()
		case idConnectionCopy:
			t.copyPanelSettings()
		case idAccessAddress, idAccessProtocol, idAccessPort, idAccessUser, idAccessPassword:
			t.copyAccess(command)
		case idSettingsSave:
			t.saveSettings()
		case idPasswordShow:
			t.togglePanelPassword()
		case idPasswordSave:
			t.savePanelPassword()
		case menuStart, menuStop, menuRestart, menuConfig, menuError:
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
