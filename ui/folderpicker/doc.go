// Package folderpicker is a hand rolled Windows folder browser dialog: Gio
// has no file/folder dialog of its own.
//
// It is built on the classic SHBrowseForFolderW shell API rather than the
// modern IFileDialog/IFileOpenDialog COM interface: SHBrowseForFolderW
// needs only a handful of flat Win32 calls (no COM interface vtable
// marshaling, no IShellItem plumbing) while still giving a resizable,
// Explorer-style browser (BIF_NEWDIALOGSTYLE) for this app's one narrow
// need, picking a single existing folder. golang.org/x/sys/windows wraps
// the COM lifetime calls this needs (CoInitializeEx, CoUninitialize,
// CoTaskMemFree) but not SHBrowseForFolderW or SHGetPathFromIDListW
// themselves, so those two are loaded from shell32.dll via
// NewLazySystemDLL, the same pattern ui/tray/tray_windows.go uses for
// Shell_NotifyIconW.
//
// The real implementation lives in folderpicker_windows.go, gated to
// windows by its own build tag rather than this file's, so that importing
// this package from platform independent code does not require CGO or a
// Windows toolchain; folderpicker_other.go supplies a no-op stand in
// everywhere else (this app only ever runs on Windows).
package folderpicker
