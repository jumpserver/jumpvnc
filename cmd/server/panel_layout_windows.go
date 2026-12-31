package main

import (
	"fmt"
	"unsafe"

	"github.com/jumpserver/jumpvnc/internal/updates"
	"golang.org/x/sys/windows"
)

const (
	idSectionService = 1200 + iota
	idSectionSSH
	idSectionPassword
	idSectionFiles
	idSectionAccess
	idSectionAdvanced
	idSectionConfirm
	idConfirmMode
	idConfirmSeconds
	_
	idSessionMode
	idSectionClipboard
	idClipboardCopy
	idClipboardPaste
	_
	idSectionWatermark
	idWatermarkEnabled
	idWatermarkText
	idWatermarkPosition
	idWatermarkOpacity
	idWatermarkTime
	_
	idWatermarkColor
	idWatermarkPick
	idWatermarkSize
	idWatermarkHostname
	idWatermarkClientIP
	idWatermarkServerIP
	idWatermarkCode
	idWatermarkCurrentTime
	idWatermarkUser
	idWatermarkPermission
	idMonitorMode
	idWatermarkPreview
)

type panelLayout struct {
	directory                     settingsDirectory
	remoteBold, remoteIcons       uintptr
	controls                      []panelControl
	sshUserLabel, runUser         uintptr
	pages                         map[uintptr][]uintptr
	side                          map[uintptr]bool
	headings                      map[uintptr]bool
	section, current              uintptr
	bodyFont, headingFont         uintptr
	brandFont                     uintptr
	confirmTitleFont, captionFont uintptr
	keyboardFocus                 bool
}

// Keep the original bounds so repeated maximize/restore cycles do not drift.
type panelControl struct {
	handle, page, x, y, w, h uintptr
}

func (p *managementWindow) resize(width, height uintptr) {
	dx := max(width, managementWidth) - managementWidth
	dy := max(height, managementHeight) - managementHeight
	for _, c := range p.layout.controls {
		switch c.handle {
		case p.status, p.about.check, p.remote.disconnect:
			c.x += dx
		case p.remote.list:
			c.h += dy
		case p.about.notes:
			c.w += dx
			c.h += dy
		case p.remote.folder:
			p.remote.folderWidth, p.remote.folderHeight = c.w+dx, c.h+dy
			p.remote.layoutFolder()
			continue
		case p.remote.title, p.remote.detail, p.remote.info:
			c.w += dx
		default:
			if c.page != menuAdmin {
				continue
			}
			c.x += dx / 2
			c.y += dy / 2
		}
		setWindowPos.Call(c.handle, 0, c.x, c.y, c.w, c.h, 0x14) // NOZORDER | NOACTIVATE
	}
}

// Page zero is the common header. Settings share the same sidebar.
const settingsSidebar = 1
const settingsFooter = 3
const settingsFolds = 4
const idSettingsEffect = 1041
const idFoldBase = 2000 // Add the section ID to distinguish headers from sidebar buttons.

func panelFont(height int32, weight uintptr) uintptr {
	family := windows.StringToUTF16Ptr("Microsoft YaHei UI")
	h, _, _ := gdi32.NewProc("CreateFontW").Call(uintptr(-height), 0, 0, 0, weight, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(family)))
	return h
}

