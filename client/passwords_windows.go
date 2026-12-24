package main

import (
	"encoding/json"
	"errors"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Connection credentials live under their own target namespace so they never
// collide with the Windows unlock store ("JumpVNC/" + unlock ref).
func connectionCredentialTarget(ref string) *uint16 {
	return windows.StringToUTF16Ptr("JumpVNC/connection/" + ref)
}

type windowsPasswordStore struct{}

func newPasswordStore() passwordStore { return windowsPasswordStore{} }

func (windowsPasswordStore) Get(ref string) (savedPasswords, error) {
	var result *winCredential
	ok, _, err := credRead.Call(uintptr(unsafe.Pointer(connectionCredentialTarget(ref))), credentialGeneric, 0, uintptr(unsafe.Pointer(&result)))
	if ok == 0 {
		if err == windows.ERROR_NOT_FOUND {
			return savedPasswords{}, errPasswordNotFound
		}
		return savedPasswords{}, errors.New("读取 Windows 凭据管理器中的密码失败")
	}
	defer credFree.Call(uintptr(unsafe.Pointer(result)))
	if result.size == 0 || result.size > maxCredentialBlob || result.blob == nil {
		return savedPasswords{}, errPasswordNotFound
	}
	data := unsafe.Slice(result.blob, result.size)
	defer clear(data)
	var passwords savedPasswords
	if err := json.Unmarshal(data, &passwords); err != nil {
		return savedPasswords{}, errors.New("Windows 凭据管理器中的密码记录无效")
	}
	return passwords, nil
}

func (windowsPasswordStore) Set(ref string, passwords savedPasswords) error {
	data, err := json.Marshal(passwords)
	if err != nil {
		return err
	}
	defer clear(data)
	if len(data) == 0 || len(data) > maxCredentialBlob {
		return errors.New("保存密码到 Windows 凭据管理器失败")
	}
	credential := winCredential{
		kind: credentialGeneric, target: connectionCredentialTarget(ref), persist: persistLocalMachine,
		blob: &data[0], size: uint32(len(data)),
	}
	ok, _, err := credWrite.Call(uintptr(unsafe.Pointer(&credential)), 0)
	if ok == 0 {
		return errors.New("保存密码到 Windows 凭据管理器失败")
	}
	return nil
}

func (windowsPasswordStore) Delete(ref string) error {
	ok, _, err := credDelete.Call(uintptr(unsafe.Pointer(connectionCredentialTarget(ref))), credentialGeneric, 0)
	if ok == 0 && err != windows.ERROR_NOT_FOUND {
		return errors.New("删除 Windows 凭据管理器中的密码失败")
	}
	return nil
}