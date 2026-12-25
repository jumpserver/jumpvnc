package main

import (
	"context"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo"
	"github.com/pkg/sftp"
)

func TestParseFileLocation(t *testing.T) {
	legacy := parseFileLocation([]byte(`{"root":"/home/user","home":true}`))
	if legacy == nil || legacy.Root != "/home/user" || !legacy.Home || legacy.Permissions != nil {
		t.Fatalf("unexpected legacy location: %+v", legacy)
	}
	for _, data := range []string{
		`{"permissions":{"upload":false,"download":true}}`,
		`{"root":"bad\npath","home":true,"permissions":{"upload":false,"download":true}}`,
	} {
		location := parseFileLocation([]byte(data))
		if location == nil || location.Root != "" || location.Home || location.Permissions == nil ||
			*location.Permissions != (FilePermissions{Download: true}) {
			t.Errorf("expected download-only permissions without a path for %s", data)
		}
	}
	for _, data := range []string{`{}`, `{"root":"bad\npath"}`, `{"permissions":`} {
		if parseFileLocation([]byte(data)) != nil {
			t.Errorf("accepted invalid location: %s", data)
		}
	}
}

func uploadTestSession(t *testing.T, handlers sftp.Handlers) *session {
	t.Helper()
	local, remote := net.Pipe()
	server := sftp.NewRequestServer(remote, handlers)
	go func() { _ = server.Serve() }()
	t.Cleanup(func() { _ = server.Close() })
	files, err := sftp.NewClientPipe(local, local)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = files.Close() })
	return &session{ctx: t.Context(), files: files}
}

type deniedDirectory struct{}

func (deniedDirectory) Filelist(*sftp.Request) (sftp.ListerAt, error) {
	return nil, sftp.ErrSSHFxPermissionDenied
}

func TestListPermissionDenied(t *testing.T) {
	handlers := sftp.InMemHandler()
	handlers.FileList = deniedDirectory{}
	s := uploadTestSession(t, handlers)
	if _, err := s.list("/"); err == nil || err.Error() != "无权访问此目录" {
		t.Fatalf("unexpected directory error: %v", err)
	}
}

