//go:build !windows

package folderpicker

// Browse is a no-op outside Windows: this app only ever runs on Windows,
// but this stub keeps `go vet ./...` and `go test ./...` clean on any
// GOOS, matching the convention internal/winproc and ui/tray's own
// platform stubs already use.
func Browse(title, initial string) (string, bool) {
	return "", false
}
