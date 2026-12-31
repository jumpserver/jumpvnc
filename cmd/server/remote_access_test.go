package main

import (
	"testing"

	"github.com/jumpserver/jumpvnc/internal/sshgateway"
)

func TestRemoteSummary(t *testing.T) {
	r := sshgateway.RemoteConnection{Access: sshgateway.RemoteAccess{Screens: "all", ClipboardKnown: true, Copy: true, Files: "write_only", Folder: "Files"}}
	if d := describeRemote(r, 2, "RDP"); d.scope != "" || d.folder != "" || d.mode != "认证状态未确认" {
		t.Fatal(d)
	}
	r.Authenticated = true
	for _, count := range []int{0, 1, 2, 3} {
		if d := describeRemote(r, count, "RDP"); d.scope != "共享全部屏幕" || d.screens != count {
			t.Fatalf("screen count %d: %+v", count, d)
		}
	}
	d := describeRemote(r, 2, "RDP")
	if !d.all || d.screens != 2 || d.folder != "Files" || d.outgoing != [2]string{"可复制本机文字", "不可下载共享文件"} || d.incoming != [2]string{"不可粘贴文字到本机", "可上传到共享目录"} || d.fileOps != "可重命名、删除目录内的文件" {
		t.Fatal(d)
	}
	r.ViewOnly = true
	r.Access = sshgateway.RemoteAccess{Screens: "primary", ClipboardKnown: true, Files: "disabled"}
	d = describeRemote(r, 2, "RDP")
	if d.scope != "仅共享主屏" || d.all || d.mode != "仅查看画面" || d.folder != "" || d.fileOps != "无共享目录访问权限" || d.outgoing[0] != "不可复制本机文字" {
		t.Fatal(d)
	}
	r.Access.Files = "read_only"
	d = describeRemote(r, 1, "")
	if d.outgoing[1] != "可下载共享文件" || d.incoming[1] != "不可上传到共享目录" || d.fileOps != "不可重命名、删除目录内的文件" {
		t.Fatal(d)
	}
	d = describeRemote(sshgateway.RemoteConnection{Authenticated: true}, 3, "RDP")
	if d.screens != 0 || d.desktop != "" || d.mode != "控制权限未知" || d.incoming[1] != "上传权限未知" {
		t.Fatal(d)
	}
}
