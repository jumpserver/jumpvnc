package main

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	unlockAdvapi = windows.NewLazySystemDLL("advapi32.dll")
	credRead     = unlockAdvapi.NewProc("CredReadW")
	credWrite    = unlockAdvapi.NewProc("CredWriteW")
	credDelete   = unlockAdvapi.NewProc("CredDeleteW")
	credFree     = unlockAdvapi.NewProc("CredFree")
)

const (
	credentialGeneric   = 1
	persistLocalMachine = 2
	maxCredentialBlob   = 5 * 512
)

// CREDENTIALW as defined in wincred.h. The generic blob is opaque UTF-8.
type winCredential struct {
	flags, kind         uint32
	target, comment     *uint16
	lastWritten         windows.Filetime
	size                uint32
	blob                *byte
	persist, attributes uint32
	attributeData       unsafe.Pointer
	alias, user         *uint16
}

type windowsUnlockStore struct{}

func newUnlockPasswordStore() passwordStore { return windowsUnlockStore{} }

func unlockCredentialTarget(ref string) *uint16 {
	// ref is always generated locally and contains only a fixed prefix and hex.
	return windows.StringToUTF16Ptr("JumpVNC/" + ref)
}

func (windowsUnlockStore) Get(ref string) (savedPasswords, error) {
	var result *winCredential
	ok, _, err := credRead.Call(uintptr(unsafe.Pointer(unlockCredentialTarget(ref))), credentialGeneric, 0, uintptr(unsafe.Pointer(&result)))
	if ok == 0 {
		if err == windows.ERROR_NOT_FOUND {
			return savedPasswords{}, errPasswordNotFound
		}
		return savedPasswords{}, err
	}
	defer credFree.Call(uintptr(unsafe.Pointer(result)))
	if result.size == 0 || result.size > maxCredentialBlob || result.blob == nil {
		return savedPasswords{}, errPasswordNotFound
	}
	data := unsafe.Slice(result.blob, result.size)
	defer clear(data)
	return savedPasswords{Unlock: string(data)}, nil
}

func (windowsUnlockStore) Set(ref string, passwords savedPasswords) error {
	data := []byte(passwords.Unlock)
	defer clear(data)
	if len(data) == 0 || len(data) > maxCredentialBlob {
		return windows.ERROR_INVALID_PARAMETER
	}
	credential := winCredential{
		kind: credentialGeneric, target: unlockCredentialTarget(ref), persist: persistLocalMachine,
		blob: &data[0], size: uint32(len(data)),
	}
	ok, _, err := credWrite.Call(uintptr(unsafe.Pointer(&credential)), 0)
	if ok == 0 {
		return err
	}
	return nil
}

func (windowsUnlockStore) Delete(ref string) error {
	ok, _, err := credDelete.Call(uintptr(unsafe.Pointer(unlockCredentialTarget(ref))), credentialGeneric, 0)
	if ok == 0 && err != windows.ERROR_NOT_FOUND {
		return err
	}
	return nil
}
