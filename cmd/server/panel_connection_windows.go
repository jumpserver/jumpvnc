package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/crypto/ssh"
	"golang.org/x/sys/windows"

	"github.com/jumpserver/jumpvnc/internal/config"
)

func settingPath(name, path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(filepath.Dir(name), path)
}

func (t *windowsTray) refreshPanelHostKey(cfg config.Config) {
	p := &t.panel
	key, err := os.ReadFile(settingPath(t.configPath, cfg.SSH.HostKeyFile))
	if err == nil {
		defer clear(key)
		signer, err := ssh.ParsePrivateKey(key)
		if err == nil {
			setControlText(p.fingerprint, ssh.FingerprintSHA256(signer.PublicKey()))
			return
		}
	}
	setControlText(p.fingerprint, "无法读取主机密钥指纹")
}

type sshSelection struct {
	listen, user string
}

func (p *managementWindow) selectedSSH() sshSelection {
	user := p.savedSSH.user
	if !p.sshUserLocked {
		user = strings.TrimSpace(controlText(p.sshUserInput))
	}
	return sshSelection{listen: strings.TrimSpace(controlText(p.sshListenInput)), user: user}
}

func (t *windowsTray) updateSSHSave() {
	p := &t.panel
	t.updateRestartSave(p.sshSave, p.sshNotice, p.rootEnabled && p.selectedSSH() != p.savedSSH)
}

func (t *windowsTray) updateRestartSave(save, notice uintptr, changed bool) {
	setControlEnabled(save, changed && t.canApplyPanelSettings())
	hint := ""
	if changed && t.service.canStop() {
		hint = "保存后将重启服务，当前连接会断开。"
	}
	setControlText(notice, hint)
}

func (t *windowsTray) savePanelSSH() {
	p := &t.panel
	if !t.canApplyPanelSettings() || !p.rootEnabled {
		return
	}
	next := p.selectedSSH()
	if next == p.savedSSH {
		return
	}
	err := updateProtectedFile(t.configPath, func(original []byte) ([]byte, error) {
		return config.WithSSHSettings(original, next.listen, next.user)
	})
	if err != nil {
		showTrayError(t.panel.window, "无法保存连接设置", err)
		return
	}
	p.savedSSH = next
	cfg, err := config.ReadSettings(t.configPath)
	p.refreshAccess(cfg, err)
	p.invalidateSettings()
	t.applyPanelSettings()
}

func (t *windowsTray) applyPanelSettings() {
	// Do not save another change halfway through a restart: all save controls
	// are disabled while the controller is busy (see updatePanel).
	t.service.update()
	if t.service.canStop() {
		t.service.stop(true)
	} else if t.service.canStart() {
		t.service.start()
	}
	t.refreshStatus()
}

func (t *windowsTray) canApplyPanelSettings() bool {
	return t.canConfigure() && (t.service.canStart() || t.service.canStop())
}

func (t *windowsTray) copyPanelSettings() {
	if !t.canConfigure() {
		return
	}
	cfg, err := config.ReadSettings(t.configPath)
	if err == nil {
		text := fmt.Sprintf("%s\r\n用户名: %s\r\n主机指纹: %s", strings.ReplaceAll(accessAccountInfo(cfg), "\n", "\r\n"), cfg.SSH.User, controlText(t.panel.fingerprint))
		err = setWindowsClipboard(t.panel.window, text)
	}
	if err != nil {
		showTrayError(t.panel.window, "无法复制", err)
		return
	}
	setControlText(t.panel.sshHint, "已复制到剪贴板。")
}

func setWindowsClipboard(owner uintptr, text string) error {
	content, err := windows.UTF16FromString(text)
	if err != nil {
		return err
	}
	defer clear(content)
	alloc := kernel32.NewProc("GlobalAlloc")
	free := kernel32.NewProc("GlobalFree")
	lock := kernel32.NewProc("GlobalLock")
	unlock := kernel32.NewProc("GlobalUnlock")
	handle, _, err := alloc.Call(2, uintptr(len(content)*2)) // GMEM_MOVEABLE
	if handle == 0 {
		return err
	}
	defer func() {
		if handle != 0 {
			free.Call(handle)
		}
	}()
	pointer, _, err := lock.Call(handle)
	if pointer == 0 {
		return err
	}
	writeErr := windows.WriteProcessMemory(windows.CurrentProcess(), pointer, (*byte)(unsafe.Pointer(&content[0])), uintptr(len(content)*2), nil)
	unlock.Call(handle)
	if writeErr != nil {
		return writeErr
	}
	if ok, _, err := user32.NewProc("OpenClipboard").Call(owner); ok == 0 {
		return err
	}
	defer user32.NewProc("CloseClipboard").Call()
	if ok, _, err := user32.NewProc("EmptyClipboard").Call(); ok == 0 {
		return err
	}
	if ok, _, err := user32.NewProc("SetClipboardData").Call(13, handle); ok == 0 {
		return err
	}
	handle = 0 // Windows owns the buffer after SetClipboardData succeeds.
	return nil
}
