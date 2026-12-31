package main

import (
	"errors"
	"fmt"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	idLogAll = 1400 + iota
	idLogAbnormal
	idLogRefresh
	idLogPrevious
	idLogNext
	idLogHeader
	idLogTitle
	idLogRow
)

const (
	logPageSize     = 8
	logRowHeight    = 38
	logDetailHeight = 64
	logWidth        = 680
	logRowsTop      = 92
	logFooter       = logRowsTop + logRowHeight*logPageSize + logDetailHeight + 12
	logHeight       = logFooter + 50
)

type serviceLogWindow struct {
	window, body, caption, title, icons            uintptr
	rows                                           [logPageSize]uintptr
	detail, status, previous, next, counter, empty uintptr

	events          []serviceLogEvent
	readErr         error
	indices         []int
	abnormal        bool
	start, selected int
}

func (t *windowsTray) openServiceLog() error {
	w := &t.logs
	if w.window == 0 {
		if err := t.createServiceLog(); err != nil {
			return err
		}
	}
	w.abnormal = false
	t.refreshServiceLog()
	showServerWindow(w.window)
	return nil
}

func (t *windowsTray) createServiceLog() error {
	w := &t.logs
	cursor, _, _ := loadCursor.Call(0, idcArrow)
	class := windowClass{
		instance: t.instance, className: windows.StringToUTF16Ptr("JumpVNC.Server.ServiceLog"),
		callback: windows.NewCallback(t.serviceLogProc), icon: t.icon, smallIcon: t.icon, cursor: cursor, brush: 6,
	}
	class.size = uint32(unsafe.Sizeof(class))
	if atom, _, err := registerClass.Call(uintptr(unsafe.Pointer(&class))); atom == 0 && !errors.Is(err, windows.ERROR_CLASS_ALREADY_EXISTS) {
		return fmt.Errorf("注册日志窗口失败：%w", err)
	}
	const style = wsCaption | wsSysMenu | wsMinimizeBox | wsClipChildren
	rect := panelRect{Right: logWidth, Bottom: logHeight}
	if ok, _, err := adjustWindowRectEx.Call(uintptr(unsafe.Pointer(&rect)), style, 0, 0); ok == 0 {
		return err
	}
	h, _, err := createWindow.Call(0, uintptr(unsafe.Pointer(class.className)), uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(productName+" · 服务日志"))), style,
		cwUseDefault, cwUseDefault, uintptr(rect.Right-rect.Left), uintptr(rect.Bottom-rect.Top), 0, 0, t.instance, 0)
	if h == 0 {
		return err
	}
	w.window = h
	w.title, w.body, w.caption = panelFont(16, 600), panelFont(14, 400), panelFont(12, 400)
	w.icons, _, _ = gdi32.NewProc("CreateFontW").Call(^uintptr(14), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(windows.StringToUTF16Ptr("Segoe MDL2 Assets"))))
	var failed error
	add := func(class, label string, id, style, font, x, y, width, height uintptr) uintptr {
		if failed != nil {
			return 0
		}
		hwnd, _, err := createWindow.Call(0, uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(class))), uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(label))),
			wsChild|wsVisible|style, x, y, width, height, h, id, t.instance, 0)
		if hwnd == 0 {
			failed = err
			return 0
		}
		sendMessage.Call(hwnd, wmSetFont, font, 0)
		return hwnd
	}
	button := func(text string, id, x, y, width uintptr) uintptr {
		return add("BUTTON", text, id, wsTabStop|0x0b, w.body, x, y, width, 32)
	}
	add("STATIC", "服务日志", idLogTitle, ssNoPrefix, w.title, 24, 20, 180, 25)
	button("全部", idLogAll, 406, 14, 66)
	button("只看异常", idLogAbnormal, 478, 14, 94)
	button("刷新", idLogRefresh, 588, 14, 68)
	add("STATIC", "时间", idLogHeader, ssNoPrefix, w.caption, 36, 66, 120, 20)
	add("STATIC", "事件", idLogHeader, ssNoPrefix, w.caption, 164, 66, 156, 20)
	add("STATIC", "来源", idLogHeader, ssNoPrefix, w.caption, 396, 66, 218, 20)
	for i := range w.rows {
		w.rows[i] = add("BUTTON", "", idLogRow+uintptr(i), wsTabStop|0x0b, w.body, 24, logRowsTop, logWidth-48, logRowHeight)
	}
	w.empty = add("STATIC", "", 0, ssNoPrefix|1, w.body, 24, 180, logWidth-48, 65)
	w.detail = add("EDIT", "", 0, esMultiline|esReadOnly|wsTabStop|wsVScroll|0x40, w.body, 36, 0, logWidth-72, 54)
	w.status = add("STATIC", "", 0, ssNoPrefix, w.caption, 24, logFooter+7, 360, 24)
	w.previous = button("上一页", idLogPrevious, 424, logFooter, 74)
	w.counter = add("STATIC", "", 0, ssNoPrefix|1, w.caption, 498, logFooter+7, 84, 22)
	w.next = button("下一页", idLogNext, 582, logFooter, 74)
	if failed != nil {
		destroyWindow.Call(h)
		return fmt.Errorf("创建日志控件失败：%w", failed)
	}
	return nil
}

