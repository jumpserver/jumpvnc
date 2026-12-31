package main

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

func (t *windowsTray) confirmServiceCommand(owner, command uintptr) bool {
	if command == menuStop {
		return t.confirmServiceChange(owner, command, "确定停止 JumpVNC 服务吗？",
			"所有桌面连接都会断开。再次启动服务前，无法通过 JumpVNC 连接这台电脑。", "确认停止")
	}
	return t.confirmServiceChange(owner, command, "确定重启 JumpVNC 服务吗？",
		"所有桌面连接都会断开。服务恢复后可重新连接。", "确认重启")
}

func (t *windowsTray) confirmPasswordRestart(count int, listErr error) bool {
	title := "无法获取当前连接数"
	detail := "重启会断开现有桌面连接。仍要保存新密码吗？"
	if listErr == nil {
		if count == 0 {
			return true
		}
		title = fmt.Sprintf("将断开 %d 个桌面连接", count)
		detail = "保存新密码需要重启服务。确定现在重启吗？"
	}
	detail += "\r\n保存后，请同步更新 JumpServer 中的连接密码。"
	return t.confirmServiceChange(t.panel.window, idPasswordSave, title, detail, "保存并重启")
}

type serviceQuestion struct {
	title, detail, action   string
	command, instance, icon uintptr
	heading, body, warning  uintptr
}

func (t *windowsTray) confirmServiceChange(owner, command uintptr, title, detail, action string) bool {
	q := serviceQuestion{title: title, detail: detail, action: action,
		command: command, instance: t.instance, icon: t.icon,
		heading: panelFont(16, 600), body: panelFont(14, 400)}
	icons := windows.StringToUTF16Ptr("Segoe MDL2 Assets")
	q.warning, _, _ = gdi32.NewProc("CreateFontW").Call(^uintptr(19), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(icons)))
	for _, font := range []uintptr{q.heading, q.body, q.warning} {
		defer gdi32.NewProc("DeleteObject").Call(font)
	}
	// Empty DLGTEMPLATE in dialog units. Windows owns the modal loop and
	// disables the owner, while WM_INITDIALOG adds the native Server controls.
	const style = 0x80000000 | wsCaption | wsSysMenu | wsClipChildren | 0x800 // WS_POPUP | DS_CENTER
	units, _, _ := user32.NewProc("GetDialogBaseUnits").Call()
	dx, dy := units&0xffff, units>>16
	template := struct {
		style, exStyle                                    uint32
		children, x, y, width, height, menu, class, title uint16
	}{style: style, width: uint16((432*4 + dx - 1) / dx), height: uint16((168*8 + dy - 1) / dy)}
	result, _, err := user32.NewProc("DialogBoxIndirectParamW").Call(t.instance, uintptr(unsafe.Pointer(&template)),
		owner, serviceQuestionProc, uintptr(unsafe.Pointer(&q)))
	if int32(result) == -1 {
		showTrayError(owner, "无法打开确认窗口", err)
	}
	// The dialog pumps service notifications. Do not apply a stale request.
	return result == command && !t.closing && t.service.canStop()
}

var serviceQuestionProc = windows.NewCallback(func(h, msg, w, l uintptr) uintptr {
	switch msg {
	case 0x0110: // WM_INITDIALOG
		q := *(**serviceQuestion)(unsafe.Pointer(&l))
		setControlText(h, productName)
		sendMessage.Call(h, 0x0080, 0, q.icon) // WM_SETICON
		add := func(class, text string, id, style, font, x, y, width, height uintptr) uintptr {
			child, _, _ := createWindow.Call(0, uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(class))), uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(text))),
				wsChild|wsVisible|style, x, y, width, height, h, id, q.instance, 0)
			if child == 0 {
				user32.NewProc("EndDialog").Call(h, idCancel)
			} else {
				sendMessage.Call(child, wmSetFont, font, 0)
			}
			return child
		}
		add("STATIC", "\ue7ba", 3, ssNoPrefix, q.warning, 24, 25, 24, 25)
		add("STATIC", q.title, 4, ssNoPrefix, q.heading, 58, 22, 350, 26)
		add("STATIC", q.detail, 5, ssNoPrefix, q.body, 58, 57, 350, 50)
		const buttonStyle = wsTabStop | 0x0b // BS_OWNERDRAW
		cancel := add("BUTTON", "取消", idCancel, buttonStyle, q.body, 200, 112, 88, 32)
		add("BUTTON", q.action, q.command, buttonStyle, q.body, 296, 112, 112, 32)
		user32.NewProc("SetFocus").Call(cancel)
		return 0
	case 0x0136: // WM_CTLCOLORDLG
		return panelBrush(w, panelWhite)
	case 0x0138: // WM_CTLCOLORSTATIC
		id, _, _ := user32.NewProc("GetDlgCtrlID").Call(l)
		color := uintptr(serverText)
		if id == 3 {
			color = serverDanger
		} else if id == 5 {
			color = serverSecondary
		}
		return serverControlBrush(w, color, panelWhite)
	case 0x002b: // WM_DRAWITEM
		if d, ok := readPanelDrawItem(l); ok {
			drawServerAction(&d, d.ID != idCancel, true)
			return 1
		}
	case wmClose:
		user32.NewProc("EndDialog").Call(h, idCancel)
		return 1
	case wmCommand:
		if w == 1 { // IDOK from Enter activates only the focused button.
			focus, _, _ := user32.NewProc("GetFocus").Call()
			w, _, _ = user32.NewProc("GetDlgCtrlID").Call(focus)
		}
		switch w {
		case idCancel, menuStop, menuRestart, idPasswordSave:
			user32.NewProc("EndDialog").Call(h, w)
			return 1
		}
	}
	return 0
})
