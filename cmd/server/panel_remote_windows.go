package main

import (
	"fmt"
	"slices"
	"time"
	"unsafe"

	"github.com/jumpserver/jumpvnc/internal/sshgateway"
	"golang.org/x/sys/windows"
)

const (
	idRemoteTitle = 1100 + iota
	idRemoteDetail
	idRemoteLabel
	idRemoteAll
	idRemoteList
	idRemoteSelected
	idRemoteDisconnect
	idRemoteBack
	idRemoteFolder
)
const remoteTimer = 3

type remotePage struct {
	summary                                             remoteSummary
	folderIcon, folder, fileOps                         uintptr
	folderWidth, folderHeight                           uintptr
	heading, title, detail, list, info, disconnect, all uintptr
	visible, autoRefresh                                bool
	rows                                                []sshgateway.RemoteConnection
}

func (t *windowsTray) showConnections(show bool) {
	p := &t.panel.remote
	if t.panel.window == 0 {
		return
	}
	p.visible = show
	if show {
		p.summary = remoteSummary{}
		t.setPanelPage(menuConnections)
		timer, _, _ := setTimer.Call(t.panel.window, remoteTimer, 1000, 0)
		p.autoRefresh = timer != 0
		t.refreshRemote(nil)
	} else {
		killTimer.Call(t.panel.window, remoteTimer)
		t.setPanelPage(t.panel.layout.section)
		t.updatePanel()
	}
}

func elapsed(start time.Time) string {
	seconds := max(0, int(time.Since(start).Seconds()))
	return fmt.Sprintf("%02d:%02d:%02d", seconds/3600, seconds/60%60, seconds%60)
}

func remoteRow(row sshgateway.RemoteConnection) string {
	peer := row.Address
	if row.User != "" {
		peer = row.User + " @ " + peer
	}
	mode := remoteMode(row)
	if mode == "可控制键盘和鼠标" {
		mode = "远程控制"
	}
	return fmt.Sprintf("  %s     ·     %s     ·     %s 接入", peer, mode, row.Started.Local().Format("15:04:05"))
}

func (t *windowsTray) selectedRemote() int {
	p := &t.panel.remote
	sel, _, _ := sendMessage.Call(p.list, 0x0188, 0, 0) // LB_GETCURSEL
	if sel >= uintptr(len(p.rows)) {
		return -1
	}
	return int(sel)
}

func (t *windowsTray) updateRemoteSelection() {
	p := &t.panel.remote
	i := t.selectedRemote()
	showPanelControl(p.disconnect, i >= 0)
	if i < 0 {
		p.showFolder(remoteSummary{})
		p.summary = remoteSummary{}
		if len(p.rows) != 0 {
			setControlText(p.info, "")
		}
		return
	}
	r := p.rows[i]
	count, desktop := 0, ""
	if r.Authenticated && r.Access.Screens != "" {
		count, desktop = remoteMonitors(r.Access.SessionID, t.registration == nil)
	}
	d := describeRemote(r, count, desktop)
	if d != p.summary {
		p.showFolder(d)
		p.summary = d
		setControlText(p.title, d.name+"  "+d.mode)
		text := ""
		if r.Authenticated {
			text = fmt.Sprintf("%s  %s\r\n本机 → 对方  %s  %s\r\n对方 → 本机  %s  %s",
				d.scope, d.desktop, d.outgoing[0], d.outgoing[1], d.incoming[0], d.incoming[1])
		}
		setControlText(p.info, text)
		user32.NewProc("InvalidateRect").Call(p.title, 0, 0)
		user32.NewProc("InvalidateRect").Call(p.info, 0, 0)
	}
	separator := "     "
	if len(r.Address) > 26 {
		separator = "\r\n"
	}
	setControlText(p.detail, r.Address+separator+r.Started.Local().Format("01/02 15:04:05")+" 接入     已连接 "+elapsed(r.Started))
}

func (p *remotePage) showFolder(d remoteSummary) {
	setControlText(p.folder, d.folder)
	setControlText(p.fileOps, d.fileOps)
	p.layoutFolder()
	showPanelControl(p.folderIcon, d.fileOps != "")
	showPanelControl(p.folder, d.folder != "")
	showPanelControl(p.fileOps, d.fileOps != "")
}

