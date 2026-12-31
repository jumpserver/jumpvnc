package main

import "github.com/jumpserver/jumpvnc/internal/sshgateway"

type remoteSummary struct {
	name, mode, scope, desktop string
	screens                    int
	all                        bool
	outgoing, incoming         [2]string
	folder, fileOps            string
}

func remoteMode(r sshgateway.RemoteConnection) string {
	switch {
	case !r.Authenticated:
		return "认证状态未确认"
	case r.ViewOnly:
		return "仅查看画面"
	case r.Access.Screens == "" && !r.Access.ClipboardKnown:
		return "控制权限未知"
	default:
		return "可控制键盘和鼠标"
	}
}

func describeRemote(r sshgateway.RemoteConnection, screens int, desktop string) remoteSummary {
	d := remoteSummary{name: r.User, mode: remoteMode(r)}
	if d.name == "" {
		d.name = "桌面连接"
	}
	if !r.Authenticated {
		return d
	}
	a := r.Access
	d.scope = "共享范围未知"
	switch a.Screens {
	case "primary":
		d.scope = "仅共享主屏"
	case "all":
		d.all = true
		d.scope = "共享全部屏幕"
	}
	if d.all || a.Screens == "primary" {
		d.screens, d.desktop = screens, desktop
	}
	grant := func(ok bool, action string) string {
		if ok {
			return "可" + action
		}
		return "不可" + action
	}
	d.outgoing[0], d.incoming[0] = "复制权限未知", "粘贴权限未知"
	if a.ClipboardKnown {
		d.outgoing[0] = grant(a.Copy, "复制本机文字")
		d.incoming[0] = grant(a.Paste, "粘贴文字到本机")
	}
	switch a.Files {
	case "disabled", "read_only", "write_only", "read_write":
		write := a.Files == "write_only" || a.Files == "read_write"
		d.outgoing[1] = grant(a.Files == "read_only" || a.Files == "read_write", "下载共享文件")
		d.incoming[1] = grant(write, "上传到共享目录")
		if a.Files == "disabled" {
			d.fileOps = "无共享目录访问权限"
		} else {
			d.folder = a.Folder
			d.fileOps = grant(write, "重命名、删除目录内的文件")
		}
	default:
		d.outgoing[1], d.incoming[1] = "下载权限未知", "上传权限未知"
	}
	return d
}
