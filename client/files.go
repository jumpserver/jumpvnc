package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

const uploadPrefix = ".jumpvnc-upload-"

type FileLocation struct {
	Root           string           `json:"root"`
	Home           bool             `json:"home"`
	Permissions    *FilePermissions `json:"permissions,omitempty"`
	MaxUploadBytes int64            `json:"maxUploadBytes,omitempty"`
}

type FilePermissions struct {
	Upload   bool  `json:"upload"`
	Download bool  `json:"download"`
	List     *bool `json:"list,omitempty"` // Older proxies only advertise upload and download.
}

func readFileLocation(client *ssh.Client) *FileLocation {
	ok, data, err := client.SendRequest("sftp-location@jumpvnc", true, nil)
	if err == nil && !ok {
		// Older servers retain the previous extension name.
		ok, data, err = client.SendRequest("sftp-location@sshvnc", true, nil)
	}
	if err != nil || !ok || len(data) > 16384 {
		return nil
	}
	return parseFileLocation(data)
}

func parseFileLocation(data []byte) *FileLocation {
	// An invalid optional field must not erase the proxy's upload/download flags.
	var payload struct {
		Root        string
		Home        bool
		Permissions *struct {
			Upload, Download bool
			List             any
		}
		MaxUploadBytes json.RawMessage
	}
	if json.Unmarshal(data, &payload) != nil {
		return nil
	}
	location := FileLocation{Root: payload.Root, Home: payload.Home}
	if p := payload.Permissions; p != nil {
		location.Permissions = &FilePermissions{Upload: p.Upload, Download: p.Download}
		if list, ok := p.List.(bool); ok {
			location.Permissions.List = &list
		}
	}
	if len(payload.MaxUploadBytes) > 0 && (json.Unmarshal(payload.MaxUploadBytes, &location.MaxUploadBytes) != nil || location.MaxUploadBytes < 0) {
		location.MaxUploadBytes = 0
	}
	// A proxy can publish permissions and limits without exposing the asset path.
	if location.Root == "" || len(location.Root) > 4096 || strings.ContainsAny(location.Root, "\x00\r\n") {
		if location.Permissions == nil && location.MaxUploadBytes == 0 {
			return nil
		}
		location.Root, location.Home = "", false
	}
	return &location
}

func (s *session) fileLocation() FileLocation {
	if location := s.fileService.Location; location != nil {
		return *location
	}
	return FileLocation{}
}

type FileEntry struct {
	Name     string `json:"name"`
	Size     int64  `json:"size"`
	Modified int64  `json:"modified"`
	Dir      bool   `json:"dir"`
	Regular  bool   `json:"regular"`
}

func remotePath(name string) (string, error) {
	if len(name) > 4096 || !strings.HasPrefix(name, "/") || strings.ContainsAny(name, "\\:\x00") || path.Clean(name) != name {
		return "", errors.New("远程路径无效")
	}
	return name, nil
}

func fileName(name string) error {
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\\:\x00") ||
		strings.HasSuffix(name, " ") || strings.HasSuffix(name, ".") || strings.HasPrefix(name, uploadPrefix) {
		return errors.New("文件名无效")
	}
	return nil
}

func (s *session) list(directory string) ([]FileEntry, error) {
	if p := s.fileLocation().Permissions; p != nil && p.List != nil && !*p.List {
		return nil, errors.New("无权访问此目录")
	}
	directory, err := remotePath(directory)
	if err != nil {
		return nil, err
	}
	entries, err := s.files.ReadDir(directory)
	if errors.Is(err, os.ErrPermission) {
		return nil, errors.New("无权访问此目录")
	}
	if err != nil {
		return nil, err
	}
	result := make([]FileEntry, 0, len(entries))
	for _, info := range entries {
		if strings.HasPrefix(info.Name(), uploadPrefix) {
			continue
		}
		result = append(result, FileEntry{
			Name: info.Name(), Size: info.Size(), Modified: info.ModTime().Unix(),
			Dir: info.IsDir(), Regular: info.Mode().IsRegular(),
		})
	}
	sort.SliceStable(result, func(i, j int) bool {
		if result[i].Dir != result[j].Dir {
			return result[i].Dir
		}
		return strings.ToLower(result[i].Name) < strings.ToLower(result[j].Name)
	})
	return result, nil
}

type TransferResult struct {
	Count          int    `json:"count"`
	Skipped        int    `json:"skipped"`
	FileCount      int    `json:"fileCount"`
	Canceled       bool   `json:"canceled"`
	Name           string `json:"name,omitempty"`
	Error          string `json:"error,omitempty"`
	RetryID        string `json:"retryID,omitempty"`
	MaxUploadBytes int64  `json:"maxUploadBytes,omitempty"`
}

// Keep native picker paths in the session, never in the WebView. A retry
// continues at the first uncommitted file, including in a numbered download.
type transferBatch struct {
	paths       []string
	destination string
	upload      bool
	count       int
	skipped     int
	retryID     string
}

