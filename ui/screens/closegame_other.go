//go:build !windows

// This file (closegame_other.go) is the non-Windows stub for
// closeSephiriaWindows: the real implementation (closegame_windows.go)
// depends on Win32 APIs (EnumWindows, PostMessage, Toolhelp32) that don't
// exist elsewhere. Sephiria and this manager only run on Windows, but this
// stub keeps `go vet ./...` and `go test ./...` clean on any GOOS, matching
// the convention internal/winproc and internal/snapshot already use.
package screens

import (
	"errors"
	"time"
)

func closeSephiriaWindows(timeout time.Duration) (exited bool, err error) {
	return false, errors.New("screens: closeSephiriaWindows is only supported on Windows")
}