func (t *windowsTray) refreshServiceLog() {
	w := &t.logs
	w.events, w.readErr = readServiceLog(t.configPath + ".service.log")
	w.filter()
}

func (w *serviceLogWindow) filter() {
	w.indices = w.indices[:0]
	count := 0
	for i, e := range w.events {
		if e.Abnormal {
			count++
		}
		if !w.abnormal || e.Abnormal {
			w.indices = append(w.indices, i)
		}
	}
	status := fmt.Sprintf("最近 %d 条记录，%d 条异常", len(w.events), count)
	empty := "暂无服务日志"
	if w.readErr != nil && !errors.Is(w.readErr, os.ErrNotExist) {
		status = "日志读取失败"
		empty = "无法读取服务日志，请检查文件和读取权限后刷新。"
	} else if w.abnormal && len(w.events) > 0 {
		empty = "最近的记录中没有异常"
	}
	setControlText(w.status, status)
	setControlText(w.empty, empty)
	w.start = 0
	w.render(-1)
}

func (w *serviceLogWindow) render(selected int) {
	hide := func(h uintptr, hidden bool) {
		if hidden {
			showWindow.Call(h, swHide)
		} else {
			showWindow.Call(h, windows.SW_SHOWNA)
		}
	}
	w.selected = selected
	page := w.indices[w.start:min(w.start+logPageSize, len(w.indices))]
	hide(w.empty, len(page) > 0)
	hide(w.detail, selected < 0 || selected >= len(page))
	rowHeight := uintptr(logRowHeight)
	if selected < 0 {
		rowHeight += logDetailHeight / logPageSize
	}
	y := uintptr(logRowsTop)
	for i, h := range w.rows {
		hide(h, i >= len(page))
		if i >= len(page) {
			continue
		}
		e := w.events[page[i]]
		setControlText(h, logTime(e)+"  "+e.Title+"  "+e.Source)
		setWindowPos.Call(h, 0, 24, y, logWidth-48, rowHeight, 0x14) // SWP_NOZORDER | NOACTIVATE
		y += rowHeight
		if i == selected {
			setWindowPos.Call(w.detail, 0, 36, y+5, 0, 0, 0x15)
			w.showDetail(e)
			y += logDetailHeight
		}
	}
	setControlEnabled(w.previous, w.start > 0)
	setControlEnabled(w.next, w.start+logPageSize < len(w.indices))
	pages := (len(w.indices) + logPageSize - 1) / logPageSize
	hide(w.counter, pages == 0)
	setControlText(w.counter, fmt.Sprintf("%d / %d", w.start/logPageSize+1, pages))
	user32.NewProc("RedrawWindow").Call(w.window, 0, 0, 0x85) // INVALIDATE | ERASE | ALLCHILDREN
}

func logTime(e serviceLogEvent) string {
	if e.Time.IsZero() {
		return "—"
	}
	return e.Time.Format("01/02 15:04:05")
}

func (w *serviceLogWindow) showDetail(e serviceLogEvent) {
	text := e.Detail
	if e.Advice != "" {
		text += "\r\n" + e.Advice
	}
	setControlText(w.detail, text)
	lines, _, _ := sendMessage.Call(w.detail, 0x00ba, 0, 0) // EM_GETLINECOUNT
	var scroll uintptr
	if lines > 2 {
		scroll = 1
	}
	user32.NewProc("ShowScrollBar").Call(w.detail, 1, scroll)
	sendMessage.Call(w.detail, 0x00b1, 0, 0) // EM_SETSEL
}

