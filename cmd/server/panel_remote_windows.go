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
)
const remoteTimer = 3

type remotePage struct {
	summary                                             remoteSummary
	heading, title, detail, list, info, disconnect, all uintptr
	visible                                             bool
	rows                                                []sshgateway.RemoteConnection
}

func (t *windowsTray) showConnections(show bool) {
	p := &t.panel.remote
	if t.panel.window == 0 {
		return
	}
	p.visible = show
	if show {
		t.setPanelPage(menuConnections)
		t.refreshRemote(nil)
		setTimer.Call(t.panel.window, remoteTimer, 1000, 0)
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
	setControlEnabled(p.disconnect, i >= 0)
	if i < 0 {
		p.summary = remoteSummary{}
		setControlText(p.info, "")
		return
	}
	r := p.rows[i]
	count, desktop := 0, ""
	if r.Authenticated && r.Access.Screens != "" {
		count, desktop = remoteMonitors(r.Access.SessionID, t.registration == nil)
	}
	d := describeRemote(r, count, desktop)
	if d != p.summary {
		p.summary = d
		setControlText(p.title, d.name+"  "+d.mode)
		text := ""
		if r.Authenticated {
			text = fmt.Sprintf("%s  %s\r\n本机 → 对方  %s  %s\r\n对方 → 本机  %s  %s\r\n%s  %s",
				d.scope, d.desktop, d.outgoing[0], d.outgoing[1], d.incoming[0], d.incoming[1], d.folder, d.fileOps)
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

func (t *windowsTray) refreshRemote(ids []string) {
	p := &t.panel.remote
	rows, err := t.remoteConnections(ids)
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
	setControlText(p.heading, fmt.Sprintf("桌面连接   %d", len(rows)))
	if len(rows) == 0 {
		title, detail := "暂无连接", "Viewer 连入后，可在这里查看和断开连接。"
		if err != nil {
			title, detail = "无法获取连接", err.Error()
		}
		p.summary = remoteSummary{}
		setControlText(p.title, title)
		setControlText(p.detail, detail)
	}

	setControlEnabled(p.all, len(rows) > 0)
	t.updateRemoteSelection()
}

func (t *windowsTray) disconnectRemote(all bool) {
	p := &t.panel.remote
	var ids []string
	if all {
		for _, row := range p.rows {
			ids = append(ids, row.ID)
		}
	} else if i := t.selectedRemote(); i >= 0 {
		ids = []string{p.rows[i].ID}
	}
	if len(ids) > 0 {
		t.refreshRemote(ids)
	}
}
