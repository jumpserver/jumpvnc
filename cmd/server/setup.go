package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"fmt"
	"github.com/jumpserver/jumpvnc/internal/config"
	"github.com/jumpserver/jumpvnc/internal/svncpassword"
	"os"
	"path/filepath"
	"strings"

	"go.yaml.in/yaml/v3"
	"golang.org/x/crypto/ssh"
)

// Keep the host identity and existing connection password across upgrades.
func initializeServiceFiles(name, fileRoot string) error {
	return initializeServiceFilesWithBackend(name, fileRoot, "backends/windows/svnc-desktop.exe")
}

func initializeServiceFilesWithBackend(name, fileRoot, backend string) error {
	dir := filepath.Dir(name)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	if _, err := ensureInstallationKey(filepath.Join(dir, "ssh_host_ed25519_key")); err != nil {
		return err
	}
	var random [24]byte
	if _, err := rand.Read(random[:]); err != nil {
		return err
	}
	path := filepath.Join(dir, svncpassword.Filename)
	if err := createInstallationFile(path, []byte(base64.RawURLEncoding.EncodeToString(random[:])+"\n")); err != nil {
		return err
	}
	password, err := svncpassword.Read(path)
	if err != nil {
		return err
	}
	clear(password)
	if original, err := os.ReadFile(name); err == nil {
		next, err := config.UpgradeInstalledAuth(original, svncpassword.Filename)
		if err != nil {
			return err
		}
		if bytes.Equal(original, next) {
			return nil
		}
		if err := createInstallationFile(name+".before-password", original); err != nil {
			return err
		}
		tmp, err := os.CreateTemp(dir, ".service-*")
		if err != nil {
			return err
		}
		defer os.Remove(tmp.Name())
		_, err = tmp.Write(next)
		if err = errors.Join(err, tmp.Sync(), tmp.Close()); err != nil {
			return err
		}
		return os.Rename(tmp.Name(), name)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	// The file root is separate from configuration, binaries and credentials.
	if err := os.MkdirAll(fileRoot, 0755); err != nil {
		return err
	}
	root, err := yaml.Marshal(fileRoot)
	if err != nil {
		return err
	}
	executable, err := yaml.Marshal(backend)
	if err != nil {
		return err
	}
	settings := fmt.Sprintf(`ssh:
  listen: "0.0.0.0:5922"
  host_key_file: ssh_host_ed25519_key
  password_file: connection-password.txt
  user: vncuser
  allow_vnc: true
sftp:
  mode: read_write
  root: %s
vnc:
  engine: libvncserver
  listen: "127.0.0.1:5900"
  executable: %s
  view_only: false
  disable_clipboard_to_remote: false
  disable_clipboard_to_local: false
  compatibility:
    enabled: false
audit: true
`, strings.TrimSpace(string(root)), strings.TrimSpace(string(executable)))
	return createInstallationFile(name, []byte(settings))
}

func ensureInstallationKey(name string) ([]byte, error) {
	if _, err := os.Lstat(name); errors.Is(err, os.ErrNotExist) {
		_, private, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			return nil, err
		}
		block, err := ssh.MarshalPrivateKey(private, "JumpVNC")
		if err != nil {
			return nil, err
		}
		if err := createInstallationFile(name, pem.EncodeToMemory(block)); err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}
	private, err := os.ReadFile(name)
	if err != nil {
		return nil, err
	}
	defer clear(private)
	signer, err := ssh.ParsePrivateKey(private)
	if err != nil {
		return nil, fmt.Errorf("read installation key %s: %w", filepath.Base(name), err)
	}
	public := ssh.MarshalAuthorizedKey(signer.PublicKey())
	return public, createInstallationFile(name+".pub", public)
}

func createInstallationFile(name string, data []byte) error {
	f, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if errors.Is(err, os.ErrExist) {
		info, statErr := os.Lstat(name)
		if statErr != nil {
			return statErr
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("installation file %s must be a regular file", filepath.Base(name))
		}
		return nil
	}
	if err != nil {
		return err
	}
	_, writeErr := f.Write(data)
	err = errors.Join(writeErr, f.Sync(), f.Close())
	if err != nil {
		_ = os.Remove(name)
	}
	return err
}
