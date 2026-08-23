// Package tray is a hand rolled Windows shell notification area (system
// tray) icon backend. Wails has no tray support of its own, so the icon,
// its menu and its balloons are built directly on Shell_NotifyIconW.
//
// golang.org/x/sys/windows does not wrap Shell_NotifyIconW, so this package
// loads it, along with every other Win32 entry point it needs, via
// windows.NewLazySystemDLL and defines the handful of structs
// (NOTIFYICONDATAW, WNDCLASSEXW) by hand.
//
// The real implementation lives in tray_windows.go, gated to windows by its
// own build tag rather than this file's, so that importing this package
// from platform independent code does not require CGO or a Windows
// toolchain; tray_other.go supplies a no-op stand in everywhere else.
package tray
