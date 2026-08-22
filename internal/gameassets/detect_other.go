//go:build !windows

// This file (detect_other.go) is the non-Windows stub for
// DetectGameFolder. Sephiria and this manager only run on Windows, and
// DetectGameFolder depends on the Windows registry (see
// detect_windows.go), which does not exist elsewhere. This stub exists
// purely so the rest of the package -- ValidateGameFolder and
// everything else, none of which is Windows-specific -- stays buildable
// and unit-testable on any GOOS, and so `go vet ./...` stays clean
// everywhere.
package gameassets

// DetectGameFolder always finds nothing on non-Windows platforms. Use
// an explicit path with ValidateGameFolder instead.
func DetectGameFolder() (found string, candidates []string) {
	return "", nil
}
