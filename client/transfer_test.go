package main

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/pkg/sftp"
)

func seedTransferFile(t *testing.T, s *session, name string) {
	t.Helper()
	f, err := s.files.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	_, err = io.WriteString(f, name)
	if err := errors.Join(err, f.Close()); err != nil {
		t.Fatal(err)
	}
}

func TestCancelDownloadPreservesExistingTarget(t *testing.T) {
	s := uploadTestSession(t, sftp.InMemHandler())
	seedTransferFile(t, s, "/remote.txt")
	dir := t.TempDir()
	target := filepath.Join(dir, "saved.txt")
	if err := os.WriteFile(target, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	batch := &transferBatch{paths: []string{"/remote.txt"}, destination: target}
	result, err := s.runTransfer(t.Context(), batch, "", nil, func(p Progress) {
		// Even a cancellation at the last progress event must precede replacement.
		if p.Done > 0 && p.Done == p.Total {
			s.cancelTransfer(p.TransferID)
		}
	})
	if err != nil || !result.Canceled || result.Count != 0 || result.FileCount != 1 || result.RetryID == "" {
		t.Fatalf("cancel: %+v, %v", result, err)
	}
	if got, err := os.ReadFile(target); err != nil || string(got) != "original" {
		t.Fatalf("original file changed: %q, %v", got, err)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 {
		t.Fatalf("unfinished download left behind: %v, %v", entries, err)
	}
	retry, err := s.runTransfer(t.Context(), nil, result.RetryID, nil, func(Progress) {})
	if err != nil || retry.Error != "" || retry.Count != 1 {
		t.Fatalf("retry: %+v, %v", retry, err)
	}
	if got, err := os.ReadFile(target); err != nil || string(got) != "original" {
		t.Fatalf("retry overwrote existing file: %q, %v", got, err)
	}
	if got, err := os.ReadFile(filepath.Join(dir, "saved (1).txt")); err != nil || string(got) != "/remote.txt" {
		t.Fatalf("retried download: %q, %v", got, err)
	}
}

func TestFileLocationLimits(t *testing.T) {
	location := parseFileLocation([]byte(`{"permissions":{"upload":true,"download":false,"list":false},"maxUploadBytes":8388608}`))
	if location == nil || location.MaxUploadBytes != 8<<20 || location.Permissions == nil ||
		!location.Permissions.Upload || location.Permissions.List == nil || *location.Permissions.List {
		t.Fatalf("missing upload-only metadata: %+v", location)
	}
	location = parseFileLocation([]byte(`{"permissions":{"upload":false,"download":true,"list":"false"},"maxUploadBytes":1024}`))
	if location == nil || location.MaxUploadBytes != 1024 || location.Permissions == nil ||
		location.Permissions.Upload || !location.Permissions.Download || location.Permissions.List != nil {
		t.Fatalf("invalid list flag changed proxy permissions: %+v", location)
	}
	for _, limit := range []string{"-1", "0", "null", `"invalid"`, "1.5"} {
		location := parseFileLocation([]byte(`{"permissions":{"upload":false,"download":true},"maxUploadBytes":` + limit + `}`))
		if location == nil || location.MaxUploadBytes != 0 || location.Permissions == nil ||
			location.Permissions.Upload || !location.Permissions.Download || location.Permissions.List != nil {
			t.Fatalf("invalid limit %s changed proxy permissions: %+v", limit, location)
		}
	}
}

func TestFilePermissionsBeforeRemoteAccess(t *testing.T) {
	// No SFTP client is installed. Denied operations must never reach it.
	s := &session{ctx: t.Context()}
	s.fileService.Location = parseFileLocation([]byte(`{"permissions":{"upload":true,"download":false,"list":false}}`))
	if _, err := s.list("/"); err == nil {
		t.Fatal("listing allowed in upload-only mode")
	}
	if _, err := s.runTransfer(t.Context(), &transferBatch{paths: []string{"/x"}}, "", nil, nil); err == nil {
		t.Fatal("download allowed in upload-only mode")
	}
	s.fileService.Location = parseFileLocation([]byte(`{"permissions":{"upload":false,"download":true}}`))
	if _, err := s.runTransfer(t.Context(), &transferBatch{upload: true, destination: "/"}, "", nil, nil); err == nil {
		t.Fatal("upload allowed in read-only mode")
	}
}

func TestUploadLimitChecksPendingBatchBeforeWriting(t *testing.T) {
	s := uploadTestSession(t, sftp.InMemHandler())
	s.fileService.Location = &FileLocation{MaxUploadBytes: 1024}
	dir := t.TempDir()
	first, second := filepath.Join(dir, "first"), filepath.Join(dir, "资料.bin")
	write := func(file string, n int) {
		t.Helper()
		if err := os.WriteFile(file, make([]byte, n), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(first, 1024)
	write(second, 1025)
	batch := &transferBatch{upload: true, paths: []string{first, second}, destination: "/"}
	result, err := s.runTransfer(t.Context(), batch, "", nil, func(Progress) { t.Fatal("transfer started") })
	if err != nil || result.Count != 0 || result.Name != "资料.bin" || !strings.Contains(result.Error, "1 KB") ||
		result.MaxUploadBytes != 1024 || result.RetryID != "" || s.retry != nil {
		t.Fatalf("unexpected size rejection: %+v, %v", result, err)
	}
	if entries, err := s.files.ReadDir("/"); err != nil || len(entries) != 0 {
		t.Fatalf("remote changes before rejection: %v, %v", entries, err)
	}

	// A file can grow after preflight, while an earlier file is uploading.
	write(second, 1024)
	result, err = s.runTransfer(t.Context(), batch, "", nil, func(p Progress) {
		if p.Name == "资料.bin" && p.Total < 0 {
			write(second, 1025)
		}
	})
	if err != nil || result.Count != 1 || result.RetryID != "" || result.MaxUploadBytes != 1024 || !strings.Contains(result.Error, "1 KB") {
		t.Fatalf("file growth was not caught: %+v, %v", result, err)
	}
	if info, err := s.files.Stat("/first"); err != nil || info.Size() != 1024 {
		t.Fatalf("file exactly at the limit: %v, %v", info, err)
	}

	// A previously completed file must not be rechecked during a retry.
	write(first, 1025)
	write(second, 1024)
	batch.count, batch.retryID, s.retry = 1, "pending", batch
	result, err = s.runTransfer(t.Context(), nil, "pending", nil, func(Progress) {})
	if err != nil || result.Count != 2 || result.Error != "" || result.MaxUploadBytes != 0 {
		t.Fatalf("retry rechecked the completed file: %+v, %v", result, err)
	}
}

func TestRetryCanceledDownloadBatch(t *testing.T) {
	s := uploadTestSession(t, sftp.InMemHandler())
	dir := t.TempDir()
	paths := []string{"/first", "/second", "/third"}
	for _, name := range paths {
		seedTransferFile(t, s, name)
	}
	var oldID string
	batch := &transferBatch{paths: paths, destination: dir}
	result, err := s.runTransfer(t.Context(), batch, "", nil, func(p Progress) {
		if p.Name == "second" && p.Total > 0 && p.Done == 0 {
			if p.Count != 1 || p.Skipped != 0 || p.FileCount != 3 || p.TransferID == "" {
				t.Fatalf("progress: %+v", p)
			}
			oldID = p.TransferID
			s.cancelTransfer(oldID)
		}
	})
	if err != nil || !result.Canceled || result.Count != 1 || result.FileCount != 3 || result.RetryID == "" {
		t.Fatalf("cancel: %+v, %v", result, err)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 || entries[0].Name() != "first" {
		t.Fatalf("expected only the completed file: %v, %v", entries, err)
	}
	retry, err := s.runTransfer(t.Context(), nil, result.RetryID, nil, func(p Progress) {
		if p.Name == "first" || p.TransferID == "" || p.TransferID == oldID {
			t.Fatalf("unexpected retry progress: %+v", p)
		}
		s.cancelTransfer(oldID)
	})
	if err != nil || retry.Canceled || retry.Error != "" || retry.Count != 3 || retry.FileCount != 3 || retry.RetryID != "" {
		t.Fatalf("retry: %+v, %v", retry, err)
	}
	for _, name := range paths {
		if got, err := os.ReadFile(filepath.Join(dir, filepath.Base(name))); err != nil || string(got) != name {
			t.Errorf("%s: got %q, %v", name, got, err)
		}
	}
	if _, err := s.runTransfer(t.Context(), nil, result.RetryID, nil, func(Progress) {}); err == nil {
		t.Fatal("accepted a consumed retry ID")
	}
}

func TestRetryFailedBatchDownload(t *testing.T) {
	s := uploadTestSession(t, sftp.InMemHandler())
	seedTransferFile(t, s, "/first")
	dir := t.TempDir()
	batch := &transferBatch{paths: []string{"/first", "/missing"}, destination: dir}
	result, err := s.runTransfer(t.Context(), batch, "", nil, func(Progress) {})
	if err != nil || result.Error == "" || result.Name != "missing" || result.Count != 1 || result.FileCount != 2 || result.RetryID == "" {
		t.Fatalf("missing file: %+v, %v", result, err)
	}
	// Only one item remains, but the original destination is still a directory.
	seedTransferFile(t, s, "/missing")
	if err := s.files.Remove("/first"); err != nil {
		t.Fatal(err)
	}
	retry, err := s.runTransfer(t.Context(), nil, result.RetryID, nil, func(Progress) {})
	if err != nil || retry.Error != "" || retry.Count != 2 || retry.FileCount != 2 || retry.RetryID != "" {
		t.Fatalf("retry: %+v, %v", retry, err)
	}
	if got, err := os.ReadFile(filepath.Join(dir, "missing")); err != nil || string(got) != "/missing" {
		t.Fatalf("retried file: %q, %v", got, err)
	}
}

func TestRetryUploadSkipsCompletedAndDeclinedFiles(t *testing.T) {
	s := uploadTestSession(t, sftp.InMemHandler())
	s.fileService.Location = &FileLocation{MaxUploadBytes: 1024}
	seedTransferFile(t, s, "/skip")
	dir := t.TempDir()
	paths := []string{filepath.Join(dir, "skip"), filepath.Join(dir, "done"), filepath.Join(dir, "missing")}
	for _, name := range paths[:2] {
		if err := os.WriteFile(name, []byte("local"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	batch := &transferBatch{paths: paths, destination: "/", upload: true}
	result, err := s.runTransfer(t.Context(), batch, "", func(string) (uploadChoice, error) {
		return skipUpload, nil
	}, func(Progress) {})
	if err != nil || result.Error == "" || result.Name != "missing" || result.Count != 1 || result.Skipped != 1 ||
		result.FileCount != 3 || result.RetryID == "" || result.MaxUploadBytes != 0 {
		t.Fatalf("partial upload: %+v, %v", result, err)
	}
	if err := os.WriteFile(paths[2], []byte("fixed"), 0600); err != nil {
		t.Fatal(err)
	}
	// Both previous destinations now exist. Repeating either without a resolver would fail.
	retry, err := s.runTransfer(t.Context(), nil, result.RetryID, nil, func(p Progress) {
		if p.Name != "missing" || p.Count != 1 || p.Skipped != 1 || p.FileCount != 3 {
			t.Fatalf("unexpected retry progress: %+v", p)
		}
	})
	if err != nil || retry.Error != "" || retry.Count != 2 || retry.Skipped != 1 || retry.FileCount != 3 || retry.RetryID != "" {
		t.Fatalf("retry: %+v, %v", retry, err)
	}
	if info, err := s.files.Stat("/missing"); err != nil || info.Size() != 5 {
		t.Fatalf("retried upload: %v, %v", info, err)
	}
}