func (p *remotePage) layoutFolder() {
	// Measure the wrapped edit at its actual width and keep the permissions visible.
	const flags = 0x14 // NOZORDER | NOACTIVATE
	y := uintptr(328)
	if length, _, _ := getWindowTextLength.Call(p.folder); length != 0 {
		setWindowPos.Call(p.folder, 0, 291, y, p.folderWidth, p.folderHeight, flags)
		lines, _, _ := sendMessage.Call(p.folder, 0xBA, 0, 0) // EM_GETLINECOUNT
		height := min(lines*21+2, p.folderHeight-28)
		setWindowPos.Call(p.folder, 0, 291, y, p.folderWidth, height, flags)
		y += height + 5
	}
	setWindowPos.Call(p.fileOps, 0, 291, y, p.folderWidth, 22, flags)
}

func (t *windowsTray) refreshRemote(ids []string) {
	t.setRemoteRows(t.remoteConnections(ids))
}

func (t *windowsTray) setRemoteRows(rows []sshgateway.RemoteConnection, err error) {
	p := &t.panel.remote
	if err != nil {
		rows = nil
	}
	selection := ""
	if i := t.selectedRemote(); i >= 0 {
		selection = p.rows[i].ID
	}
	changed := !slices.Equal(rows, p.rows)
	p.rows = rows
	if changed {
		sendMessage.Call(p.list, 0x0184, 0, 0) // LB_RESETCONTENT
		selected := 0
		for i, r := range rows {
			value := windows.StringToUTF16Ptr(remoteRow(r))
			sendMessage.Call(p.list, 0x0180, 0, uintptr(unsafe.Pointer(value)))
			if r.ID == selection {
				selected = i
			}
		}
		if len(rows) > 0 {
			sendMessage.Call(p.list, 0x0186, uintptr(selected), 0)
		}
	}
	heading := fmt.Sprintf("桌面连接   %d", len(rows))
	if len(rows) == 0 {
		title, detail, reason := "暂无连接", "Viewer 连入后，可在这里查看和断开连接。", ""
		if err != nil {
			heading = "桌面连接   —"
			title, detail, reason = "无法获取连接列表", "", err.Error()
			if p.visible && p.autoRefresh {
				detail = "正在自动重试。"
			}
		}
		p.summary = remoteSummary{}
		setControlText(p.title, title)
		setControlText(p.detail, detail)
		setControlText(p.info, reason)
	}
	setControlText(p.heading, heading)

	showPanelControl(p.all, len(rows) > 1)
	t.updateRemoteSelection()
}

func (p *managementWindow) confirmDisconnectAll(count int) bool {
	var r panelRect
	if ok, _, _ := user32.NewProc("GetWindowRect").Call(p.remote.all, uintptr(unsafe.Pointer(&r))); ok == 0 {
		return false
	}
	menu, _, _ := createPopupMenu.Call()
	if menu == 0 {
		return false
	}
	defer destroyMenu.Call(menu)
	label := windows.StringToUTF16Ptr(fmt.Sprintf("断开全部（%d）", count))
	if ok, _, _ := appendMenu.Call(menu, 0, idRemoteAll, uintptr(unsafe.Pointer(label))); ok == 0 {
		return false
	}
	const tpmRightAlign = 0x8
	command, _, _ := trackPopupMenu.Call(menu, tpmReturnCommand|tpmRightAlign, uintptr(r.Right), uintptr(r.Bottom+4), 0, p.window, 0)
	if command != idRemoteAll || !p.remote.visible {
		return false
	}
	message := windows.StringToUTF16Ptr(fmt.Sprintf("确定要断开这 %d 个桌面连接吗？", count))
	answer, _ := windows.MessageBox(windows.HWND(p.window), message, windows.StringToUTF16Ptr("断开全部连接"),
		windows.MB_OKCANCEL|windows.MB_ICONWARNING|windows.MB_DEFBUTTON2)
	return answer == 1 // IDOK
}

func (p *remotePage) confirmedIDs(confirm func(int) bool) []string {
	if len(p.rows) < 2 {
		return nil
	}
	// Both native popups pump timer messages. Never include a later arrival.
	ids := make([]string, len(p.rows))
	for i, row := range p.rows {
		ids[i] = row.ID
	}
	if !confirm(len(ids)) {
		return nil
	}
	return ids
}

func (t *windowsTray) disconnectRemote(all bool) {
	p := &t.panel.remote
	var ids []string
	if all {
		ids = p.confirmedIDs(t.panel.confirmDisconnectAll)
	} else if i := t.selectedRemote(); i >= 0 {
		ids = []string{p.rows[i].ID}
	}
	if len(ids) > 0 && p.visible && !t.closing {
		t.refreshRemote(ids)
	}
}
