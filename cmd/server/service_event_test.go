package main

import (
	"strings"
	"testing"
	"time"
)

func TestParseServiceEvent(t *testing.T) {
	line := `{"time":"2026-12-30T16:35:02.125+08:00","msg":"vnc.session","level":"INFO","source_ip":"2001:db8::1","user":"vncuser","event":"end","reason":"io_error","duration_ms":72000}`
	e := parseServiceEvent([]byte(line))
	if !e.Time.Equal(time.Date(2026, 12, 30, 8, 35, 2, 125000000, time.UTC)) || e.Time.Location() != time.Local || e.Source != "2001:db8::1" {
		t.Fatalf("metadata = %+v", e)
	}
	if !e.Abnormal || e.Title != "桌面连接中断" || !strings.Contains(e.Detail, "vncuser") || !strings.Contains(e.Detail, "1 分 12 秒") || e.Advice == "" {
		t.Fatalf("interruption = %+v", e)
	}
	for _, tc := range []struct {
		line, title string
		abnormal    bool
	}{
		{`{"level":"INFO","msg":"ssh.auth","result":"denied"}`, "身份验证失败", true},
		{`{"msg":"ssh.auth","result":"success"}`, "身份验证通过", false},
		{`{"msg":"ssh.connection","result":"handshake_failed"}`, "连接握手失败", true},
		{`{"msg":"vnc.subsystem","result":"failed","reason":"backend_unavailable","svnc_code":"SVNC-3001"}`, "桌面服务不可用", true},
		{`{"msg":"sftp.session","result":"interrupted","event":"end"}`, "文件传输中断", true},
		{`{"msg":"sftp.operation","result":"failed"}`, "文件操作失败", true},
		{`{"msg":"sftp.operation","operation":"Stat","result":"failed"}`, "查询文件属性失败", true},
		{`{"msg":"sftp.operation","operation":"Put","result":"failed"}`, "写入文件失败", true},
		{`{"msg":"sftp.operation","operation":"List","result":"success"}`, "浏览目录成功", false},
		{`{"msg":"policy.denied"}`, "请求被拒绝", true},
		{`{"msg":"svnc.confirmation","result":"SVNC-5002"}`, "连接确认超时", true},
		{`{"msg":"svnc.confirmation","result":"view"}`, "已允许仅查看", false},
		{`{"msg":"vnc.ready","console_session":97,"rdp":true}`, "远程桌面已就绪", false},
		{`{"msg":"vnc.session","event":"end","reason":"eof"}`, "桌面连接已结束", false},
		{`{"msg":"future","level":"INFO"}`, "其他服务事件", false},
		{`{"msg":"future","level":"WARN"}`, "服务异常", true},
		{`{"msg":"service.error","level":"ERROR"}`, "服务出错", true},
		{`{"msg":"broken"`, "无法解析日志", true},
	} {
		e := parseServiceEvent([]byte(tc.line))
		if e.Title != tc.title || e.Abnormal != tc.abnormal || e.Detail == "" {
			t.Errorf("parse %s = %+v", tc.line, e)
		}
	}
}

func TestServiceEventSafeText(t *testing.T) {
	for _, line := range []string{"bad\x00line", `{"user":"a\n\u0000b","source_ip":"fe80::1%zone\u0000","msg":"future\u0000"}`} {
		e := parseServiceEvent([]byte(line))
		if strings.ContainsAny(e.Source+e.Title+e.Advice+e.Detail, "\x00\r\n") {
			t.Fatalf("unsafe text = %+v", e)
		}
	}
}

func TestServiceEventDetails(t *testing.T) {
	for _, tc := range []struct{ line, detail string }{
		{`{"msg":"service.error","error":"listen for SSH: bind: address already in use"}`, "端口已被占用"},
		{`{"msg":"service.error","error":"listen for SSH: bind: access denied"}`, "无法监听指定地址"},
		{`{"msg":"service.error","error":"load configuration: private/path"}`, "服务配置"},
		{`{"msg":"vnc.console.retry","error":"waiting for Windows desktop session: context deadline exceeded"}`, "Windows 桌面会话"},
		{`{"msg":"vnc.console.retry","error":"waiting for capture worker: context deadline exceeded"}`, "未及时就绪"},
	} {
		e := parseServiceEvent([]byte(tc.line))
		if !e.Abnormal || e.Advice == "" || !strings.Contains(e.Detail, tc.detail) || strings.Contains(e.Detail, "private/path") {
			t.Errorf("parse %s = %+v", tc.line, e)
		}
	}
	e := parseServiceEvent([]byte(`{"msg":"sftp.operation","operation":"Put","path":"private/path","result":"success","bytes_written":425}`))
	if e.Abnormal || e.Title != "写入文件成功" || !strings.Contains(e.Detail, "写入 425 字节") || strings.Contains(e.Detail, "private/path") {
		t.Errorf("file operation = %+v", e)
	}
	e = parseServiceEvent([]byte(`{"msg":"sftp.operation","operation":"Lstat","result":"failed"}`))
	if !e.Abnormal || !strings.Contains(e.Advice, "后续的写入记录") {
		t.Errorf("pre-upload check = %+v", e)
	}
}
