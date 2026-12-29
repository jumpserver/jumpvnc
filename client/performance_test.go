package main

import (
	"context"
	"io"
	"net"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestDiagnosticSamples(t *testing.T) {
	if !validDiagnosticSamples("[" + strings.Repeat(`{"rtt":12.5},`, 59) + ` {"rtt":null}]`) {
		t.Fatal("rejected a full minute of samples")
	}
	for _, invalid := range []string{
		"", "null", "{}", "[]", "[null]", "[12]", "[{}]{}", "[{", "[[]]", "[{\"status\":\"\xff\"}]",
		"[" + strings.Repeat("{},", 60) + "{}]", "[{}]" + strings.Repeat(" ", 256<<10),
	} {
		if validDiagnosticSamples(invalid) {
			t.Fatalf("accepted invalid samples: %.40q", invalid)
		}
	}
}

func TestExportDiagnosticsRequiresActiveViewer(t *testing.T) {
	if saved, err := (&Viewer{}).ExportDiagnostics(t.Context(), "stale", "JSON", "[{}]"); saved || err == nil {
		t.Fatal("exported diagnostics for a missing session")
	}
}

func TestMeasuredConnCountsVNCBytes(t *testing.T) {
	local, remote := net.Pipe()
	defer local.Close()
	defer remote.Close()
	s := &session{started: time.Now()}
	conn := &measuredConn{Conn: local, session: s}
	done := make(chan error, 1)
	go func() {
		if _, err := remote.Write([]byte("frame")); err != nil {
			done <- err
			return
		}
		_, err := io.ReadFull(remote, make([]byte, 3))
		done <- err
	}()
	if _, err := io.ReadFull(conn, make([]byte, 5)); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.Write([]byte("key")); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if s.received.Load() != 5 || s.sent.Load() != 3 {
		t.Fatalf("received=%d sent=%d", s.received.Load(), s.sent.Load())
	}
}

func TestPerformanceRejectsOldConnectionAndExpiresRTT(t *testing.T) {
	now := time.Now()
	s := &session{id: "new", ctx: context.Background(), started: now.Add(-time.Second), rtt: 12 * time.Millisecond, rttAt: now}
	s.received.Store(123)
	d := &Desktop{current: s}
	if _, err := d.Performance("old"); err == nil {
		t.Fatal("returned metrics for a different connection")
	}
	p := s.performance(now)
	if p.ElapsedSeconds != 1 || p.ReceivedBytes != 123 || p.RTTMillis == nil || *p.RTTMillis != 12 {
		t.Fatalf("unexpected sample: %+v", p)
	}
	if p := s.performance(now.Add(16 * time.Second)); p.RTTMillis != nil {
		t.Fatal("reported a stale RTT")
	}
	s.rttAt = time.Time{}
	if p := s.performance(now); p.RTTMillis != nil {
		t.Fatal("reported an RTT before the first successful probe")
	}
}

func TestRollingRTTUsesSuccessfulProbesOnce(t *testing.T) {
	now := time.Now()
	s := &session{}
	for i, delay := range []time.Duration{100, 8, 16, 4, 6} {
		s.recordRTT(now.Add(time.Duration(i)*5*time.Second-time.Minute), delay*time.Millisecond)
	}
	p := s.performance(now)
	if *p.RTTMedianMillis != 7 || *p.RTTMaxMillis != 16 {
		t.Fatalf("unexpected rolling RTT: %+v", p)
	}
	want := []RTTPoint{{55000, 8}, {50000, 16}, {45000, 4}, {40000, 6}}
	if p.RTTMillis != nil || !slices.Equal(p.RTTHistory, want) {
		t.Fatalf("expected expired current RTT and chronological history %v, got %+v", want, p)
	}
	if p := s.performance(now.Add(time.Minute)); p.RTTMedianMillis != nil || p.RTTMaxMillis != nil || len(p.RTTHistory) != 0 {
		t.Fatal("expired window still has RTT statistics")
	}
}
