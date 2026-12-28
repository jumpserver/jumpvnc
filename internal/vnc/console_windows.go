package vnc

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"path/filepath"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/jumpserver/jumpvnc/internal/config"
)

type rfbHost struct {
	token   string
	pid     uint32
	session atomic.Uint32
}

// A confirmation is bound to one desktop. Only unprompted RDP sharing may
// keep the Session 0 RFB listener across interactive worker replacements.
func StartConsole(ctx context.Context, cfg config.VNC, log *slog.Logger, logPath string) (Backend, error) {
	probe, err := net.Listen("tcp4", cfg.Listen)
	if err != nil {
		return Backend{}, fmt.Errorf("VNC backend port is unavailable: %w", err)
	}
	probe.Close()
	if !cfg.ConnectToRDPSession || cfg.ConfirmationEnabled() {
		return startConsoleWorker(ctx, cfg, log, logPath, nil)
	}
	cmd, err := command(ctx, cfg)
	if err != nil {
		return Backend{}, err
	}
	host := &rfbHost{token: rand.Text()[:26]}
	cmd.Args = append(cmd.Args, "--rfb-host", host.token, "--log-file", logPath)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
	if err := cmd.Start(); err != nil {
		return Backend{}, fmt.Errorf("launch RFB host: %w", err)
	}
	host.pid = uint32(cmd.Process.Pid)
	exited := make(chan error, 1)
	go func() {
		exited <- cmd.Wait()
		close(exited)
	}()
	stop := func() {
		_ = cmd.Process.Kill()
		<-exited
	}
	if err := waitForRFB(ctx, cfg, exited, func(ctx context.Context) (net.Conn, error) {
		return dialConsoleProcess(ctx, cfg.Listen, host.pid)
	}); err != nil {
		stop()
		return Backend{}, err
	}
	workers := SuperviseConsole(ctx, func(ctx context.Context) (Backend, error) {
		return startConsoleWorker(ctx, cfg, log, logPath, host)
	}, log)
	return Backend{
		Exited: exited,
		Stop:   func() { workers.Stop(); stop() },
		Dial: func(ctx context.Context) (Desktop, error) {
			desktop, err := workers.Dial(ctx)
			if err != nil {
				return Desktop{}, err
			}
			return desktop.followSession(&host.session), nil
		},
	}, nil
}

