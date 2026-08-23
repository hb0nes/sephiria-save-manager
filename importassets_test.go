package main

import (
	"os"
	"path/filepath"
	"testing"
)

// defaultGameDataDir mirrors internal/gameassets' own test constant:
// the usual Steam install location. These are light wrapper-behaviour
// checks against a real install when one happens to be on the dev
// machine; internal/gameassets' own test suite is what actually proves
// the import pipeline correct (container/catalog/icon decode, the
// atomic swap, and a forced mid-import failure leaving the previous
// assets intact), all with synthetic fixtures needing no game install.
const defaultGameRoot = `C:\Program Files (x86)\Steam\steamapps\common\Sephiria`

func requireRealGame(t *testing.T) string {
	t.Helper()
	if _, err := os.Stat(filepath.Join(defaultGameRoot, "Sephiria_Data", "globalgamemanagers.assets")); err != nil {
		t.Skip("no installed copy of Sephiria found at the default Steam path; skipping")
	}
	return defaultGameRoot
}

func TestValidateGameFolderWrapping(t *testing.T) {
	root := requireRealGame(t)
	a := &App{}

	vm := a.ValidateGameFolder(root)
	if !vm.Valid || vm.Error != "" {
		t.Fatalf("ValidateGameFolder(%q) = %+v, want Valid with no error", root, vm)
	}
	if vm.GameVersion == "" {
		t.Errorf("GameVersion is empty")
	}
}

func TestValidateGameFolderWrappingRejectsBadPath(t *testing.T) {
	a := &App{}
	vm := a.ValidateGameFolder(t.TempDir())
	if vm.Valid || vm.Error == "" {
		t.Fatalf("ValidateGameFolder(empty dir) = %+v, want invalid with an error", vm)
	}
}

func TestDetectGameFolderDoesNotPanic(t *testing.T) {
	a := &App{}
	vm := a.DetectGameFolder()
	// No assertion on Found/Candidates: this is a real registry/Steam
	// lookup on whatever machine runs the test. Just confirm the
	// wrapper does not panic and returns a usable zero-or-populated VM.
	_ = vm
}
