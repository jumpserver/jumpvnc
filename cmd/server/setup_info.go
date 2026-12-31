package main

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"

	"github.com/jumpserver/jumpvnc/internal/config"
)

// This is an explicit local credential-display action, never a startup log.
// Only the credential path is printed.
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
	return fmt.Sprintf("%s\n用户名: %s\n连接密码文件: %s\n%s\n", accessAccountInfo(cfg), cfg.SSH.User, resolve(cfg.SSH.PasswordFile), accessGrantInfo()), nil
}

func accessGrantInfo() string {
	return "将此账号授权给需要连接的用户。"
}

func accessAccountInfo(cfg config.Config) string {
	addresses, port := accessEndpoints(cfg.SSH.Listen)
	return fmt.Sprintf("资产协议: SVNC    端口: %s\n服务器: %s", port, strings.Join(addresses, ", "))
}

func accessEndpoints(endpoint string) ([]string, string) {
	listen, port, _ := net.SplitHostPort(endpoint)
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
	return addresses, port
}
