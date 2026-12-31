package main

import (
	"encoding/json"
	"fmt"
	"net/netip"
	"strings"
	"time"
	"unicode"

	"github.com/jumpserver/jumpvnc/internal/sshgateway"
)

type serviceLogEvent struct {
	Time                          time.Time
	Title, Source, Detail, Advice string
	Abnormal                      bool
}

var serviceEventTitles = map[string]string{
	"vnc.console.restarting":              "正在重启桌面服务",
	"vnc.console.sas_received":            "收到 Ctrl+Alt+Del 请求",
	"vnc.console.sas_call":                "正在发送 Ctrl+Alt+Del",
	"vnc.console.sas_api_returned":        "系统已处理按键请求",
	"vnc.console.sas_failed":              "发送 Ctrl+Alt+Del 失败",
	"vnc.desktop.stop":                    "停止桌面采集失败",
	"vnc.desktop.terminate":               "结束桌面进程失败",
	"vnc.watermark.retry":                 "正在重试更新水印",
	"vnc.watermark.invalid_config":        "水印配置读取失败",
	"vnc.compatibility.ready":             "VNC 兼容连接已就绪",
	"windows_login.sas_unavailable":       "无法发送登录组合键",
	"windows_login.switch_lock_requested": "已请求锁定桌面",
}

func parseServiceEvent(line []byte) serviceLogEvent {
	var r struct {
		Time, Level, Msg, User, Method, Result, Reason, Event, Error string
		Listen, Code, Message, Operation                             string
		Source                                                       string `json:"source_ip"`
		SVNCCode                                                     string `json:"svnc_code"`
		BytesRead                                                    uint64 `json:"bytes_read"`
		BytesWritten                                                 uint64 `json:"bytes_written"`
		Session                                                      uint32 `json:"console_session"`
		Duration                                                     int64  `json:"duration_ms"`
		RDP                                                          bool
	}
	e := serviceLogEvent{Source: "本机"}
	if json.Unmarshal(line, &r) != nil || r.Msg == "" {
		e.Title, e.Source, e.Detail, e.Abnormal = "无法解析日志", "—", "记录不完整或格式不受支持。", true
		return e
	}
	if t, err := time.Parse(time.RFC3339Nano, r.Time); err == nil {
		e.Time = t.Local()
	}
	if _, err := netip.ParseAddr(r.Source); err == nil && !strings.ContainsRune(r.Source, 0) {
		e.Source = r.Source
	} else if r.Source != "" {
		e.Source = "—"
	}

	// The gateway records unsuccessful requests at INFO, including SSH authentication.
	e.Abnormal = r.Level == "ERROR" || r.Level == "WARN" || r.Error != "" || r.Reason == "io_error" || r.Msg == "policy.denied"
	switch r.Result {
	case "denied", "failed", "interrupted", "handshake_failed":
		e.Abnormal = true
	}
	switch {
	case r.Msg == "ssh.auth" && r.Result == "success":
		e.Title, e.Detail = "身份验证通过", "已通过 SSH 身份验证。"
		if r.Method == "password" {
			e.Detail = "密码认证通过。"
		}
	case r.Msg == "ssh.auth" && r.Result == "denied":
		e.Title, e.Detail, e.Advice = "身份验证失败", "SSH 身份验证未通过。", "核对账号和认证方式后重试。"
		if r.Method == "password" {
			e.Detail, e.Advice = "密码认证未通过。", "核对账号和连接密码后重试。"
		}
	case r.Msg == "ssh.connection" && r.Result == "handshake_failed":
		e.Title, e.Detail, e.Advice = "连接握手失败", "未能建立 SSH 连接。", "检查连接协议和端口。"
	case r.Reason == "backend_unavailable":
		e.Abnormal = true
		e.Title, e.Detail, e.Advice = "桌面服务不可用", "未能连接到桌面服务。", "确认桌面服务已就绪后重试。"
	case r.Msg == "vnc.session" && r.Event == "start":
		e.Title, e.Detail = "桌面通道已打开", "已建立桌面传输通道。"
	case r.Msg == "vnc.session" && r.Event == "end":
		e.Title, e.Detail = "桌面连接已结束", "桌面传输已结束。"
		if r.Reason == "io_error" {
			e.Title, e.Detail, e.Advice = "桌面连接中断", "数据传输发生错误。", "检查两端网络后重连。"
		}
		if r.Duration >= 60000 {
			e.Detail += fmt.Sprintf("连接时长 %d 分 %d 秒。", r.Duration/60000, r.Duration/1000%60)
		} else if r.Duration >= 1000 {
			e.Detail += fmt.Sprintf("连接时长 %d 秒。", r.Duration/1000)
		}
	case r.Msg == "svnc.confirmation":
		switch sshgateway.Decision(r.Result) {
		case sshgateway.Control:
			e.Title = "已允许远程控制"
		case sshgateway.View:
			e.Title = "已允许仅查看"
		case sshgateway.Rejected:
			e.Title, e.Abnormal = "已拒绝远程连接", true
		case sshgateway.Expired:
			e.Title, e.Abnormal = "连接确认超时", true
		case sshgateway.Unavailable:
			e.Title, e.Abnormal = "无法发起连接确认", true
		case sshgateway.Busy:
			e.Title, e.Abnormal = "正在处理其他连接确认", true
		}
	case r.Msg == "sftp.session" && r.Event == "start":
		e.Title = "文件传输通道已打开"
	case r.Msg == "sftp.session" && r.Result == "interrupted":
		e.Title, e.Advice = "文件传输中断", "检查网络并核对文件是否传输完整。"
	case r.Msg == "sftp.session" && r.Result == "success":
		e.Title = "文件传输通道已关闭"
	case r.Msg == "sftp.operation" && (r.Result == "success" || r.Result == "failed"):
		op := map[string]string{
			"List": "浏览目录", "Stat": "查询文件属性", "Lstat": "查询文件属性",
			"Mkdir": "创建目录", "Rmdir": "删除目录", "Remove": "删除文件",
			"Rename": "移动或重命名", "PosixRename": "移动或重命名",
			"Get": "读取文件", "Put": "写入文件", "Open": "打开文件",
		}[r.Operation]
		if op == "" {
			op = "文件操作"
		}
		e.Title = op + "成功"
		e.Detail = "文件传输通道"
		if r.Result == "failed" {
			e.Title, e.Advice = op+"失败", "检查共享目录、文件路径和访问权限。"
			if r.Operation == "Stat" || r.Operation == "Lstat" {
				e.Detail = "上传前检查同名文件时，文件不存在也会产生这条记录。"
				e.Advice = "如需确认上传结果，请查看后续的写入记录。"
			}
		}
		if r.BytesRead != 0 || r.BytesWritten != 0 {
			e.Detail = fmt.Sprintf("读取 %d 字节，写入 %d 字节", r.BytesRead, r.BytesWritten)
		}
	case r.Msg == "policy.denied":
		e.Title, e.Detail = "请求被拒绝", "请求未通过服务端策略检查。"
	case r.Msg == "ssh.forward" && r.Result == "allowed":
		e.Title = "已允许端口转发"
	case r.Msg == "ssh.forward":
		e.Title = "端口转发未完成"
	case r.Msg == "service.error" || r.Msg == "agent.error" || r.Msg == "vnc.console.retry":
		e.Abnormal = true
		e.Title, e.Detail, e.Advice = serviceFailure(r.Error)
		if r.Msg == "vnc.console.retry" {
			e.Title = "正在重试启动桌面服务"
		}
	case r.Msg == "ssh.ready":
		e.Title, e.Detail = "连接服务已就绪", "SSH 服务已开始监听 "+r.Listen
	case r.Msg == "vnc.ready":
		e.Title = "远程桌面已就绪"
		if r.Session != 0 {
			e.Detail = fmt.Sprintf("桌面会话 %d", r.Session)
			if r.RDP {
				e.Detail += "（RDP）"
			}
		}
	case r.Msg == "vnc.desktop.changed":
		e.Title = "共享桌面已切换"
	case r.Msg == "vnc.backend":
		e.Title = "桌面服务记录"
		e.Detail = fmt.Sprintf("%.128s", r.Message)
	case r.Msg == "vnc.watermark":
		e.Title = "画面水印已更新"
		if r.Code != "" {
			e.Detail = "水印编号 " + r.Code
		}
	case r.Msg == "vnc.console.sas_skipped":
		e.Title, e.Abnormal = "未发送 Ctrl+Alt+Del", true
	default:
		e.Title = serviceEventTitles[r.Msg]
	}
	if e.Title == "" {
		e.Title = "其他服务事件"
		if e.Abnormal {
			e.Title = "服务异常"
		}
		e.Detail = r.Msg
	}
	if e.Detail == "" {
		e.Detail = e.Title
	}
	if r.SVNCCode != "" {
		e.Detail += " " + r.SVNCCode
	}
	if r.User != "" {
		e.Detail = fmt.Sprintf("%.32s　%s", r.User, e.Detail)
	}
	e.Detail = strings.TrimSpace(strings.Map(func(c rune) rune {
		if unicode.IsControl(c) {
			return ' '
		}
		return c
	}, e.Detail))
	return e
}