func startConsoleWorker(ctx context.Context, cfg config.VNC, log *slog.Logger, logPath string, host *rfbHost) (Backend, error) {
	cmd, err := command(ctx, cfg)
	if err != nil {
		return Backend{}, err
	}
	startup, cancel := context.WithTimeout(ctx, time.Duration(cfg.StartupTimeoutSeconds)*time.Second)
	defer cancel()
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	var target DesktopSession
	for {
		target, err = ActiveDesktopSession(cfg.ConnectToRDPSession)
		if err != nil {
			return Backend{}, fmt.Errorf("select Windows desktop: %w", err)
		}
		if target.ID != 0 && target.ID != ^uint32(0) {
			break
		}
		select {
		case <-startup.Done():
			return Backend{}, fmt.Errorf("waiting for Windows desktop session: %w", startup.Err())
		case <-ticker.C:
		}
	}

	eventName := `Global\JumpVNC-SAS-` + rand.Text()
	event, err := consoleEvent(eventName)
	if err != nil {
		return Backend{}, fmt.Errorf("create console SAS event: %w", err)
	}
	session := target.ID
	args := append(cmd.Args, "--console-session", fmt.Sprint(session), "--log-file", logPath, "--sas-event", eventName)
	if target.RDP {
		args = append(args, "--rdp-session")
	}
	if cfg.ConfirmationEnabled() {
		args = append(args, "--confirm")
	}
	var ready, shutdown windows.Handle
	if host != nil {
		args = append(args, "--capture-worker", host.token)
		ready, err = consoleEvent(eventName + "-Ready")
		if err != nil {
			windows.CloseHandle(event)
			return Backend{}, fmt.Errorf("create worker ready event: %w", err)
		}
		defer windows.CloseHandle(ready)
		shutdown, err = consoleEvent(eventName + "-Stop")
		if err != nil {
			windows.CloseHandle(event)
			return Backend{}, fmt.Errorf("create worker stop event: %w", err)
		}
	}
	child, err := launchConsoleProcess(session, cmd.Path, args)
	if err != nil {
		windows.CloseHandle(event)
		if shutdown != 0 {
			windows.CloseHandle(shutdown)
		}
		return Backend{}, fmt.Errorf("launch VNC backend in Windows session %d: %w", session, err)
	}
	process := child.Process
	exited, waited := make(chan error, 1), make(chan struct{})
	go func() {
		defer close(waited)
		exited <- waitConsoleProcess(child.Process, event, target, cfg.ConnectToRDPSession, log, logPath)
	}()
	stop := func() {
		var grace uint32
		if host != nil {
			host.session.Store(0)
			defer windows.CloseHandle(shutdown)
			if err := windows.SetEvent(shutdown); err == nil {
				grace = 2000
			} else {
				log.Warn("vnc.desktop.stop", "session", session, "error", err)
			}
		}
		// A desktop change can end the monitor before the old worker exits.
		if result, _ := windows.WaitForSingleObject(process, grace); result != windows.WAIT_OBJECT_0 {
			if err := windows.TerminateProcess(process, 0); err != nil {
				log.Warn("vnc.desktop.terminate", "session", session, "error", err)
			}
			if _, err := windows.WaitForSingleObject(process, windows.INFINITE); err != nil {
				log.Warn("vnc.desktop.stop", "session", session, "error", err)
			}
		}
		<-waited
		windows.CloseHandle(process)
		windows.CloseHandle(event)
	}
	checkTarget := func() error {
		current, err := ActiveDesktopSession(cfg.ConnectToRDPSession)
		if err == nil && current != target {
			return errDesktopChanged
		}
		return err
	}
	pid := child.ProcessId
	if host != nil {
		pid = host.pid
		err = waitForCapture(startup, ready, exited)
		if err == nil {
			err = checkTarget()
		}
	} else {
		err = waitForRFB(startup, cfg, exited, func(ctx context.Context) (net.Conn, error) {
			return dialConsoleProcess(ctx, cfg.Listen, pid)
		})
	}
	if err != nil {
		stop()
		return Backend{}, err
	}
	if host != nil {
		host.session.Store(session)
	}
	log.Info("vnc.ready", "engine", cfg.Engine, "listen", cfg.Listen, "console_session", session, "rdp", target.RDP)
	return Backend{Exited: exited, Stop: stop, Dial: func(ctx context.Context) (Desktop, error) {
		if err := checkTarget(); err != nil {
			return Desktop{}, err
		}
		conn, err := dialConsoleProcess(ctx, cfg.Listen, pid)
		desktop := Desktop{TCPConn: conn, Session: target}
		if err == nil && !target.RDP && cfg.Engine == "libvncserver" && !cfg.ViewOnly && !cfg.Compatibility.Enabled {
			desktop.Control = newConsoleControl(session, child.ProcessId, eventName, cfg.ConnectToRDPSession)
			desktop.ConsoleAccount = func() string { return consoleAccount(session) }
		}
		return desktop, err
	}}, nil
}

func waitForCapture(ctx context.Context, ready windows.Handle, exited <-chan error) error {
	for {
		select {
		case err := <-exited:
			return ExitError("capture worker", err)
		case <-ctx.Done():
			return fmt.Errorf("waiting for capture worker: %w", ctx.Err())
		default:
		}
		result, err := windows.WaitForSingleObject(ready, 50)
		if err != nil || result == windows.WAIT_OBJECT_0 {
			return err
		}
	}
}