func (t *windowsTray) serviceLogProc(hwnd uintptr, msg uint32, wp, lp uintptr) uintptr {
	w := &t.logs
	switch msg {
	case wmClose:
		showWindow.Call(hwnd, swHide)
		w.start = 0
		w.events = nil
		w.indices = nil
		setControlText(w.detail, "")
		return 0
	case 2: // WM_DESTROY
		for _, f := range []uintptr{w.title, w.body, w.caption, w.icons} {
			gdi32.NewProc("DeleteObject").Call(f)
		}
		*w = serviceLogWindow{}
		return 0
	case wmCommand:
		if wp>>16 != 0 {
			break
		}
		switch wp {
		case idCancel:
			postMessage.Call(hwnd, wmClose, 0, 0)
		case idLogRefresh:
			t.refreshServiceLog()
		case idLogAll, idLogAbnormal:
			w.abnormal = wp == idLogAbnormal
			w.filter()
		case idLogPrevious:
			w.start = max(0, w.start-logPageSize)
			w.render(-1)
		case idLogNext:
			if w.start+logPageSize < len(w.indices) {
				w.start += logPageSize
				w.render(-1)
			}
		default:
			if wp >= idLogRow && wp < idLogRow+logPageSize {
				i := int(wp - idLogRow)
				if i == w.selected {
					i = -1
				}
				w.render(i)
			}
		}
		return 0
	case 0x0138: // WM_CTLCOLORSTATIC
		id, _, _ := user32.NewProc("GetDlgCtrlID").Call(lp)
		if id == idLogTitle || lp == w.detail {
			return serverControlBrush(wp, serverText, panelWhite)
		}
		if id == idLogHeader {
			return serverControlBrush(wp, serverSecondary, panelSide)
		}
		return serverControlBrush(wp, serverSecondary, panelWhite)
	case 0x0014: // WM_ERASEBKGND
		panelFill(wp, panelRect{0, 0, logWidth, logHeight}, panelWhite)
		panelFill(wp, panelRect{24, 59, logWidth - 24, logRowsTop}, panelSide)
		panelFill(wp, panelRect{24, logFooter - 8, logWidth - 24, logFooter - 7}, serverDivider)
		return 1
	case 0x002b: // WM_DRAWITEM
		d, ok := readPanelDrawItem(lp)
		if !ok {
			break
		}
		if d.ID >= idLogRow && d.ID < idLogRow+logPageSize {
			w.drawRow(&d)
		} else {
			drawServerAction(&d, d.ID == idLogAll && !w.abnormal || d.ID == idLogAbnormal && w.abnormal, true)
		}
		return 1
	}
	r, _, _ := defWindowProc.Call(hwnd, uintptr(msg), wp, lp)
	return r
}

func (w *serviceLogWindow) drawRow(d *panelDrawItem) {
	i := int(d.ID - idLogRow)
	if w.start+i >= len(w.indices) {
		return
	}
	e := w.events[w.indices[w.start+i]]
	dc, r := d.DC, d.Rect
	bg, fg, accent := uintptr(panelWhite), uintptr(serverText), uintptr(serverPrimary)
	icon, arrow := "\ue946", "\ue76c"
	if e.Abnormal {
		fg, accent, icon = serverDanger, serverDanger, "\ue783"
	}
	if w.selected == i {
		bg, arrow = panelMint, "\ue70d"
	}
	panelFill(dc, r, bg)
	panelFill(dc, panelRect{0, r.Bottom - 1, r.Right, r.Bottom}, serverDivider)
	panelTextMode.Call(dc, 1)
	prev, _, _ := panelSelect.Call(dc, w.caption)
	defer panelSelect.Call(dc, prev)
	text := func(value string, left, right int32, font, color uintptr) {
		panelSelect.Call(dc, font)
		panelText(dc, value, panelRect{left, 0, right, r.Bottom}, color, 0x24)
	}
	text(logTime(e), 12, 137, w.caption, serverSecondary)
	text(icon, 140, 160, w.icons, accent)
	text(e.Title, 164, 367, w.body, fg)
	text(e.Source, 372, r.Right-35, w.caption, serverSecondary)
	text(arrow, r.Right-26, r.Right-3, w.icons, serverSecondary)
	if d.State&0x10 != 0 {
		user32.NewProc("DrawFocusRect").Call(dc, uintptr(unsafe.Pointer(&r)))
	}
}
