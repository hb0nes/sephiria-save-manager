//go:build !windows

// This file (reveal_other.go) is the non-Windows stub for revealInExplorer:
// the real implementation (reveal_windows.go) depends on Win32 APIs
// (EnumWindows, SetForegroundWindow, Explorer's own window class) that
// don't exist elsewhere. Sephiria and this manager only run on Windows, but
// this stub keeps `go vet ./...` and `go test ./...` clean on any GOOS,
// matching the convention closegame_other.go and internal/winproc's own
// stub use.
package screens

// revealInExplorer is a no-op outside Windows.
func revealInExplorer(path string) {}