func (t *windowsTray) createPanelControls() error {
	p := &t.panel
	l := &p.layout
	*l = panelLayout{pages: make(map[uintptr][]uintptr), side: make(map[uintptr]bool), headings: make(map[uintptr]bool)}
	l.bodyFont, l.headingFont = panelFont(14, 400), panelFont(22, 600)
	l.confirmTitleFont, l.captionFont = panelFont(20, 600), panelFont(12, 400)
	l.remoteBold = panelFont(14, 600)
	icons := windows.StringToUTF16Ptr("Segoe MDL2 Assets")
	l.remoteIcons, _, _ = gdi32.NewProc("CreateFontW").Call(^uintptr(14), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(icons)))
	page := uintptr(0)
	var firstErr error
	add := func(class, text string, id, style, ex, x, y, w, h uintptr) uintptr {
		if firstErr != nil {
			return 0
		}
		if page == 0 {
			style |= wsVisible
		}
		parent := p.window
		if isSettingsPage(page) || page == settingsFolds && id != idSettingsEffect {
			parent = l.directory.sheet
		}
		handle, _, err := createWindow.Call(ex, uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(class))), uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(text))),
			wsChild|style, x, y, w, h, parent, id, t.instance, 0)
		if handle == 0 {
			firstErr = fmt.Errorf("create %s control %d: %w", class, id, err)
			return 0
		}
		sendMessage.Call(handle, wmSetFont, l.bodyFont, 0)
		l.controls = append(l.controls, panelControl{handle, page, x, y, w, h})
		if page != 0 {
			l.pages[page] = append(l.pages[page], handle)
		}
		l.side[handle] = page != menuAbout && x < panelSidebarWidth && y >= panelHeaderHeight
		return handle
	}
	label := func(text string, id, x, y, w, h uintptr) uintptr {
		return add("STATIC", text, id, ssNoPrefix, 0, x, y, w, h)
	}
	heading := func(text string, id, x, y, w uintptr) uintptr {
		h := label(text, id, x, y, w, 35)
		sendMessage.Call(h, wmSetFont, l.headingFont, 0)
		l.headings[h] = true
		return h
	}
	button := func(text string, id, x, y, w uintptr) uintptr {
		return add("BUTTON", text, id, wsTabStop|0x0b, 0, x, y, w, 32)
	} // BS_OWNERDRAW
	edit := func(id, style, x, y, w, h uintptr) uintptr {
		control := add("EDIT", "", id, wsTabStop|style|0x00800000, 0, x, y, w, h) // WS_BORDER
		sendMessage.Call(control, 0x00d3, 3, 8|8<<16)                             // EM_SETMARGINS, left and right
		return control
	}
	l.brandFont = panelFont(18, 600)
	sendMessage.Call(heading("JumpVNC", 0, 20, 16, 135), wmSetFont, l.brandFont, 0)
	button("当前连接", menuConnections, 174, 12, 84)
	button("设置", idRemoteBack, 266, 12, 64)
	p.about.tab = button("关于", menuAbout, 338, 12, 64)
	const ssOwnerDraw = 0x0d
	p.status = add("STATIC", "", idPanelStatus, ssOwnerDraw, 0, 510, 12, 230, 32)

	page = menuAbout
	heading(productName, 0, 54, 89, 475)
	if updates.IsStable(t.updates.version) {
		p.about.version = button(t.updates.version, idUpdateVersion, 50, 119, 1)
		p.layout.sizeVersionLink(p.about.version, t.updates.version)
	} else {
		label(t.updates.version, idUpdateVersion, 54, 126, 490, 24)
	}
	p.about.check = button("检查更新", idCheckUpdate, 602, 98, 104)
	p.about.automatic = add("BUTTON", "自动检查更新", idAutomaticUpdate, wsTabStop|3, 0, 54, 166, 128, 26) // BS_AUTOCHECKBOX
	p.about.hint = label("", 0, 192, 171, 514, 24)
	p.about.status = label("", idUpdateStatus, 54, 225, 652, 26)
	p.about.release = button("", idReleaseVersion, 128, 218, 1)
	p.about.notes = add("EDIT", "", idUpdateNotes, esReadOnly|esMultiline|wsVScroll|wsTabStop, 0, 54, 257, 652, 160)

	page = menuConnections
	tips := accessTooltips(p.window)
	p.remote.heading = label("桌面连接", idRemoteLabel, 20, 80, 152, 22)
	p.remote.all = button("更多连接操作", idRemoteAll, panelSidebarWidth-48, 72, 32)
	addCopyTip(tips, p.window, p.remote.all, "更多连接操作")
	p.remote.list = add("LISTBOX", "", idRemoteList, wsTabStop|wsVScroll|0x151, 0, 10, 112, panelSidebarWidth-20, 320) // NOTIFY | OWNERDRAWFIXED | HASSTRINGS | NOINTEGRALHEIGHT
	sendMessage.Call(p.remote.list, 0x01a0, 0, 58)                                                                     // LB_SETITEMHEIGHT
	const disconnectWidth = 106
	p.remote.title = add("STATIC", "", idRemoteTitle, ssOwnerDraw, 0, 268, 72, 452-disconnectWidth-12, 32)
	p.remote.disconnect = button("断开此连接", idRemoteDisconnect, 720-disconnectWidth, 72, disconnectWidth)
	p.remote.detail = label("", idRemoteDetail, 268, 107, 452, 32)
	sendMessage.Call(p.remote.detail, wmSetFont, l.captionFont, 0)
	p.remote.info = add("STATIC", "", idRemoteSelected, ssOwnerDraw, 0, 268, 140, 452, 184)
	p.remote.folderIcon = label("\ue8b7", 0, 268, 331, 22, 22)
	sendMessage.Call(p.remote.folderIcon, wmSetFont, l.remoteIcons, 0)
	// Native wrapping and keyboard scrolling keep even very long paths selectable.
	p.remote.folder = add("EDIT", "", idRemoteFolder, wsTabStop|esReadOnly|esMultiline|0x40, 0, 291, 328, 429, 104) // ES_AUTOVSCROLL
	l.headings[p.remote.folder] = true
	p.remote.fileOps = label("", 0, 291, 356, 429, 22)
	sendMessage.Call(p.remote.fileOps, wmSetFont, l.captionFont, 0)
	if !t.canConfigure() {
		// Show only the elevation entry. Never create protected controls here.
		page, l.section = menuAdmin, menuAdmin
		const ssIcon, ssCenter, stmSetIcon = 3, 1, 0x0170
		shield, _, _ := loadIcon.Call(0, 32518) // IDI_SHIELD
		icon := add("STATIC", "", 0, ssIcon, 0, 364, 181, 32, 32)
		sendMessage.Call(icon, stmSetIcon, shield, 0)
		title := add("STATIC", "设置需要管理员权限", 0, ssCenter|ssNoPrefix, 0, 234, 225, 292, 30)
		sendMessage.Call(title, wmSetFont, l.confirmTitleFont, 0)
		l.headings[title] = true
		add("STATIC", "授权后可修改共享屏幕、剪贴板等设置。", 0, ssCenter|ssNoPrefix, 0, 234, 260, 292, 24)
		button("以管理员身份打开设置", menuAdmin, 286, 298, 188)
		return firstErr
	}

	page = settingsSidebar
	label("设置", 0, 20, 80, 176, 24)
	sideY := uintptr(116)
	for _, item := range directoryOrder {
		if item.page == idSectionConfirm && t.registration == nil {
			continue
		}
		button(item.name, item.page, 12, sideY, panelSidebarWidth-24)
		sideY += 42
	}
	if err := t.createDirectory(); err != nil {
		return err
	}
	page = settingsFolds
	d := &l.directory
	d.effect = add("STATIC", "连接效果预览", idSettingsEffect, ssOwnerDraw, 0, 0, 0, 1, 1)
	d.folds = make(map[uintptr]uintptr)
	for _, item := range directoryOrder {
		if item.page != idSectionConfirm || t.registration != nil {
			d.folds[item.page] = button(item.name, idFoldBase+item.page, 0, 0, 1)
		}
	}

	page = idSectionAccess
	sendMessage.Call(heading("JumpServer 接入", 0, 268, 78, 452), wmSetFont, l.confirmTitleFont, 0)
	a := &p.access
	fieldRow := func(name string, id, y uintptr) accessField {
		label(name, 0, 268, y+6, 112, 24)
		value := add("STATIC", "", 0, ssNoPrefix|0x4000, 0, 396, y+6, 276, 24) // SS_ENDELLIPSIS
		l.headings[value] = true
		copyButton := button("复制"+name, id, 688, y, 32)
		addCopyTip(tips, p.window, copyButton, "复制"+name)
		return accessField{value: value, copy: copyButton}
	}
	a.choices = add("COMBOBOX", "", idAccessChoices, wsTabStop|cbsDropDownList|wsVScroll, 0, 396, 126, 276, 176)
	sendMessage.Call(a.choices, 0x0153, ^uintptr(0), 26) // CB_SETITEMHEIGHT
	a.address = fieldRow("服务器地址", idAccessAddress, 126)
	a.protocol = fieldRow("资产协议", idAccessProtocol, 178)
	a.port = fieldRow("端口", idAccessPort, 230)
	a.user = fieldRow("用户名", idAccessUser, 282)
	a.password = fieldRow("连接密码", idAccessPassword, 334)
	a.hint = label("", 0, 268, 392, 452, 48)
	sendMessage.Call(a.hint, wmSetFont, l.captionFont, 0)

	page = idSectionAdvanced
	heading("高级设置", 0, 268, 77, 460)
	button("SSH 连接", idSectionSSH, 268, 140, 160)
	button("连接密码", idSectionPassword, 268, 190, 160)

	page = idSectionService
	heading("服务", 0, 268, 77, 440)
	label("服务端版本", 0, 268, 132, 100, 24)
	p.version = label("", idServerVersion, 386, 132, 348, 26)
	label("运行账户", 0, 268, 166, 100, 24)
	l.runUser = label(t.backendRunUser(), idPanelRunUser, 386, 166, 348, 28)
	p.start = button("启动服务", menuStart, 268, 218, 104)
	p.stop = button("停止服务", menuStop, 384, 218, 104)
	p.restart = button("重启服务", menuRestart, 500, 218, 104)
	errorX := uintptr(268)
	if t.registration != nil {
		button("查看日志", menuServiceLog, 268, 267, 104)
		errorX = 384
	}
	p.lastError = button("查看错误", menuError, errorX, 267, 104)
	button("高级配置", menuConfig, errorX+116, 267, 104)

	page = idSectionSSH
	heading("SSH 连接", 0, 268, 77, 460)
	label("监听地址", 0, 268, 137, 130, 22)
	p.sshListenInput = edit(idSSHListenInput, esAutoHScroll, 268, 165, 246, 30)
	l.sshUserLabel = label("用户名", 0, 534, 137, 190, 22)
	p.sshUserInput = edit(idSSHUserInput, esAutoHScroll, 534, 165, 186, 30)
	label("主机密钥指纹", 0, 268, 224, 200, 22)
	p.fingerprint = label("", 0, 268, 254, 452, 48)
	p.sshNotice = label("", 0, 268, 344, 452, 24)
	sendMessage.Call(p.sshNotice, wmSetFont, l.captionFont, 0)
	p.connectionCopy = button("复制连接信息", idConnectionCopy, 268, 372, 136)
	p.sshSave = button("保存并应用", idSSHSave, 604, 372, 116)

	page = idSectionPassword
	heading("连接密码", 0, 268, 77, 460)
	label("当前密码", 0, 268, 137, 180, 22)
	p.passwordCurrent = edit(idPasswordCurrent, esReadOnly|esPassword, 268, 165, 315, 30)
	p.passwordShow = button("显示密码", idPasswordShow, 600, 164, 120)
	label("新密码", 0, 268, 220, 180, 22)
	p.passwordInput = edit(idPasswordInput, esPassword|esAutoHScroll, 268, 248, 452, 30)
	p.passwordHint = label("", idPasswordHint, 268, 294, 452, 63)
	p.passwordSave = button("保存并重启服务", idPasswordSave, 576, 372, 144)

	page = idSectionClipboard
	sendMessage.Call(heading("文本剪贴板", 0, 268, 78, 452), wmSetFont, l.confirmTitleFont, 0)
	const checkStyle = wsTabStop | 3 | 0x20 | 0x100 // BS_AUTOCHECKBOX | BS_LEFTTEXT | BS_LEFT
	clipboardRow := func(name, description string, id, y uintptr) uintptr {
		h := add("BUTTON", name, id, wsTabStop|3, 0, 268, y, 452, 32)
		sendMessage.Call(label(description, 0, 268, y+36, 452, 24), wmSetFont, l.captionFont, 0)
		return h
	}
	p.clipboard.copy = clipboardRow("允许复制", "从这台电脑复制文本到 Viewer。", idClipboardCopy, 126)
	p.clipboard.paste = clipboardRow("允许粘贴", "从 Viewer 粘贴文本到这台电脑。", idClipboardPaste, 216)
	p.clipboard.hint = label("", 0, 268, 304, 452, 52)
	sendMessage.Call(p.clipboard.hint, wmSetFont, l.captionFont, 0)

	combo := func(id, x, y, width uintptr, options ...string) uintptr {
		style := uintptr(cbsDropDownList)
		if id == idWatermarkSize {
			style = 0x02 | 0x40 // CBS_DROPDOWN | CBS_AUTOHSCROLL, allow custom sizes
		}
		h := add("COMBOBOX", "", id, wsTabStop|style|wsVScroll, 0, x, y, width, 150)
		sendMessage.Call(h, 0x0153, ^uintptr(0), 26) // CB_SETITEMHEIGHT, selection field
		for _, text := range options {
			sendMessage.Call(h, cbAddString, 0, uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(text))))
		}
		return h
	}
	page = idSectionWatermark
	w := &p.watermark
	sendMessage.Call(heading("画面水印", 0, 268, 78, 260), wmSetFont, l.confirmTitleFont, 0)
	w.enabled = add("BUTTON", "启用水印", idWatermarkEnabled, checkStyle, 0, 634, 76, 86, 32)
	label("自定义文字", 0, 268, 118, 98, 24)
	w.text = edit(idWatermarkText, esAutoHScroll, 368, 112, 160, 30)
	sendMessage.Call(w.text, 0x1501, 0, uintptr(unsafe.Pointer(windows.StringToUTF16Ptr("可选")))) // EM_SETCUEBANNER
	field := func(text string, id, x, y uintptr) uintptr {
		return add("BUTTON", text, id, wsTabStop|3, 0, x, y, 92, 26) // BS_AUTOCHECKBOX
	}
	w.hostname = field("主机名称", idWatermarkHostname, 268, 146)
	w.clientIP = field("客户端 IP", idWatermarkClientIP, 398, 146)
	w.code = field("连接编号", idWatermarkCode, 268, 172)
	w.showTime = field("连接时间", idWatermarkTime, 398, 172)
	w.user = field("登录用户", idWatermarkUser, 268, 198)
	w.serverIP = field("服务端 IP", idWatermarkServerIP, 398, 198)
	w.permission = field("操作权限", idWatermarkPermission, 268, 224)
	w.currentTime = field("当前时间", idWatermarkCurrentTime, 398, 224)
	label("显示位置", 0, 268, 268, 98, 24)
	w.position = combo(idWatermarkPosition, 368, 262, 160, "倾斜平铺", "左上角", "右上角", "左下角", "右下角")
	label("字体颜色", 0, 268, 302, 98, 24)
	w.color = edit(idWatermarkColor, esAutoHScroll, 368, 296, 84, 32)
	w.pick = button("选色", idWatermarkPick, 460, 296, 68)
	label("字体大小 (px)", 0, 268, 338, 98, 24)
	w.fontSize = combo(idWatermarkSize, 368, 332, 160, "自动", "12", "14", "16", "18", "20", "24", "28", "32", "36", "48", "64", "72", "96")
	label("不透明度 (%)", 0, 268, 372, 98, 24)
	w.opacity = edit(idWatermarkOpacity, esAutoHScroll|0x2000, 368, 366, 160, 30) // ES_NUMBER
	w.preview = add("STATIC", "直连预览", idWatermarkPreview, ssOwnerDraw, 0, 552, 112, 168, previewHeader+168*9/16)
	w.hint = label("", 0, 268, 418, 328, 34)
	sendMessage.Call(w.hint, wmSetFont, l.captionFont, 0)

	if t.registration != nil {
		page = idSectionConfirm
		title := heading("连接设置", 0, 268, 78, 452)
		sendMessage.Call(title, wmSetFont, l.confirmTitleFont, 0)
		row := func(name string, id, y, hintHeight uintptr, options ...string) (uintptr, uintptr) {
			l.headings[label(name, 0, 268, y+6, 180, 24)] = true
			h := combo(id, 512, y, 208, options...)
			hint := label("", 0, 268, y+32, 452, hintHeight)
			sendMessage.Call(hint, wmSetFont, l.captionFont, 0)
			return h, hint
		}
		p.monitorMode, p.monitorHint = row("共享屏幕", idMonitorMode, 120, 18, "仅主屏", "全部屏幕")
		p.sessionMode, p.sessionHint = row("桌面来源", idSessionMode, 184, 36, "本机桌面", "优先使用远程桌面（RDP）")
		p.confirmMode, p.confirmHint = row("确认方式", idConfirmMode, 266, 18, "无需确认", "始终确认", "仅有人使用时确认")
		p.confirmSeconds, p.confirmWaitHint = row("等待时间", idConfirmSeconds, 330, 18, "15 秒", "30 秒", "60 秒")
	}
	page = idSectionFiles
	heading("文件传输", 0, 268, 77, 460)
	label("访问模式", 0, 268, 137, 180, 22)
	p.sftpMode = add("COMBOBOX", "", idSFTPMode, wsTabStop|cbsDropDownList|wsVScroll, 0, 268, 165, 195, 176)
	for _, label := range []string{"关闭", "读写", "只读", "只写"} {
		text := windows.StringToUTF16Ptr(label)
		sendMessage.Call(p.sftpMode, cbAddString, 0, uintptr(unsafe.Pointer(text)))
	}
	p.rootLabel = label("根目录", 0, 268, 220, 180, 22)
	p.rootInput = edit(idRootInput, esAutoHScroll, 268, 248, 345, 30)
	p.rootBrowse = button("浏览…", idRootBrowse, 625, 247, 95)
	p.rootHint = label("", idRootHint, 268, 294, 452, 63)
	page = settingsFooter
	p.settingsSummary = label("", 0, 268, 0, 310, 22)
	l.headings[p.settingsSummary] = true
	p.settingsNotice = label("", 0, 268, 0, 310, 20)
	sendMessage.Call(p.settingsNotice, wmSetFont, l.captionFont, 0)
	p.settingsSave = button("保存并应用", idSettingsSave, 604, 0, 144)
	setControlEnabled(p.settingsSave, false)
	if firstErr != nil {
		return firstErr
	}
	// Tab through the native controls in the same order as the directory.
	for _, item := range directoryOrder {
		if h := d.folds[item.page]; h != 0 {
			setWindowPos.Call(h, 1, 0, 0, 0, 0, 0x13)
		}
		for _, h := range l.pages[item.page] {
			setWindowPos.Call(h, 1, 0, 0, 0, 0, 0x13) // HWND_BOTTOM, NOSIZE | NOMOVE | NOACTIVATE
		}
	}
	return nil
}

