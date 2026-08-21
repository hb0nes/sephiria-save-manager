//go:build !windows

// This file (winproc_other.go) is the non-Windows stub: Sephiria and this
// manager only run on Windows, and process enumeration depends on the
// Win32 Toolhelp32 API (see winproc_windows.go), which does not exist
// elsewhere. It exists purely so callers, tests, and `go vet ./...` stay
// buildable on any GOOS; both functions always report "not running" with
// no error.
package winproc

// SephiriaRunning always reports false on non-Windows platforms.
func SephiriaRunning() (bool, error) {
	return false, nil
}

// ProcessRunning always reports false on non-Windows platforms.
func ProcessRunning(imageName string) (bool, error) {
	return false, nil
}
