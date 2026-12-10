package sshgateway

import (
	"context"
	"log/slog"
	"net"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

func (s *Server) session(ctx context.Context, incoming ssh.NewChannel, log *slog.Logger) {
	if (s.files == nil && !s.cfg.SSH.AllowVNC) || len(incoming.ExtraData()) != 0 {
		incoming.Reject(ssh.Prohibited, "session not permitted")
		log.Info("policy.denied", "reason", "session_policy")
		return
	}
	channel, requests, err := incoming.Accept()
	if err != nil {
		return
	}
	defer channel.Close()
	timer := time.NewTimer(time.Duration(s.cfg.SSH.Limits.HandshakeTimeoutSeconds) * time.Second)
	defer timer.Stop()
	for {
		select {
		case <-timer.C:
			log.Info("policy.denied", "reason", "subsystem_timeout")
			return
		case req, ok := <-requests:
			if !ok {
				return
			}
			var subsystem struct{ Name string }
			if req.Type != "subsystem" || ssh.Unmarshal(req.Payload, &subsystem) != nil {
				rejectRequest(req, log)
				continue
			}
			password := ""
			if subsystem.Name == "desktop-session@jumpvnc" {
				password, _ = ctx.Value(desktopPasswordKey{}).(string)
			}
			if (subsystem.Name == "vnc" || password != "") && s.cfg.SSH.AllowVNC {
				timer.Stop()
				s.vncSubsystem(ctx, channel, requests, req, password, log.With("subsystem", subsystem.Name))
				return
			}
			if subsystem.Name != "sftp" || s.files == nil {
				rejectRequest(req, log)
				continue
			}
			timer.Stop()
			if req.WantReply && req.Reply(true, nil) != nil {
				return
			}
			done := make(chan struct{})
			defer close(done)
			go denyRequests(requests, done, log)
			server := sftp.NewRequestServer(channel, s.files.Handlers(log))
			defer server.Close()
			start := time.Now()
			log.Info("sftp.session", "event", "start")
			result := "success"
			if err := server.Serve(); !closedNormally(err) {
				result = "interrupted"
			}
			log.Info("sftp.session", "event", "end", "result", result, "duration_ms", time.Since(start).Milliseconds())
			return
		}
	}
}

func denyRequests(requests <-chan *ssh.Request, done <-chan struct{}, log *slog.Logger) {
	for {
		select {
		case <-done:
			return
		case req, ok := <-requests:
			if !ok {
				return
			}
			rejectRequest(req, log)
		}
	}
}

func rejectRequest(req *ssh.Request, log *slog.Logger) {
	if req.WantReply {
		req.Reply(false, nil)
	}
	log.Info("policy.denied", "request", req.Type)
}

func (s *Server) vncSubsystem(ctx context.Context, channel ssh.Channel, requests <-chan *ssh.Request, req *ssh.Request, sessionPassword string, log *slog.Logger) {
	if s.Managed != nil {
		peer, _ := ctx.Value(peerKey{}).(desktopPeer)
		if peer.Key != s.Managed.Fingerprint || !s.Managed.Valid() {
			rejectRequest(req, log)
			return
		}
	}
	if !s.desktops.enter() {
		rejectRequest(req, log)
		return
	}
	login := &desktopLogin{}
	defer func() { s.desktops.leave(login.exclusive) }()
	backend, err := s.dialVNC(ctx)
	if err != nil {
		rejectRequest(req, log)
		log.Info("vnc.subsystem", "result", "failed", "reason", "backend_unavailable")
		return
	}
	defer backend.Close()
	ctx, cancel := backend.Context(ctx)
	defer cancel()
	if req.WantReply && req.Reply(true, nil) != nil {
		return
	}
	if sessionPassword != "" {
		host, _, err := net.SplitHostPort(s.cfg.VNC.Listen)
		if err != nil || !net.ParseIP(host).IsLoopback() {
			return
		}
		if err = s.authenticateDesktopSession(ctx, channel, backend.TCPConn, sessionPassword); err != nil {
			log.Info("vnc.session", "result", "failed", "reason", "desktop_authentication")
			return
		}
		login.proof.ok.Store(true)
	}
	login.provider = backend.Login
	if login.provider == nil {
		done := make(chan struct{})
		defer close(done)
		go denyRequests(requests, done, log)
		s.relayDesktop(ctx, channel, backend.TCPConn, &login.proof, log)
		return
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for {
			select {
			case <-ctx.Done():
				return
			case request, ok := <-requests:
				if !ok {
					return
				}
				login.handle(ctx, s, request, log)
			}
		}
	}()
	s.relayDesktop(ctx, channel, backend.TCPConn, &login.proof, log)
	cancel()
	<-done
}