func (t *windowsTray) setPanelPage(next uintptr) {
	p := &t.panel
	l := &p.layout
	d := &l.directory
	if next == 0 {
		next = idSectionClipboard
		if p.confirmMode != 0 {
			next = idSectionConfirm
		}
	}
	settings := isSettingsPage(next)
	if d.active && settings && !detailPage(l.current) && !detailPage(next) {
		p.selectFold(next, false)
		return
	}
	if l.current == next {
		return
	}
	if l.shows(idSectionAccess) {
		p.clearAccessCopy()
	}
	if l.current == idSectionPassword {
		p.hidePassword()
		if next != idSectionPassword {
			setControlText(p.passwordInput, "")
		}
	}
	if d.active {
		showWindow.Call(d.viewport, swHide)
		showWindow.Call(d.effect, swHide)
	}
	d.active = settings
	d.collapsed = false
	l.current = next
	if settings {
		l.section = next
	}
	if l.shows(idSectionWatermark) {
		t.enterWatermark()
	} else {
		p.leaveWatermark()
		t.updateSettingsSave()
	}
	if l.shows(idSectionService) {
		setControlText(p.version, t.serverVersion())
	}
	if settings {
		var bounds panelRect
		user32.NewProc("GetClientRect").Call(p.window, uintptr(unsafe.Pointer(&bounds)))
		p.layoutDirectory(bounds.Right, bounds.Bottom)
	}
	for page, handles := range l.pages {
		if page == settingsFooter || page == settingsFolds || isSettingsPage(page) || settings && page == settingsSidebar {
			continue
		}
		for _, h := range handles {
			if page == menuConnections && next == menuConnections && (h == p.remote.all || h == p.remote.disconnect) {
				continue // refreshRemote shows actions only after the new rows arrive.
			}
			showPanelControl(h, l.shows(page))
		}
	}
	if settings {
		showWindow.Call(d.viewport, windows.SW_SHOWNA)
	}
	// Redraw tab selection and the divider after changing visible controls.
	user32.NewProc("RedrawWindow").Call(p.window, 0, 0, 0x85) // INVALIDATE | ERASE | ALLCHILDREN
}

