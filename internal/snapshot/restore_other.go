//go:build !windows

// This file (restore_other.go) is the non-Windows fallback for the atomic
// pair write's move-with-replace step: Sephiria and this manager only run
// on Windows, where MoveFileEx provides atomic replace-in-place semantics
// (see restore_windows.go); os.Rename is the closest portable equivalent,
// and is sufficient for `go vet ./...` and `go test ./...` to stay
// buildable and runnable on any GOOS.
package snapshot

import (
	"fmt"
	"os"
)

// platformMoveFile atomically replaces dst with the contents of src via
// os.Rename. src and dst must be on the same volume.
func platformMoveFile(src, dst string) error {
	if err := os.Rename(src, dst); err != nil {
		return fmt.Errorf("snapshot: rename %s -> %s: %w", src, dst, err)
	}
	return nil
}