func launchConsoleProcess(session uint32, executable string, args []string) (windows.ProcessInformation, error) {
	var process windows.ProcessInformation
	application, err := windows.UTF16PtrFromString(executable)
	if err != nil {
		return process, err
	}
	commandLine, err := windows.UTF16FromString(windows.ComposeCommandLine(args))
	if err != nil {
		return process, err
	}
	directory, err := windows.UTF16PtrFromString(filepath.Dir(executable))
	if err != nil {
		return process, err
	}
	var serviceToken windows.Token
	err = windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_QUERY|windows.TOKEN_DUPLICATE|windows.TOKEN_ADJUST_PRIVILEGES, &serviceToken)
	if err != nil {
		return process, err
	}
	defer serviceToken.Close()
	var privilege windows.Tokenprivileges
	privilege.PrivilegeCount = 1
	name, _ := windows.UTF16PtrFromString("SeTcbPrivilege")
	if err := windows.LookupPrivilegeValue(nil, name, &privilege.Privileges[0].Luid); err != nil {
		return process, err
	}
	privilege.Privileges[0].Attributes = windows.SE_PRIVILEGE_ENABLED
	var previous windows.Tokenprivileges
	var previousSize uint32
	if err := windows.AdjustTokenPrivileges(serviceToken, false, &privilege, uint32(unsafe.Sizeof(previous)), &previous, &previousSize); err != nil {
		return process, err
	}
	defer windows.AdjustTokenPrivileges(serviceToken, false, &previous, 0, nil, nil)

	var token windows.Token
	if err := windows.DuplicateTokenEx(serviceToken, windows.MAXIMUM_ALLOWED, nil, windows.SecurityImpersonation, windows.TokenPrimary, &token); err != nil {
		return process, err
	}
	defer token.Close()
	if err := windows.SetTokenInformation(token, windows.TokenSessionId, (*byte)(unsafe.Pointer(&session)), uint32(unsafe.Sizeof(session))); err != nil {
		return process, err
	}
	desktop, _ := windows.UTF16PtrFromString(`winsta0\Winlogon`)
	startup := windows.StartupInfo{Cb: uint32(unsafe.Sizeof(windows.StartupInfo{})), Desktop: desktop}
	if err := windows.CreateProcessAsUser(token, application, &commandLine[0], nil, nil, false, windows.CREATE_NO_WINDOW, nil, directory, &startup, &process); err != nil {
		return process, err
	}
	windows.CloseHandle(process.Thread)
	return process, nil
}

func consoleEvent(name string) (windows.Handle, error) {
	name16, _ := windows.UTF16PtrFromString(name)
	descriptor, err := windows.SecurityDescriptorFromString("D:P(A;;GA;;;SY)")
	if err != nil {
		return 0, err
	}
	attributes := windows.SecurityAttributes{Length: uint32(unsafe.Sizeof(windows.SecurityAttributes{})), SecurityDescriptor: descriptor}
	event, err := windows.CreateEvent(&attributes, 0, 0, name16)
	if err != nil && event != 0 {
		windows.CloseHandle(event)
	}
	return event, err
}

