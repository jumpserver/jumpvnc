package main

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const thisPC = "shell:MyComputerFolder"

// Follow the SFTP root's base directory even when the user is editing a draft.
// If the drive is unavailable, This PC avoids preselecting an unrelated folder.
func initialRootFolder(configPath, root string) string {
	switch root {
	case "":
		return thisPC
	case "~":
		home, err := os.UserHomeDir()
		if err != nil {
			return thisPC
		}
		root = home
	default:
		if !filepath.IsAbs(root) {
			root = filepath.Join(filepath.Dir(configPath), root)
		}
	}
	for dir := filepath.Clean(root); ; {
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return thisPC
		}
		dir = parent
	}
}

var (
	ole32               = windows.NewLazySystemDLL("ole32.dll")
	clsidFileOpenDialog = windows.GUID{Data1: 0xdc1c5a9c, Data2: 0xe88a, Data3: 0x4dde, Data4: [8]byte{0xa5, 0xa1, 0x60, 0xf8, 0x2a, 0x20, 0xae, 0xf7}}
	iidFileOpenDialog   = windows.GUID{Data1: 0xd57c7288, Data2: 0xd4ad, Data3: 0x4768, Data4: [8]byte{0xbe, 0x02, 0x9d, 0x96, 0x95, 0x32, 0xd9, 0x60}}
	iidShellItem        = windows.GUID{Data1: 0x43826d1e, Data2: 0xe718, Data3: 0x42ee, Data4: [8]byte{0xbc, 0x55, 0xa1, 0xe2, 0x61, 0xc3, 0x7b, 0xfe}}
)

// Prefixes of the IFileOpenDialog and IShellItem vtables in shobjidl_core.h.
type fileOpenDialog struct {
	vtbl *struct {
		queryInterface, addRef, release, show                              uintptr
		setFileTypes, setFileTypeIndex, getFileTypeIndex, advise, unadvise uintptr
		setOptions, getOptions, setDefaultFolder, setFolder, getFolder     uintptr
		getCurrentSelection, setFileName, getFileName, setTitle            uintptr
		setOKButtonLabel, setFileNameLabel, getResult                      uintptr
	}
}

type shellItem struct {
	vtbl *struct {
		queryInterface, addRef, release, bindToHandler, getParent, getDisplayName uintptr
	}
}

// Called on the tray's locked UI thread. An empty result means Cancel.
func pickRootFolder(owner uintptr, start string) (string, error) {
	const (
		fosNoChangeDir     = 0x8
		fosPickFolders     = 0x20
		fosForceFileSystem = 0x40
		fosPathMustExist   = 0x800
		sigdnFileSysPath   = 0x80058000
		hrCancelled        = 0x800704c7 // HRESULT_FROM_WIN32(ERROR_CANCELLED)
	)
	hr, _, _ := ole32.NewProc("OleInitialize").Call(0)
	if int32(hr) < 0 {
		return "", fmt.Errorf("OleInitialize: 0x%08x", uint32(hr))
	}
	defer ole32.NewProc("OleUninitialize").Call()

	var dlg *fileOpenDialog
	hr, _, _ = ole32.NewProc("CoCreateInstance").Call(uintptr(unsafe.Pointer(&clsidFileOpenDialog)), 0,
		windows.CLSCTX_INPROC_SERVER, uintptr(unsafe.Pointer(&iidFileOpenDialog)), uintptr(unsafe.Pointer(&dlg)))
	if int32(hr) < 0 {
		return "", fmt.Errorf("CoCreateInstance: 0x%08x", uint32(hr))
	}
	self := uintptr(unsafe.Pointer(dlg))
	defer syscall.SyscallN(dlg.vtbl.release, self)
	var options uint32
	hr, _, _ = syscall.SyscallN(dlg.vtbl.getOptions, self, uintptr(unsafe.Pointer(&options)))
	if int32(hr) < 0 {
		return "", fmt.Errorf("GetOptions: 0x%08x", uint32(hr))
	}
	options |= fosPickFolders | fosForceFileSystem | fosPathMustExist | fosNoChangeDir
	hr, _, _ = syscall.SyscallN(dlg.vtbl.setOptions, self, uintptr(options))
	if int32(hr) < 0 {
		return "", fmt.Errorf("SetOptions: 0x%08x", uint32(hr))
	}
	title := windows.StringToUTF16Ptr("选择文件传输根目录")
	hr, _, _ = syscall.SyscallN(dlg.vtbl.setTitle, self, uintptr(unsafe.Pointer(title)))
	if int32(hr) < 0 {
		return "", fmt.Errorf("SetTitle: 0x%08x", uint32(hr))
	}

	var folder *shellItem
	hr, _, _ = shell32.NewProc("SHCreateItemFromParsingName").Call(uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(start))),
		0, uintptr(unsafe.Pointer(&iidShellItem)), uintptr(unsafe.Pointer(&folder)))
	if int32(hr) < 0 {
		return "", fmt.Errorf("无法打开 %s (0x%08x)", start, uint32(hr))
	}
	defer syscall.SyscallN(folder.vtbl.release, uintptr(unsafe.Pointer(folder)))
	// SetFolder overrides the last directory remembered by Windows.
	hr, _, _ = syscall.SyscallN(dlg.vtbl.setFolder, self, uintptr(unsafe.Pointer(folder)))
	if int32(hr) < 0 {
		return "", fmt.Errorf("SetFolder: 0x%08x", uint32(hr))
	}
	hr, _, _ = syscall.SyscallN(dlg.vtbl.show, self, owner)
	if uint32(hr) == hrCancelled {
		return "", nil
	}
	if int32(hr) < 0 {
		return "", fmt.Errorf("Show: 0x%08x", uint32(hr))
	}
	var result *shellItem
	hr, _, _ = syscall.SyscallN(dlg.vtbl.getResult, self, uintptr(unsafe.Pointer(&result)))
	if int32(hr) < 0 {
		return "", fmt.Errorf("GetResult: 0x%08x", uint32(hr))
	}
	defer syscall.SyscallN(result.vtbl.release, uintptr(unsafe.Pointer(result)))
	var path *uint16
	hr, _, _ = syscall.SyscallN(result.vtbl.getDisplayName, uintptr(unsafe.Pointer(result)), sigdnFileSysPath, uintptr(unsafe.Pointer(&path)))
	if int32(hr) < 0 {
		return "", fmt.Errorf("GetDisplayName: 0x%08x", uint32(hr))
	}
	defer windows.CoTaskMemFree(unsafe.Pointer(path))
	return windows.UTF16PtrToString(path), nil
}
