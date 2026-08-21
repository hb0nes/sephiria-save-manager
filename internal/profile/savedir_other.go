//go:build !windows

// This file (savedir_other.go) is the non-Windows stub for SaveDir. Sephiria
// and this manager only run on Windows, and SaveDir depends on the Win32
// known-folder API (see savedir_windows.go), which does not exist elsewhere.
// This stub exists purely so the rest of the package -- Validate, Slots,
// SelectedSlot, all of which take an explicit directory and have nothing
// Windows-specific about them -- stays buildable and unit-testable on any
// GOOS, and so `go vet ./...` stays clean everywhere.
package profile

import "errors"

// SaveDir always fails on non-Windows platforms. Use an explicit directory
// (e.g. via config.SaveDirOverride) with Validate/Slots/SelectedSlot
// instead.
func SaveDir() (string, error) {
	return "", errors.New("profile: SaveDir is only supported on Windows")
}
