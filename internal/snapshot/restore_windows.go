// This file (restore_windows.go) is the real, Windows-only move-with-
// replace implementation the atomic pair write (restore.go) uses:
// windows.MoveFileEx with MOVEFILE_REPLACE_EXISTING (atomically replace an
// existing destination rather than failing because it exists, which plain
// os.Rename does not guarantee cross-platform) and MOVEFILE_WRITE_THROUGH
// (don't return until the move is flushed to disk, not just cached). See
// restore_other.go for the non-Windows fallback that keeps `go vet ./...`
// and `go test ./...` buildable on any GOOS -- Sephiria and this manager
// only run on Windows, but the package stays buildable everywhere.
package snapshot

import (
	"fmt"

	"golang.org/x/sys/windows"
)

// platformMoveFile atomically replaces dst with the contents of src via
// MoveFileEx. src and dst must be on the same volume.
func platformMoveFile(src, dst string) error {
	srcPtr, err := windows.UTF16PtrFromString(src)
	if err != nil {
		return fmt.Errorf("snapshot: MoveFileEx: encoding source path %s: %w", src, err)
	}
	dstPtr, err := windows.UTF16PtrFromString(dst)
	if err != nil {
		return fmt.Errorf("snapshot: MoveFileEx: encoding destination path %s: %w", dst, err)
	}

	flags := uint32(windows.MOVEFILE_REPLACE_EXISTING | windows.MOVEFILE_WRITE_THROUGH)
	if err := windows.MoveFileEx(srcPtr, dstPtr, flags); err != nil {
		return fmt.Errorf("snapshot: MoveFileEx(%s -> %s): %w", src, dst, err)
	}
	return nil
}
