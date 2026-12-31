package main

import (
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/jumpserver/jumpvnc/internal/config"
	"github.com/jumpserver/jumpvnc/internal/svncpassword"
)

const accessCopyTimer = 5

type accessField struct{ value, copy uintptr }

type accessPage struct {
	address, protocol, port, user, password accessField
	choices, hint, copied                   uintptr
	multiple                                bool
}

func (f accessField) set(value string) {
	setControlText(f.value, value)
	setControlEnabled(f.copy, value != "")
}

func (p *managementWindow) refreshAccess(cfg config.Config, err error) {
	p.clearAccessCopy()
	a := &p.access
	if err != nil {
		p.setAccessAddresses(nil)
		a.protocol.set("")
		a.port.set("")
		a.user.set("")
		a.password.set("")
		setControlText(a.hint, "无法读取配置文件，请检查 YAML 配置。")
		return
	}
	addresses, port := accessEndpoints(cfg.SSH.Listen)
	p.setAccessAddresses(addresses)
	a.protocol.set("SVNC")
	a.port.set(port)
	a.user.set(cfg.SSH.User)
	hint := accessGrantInfo()
	if p.passwordFile != "" {
		a.password.set("••••••••")
	} else {
		a.password.set("")
		setControlText(a.password.value, "—")
		if cfg.SSH.AllowVNC {
			hint = "请从外部 VNC 服务获取桌面密码。"
		}
	}
	setControlText(a.hint, hint)
}

func (p *managementWindow) setAccessAddresses(addresses []string) {
	a := &p.access
	a.multiple = len(addresses) > 1
	sendMessage.Call(a.choices, 0x014b, 0, 0) // CB_RESETCONTENT
	d := &p.layout.directory
	if p.layout.shows(idSectionAccess) && (!d.folded || !d.collapsed && p.layout.current == idSectionAccess) {
		a.showAddress()
	}
	if len(addresses) == 0 {
		a.address.set("")
		return
	}
	a.address.set(addresses[0])
	if a.multiple {
		for _, address := range addresses {
			sendMessage.Call(a.choices, cbAddString, 0, uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(address))))
		}
		sendMessage.Call(a.choices, cbSetCurSel, 0, 0)
	}
}

func (a *accessPage) showAddress() {
	visible, hidden := a.address.value, a.choices
	if a.multiple {
		visible, hidden = hidden, visible
	}
	showWindow.Call(hidden, swHide)
	showWindow.Call(visible, windows.SW_SHOW)
}

func (t *windowsTray) copyAccess(command uintptr) {
	p := &t.panel
	if !t.canConfigure() || !p.rootEnabled || !p.layout.shows(idSectionAccess) {
		return
	}
	a := &p.access
	p.clearAccessCopy()
	var field accessField
	switch command {
	case idAccessAddress:
		field = a.address
		if a.multiple {
			field.value = a.choices
		}
	case idAccessProtocol:
		field = a.protocol
	case idAccessPort:
		field = a.port
	case idAccessUser:
		field = a.user
	case idAccessPassword:
		if p.passwordFile == "" {
			return
		}
		field = a.password
	default:
		return
	}
	value := controlText(field.value)
	if command == idAccessPassword {
		name, err := t.currentPanelPasswordFile()
		if err != nil {
			showTrayError(p.window, "无法复制", err)
			return
		}
		password, err := svncpassword.Read(name)
		if err != nil {
			showTrayError(p.window, "无法复制", err)
			return
		}
		value = string(password)
		clear(password)
	}
	if value == "" {
		return
	}
	if err := setWindowsClipboard(p.window, value); err != nil {
		showTrayError(p.window, "无法复制", err)
		return
	}
	if ok, _, _ := setTimer.Call(p.window, accessCopyTimer, 2000, 0); ok != 0 {
		a.copied = field.copy
		user32.NewProc("InvalidateRect").Call(a.copied, 0, 0)
	}
}

func (p *managementWindow) clearAccessCopy() {
	if h := p.access.copied; h != 0 {
		killTimer.Call(p.window, accessCopyTimer)
		p.access.copied = 0
		user32.NewProc("InvalidateRect").Call(h, 0, 0)
	}
}

func accessTooltips(owner uintptr) uintptr {
	windows.NewLazySystemDLL("comctl32.dll").NewProc("InitCommonControls").Call()
	class := windows.StringToUTF16Ptr("tooltips_class32")
	h, _, _ := createWindow.Call(0, uintptr(unsafe.Pointer(class)), 0, 0x80000003, 0, 0, 0, 0, owner, 0, 0, 0) // WS_POPUP | TTS_ALWAYSTIP | TTS_NOPREFIX
	return h
}

func addCopyTip(tips, owner, button uintptr, title string) {
	var tool struct {
		size, flags uint32
		owner, id   uintptr
		rect        panelRect
		instance    uintptr
		text        *uint16
		data, extra uintptr
	}
	tool.size = uint32(unsafe.Sizeof(tool))
	tool.flags = 0x11 // TTF_IDISHWND | TTF_SUBCLASS
	tool.owner, tool.id, tool.text = owner, button, windows.StringToUTF16Ptr(title)
	sendMessage.Call(tips, 0x0432, 0, uintptr(unsafe.Pointer(&tool))) // TTM_ADDTOOLW
}
