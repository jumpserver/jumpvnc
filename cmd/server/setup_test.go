package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"

	"github.com/jumpserver/jumpvnc/internal/config"
	"github.com/jumpserver/jumpvnc/internal/svncpassword"
)

func TestInstallationGeneratesWorkingDistinctCredentialsAndPreservesUpgrades(t *testing.T) {
	dir := t.TempDir()
	name := filepath.Join(dir, "service.yaml")
	root := filepath.Join(t.TempDir(), "files")
	if err := initializeServiceFiles(name, root); err != nil {
		t.Fatal(err)
	}
	read := func(file string) []byte {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(dir, file))
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	_, err := ssh.ParsePrivateKey(read("ssh_host_ed25519_key"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"client_ed25519_key", "authorized_keys", "vnc-password.txt"} {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Fatal("unexpected legacy credential", name)
		}
	}
	if _, err := svncpassword.Read(filepath.Join(dir, svncpassword.Filename)); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.ReadSettings(name)
	if err != nil || cfg.SSH.User != "vncuser" || cfg.SFTP.Mode != "read_write" || cfg.SFTP.Root != root || cfg.VNC.Compatibility.Enabled {
		t.Fatalf("unexpected installation configuration: %+v, %v", cfg, err)
	}
	snapshot := map[string][]byte{}
	for _, file := range []string{"service.yaml", "ssh_host_ed25519_key", svncpassword.Filename} {
		snapshot[file] = read(file)
	}
	if err := initializeServiceFiles(name, root); err != nil {
		t.Fatal(err)
	}
	for file, original := range snapshot {
		if !bytes.Equal(original, read(file)) {
			t.Fatalf("upgrade replaced %s", file)
		}
	}
	if err := createInstallationFile(dir, []byte("not a file")); err == nil {
		t.Fatal("accepted a directory in place of a credential file")
	}
}

func TestLinuxInstallationBackendAndCurrentConnectionInformation(t *testing.T) {
	dir := t.TempDir()
	name := filepath.Join(dir, "config.yaml")
	root := t.TempDir()
	backend := filepath.Join(t.TempDir(), "svnc-desktop")
	if err := os.WriteFile(backend, []byte("fixture"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := initializeServiceFilesWithBackend(name, root, backend); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(name)
	if err != nil || cfg.VNC.Executable != backend {
		t.Fatalf("Linux package backend not configured: %+v, %v", cfg.VNC, err)
	}
	original, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	updated, err := config.WithSSHSettings(original, "127.0.0.1:15922", "vncuser")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, updated, 0600); err != nil {
		t.Fatal(err)
	}
	info, err := installationConnectionInfo(name)
	if err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{"SVNC", "127.0.0.1", "15922", "vncuser", filepath.Join(dir, svncpassword.Filename)} {
		if !bytes.Contains([]byte(info), []byte(expected)) {
			t.Fatalf("connection information omitted %q", expected)
		}
	}
	password, err := svncpassword.Read(filepath.Join(dir, svncpassword.Filename))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(info, string(password)) || strings.Contains(info, "PRIVATE KEY") {
		t.Fatal("connection information included credentials")
	}
}

func TestUpgradePackagedConfigToConnectionPassword(t *testing.T) {
	dir := t.TempDir()
	name := filepath.Join(dir, "service.yaml")
	root := t.TempDir()
	if err := initializeServiceFiles(name, root); err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	legacy := strings.Replace(string(original), "password_file: connection-password.txt", "authorized_keys_file: authorized_keys", 1)
	legacy = strings.Replace(legacy, "  engine: libvncserver", "  engine: libvncserver\n  password_file: vnc-password.txt", 1)
	legacy = strings.Replace(legacy, ":5922", ":15922", 1)
	if err := os.WriteFile(name, []byte(legacy), 0600); err != nil {
		t.Fatal(err)
	}
	if err := initializeServiceFiles(name, root); err != nil {
		t.Fatal(err)
	}
	settings, err := config.ReadSettings(name)
	if err != nil || settings.SSH.AuthorizedKeysFile != "" || settings.SSH.PasswordFile != svncpassword.Filename || settings.SSH.Listen != "0.0.0.0:15922" || settings.SFTP.Root != root || settings.VNC.PasswordFile != "" {
		t.Fatal("unexpected upgraded settings", err)
	}
	backup, err := os.ReadFile(name + ".before-password")
	if err != nil || string(backup) != legacy {
		t.Fatal("missing original configuration", err)
	}
}
