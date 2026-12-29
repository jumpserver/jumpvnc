package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo"
)

type rttSample struct {
	at    time.Time
	delay time.Duration
}

func (s *session) recordRTT(now time.Time, delay time.Duration) {
	s.rttMu.Lock()
	defer s.rttMu.Unlock()
	s.rttAt, s.rtt = now, delay
	for len(s.rttHistory) > 0 && now.Sub(s.rttHistory[0].at) >= time.Minute {
		s.rttHistory = s.rttHistory[1:]
	}
	s.rttHistory = append(s.rttHistory, rttSample{now, delay})
}

type RTTPoint struct {
	AgeMillis int64   `json:"ageMillis"`
	RTTMillis float64 `json:"rttMillis"`
}

type Performance struct {
	RTTHistory      []RTTPoint `json:"rttHistory"`
	RTTMedianMillis *float64   `json:"rttMedianMillis"`
	RTTMaxMillis    *float64   `json:"rttMaxMillis"`
	ID              string     `json:"id"`
	ElapsedSeconds  float64    `json:"elapsedSeconds"`
	ReceivedBytes   int64      `json:"receivedBytes"`
	SentBytes       int64      `json:"sentBytes"`
	RTTMillis       *float64   `json:"rttMillis"`
}

// Performance only counts the VNC channel, excluding SFTP and SSH overhead.
func (d *Desktop) Performance(id string) (Performance, error) {
	s, err := d.active()
	if err != nil {
		return Performance{}, err
	}
	if s.id != id {
		return Performance{}, errors.New("连接已更换")
	}
	return s.performance(time.Now()), nil
}

func validDiagnosticSamples(data string) bool {
	var samples []json.RawMessage
	if len(data) > 256<<10 || !utf8.ValidString(data) || json.Unmarshal([]byte(data), &samples) != nil ||
		len(samples) == 0 || len(samples) > 60 {
		return false
	}
	for _, sample := range samples {
		if sample[0] != '{' {
			return false
		}
	}
	return true
}

func (v *Viewer) ExportDiagnostics(ctx context.Context, id, title, data string) (bool, error) {
	active := func() bool {
		if _, err := v.callerSession(ctx, id); err != nil {
			return false
		}
		v.mu.RLock()
		defer v.mu.RUnlock()
		return ctx.Err() == nil && v.front != nil && v.front == mygo.CallerPage(ctx)
	}
	win := mygo.CallerWindow(ctx)
	if !active() || win == nil || !win.IsFocused() {
		return false, errors.New("inactive viewer")
	}
	if !validDiagnosticSamples(data) {
		return false, errors.New("invalid diagnostic samples")
	}
	filename, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
		Parent: win, Title: title, DefaultPath: time.Now().Format("jumpvnc-20060102-150405.json"),
		Filters: []mygo.FileFilter{{Name: "JSON", Extensions: []string{"json"}}},
	})
	if err != nil || filename == "" {
		return false, err
	}
	// The desktop can close or reconnect while the native chooser is open.
	if !active() {
		return false, errors.New("inactive viewer")
	}
	if !strings.EqualFold(filepath.Ext(filename), ".json") {
		return false, errors.New("expected a .json file")
	}
	err = writeConnectionFile(filename, []byte(data))
	return err == nil, err
}

func (s *session) performance(now time.Time) Performance {
	p := Performance{
		ID: s.id, ElapsedSeconds: now.Sub(s.started).Seconds(),
		ReceivedBytes: s.received.Load(), SentBytes: s.sent.Load(),
	}
	// Direct VNC has no SSH keepalive. Don't refresh an idle socket's last estimate.
	if total := p.ReceivedBytes + p.SentBytes; s.directTCP != nil && s.sampledBytes.Swap(total) != total {
		if raw, err := s.directTCP.SyscallConn(); err == nil {
			var delay time.Duration
			if err := raw.Control(func(fd uintptr) { delay = tcpRTT(fd) }); err == nil && delay > 0 {
				s.recordRTT(now, delay)
			}
		}
	}
	s.rttMu.RLock()
	defer s.rttMu.RUnlock()
	if !s.rttAt.IsZero() && now.Sub(s.rttAt) <= 15*time.Second {
		millis := float64(s.rtt) / float64(time.Millisecond)
		p.RTTMillis = &millis
	}
	p.RTTHistory = make([]RTTPoint, 0, len(s.rttHistory))
	delays := make([]float64, 0, len(s.rttHistory))
	for _, sample := range s.rttHistory {
		if age := now.Sub(sample.at); age < time.Minute {
			millis := float64(sample.delay) / float64(time.Millisecond)
			p.RTTHistory = append(p.RTTHistory, RTTPoint{AgeMillis: max(0, age.Milliseconds()), RTTMillis: millis})
			delays = append(delays, millis)
		}
	}
	if n := len(delays); n > 0 {
		slices.Sort(delays)
		median := (delays[(n-1)/2] + delays[n/2]) / 2
		p.RTTMedianMillis, p.RTTMaxMillis = &median, &delays[n-1]
	}
	return p
}

type measuredConn struct {
	Conn    io.ReadWriteCloser
	session *session
}

func (c *measuredConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	c.session.received.Add(int64(n))
	if a := c.session.transfer.Load(); a != nil && n > 0 {
		if start := a.pending.Swap(0); start != 0 {
			wait := int64(time.Since(c.session.started)) - start
			if wait > a.response.Load() {
				a.response.Store(wait)
			}
		}
	}
	return n, err
}

func (c *measuredConn) Write(p []byte) (int, error) {
	// The next inbound bytes need not be a reply to this input. Use the
	// interval only as a hint alongside SSH latency, never on its own.
	if a := c.session.transfer.Load(); a != nil && len(p) > 0 {
		a.pending.CompareAndSwap(0, int64(time.Since(c.session.started)))
	}
	n, err := c.Conn.Write(p)
	c.session.sent.Add(int64(n))
	return n, err
}

func (c *measuredConn) Close() error { return c.Conn.Close() }
