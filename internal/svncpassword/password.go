package svncpassword

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"unicode"
	"unicode/utf8"
)

const Filename = "connection-password.txt"
const MinCharacters = 8

func Validate(password []byte) error {
	if !utf8.Valid(password) || utf8.RuneCount(password) < MinCharacters || len(password) > 1024 || bytes.IndexFunc(password, unicode.IsControl) >= 0 {
		return fmt.Errorf("连接密码至少需要 %d 个字符，最多 1024 字节，且不能包含控制字符", MinCharacters)
	}
	return nil
}

func Read(path string) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 && runtime.GOOS != "windows" {
		return nil, errors.New("connection password file must be a protected regular file")
	}
	data, err := io.ReadAll(io.LimitReader(f, 1027))
	if err != nil {
		return nil, err
	}
	data = bytes.TrimSuffix(bytes.TrimSuffix(data, []byte("\n")), []byte("\r"))
	if err := Validate(data); err != nil {
		clear(data)
		return nil, err
	}
	return data, nil
}

func Desktop(password []byte) string {
	mac := hmac.New(sha256.New, password)
	mac.Write([]byte("JumpVNC/SVNC/RFB/v1"))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil)[:6])
}
