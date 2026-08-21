// This file (savedir_windows.go) implements SaveDir for Windows, the only
// platform Sephiria and this manager run on. See savedir_other.go for the
// non-Windows stub that keeps the rest of the package (and `go vet ./...`)
// buildable and testable on any GOOS.
package profile

import (
	"fmt"
	"path/filepath"

	"golang.org/x/sys/windows"
)

// SaveDir resolves the Sephiria save directory: the current user's
// Documents folder, resolved via SHGetKnownFolderPath(FOLDERID_Documents),
// plus "Saved Games\Sephiria".
//
// This deliberately never string-concatenates %USERPROFILE%\Documents --
// that breaks under OneDrive Known Folder redirection and under localized
// (non-English) folder names, both of which are common. The known-folder
// API is the only reliable source for this path.
func SaveDir() (string, error) {
	documents, err := windows.KnownFolderPath(windows.FOLDERID_Documents, windows.KF_FLAG_DEFAULT)
	if err != nil {
		return "", fmt.Errorf("profile: SaveDir: resolving Documents folder: %w", err)
	}
	return filepath.Join(documents, "Saved Games", "Sephiria"), nil
}
