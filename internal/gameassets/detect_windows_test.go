package gameassets

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestLibraryRootsParsesVDF covers the VDF path-extraction regex
// against a realistic libraryfolders.vdf (modelled on the installed
// Steam client's own file): escaped backslashes, several apps per
// library, and the main install's own entry.
func TestLibraryRootsParsesVDF(t *testing.T) {
	dir := t.TempDir()
	steamappsDir := filepath.Join(dir, "steamapps")
	if err := os.MkdirAll(steamappsDir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	// libraryfolders.vdf escapes backslashes; dir is Steam's own path,
	// listed as library "0", the same way the real file lists it.
	escapedDir := strings.ReplaceAll(dir, `\`, `\\`)
	vdf := `"libraryfolders"
{
	"0"
	{
		"path"		"` + escapedDir + `"
		"label"		""
		"apps"
		{
			"228980"		"190826351"
		}
	}
	"1"
	{
		"path"		"D:\\SteamLibrary"
		"label"		""
		"apps"
		{
			"1245620"		"71956711038"
		}
	}
}
`
	if err := os.WriteFile(filepath.Join(steamappsDir, "libraryfolders.vdf"), []byte(vdf), 0o644); err != nil {
		t.Fatalf("writing libraryfolders.vdf: %v", err)
	}

	roots := libraryRoots(dir)
	want := []string{dir, `D:\SteamLibrary`}
	if len(roots) != len(want) {
		t.Fatalf("roots = %v, want %v", roots, want)
	}
	for i, w := range want {
		if roots[i] != w {
			t.Errorf("roots[%d] = %q, want %q", i, roots[i], w)
		}
	}
}

// TestLibraryRootsMissingVDF covers the fallback: Steam's own path is
// still returned as the sole candidate.
func TestLibraryRootsMissingVDF(t *testing.T) {
	dir := t.TempDir()
	roots := libraryRoots(dir)
	if len(roots) != 1 || roots[0] != dir {
		t.Fatalf("roots = %v, want [%q]", roots, dir)
	}
}
