package main

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/crypto/ssh"

	"github.com/jumpserver/jumpvnc/internal/config"
)

// This is an explicit local credential-display action, never a startup log.
// The client private key is referenced by path, never printed.
func installationConnectionInfo(name string) (string, error) {
	name, err := filepath.Abs(name)
	if err != nil {
		return "", err
	}
	cfg, err := config.ReadSettings(name)
	if err != nil {
		return "", err
	}
	resolve := func(path string) string {
		if filepath.IsAbs(path) {
			return path
		}
		return filepath.Join(filepath.Dir(name), path)
	}
	identity := "使用原有客户端私钥"
	clientPath := filepath.Join(filepath.Dir(name), connectionKeyName)
	if client, err := os.ReadFile(clientPath); err == nil {
		defer clear(client)
		key, err := ssh.ParsePrivateKey(client)
		if err == nil {
			if keys, err := os.ReadFile(resolve(cfg.SSH.AuthorizedKeysFile)); err == nil && authorizedContains(keys, key.PublicKey()) {
				identity = clientPath
			}
		}
	}
	password := "使用外部 VNC 服务的密码"
	if cfg.VNC.Engine == "libvncserver" && cfg.VNC.PasswordFile != "" {
		password = "VNC 密码文件: " + resolve(cfg.VNC.PasswordFile)
	}
	return fmt.Sprintf("%s\n1. SSH 密钥账号 — 用户名: %s\n连接私钥文件: %s\n2. 密码账号 — 名称和用户名可填 vnc-desktop\n%s\n%s\n", accessAccountInfo(cfg), cfg.SSH.User, identity, password, accessGrantInfo(cfg)), nil
}

func accessGrantInfo(cfg config.Config) string {
	if cfg.SSH.User != "vncuser" {
		return "在 JumpServer 授权这两个账号，连接时选择桌面密码账号。"
	}
	return "隧道账号保留为非特权账号。在 JumpServer 授权桌面密码账号，连接时选择该账号。"
}

func accessAccountInfo(cfg config.Config) string {
	listen, port, _ := net.SplitHostPort(cfg.SSH.Listen)
	var addresses []string
	if listen != "" && listen != "0.0.0.0" && listen != "::" {
		addresses = []string{listen}
	} else if interfaces, err := net.InterfaceAddrs(); err == nil {
		for _, address := range interfaces {
			ip, _, err := net.ParseCIDR(address.String())
			if err == nil && ip.To4() != nil && !ip.IsLoopback() {
				addresses = append(addresses, ip.String())
			}
		}
	}
	if len(addresses) == 0 {
		hostname, _ := os.Hostname()
		addresses = []string{hostname}
	}
	return fmt.Sprintf("资产协议: SVNC    端口: %s\n服务器: %s", port, strings.Join(addresses, ", "))
}