func waitConsoleProcess(process, sasEvent windows.Handle, target DesktopSession, preferRDP bool, log *slog.Logger, logPath string) error {
	handles := []windows.Handle{process, sasEvent}
	timeout := uint32(windows.INFINITE)
	if preferRDP {
		// RDP may connect or disconnect without changing the physical console ID.
		timeout = 500
	}
	var previousSAS time.Time
	for {
		result, err := windows.WaitForMultipleObjects(handles, false, timeout)
		if err != nil {
			return err
		}
		if result == windows.WAIT_OBJECT_0 {
			var code uint32
			if err := windows.GetExitCodeProcess(process, &code); err != nil {
				return err
			}
			if code != 0 {
				return fmt.Errorf("exit status %d; see %s", code, logPath)
			}
			return nil
		}
		current, err := ActiveDesktopSession(preferRDP)
		if err != nil {
			return fmt.Errorf("check Windows desktop: %w", err)
		}
		if current != target {
			log.Info("vnc.desktop.changed", "previous", target.ID, "current", current.ID, "rdp", current.RDP)
			return errDesktopChanged
		}
		if result == uint32(windows.WAIT_TIMEOUT) {
			continue
		}
		active := windows.WTSGetActiveConsoleSessionId()
		requestLog := log.With("console_session", target.ID, "active_session", active)
		requestLog.Info("vnc.console.sas_received")
		if target.RDP || active != target.ID {
			requestLog.Info("vnc.console.sas_skipped", "reason", "console_changed")
			continue
		}
		if time.Since(previousSAS) < time.Second {
			requestLog.Info("vnc.console.sas_skipped", "reason", "rate_limit")
			continue
		}
		previousSAS = time.Now()
		if err := sendConsoleSAS(requestLog); err != nil {
			requestLog.Warn("vnc.console.sas_failed", "error", err)
		}
	}
}

var sendSAS = windows.NewLazySystemDLL("sas.dll").NewProc("SendSAS")

// Only the physical console supports SAS from the SCM service.
func sendConsoleSAS(log *slog.Logger) error {
	if err := sendSAS.Find(); err != nil {
		return err
	}
	log.Info("vnc.console.sas_call", "caller", "service")
	sendSAS.Call(0)
	log.Info("vnc.console.sas_api_returned", "caller", "service")
	return nil
}

var getExtendedTCPTable = windows.NewLazySystemDLL("iphlpapi.dll").NewProc("GetExtendedTcpTable")

func dialConsoleProcess(ctx context.Context, address string, pid uint32) (*net.TCPConn, error) {
	var dialer net.Dialer
	conn, err := dialer.DialContext(ctx, "tcp4", address)
	if err != nil {
		return nil, err
	}
	tcp := conn.(*net.TCPConn)
	if err := checkConsolePeer(tcp, pid); err != nil {
		tcp.Close()
		return nil, err
	}
	return tcp, nil
}

func checkConsolePeer(conn *net.TCPConn, pid uint32) error {
	remote := conn.RemoteAddr().(*net.TCPAddr).AddrPort()
	local := conn.LocalAddr().(*net.TCPAddr).AddrPort()
	remoteIP, localIP := remote.Addr().Unmap().As4(), local.Addr().Unmap().As4()
	var size uint32
	const tcpTableOwnerPIDConnections = 4
	const afInet = windows.AF_INET
	for range 4 {
		var data []byte
		var buffer *byte
		if size > 16*1024*1024 {
			break
		}
		if size != 0 {
			data = make([]byte, size)
			buffer = &data[0]
		}
		result, _, _ := getExtendedTCPTable.Call(uintptr(unsafe.Pointer(buffer)), uintptr(unsafe.Pointer(&size)), 0, afInet, tcpTableOwnerPIDConnections, 0)
		if result == uintptr(windows.ERROR_INSUFFICIENT_BUFFER) {
			continue
		}
		if result != 0 {
			return windows.Errno(result)
		}
		// MIB_TCPTABLE_OWNER_PID starts with a count followed by 24-byte rows.
		const rowSize = 24
		for offset := 4; offset+rowSize <= len(data) && uint32((offset-4)/rowSize) < binary.LittleEndian.Uint32(data[:4]); offset += rowSize {
			row := data[offset : offset+rowSize]
			if binary.LittleEndian.Uint32(row[20:24]) == pid && [4]byte(row[4:8]) == remoteIP &&
				binary.BigEndian.Uint16(row[8:10]) == remote.Port() && [4]byte(row[12:16]) == localIP &&
				binary.BigEndian.Uint16(row[16:18]) == local.Port() {
				return nil
			}
		}
		break
	}
	return errors.New("VNC loopback connection is not owned by the console backend")
}
