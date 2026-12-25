package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"runtime"
	"strings"
	"time"
	"unsafe"

	"github.com/Microsoft/go-winio"
	"github.com/jumpserver/jumpvnc/internal/sshgateway"
	"github.com/jumpserver/jumpvnc/internal/vnc"
	"golang.org/x/sys/windows"
)

const confirmPipe = "\\\\.\\pipe\\JumpVNC-Confirmation-v1"

type prompt struct {
	User, Address string
	Until         time.Time
}

func validTray(c net.Conn, session uint32) bool {
	h := windows.Handle(c.(interface{ Fd() uintptr }).Fd())
	var id, pid uint32
	ok, _, _ := pipeClientSession.Call(uintptr(h), uintptr(unsafe.Pointer(&id)))
	if ok == 0 || id != session || windows.GetNamedPipeClientProcessId(h, &pid) != nil {
		return false
	}
	process, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return false
	}
	defer windows.CloseHandle(process)
	path := make([]uint16, 32768)
	size := uint32(len(path))
	exe, err := os.Executable()
	return err == nil && windows.QueryFullProcessImageName(process, 0, &path[0], &size) == nil && strings.EqualFold(exe, windows.UTF16ToString(path[:size]))
}

func confirmConsole(ctx context.Context, user, addr, mode string, _ int) sshgateway.Decision {
	session := windows.WTSGetActiveConsoleSessionId()
	active, known := vnc.ConsolePresence(session)
	if decision := consoleDecision(mode, active, known); decision != "" {
		return decision
	}
	event, err := windows.CreateEvent(nil, 1, 1, windows.StringToUTF16Ptr("Global\\JumpVNC-Confirming"))
	if event != 0 {
		defer windows.CloseHandle(event)
	}
	if err != nil {
		return sshgateway.Unavailable
	}
	// A local-only per-prompt pipe. Only the installed tray in the active console
	// may answer. A stale reply never applies to a subsequent request.
	listener, err := winio.ListenPipe(confirmPipe, &winio.PipeConfig{SecurityDescriptor: "D:P(A;;GA;;;SY)(A;;0x12019b;;;IU)"})
	if err != nil {
		return sshgateway.Unavailable
	}
	defer listener.Close()
	stop := time.AfterFunc(2500*time.Millisecond, func() { listener.Close() })
	defer stop.Stop()
	until, _ := ctx.Deadline()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		ticker := time.NewTicker(250 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if ok, known := vnc.ConsolePresence(session); !known || !ok {
					cancel()
					return
				}
			}
		}
	}()
	defer context.AfterFunc(ctx, func() { listener.Close() })()
	for {
		conn, err := listener.Accept()
		if err != nil {
			return sshgateway.Unavailable
		}
		if !validTray(conn, session) {
			conn.Close()
			continue
		}
		stop.Stop()
		defer conn.Close()
		defer context.AfterFunc(ctx, func() { conn.Close() })()
		conn.SetDeadline(until)
		if json.NewEncoder(conn).Encode(prompt{user, addr, until}) != nil {
			return sshgateway.Unavailable
		}
		var decision sshgateway.Decision
		err = json.NewDecoder(io.LimitReader(conn, 128)).Decode(&decision)
		if !time.Now().Before(until) {
			return sshgateway.Expired
		}
		if ok, known := vnc.ConsolePresence(session); err != nil || !ok || !known || ctx.Err() != nil {
			return sshgateway.Unavailable
		}
		return decision
	}
}

func watchConfirmation(ctx context.Context, instance uintptr) {
	ticker := time.NewTicker(400 * time.Millisecond)
	defer ticker.Stop()
	path := windows.StringToUTF16Ptr(confirmPipe)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			ready, _, _ := kernel32.NewProc("WaitNamedPipeW").Call(uintptr(unsafe.Pointer(path)), 1)
			if ready != 0 {
				readConfirmation(ctx, instance)
			}
		}
	}
}

func readConfirmation(ctx context.Context, instance uintptr) {
	ctx, cancel := context.WithTimeout(ctx, 65*time.Second)
	defer cancel()
	conn, err := winio.DialPipeAccessImpLevel(ctx, confirmPipe, windows.FILE_READ_DATA|windows.FILE_WRITE_DATA|windows.SYNCHRONIZE, winio.PipeImpLevelIdentification)
	if err != nil {
		return
	}
	defer conn.Close()
	service, err := openManagedWindowsService(windows.SERVICE_QUERY_STATUS)
	if err != nil {
		return
	}
	status, err := service.Query()
	service.Close()
	var pid uint32
	if err != nil || windows.GetNamedPipeServerProcessId(windows.Handle(conn.(interface{ Fd() uintptr }).Fd()), &pid) != nil || pid == 0 || pid != status.ProcessId {
		return
	}
	var p prompt
	conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	if json.NewDecoder(io.LimitReader(conn, 4096)).Decode(&p) != nil {
		return
	}
	conn.SetDeadline(p.Until)
	go func() { var b [1]byte; conn.Read(b[:]); cancel() }()
	result := showConfirmation(ctx, instance, p)
	if ctx.Err() == nil {
		json.NewEncoder(conn).Encode(result)
	}
}

