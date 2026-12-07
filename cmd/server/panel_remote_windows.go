package main

import (
	"fmt"
	"slices"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"github.com/jumpserver/jumpvnc/internal/sshgateway"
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
	heading, title, detail, list, labels, info, disconnect, all uintptr
	visible                                                     bool
	rows                                                        []sshgateway.RemoteConnection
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

func remoteMode(row sshgateway.RemoteConnection) string {
	mode := "桌面通道"
	if row.Authenticated {
		mode = "远程控制"
		if row.ViewOnly {
			mode = "仅查看"
		}
	}
	return mode
}

func remoteRow(row sshgateway.RemoteConnection) string {
	peer := row.Address
	if row.User != "" {
		peer = row.User + " @ " + peer
	}
	return fmt.Sprintf("  %s     ·     %s     ·     %s 接入", peer, remoteMode(row), row.Started.Local().Format("15:04:05"))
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
		setControlText(p.labels, "")
		setControlText(p.info, "")
		return
	}
	r := p.rows[i]
	name := r.User
	if name == "" {
		name = "桌面连接"
	}
	setControlText(p.title, name)
	setControlText(p.detail, remoteMode(r))
	setControlText(p.labels, "来源地址\r\n\r\n接入时间\r\n\r\n连接时长")
	setControlText(p.info, fmt.Sprintf("%s\r\n\r\n%s\r\n\r\n%s", r.Address, r.Started.Local().Format("2006/01/02  15:04:05"), elapsed(r.Started)))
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