type activeTransfer struct {
	id     string
	cancel context.CancelFunc
}

func (s *session) cancelTransfer(id string) {
	if active := s.transfer.Load(); active != nil && active.id == id {
		active.cancel()
	}
}

type uploadChoice int

const (
	skipUpload uploadChoice = iota
	keepBoth
	replaceFile
)

// Match KoKo's "report (1).txt" convention without treating ".env" as an extension.
func numberedName(name string, index int) string {
	ext := path.Ext(name)
	if ext == name {
		ext = ""
	}
	return fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(name, ext), index, ext)
}

var errUploadSkipped = errors.New("upload skipped")

type uploadLimitError int64

func (limit uploadLimitError) Error() string {
	units := [...]string{"B", "KB", "MB", "GB", "TB"}
	i := 0
	for i < len(units)-1 && limit%1024 == 0 {
		limit /= 1024
		i++
	}
	return fmt.Sprintf("单个文件不能超过 %d %s，请重新选择文件", limit, units[i])
}

func (s *session) runTransfer(ctx context.Context, batch *transferBatch, retryID string, resolve func(string) (uploadChoice, error), report func(Progress)) (TransferResult, error) {
	var result TransferResult
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	active := &activeTransfer{id: rand.Text(), cancel: cancel}
	if !s.transfer.CompareAndSwap(nil, active) {
		return result, errors.New("另一个传输正在进行")
	}
	defer s.transfer.Store(nil)
	stop := context.AfterFunc(s.ctx, cancel)
	defer stop()

	if batch == nil {
		batch = s.retry
		if batch == nil || batch.retryID != retryID {
			return result, errors.New("该传输已失效，请重新选择文件")
		}
	}
	if batch.upload {
		if _, err := remotePath(batch.destination); err != nil {
			return result, err
		}
	}
	s.retry = nil
	result = TransferResult{Count: batch.count, Skipped: batch.skipped, FileCount: len(batch.paths)}
	if p := s.fileLocation().Permissions; p != nil {
		if batch.upload && !p.Upload {
			return result, errors.New("无权上传文件")
		}
		if !batch.upload && !p.Download {
			return result, errors.New("无权下载文件")
		}
	}
	pending := batch.paths[result.Count+result.Skipped:]
	// Check the entire pending batch before the first remote operation. Other
	// local errors still go through upload so normal retries remain available.
	if limit := s.fileLocation().MaxUploadBytes; batch.upload && limit > 0 {
		for _, file := range pending {
			if err := ctx.Err(); err != nil {
				return result, err
			}
			if !filepath.IsAbs(file) {
				continue
			}
			if info, err := os.Lstat(file); err == nil && info.Mode().IsRegular() && info.Size() > limit {
				result.Name = filepath.Base(file)
				result.MaxUploadBytes = limit
				result.Error = uploadLimitError(limit).Error()
				return result, nil
			}
		}
	}
	emit := func(p Progress) {
		p.TransferID, p.Count, p.Skipped, p.FileCount = active.id, result.Count, result.Skipped, result.FileCount
		report(p)
	}
	for _, file := range pending {
		emit(Progress{Name: filepath.Base(file), Total: -1})
		var err error
		if batch.upload {
			err = s.upload(ctx, file, batch.destination, resolve, emit)
		} else {
			local := batch.destination
			multiple := result.FileCount > 1
			if multiple {
				local = filepath.Join(local, path.Base(file))
			}
			// A retry has no fresh overwrite confirmation from the save dialog.
			err = s.download(ctx, file, local, multiple || retryID != "", emit)
		}
		switch {
		case err == nil:
			result.Count++
		case errors.Is(err, errUploadSkipped):
			result.Skipped++
		default:
			result.Name = filepath.Base(file)
			result.Canceled = errors.Is(err, context.Canceled)
			if !result.Canceled {
				result.Error = err.Error()
			}
			if limit, tooLarge := err.(uploadLimitError); tooLarge {
				result.MaxUploadBytes = int64(limit)
				return result, nil
			}
			result.RetryID = active.id
			batch.count, batch.skipped, batch.retryID = result.Count, result.Skipped, result.RetryID
			s.retry = batch
			return result, nil
		}
	}
	if result.FileCount == 1 {
		result.Name = filepath.Base(batch.paths[0])
	}
	return result, nil
}

