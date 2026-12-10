package sshgateway

import (
	"bytes"
	"context"
	"crypto/des"
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"io"
	"math/bits"
	"net"
	"time"

	"github.com/jumpserver/jumpvnc/internal/vnc"
	"golang.org/x/crypto/ssh"
)

type desktopPasswordKey struct{}

const rfb38 = "RFB 003.008\n"

var errDesktopAuth = errors.New("desktop authentication failed")

func expectDesktopBytes(r io.Reader, expected string) error {
	data := make([]byte, len(expected))
	if _, err := io.ReadFull(r, data); err != nil {
		return err
	}
	if !bytes.Equal(data, []byte(expected)) {
		return errDesktopAuth
	}
	return nil
}

func vncResponse(password []byte, challenge [16]byte) [16]byte {
	var key [8]byte
	copy(key[:], password)
	for i := range key {
		key[i] = bits.Reverse8(key[i])
	}
	cipher, _ := des.NewCipher(key[:]) // RFB VNCAuth specifies single DES with reversed key bits.
	clear(key[:])
	cipher.Encrypt(challenge[:8], challenge[:8])
	cipher.Encrypt(challenge[8:], challenge[8:])
	return challenge
}

// Use separate challenges on the SSH channel and on the configured local backend.
// Neither the backend password nor a response to a client-selected challenge leaves the Agent.
func (s *Server) authenticateDesktopSession(ctx context.Context, peer ssh.Channel, backend *net.TCPConn, sessionPassword string) error {
	ctx, cancel := context.WithTimeout(ctx, time.Duration(s.cfg.SSH.Limits.HandshakeTimeoutSeconds)*time.Second)
	defer cancel()
	stop := context.AfterFunc(ctx, func() { backend.Close(); peer.Close() })
	defer stop()
	if _, err := io.WriteString(peer, rfb38); err != nil {
		return err
	}
	if err := expectDesktopBytes(peer, rfb38); err != nil {
		return err
	}
	if _, err := peer.Write([]byte{1, 2}); err != nil {
		return err
	}
	if err := expectDesktopBytes(peer, "\x02"); err != nil {
		return err
	}
	var challenge, response [16]byte
	rand.Read(challenge[:])
	if _, err := peer.Write(challenge[:]); err != nil {
		return err
	}
	if _, err := io.ReadFull(peer, response[:]); err != nil {
		return err
	}
	wanted := vncResponse([]byte(sessionPassword), challenge)
	if subtle.ConstantTimeCompare(response[:], wanted[:]) != 1 {
		return errDesktopAuth
	}

	password, err := vnc.ReadDesktopPassword(s.cfg.VNC.PasswordFile)
	if err != nil {
		return err
	}
	defer clear(password)
	if err := expectDesktopBytes(backend, rfb38); err != nil {
		return err
	}
	if _, err := io.WriteString(backend, rfb38); err != nil {
		return err
	}
	if err := expectDesktopBytes(backend, "\x01\x02"); err != nil {
		return err
	}
	if _, err := backend.Write([]byte{2}); err != nil {
		return err
	}
	if _, err := io.ReadFull(backend, challenge[:]); err != nil {
		return err
	}
	answer := vncResponse(password, challenge)
	if _, err := backend.Write(answer[:]); err != nil {
		return err
	}
	if err := expectDesktopBytes(backend, "\x00\x00\x00\x00"); err != nil {
		return err
	}
	_, err = peer.Write([]byte{0, 0, 0, 0})
	return err
}