func showPanelControl(h uintptr, visible bool) {
	cmd := uintptr(swHide)
	if visible {
		cmd = windows.SW_SHOWNA
	}
	showWindow.Call(h, cmd)
}

// Keep the clickable area and focus ring close to the actual version text.
func (l *panelLayout) sizeVersionLink(h uintptr, version string) {
	width := panelTextWidth(h, l.bodyFont, version)
	setWindowPos.Call(h, 0, 0, 0, width+8, 32, 0x16) // NOMOVE | NOZORDER | NOACTIVATE
}

func panelTextWidth(h, font uintptr, text string) uintptr {
	dc, _, _ := user32.NewProc("GetDC").Call(h)
	prev, _, _ := panelSelect.Call(dc, font)
	var rect panelRect
	panelDrawText.Call(dc, uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(text))), ^uintptr(0),
		uintptr(unsafe.Pointer(&rect)), 0xc20) // DT_CALCRECT | DT_SINGLELINE | DT_NOPREFIX
	panelSelect.Call(dc, prev)
	user32.NewProc("ReleaseDC").Call(h, dc)
	return uintptr(rect.Right)
}

func (l *panelLayout) dispose() {
	for _, h := range []uintptr{l.bodyFont, l.headingFont, l.brandFont, l.confirmTitleFont, l.captionFont, l.remoteBold, l.remoteIcons} {
		if h != 0 {
			gdi32.NewProc("DeleteObject").Call(h)
		}
	}
}