func (s *session) upload(ctx context.Context, local, directory string, resolve func(string) (uploadChoice, error), report func(Progress)) (err error) {
	if err := ctx.Err(); err != nil {
		return err
	}
	name := filepath.Base(local)
	if err := fileName(name); err != nil {
		return err
	}
	if !filepath.IsAbs(local) {
		return errors.New("本地文件路径无效")
	}
	candidate, err := os.Lstat(local)
	if err != nil {
		return err
	}
	if !candidate.Mode().IsRegular() {
		return errors.New("请选择普通文件")
	}
	input, err := os.Open(local)
	if err != nil {
		return err
	}
	defer input.Close()
	info, err := input.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("请选择普通文件，目录上传暂不支持")
	}
	// The file may have changed since the batch was checked.
	if limit := s.fileLocation().MaxUploadBytes; limit > 0 && info.Size() > limit {
		return uploadLimitError(limit)
	}
	target := path.Join(directory, name)
	var choice uploadChoice
	if existing, err := s.files.Lstat(target); err == nil {
		if !existing.Mode().IsRegular() {
			return errors.New("远程目录已有同名文件夹或特殊文件")
		}
		if resolve == nil {
			return errors.New("远程目录已有同名文件")
		}
		choice, err = resolve(name)
		if err != nil {
			return err
		}
		if choice != replaceFile && choice != keepBoth {
			return errUploadSkipped
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	temp := path.Join(directory, uploadPrefix+rand.Text())
	output, err := s.files.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL)
	if err != nil {
		return err
	}
	defer func() {
		if err == nil {
			return
		}
		cleanupErr := s.files.Remove(temp)
		if cleanupErr != nil && !os.IsNotExist(cleanupErr) && errors.Is(err, context.Canceled) {
			err = fmt.Errorf("清理未完成的上传文件失败: %w", cleanupErr)
		}
	}()
	err = copyFile(ctx, output, input, Progress{Name: name, Total: info.Size()}, report)
	if closeErr := output.Close(); closeErr != nil {
		return errors.Join(err, closeErr)
	}
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	switch choice {
	case replaceFile:
		// Never remove the original if the server lacks posix-rename.
		return s.files.PosixRename(temp, target)
	case keepBoth:
		return s.commitUploadCopy(ctx, temp, directory, name)
	default:
		return s.files.Rename(temp, target)
	}
}

func (s *session) commitUploadCopy(ctx context.Context, temp, directory, name string) error {
	for i := 1; i <= 10000; i++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		target := path.Join(directory, numberedName(name, i))
		if _, err := s.files.Lstat(target); err == nil {
			continue
		} else if !os.IsNotExist(err) {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := s.files.Rename(temp, target); err != nil {
			// SFTP v3 can report a generic failure when a concurrent upload won.
			if _, statErr := s.files.Lstat(target); statErr == nil {
				continue
			}
			return err
		}
		return nil
	}
	return os.ErrExist
}

func (s *session) download(ctx context.Context, remote, local string, exclusive bool, report func(Progress)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	input, err := s.files.Open(remote)
	if err != nil {
		return err
	}
	defer input.Close()
	info, err := input.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errors.New("请选择普通文件")
	}
	var output *os.File
	if exclusive {
		// The folder picker doesn't confirm individual replacements. Reserve a
		// new file exclusively, including on case-insensitive file systems.
		name := filepath.Base(local)
		for i := 0; i <= 10000; i++ {
			if err := ctx.Err(); err != nil {
				return err
			}
			if i > 0 {
				local = filepath.Join(filepath.Dir(local), numberedName(name, i))
			}
			output, err = os.OpenFile(local, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
			if !os.IsExist(err) {
				break
			}
		}
	} else {
		output, err = os.CreateTemp(filepath.Dir(local), ".jumpvnc-download-*")
	}
	if err != nil {
		return err
	}
	err = copyFile(ctx, output, input, Progress{Name: path.Base(remote), Total: info.Size()}, report)
	if err := errors.Join(err, output.Close(), ctx.Err()); err != nil {
		if cleanupErr := os.Remove(output.Name()); cleanupErr != nil && !os.IsNotExist(cleanupErr) {
			return fmt.Errorf("清理未完成的下载文件失败: %w", cleanupErr)
		}
		return err
	}
	if exclusive {
		return nil
	}
	defer os.Remove(output.Name())
	return os.Rename(output.Name(), local)
}

type Progress struct {
	TransferID string `json:"transferID"`
	Count      int    `json:"count"`
	Skipped    int    `json:"skipped"`
	FileCount  int    `json:"fileCount"`
	Name       string `json:"name"`
	Done       int64  `json:"done"`
	Total      int64  `json:"total"`
}

type progressWriter struct {
	ctx context.Context
	io.Writer
	Progress
	report func(Progress)
	last   time.Time
}

func (w *progressWriter) Write(p []byte) (int, error) {
	if err := w.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := w.Writer.Write(p)
	w.Done += int64(n)
	if time.Since(w.last) >= 100*time.Millisecond {
		w.report(w.Progress)
		w.last = time.Now()
	}
	return n, err
}

func copyFile(ctx context.Context, dst io.Writer, src io.Reader, progress Progress, report func(Progress)) error {
	report(progress)
	if err := ctx.Err(); err != nil {
		return err
	}
	w := &progressWriter{ctx: ctx, Writer: dst, Progress: progress, report: report, last: time.Now()}
	_, err := io.Copy(w, src)
	if err == nil && w.Done != progress.Total {
		err = fmt.Errorf("传输期间文件大小改变了（已传输 %d / %d 字节）", w.Done, progress.Total)
	}
	report(w.Progress)
	return err
}
