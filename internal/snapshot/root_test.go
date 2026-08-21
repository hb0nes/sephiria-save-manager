package snapshot

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestDefaultRootIsUnderSnapshotsDir(t *testing.T) {
	got, err := DefaultRoot()
	if err != nil {
		t.Fatalf("DefaultRoot: %v", err)
	}
	if filepath.Base(got) != DirName {
		t.Errorf("DefaultRoot() = %q, want it to end in %q", got, DirName)
	}
	if !strings.Contains(got, "SephiriaSaveManager") {
		t.Errorf("DefaultRoot() = %q, want it under the app data directory", got)
	}
}