const promptResult = 0x8008

var promptProc = windows.NewCallback(func(hwnd, msg, w, l uintptr) uintptr {
	if msg == wmClose || msg == wmCommand {
		if msg == wmClose {
			w = 2
		}
		postMessage.Call(hwnd, promptResult, w&65535, 0)
		return 0
	}
	r, _, _ := defWindowProc.Call(hwnd, msg, w, l)
	return r
})

func showConfirmation(ctx context.Context, instance uintptr, p prompt) sshgateway.Decision {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	cls := windowClass{instance: instance, className: windows.StringToUTF16Ptr("JumpVNC.Confirmation"), callback: promptProc, brush: 6}
	cls.size = uint32(unsafe.Sizeof(cls))
	if atom, _, err := registerClass.Call(uintptr(unsafe.Pointer(&cls))); atom == 0 && !errors.Is(err, windows.ERROR_CLASS_ALREADY_EXISTS) {
		return sshgateway.Unavailable
	}
	metric := func(i uintptr) uintptr { n, _, _ := user32.NewProc("GetSystemMetrics").Call(i); return n }
	h, _, _ := createWindow.Call(8, uintptr(unsafe.Pointer(cls.className)), uintptr(unsafe.Pointer(windows.StringToUTF16Ptr("JumpVNC"))), wsCaption|wsSysMenu, (metric(0)-448)/2, (metric(1)-276)/2, 448, 276, 0, 0, instance, 0)
	if h == 0 {
		return sshgateway.Unavailable
	}
	defer destroyWindow.Call(h)
	font, _, _ := gdi32.NewProc("CreateFontW").Call(^uintptr(13), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(windows.StringToUTF16Ptr("Microsoft YaHei UI"))))
	defer gdi32.NewProc("DeleteObject").Call(font)
	add := func(class, text string, id, x, y, width, height uintptr) uintptr {
		style := uintptr(wsChild | wsVisible)
		if id != 0 {
			style |= wsTabStop
		} else {
			style |= 0x80
		}
		child, _, _ := createWindow.Call(0, uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(class))), uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(text))), style, x, y, width, height, h, id, instance, 0)
		sendMessage.Call(child, wmSetFont, font, 1)
		return child
	}
	add("STATIC", "有人请求远程访问你的电脑", 0, 20, 16, 390, 25)
	add("STATIC", "连接账号    "+p.User+"\r\n来源地址    "+p.Address, 0, 20, 52, 394, 49)
	add("STATIC", "允许控制后，对方可在已有权限内操作电脑。", 0, 20, 105, 392, 24)
	counter := add("STATIC", "", 0, 20, 134, 392, 24)
	deny := add("BUTTON", "拒绝", 2, 100, 174, 96, 32)
	add("BUTTON", "仅查看", 3, 206, 174, 96, 32)
	add("BUTTON", "允许控制", 4, 312, 174, 100, 32)
	if timer, _, _ := setTimer.Call(h, 1, 200, 0); timer == 0 {
		return sshgateway.Unavailable
	}
	defer killTimer.Call(h, 1)
	showWindow.Call(h, 5)
	setForegroundWindow.Call(h)
	user32.NewProc("SetFocus").Call(deny)
	var msg windowMessage
	last := 0
	for ctx.Err() == nil {
		seconds := int((time.Until(p.Until) + time.Second - 1) / time.Second)
		if seconds <= 0 {
			return sshgateway.Expired
		}
		if seconds != last {
			setControlText(counter, fmt.Sprintf("%d 秒后自动拒绝", seconds))
			last = seconds
		}
		r, _, _ := getMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(r) <= 0 {
			return sshgateway.Unavailable
		}
		if msg.window == h && msg.message == promptResult {
			switch msg.wParam {
			case 3:
				return sshgateway.View
			case 4:
				return sshgateway.Control
			}
			return sshgateway.Rejected
		}
		if msg.message == 0x100 && msg.wParam == 27 {
			return sshgateway.Rejected
		}
		if handled, _, _ := isDialogMessage.Call(h, uintptr(unsafe.Pointer(&msg))); handled == 0 {
			translateMessage.Call(uintptr(unsafe.Pointer(&msg)))
			dispatchMessage.Call(uintptr(unsafe.Pointer(&msg)))
		}
	}
	return sshgateway.Unavailable
}