func TestCancelUploadBatch(t *testing.T) {
	s := uploadTestSession(t, sftp.InMemHandler())
	files := s.files
	dir := t.TempDir()
	var paths []string
	for _, name := range []string{"first.txt", "second.bin", "third.txt"} {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, make([]byte, 65536), 0600); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, p)
	}
	for _, atEnd := range []bool{false, true} {
		var id string
		result, err := s.runTransfer(t.Context(), &transferBatch{paths: paths, destination: "/", upload: true}, "", nil, func(p Progress) {
			if id == "" {
				id = p.TransferID
			}
			if id == "" || id != p.TransferID {
				t.Fatal("expected a stable batch ID")
			}
			if p.Name == "second.bin" && (p.Done == p.Total) == atEnd {
				s.cancelTransfer(id)
			}
		})
		if err != nil || !result.Canceled || result.Count != 1 {
			t.Fatalf("cancel (at end %v): %+v, %v", atEnd, result, err)
		}
		entries, err := files.ReadDir("/")
		if err != nil || len(entries) != 1 || entries[0].Name() != "first.txt" {
			t.Fatalf("expected only the completed file, got %v, %v", entries, err)
		}
		// A delayed cancel must not stop the next upload in the same tab.
		result, err = s.runTransfer(t.Context(), &transferBatch{paths: paths[1:2], destination: "/", upload: true}, "", nil, func(Progress) { s.cancelTransfer(id) })
		if err != nil || result.Canceled || result.Count != 1 {
			t.Fatalf("retry: %+v, %v", result, err)
		}
		for _, name := range []string{"/first.txt", "/second.bin"} {
			if err := files.Remove(name); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// Stop the tab after the server has written the first block of the second
// file, before the client has received the write acknowledgement.
type interruptUpload struct {
	sftp.FileWriter
	writes    int
	interrupt func()
}

func (h *interruptUpload) Filewrite(r *sftp.Request) (io.WriterAt, error) {
	file, err := h.FileWriter.Filewrite(r)
	h.writes++
	if err != nil || h.writes != 2 {
		return file, err
	}
	return interruptWriter{file, h.interrupt}, nil
}

type interruptWriter struct {
	io.WriterAt
	interrupt func()
}

func (w interruptWriter) WriteAt(p []byte, offset int64) (int, error) {
	n, err := w.WriterAt.WriteAt(p, offset)
	if offset == 0 {
		w.interrupt()
	}
	return n, err
}

func TestCloseTabDuringUpload(t *testing.T) {
	t.Run("remove partial file", func(t *testing.T) { testCloseTabDuringUpload(t, false, false) })
	t.Run("remove denied", func(t *testing.T) { testCloseTabDuringUpload(t, true, false) })
	t.Run("page destroyed before disconnect", func(t *testing.T) { testCloseTabDuringUpload(t, true, true) })
}

func testCloseTabDuringUpload(t *testing.T, deny, pageFirst bool) {
	handlers := sftp.InMemHandler()
	// Use a separate connection so we can inspect hidden files after detach.
	observer := uploadTestSession(t, handlers)
	const other = uploadPrefix + "other-session"
	seedTransferFile(t, observer, "/"+other)
	if deny {
		handlers.FileCmd = denyCleanup{handlers.FileCmd}
	}
	writer := &interruptUpload{FileWriter: handlers.FilePut}
	handlers.FilePut = writer
	s := uploadTestSession(t, handlers)
	s.ctx, s.cancel = context.WithCancel(t.Context())
	defer s.cancel()
	page, destroy := context.WithCancel(t.Context())
	defer destroy()
	var warned string
	desktop := &Desktop{current: s, warnUpload: func(name string) { warned = name }}
	viewer := &Viewer{sessions: map[*mygo.Page]*viewerSession{nil: {desktop: desktop}}}
	writer.interrupt = func() {
		if pageFirst {
			destroy()
			return
		}
		viewer.detach(nil)
		<-s.ctx.Done()
	}
	batch := &transferBatch{upload: true, destination: "/"}
	dir := t.TempDir()
	for _, name := range []string{"01.txt", "02.bin", "03.txt"} {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, make([]byte, 2*sftpBlock), 0600); err != nil {
			t.Fatal(err)
		}
		batch.paths = append(batch.paths, p)
	}
	result, err := s.runTransfer(page, batch, "", nil, func(Progress) {})
	if pageFirst {
		viewer.detach(nil)
	}
	viewer.closing.Wait()
	if err != nil || result.Count != 1 || result.Canceled == deny || (result.Error != "") != deny {
		t.Fatalf("unexpected transfer result: %+v, %v", result, err)
	}
	entries, listErr := observer.files.ReadDir("/")
	if listErr != nil {
		t.Fatal(listErr)
	}
	files := make(map[string]int64)
	for _, entry := range entries {
		files[entry.Name()] = entry.Size()
	}
	if deny {
		if !strings.HasPrefix(warned, uploadPrefix) || warned == other || files[warned] == 0 {
			t.Fatalf("warning %q did not identify the leftover: %v", warned, files)
		}
		delete(files, warned)
	} else if warned != "" {
		t.Fatalf("unexpected warning: %q", warned)
	}
	if len(files) != 2 || files[other] != int64(len("/"+other)) || files["01.txt"] != 2*sftpBlock {
		t.Fatalf("unexpected files after close: %v", files)
	}
}

type denyCleanup struct{ sftp.FileCmder }

func (h denyCleanup) Filecmd(r *sftp.Request) error {
	if r.Method == "Remove" {
		return os.ErrPermission
	}
	return h.FileCmder.Filecmd(r)
}

func TestUploadCancelReportsCleanupFailure(t *testing.T) {
	handlers := sftp.InMemHandler()
	handlers.FileCmd = denyCleanup{handlers.FileCmd}
	s := uploadTestSession(t, handlers)
	p := filepath.Join(t.TempDir(), "cancel.txt")
	if err := os.WriteFile(p, []byte("cancel"), 0600); err != nil {
		t.Fatal(err)
	}
	result, err := s.runTransfer(t.Context(), &transferBatch{paths: []string{p}, destination: "/", upload: true}, "", nil, func(p Progress) {
		if p.Done > 0 {
			s.cancelTransfer(p.TransferID)
		}
	})
	if err != nil || result.Error == "" || result.Canceled || result.Count != 0 {
		t.Fatalf("cleanup failure was not reported: %+v, %v", result, err)
	}
	if s.pendingUpload.Load() != nil {
		t.Fatal("a reported failure should not trigger a second warning at disconnect")
	}
}

func TestUploadConflict(t *testing.T) {
	s := uploadTestSession(t, sftp.InMemHandler())
	name := filepath.Join(t.TempDir(), "report.txt")
	upload := func(content string, choice uploadChoice) error {
		t.Helper()
		if err := os.WriteFile(name, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
		return s.upload(t.Context(), name, "/", nil, func(filename string) (uploadChoice, error) {
			if content == "original" || filename != "report.txt" {
				t.Fatalf("unexpected conflict for %q", filename)
			}
			return choice, nil
		}, func(Progress) {})
	}
	if err := upload("original", skipUpload); err != nil {
		t.Fatal(err)
	}
	if err := upload("skipped", skipUpload); !errors.Is(err, errUploadSkipped) {
		t.Fatalf("skip: %v", err)
	}
	if err := upload("copy", keepBoth); err != nil {
		t.Fatal(err)
	}
	if err := upload("another", keepBoth); err != nil {
		t.Fatal(err)
	}
	check := func(remote, want string) {
		t.Helper()
		file, err := s.files.Open(remote)
		if err != nil {
			t.Fatal(err)
		}
		defer file.Close()
		got, err := io.ReadAll(file)
		if err != nil || string(got) != want {
			t.Fatalf("%s: got %q, want %q, err %v", remote, got, want, err)
		}
	}
	check("/report.txt", "original")
	result, err := s.runTransfer(t.Context(), &transferBatch{paths: []string{name}, destination: "/", upload: true}, "", func(_ string, moreFiles bool) (uploadChoice, bool, error) {
		if moreFiles {
			t.Fatal("single file offered to apply the choice to more files")
		}
		return replaceFile, false, nil
	}, func(p Progress) {
		if p.Done == p.Total {
			s.cancelTransfer(p.TransferID)
		}
	})
	if err != nil || !result.Canceled || result.Count != 0 {
		t.Fatalf("canceled replacement: %+v, %v", result, err)
	}
	check("/report.txt", "original")
	if err := upload("new", replaceFile); err != nil {
		t.Fatal(err)
	}
	check("/report.txt", "new")
	check("/report (1).txt", "copy")
	check("/report (2).txt", "another")
	if files, err := s.files.ReadDir("/"); err != nil || len(files) != 3 {
		t.Fatalf("unexpected files: %v, %v", files, err)
	}
}

func TestBatchDownloadKeepsExistingFiles(t *testing.T) {
	s := uploadTestSession(t, sftp.InMemHandler())
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("local"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{".env", "report.txt"} {
		f, err := s.files.Create("/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(f, "remote "+name); err != nil {
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
		if err := s.download(t.Context(), "/"+name, filepath.Join(dir, name), true, func(Progress) {}); err != nil {
			t.Fatal(err)
		}
	}
	for name, want := range map[string]string{".env": "local", ".env (1)": "remote .env", "report.txt": "remote report.txt"} {
		if data, err := os.ReadFile(filepath.Join(dir, name)); err != nil || string(data) != want {
			t.Errorf("%s: got %q, want %q, err %v", name, data, want, err)
		}
	}
}