// Match known error prefixes without exposing arbitrary paths or credentials in the summary.
func serviceFailure(reason string) (title, detail, advice string) {
	switch {
	case strings.HasPrefix(reason, "load configuration:"):
		return "配置加载失败", "无法读取或解析服务配置。", "检查配置文件的路径、格式和读取权限。"
	case strings.HasPrefix(reason, "open SFTP root:"):
		return "共享目录不可用", "服务无法打开文件传输目录。", "检查共享目录是否存在、服务是否有权访问。"
	case strings.HasPrefix(reason, "listen for SSH:"), strings.HasPrefix(reason, "listen for VNC compatibility:"), strings.HasPrefix(reason, "VNC backend port is unavailable:"):
		title = "SSH 监听失败"
		if strings.HasPrefix(reason, "listen for VNC") {
			title = "VNC 兼容端口监听失败"
		} else if strings.HasPrefix(reason, "VNC backend") {
			title = "桌面服务端口不可用"
		}
		if strings.Contains(reason, "address already in use") || strings.Contains(reason, "Only one usage of each socket address") || strings.Contains(reason, "每个套接字地址") {
			return title, "监听端口已被占用。", "检查占用该端口的程序，或更换监听端口。"
		}
		return title, "无法监听指定地址。", "检查监听地址和端口是否可用。"
	case strings.HasPrefix(reason, "waiting for Windows desktop session:"), strings.HasPrefix(reason, "select Windows desktop:"), strings.HasPrefix(reason, "check Windows desktop:"):
		return "桌面会话不可用", "未能获取 Windows 桌面会话。", "确认本机有可用的 Windows 桌面会话。"
	case strings.HasPrefix(reason, "waiting for capture worker:"), strings.HasPrefix(reason, "waiting for RFB at "):
		return "桌面启动超时", "桌面采集或传输服务未及时就绪。", "若持续重试，请检查桌面服务进程是否正在运行。"
	case strings.Contains(reason, "VNC backend exited"), strings.HasPrefix(reason, "exit status "):
		return "桌面进程已退出", "桌面服务进程意外退出。", "请检查本机桌面会话是否可用。"
	}
	return "服务出错", "服务运行时发生错误。", "请检查服务配置和运行状态。"
}
