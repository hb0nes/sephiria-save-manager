package snapshot

import (
	"path/filepath"

	"github.com/b0nes/sephiria-save-manager/internal/config"
)

// DirName is the subdirectory of the application data directory that holds
// snapshots. It is kept separate from config.json and log/ so that walking
// the store never has to skip unrelated files.
const DirName = "snapshots"

// DefaultRoot returns the directory a Store should be rooted at:
// %LOCALAPPDATA%\SephiriaSaveManager\snapshots
//
// NewStore takes a literal root and appends only {slot}/{id}, which keeps it
// trivially testable against t.TempDir(). Callers wiring up the real
// application must go through DefaultRoot rather than passing config.Dir()
// directly, or snapshots would land beside config.json instead of under
// snapshots/, diverging from the layout documented in the save format notes.
func DefaultRoot() (string, error) {
	dir, err := config.Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, DirName), nil
}
