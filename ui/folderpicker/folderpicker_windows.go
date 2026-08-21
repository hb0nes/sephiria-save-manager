//go:build windows

package folderpicker

import (
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

// --- Win32 constants this package needs, spelled out by hand the same way
// ui/tray/tray_windows.go does for Shell_NotifyIconW's constants: neither
// SHBrowseForFolderW nor its BROWSEINFOW flags are wrapped by
// golang.org/x/sys/windows. ---

const (
	bifReturnOnlyFSDirs = 0x00000001
	bifNewDialogStyle   = 0x00000040

	bffmInitialized   = 1
	bffmSetSelectionW = 0x0467

	maxPath = 260
)

var (
	shell32 = windows.NewLazySystemDLL("shell32.dll")
	user32  = windows.NewLazySystemDLL("user32.dll")
	ole32   = windows.NewLazySystemDLL("ole32.dll")

	procSHBrowseForFolderW   = shell32.NewProc("SHBrowseForFolderW")
	procSHGetPathFromIDListW = shell32.NewProc("SHGetPathFromIDListW")
	procSendMessageW         = user32.NewProc("SendMessageW")
	// procCoTaskMemFree is called directly (rather than through
	// golang.org/x/sys/windows.CoTaskMemFree, which takes unsafe.Pointer)
	// so freeing the PIDL below never needs a uintptr->unsafe.Pointer
	// conversion on a value with no corresponding live Go pointer -- `go
	// vet` flags exactly that conversion shape ("possible misuse of
	// unsafe.Pointer"), and the raw syscall.Call form sidesteps it
	// entirely since Call's arguments are plain uintptr.
	procCoTaskMemFree = ole32.NewProc("CoTaskMemFree")
)

// browseInfoW mirrors BROWSEINFOW (shlobj_core.h) field for field.
type browseInfoW struct {
	hwndOwner      windows.HWND
	pidlRoot       uintptr
	pszDisplayName *uint16
	lpszTitle      *uint16
	ulFlags        uint32
	lpfn           uintptr
	lParam         uintptr
	iImage         int32
}

// Browse shows the classic Explorer folder browser dialog titled title,
// preselecting initial if it's a valid path, and returns the chosen
// folder and true, or ("", false) if the user canceled.
//
// CoInitializeEx is called (and unconditionally paired with
// CoUninitialize) around the call, per SHBrowseForFolderW's documented
// requirement that COM be initialized on the calling thread for
// BIF_NEWDIALOGSTYLE's shell-item-backed UI to work; RPC_E_CHANGED_MODE
// (the thread already has COM initialized in a different concurrency
// model -- entirely possible, since this is called from whatever
// goroutine is driving the Gio window) is tolerated exactly like every
// other CoInitializeEx failure here: the dialog is still attempted
// regardless, since a non-S_OK return does not mean COM is unusable on
// this thread, only that this call didn't do the initializing.
func Browse(title, initial string) (string, bool) {
	_ = windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED)
	defer windows.CoUninitialize()

	titlePtr, err := windows.UTF16PtrFromString(title)
	if err != nil {
		return "", false
	}

	var initialPtr *uint16
	if initial != "" {
		if p, err := windows.UTF16PtrFromString(initial); err == nil {
			initialPtr = p
		}
	}

	displayName := make([]uint16, maxPath)

	bi := browseInfoW{
		pszDisplayName: &displayName[0],
		lpszTitle:      titlePtr,
		ulFlags:        bifReturnOnlyFSDirs | bifNewDialogStyle,
	}
	if initialPtr != nil {
		bi.lpfn = windows.NewCallback(browseCallback)
		bi.lParam = uintptr(unsafe.Pointer(initialPtr))
	}

	pidl, _, _ := procSHBrowseForFolderW.Call(uintptr(unsafe.Pointer(&bi)))
	if pidl == 0 {
		return "", false // user canceled, or the dialog failed to open
	}
	defer procCoTaskMemFree.Call(pidl)

	pathBuf := make([]uint16, maxPath)
	ok, _, _ := procSHGetPathFromIDListW.Call(pidl, uintptr(unsafe.Pointer(&pathBuf[0])))
	if ok == 0 {
		return "", false
	}

	path := windows.UTF16ToString(pathBuf)
	if path == "" {
		return "", false
	}
	return filepath.Clean(path), true
}

// browseCallback handles SHBrowseForFolderW's BFFM_INITIALIZED
// notification by preselecting the folder passed via BROWSEINFOW.lParam
// (lpData here), so the dialog opens already showing whatever the caller
// passed as initial rather than always starting at the desktop.
func browseCallback(hwnd windows.HWND, msg uint32, _ uintptr, lpData uintptr) uintptr {
	if msg == bffmInitialized && lpData != 0 {
		procSendMessageW.Call(uintptr(hwnd), bffmSetSelectionW, 1, lpData)
	}
	return 0
}
