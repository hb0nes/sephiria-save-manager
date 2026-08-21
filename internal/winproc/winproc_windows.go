// Package winproc detects whether a specific process -- primarily
// Sephiria.exe itself -- is currently running, so the rest of the app can
// enforce the "don't restore or edit while the game is running" interlock
// (internal/snapshot's restore path and the editor's save path both gate on
// this).
//
// This file (winproc_windows.go) is the real, Windows-only implementation:
// it enumerates every running process via a Toolhelp32 snapshot
// (CreateToolhelp32Snapshot / Process32FirstW / Process32NextW), the same
// mechanism Task Manager itself uses. See winproc_other.go for the
// non-Windows stub that keeps `go vet ./...` and `go test ./...` clean on
// any GOOS.
package winproc

import (
	"errors"
	"fmt"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// sephiriaImageName is the executable filename (no path) Sephiria.exe
// registers itself under while running.
const sephiriaImageName = "Sephiria.exe"

// SephiriaRunning reports whether Sephiria.exe is currently running,
// matched case-insensitively against every running process's image name.
func SephiriaRunning() (bool, error) {
	return ProcessRunning(sephiriaImageName)
}

// ProcessRunning reports whether any currently running process has an
// image name (its executable filename, with no path) equal to imageName,
// matched case-insensitively.
func ProcessRunning(imageName string) (bool, error) {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return false, fmt.Errorf("winproc: CreateToolhelp32Snapshot: %w", err)
	}
	defer windows.CloseHandle(snapshot)

	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))

	err = windows.Process32First(snapshot, &entry)
	for err == nil {
		name := windows.UTF16ToString(entry.ExeFile[:])
		if strings.EqualFold(name, imageName) {
			return true, nil
		}
		err = windows.Process32Next(snapshot, &entry)
	}
	// Process32Next returning ERROR_NO_MORE_FILES is the normal end of the
	// snapshot, not a failure.
	if !errors.Is(err, windows.ERROR_NO_MORE_FILES) {
		return false, fmt.Errorf("winproc: Process32Next: %w", err)
	}
	return false, nil
}
