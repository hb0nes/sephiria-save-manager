package gameassets

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// ImportResult is what a successful ImportAssets call produced.
type ImportResult struct {
	Catalog     *Catalog
	Issues      []IconIssue
	GamePath    string
	GameVersion string
	ImportedAt  time.Time
}

// metaFile is meta.json's shape: what was imported, from where, and
// when, so a caller can later notice a game update and suggest
// re-importing.
type metaFile struct {
	GamePath    string `json:"gamePath"`
	GameVersion string `json:"gameVersion"`
	ImportedAt  string `json:"importedAt"` // RFC3339
	ItemCount   int    `json:"itemCount"`
}

// ImportAssets runs the full pipeline (catalog scan plus icon decode)
// from gamePath into a fresh temporary directory, then atomically swaps
// it into place at assetsDir: catalog.json, weapons.json, meta.json and
// items/*.png are only ever replaced as a complete, already-decoded
// set, never edited in place, so a failed or cancelled import leaves
// whatever was at assetsDir before untouched.
//
// onProgress may be nil. Stages are "scanning", "parsing catalog" and
// "decoding icons" (from BuildCatalogAndIcons), then finally
// "finishing" for the atomic swap itself.
func ImportAssets(gamePath, assetsDir string, onProgress func(ImportProgress)) (*ImportResult, error) {
	version, err := ValidateGameFolder(gamePath)
	if err != nil {
		return nil, err
	}
	gameDataDir := filepath.Join(gamePath, "Sephiria_Data")

	parent := filepath.Dir(assetsDir)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return nil, fmt.Errorf("gameassets: creating %s: %w", parent, err)
	}
	tempDir, err := os.MkdirTemp(parent, ".assets-import-*")
	if err != nil {
		return nil, fmt.Errorf("gameassets: creating a temp import directory: %w", err)
	}
	// Cleans up the temp directory on any early return. Once the swap
	// below succeeds this is a no-op: tempDir has already been renamed
	// to assetsDir and no longer exists under its original name.
	defer os.RemoveAll(tempDir)

	iconsDir := filepath.Join(tempDir, "items")
	cat, issues, err := BuildCatalogAndIcons(gameDataDir, iconsDir, onProgress)
	if err != nil {
		return nil, err
	}

	if err := writeJSON(filepath.Join(tempDir, "catalog.json"), cat.Items); err != nil {
		return nil, fmt.Errorf("gameassets: writing catalog.json: %w", err)
	}
	if err := writeJSON(filepath.Join(tempDir, "weapons.json"), cat.Weapons); err != nil {
		return nil, fmt.Errorf("gameassets: writing weapons.json: %w", err)
	}
	importedAt := time.Now().UTC()
	meta := metaFile{GamePath: gamePath, GameVersion: version, ImportedAt: importedAt.Format(time.RFC3339), ItemCount: len(cat.Items)}
	if err := writeJSON(filepath.Join(tempDir, "meta.json"), meta); err != nil {
		return nil, fmt.Errorf("gameassets: writing meta.json: %w", err)
	}

	if onProgress != nil {
		onProgress(ImportProgress{Stage: "finishing"})
	}

	if err := swapIn(tempDir, assetsDir); err != nil {
		return nil, err
	}

	return &ImportResult{Catalog: cat, Issues: issues, GamePath: gamePath, GameVersion: version, ImportedAt: importedAt}, nil
}

// swapIn atomically replaces assetsDir with tempDir's contents: the
// previous assetsDir (if any) is moved aside, tempDir is renamed into
// its place, and only then is the moved-aside copy deleted. If the
// process dies between the two renames, assetsDir still exists as
// either the complete new set or the complete previous one -- never a
// mix of the two -- and only a harmless "<assetsDir>.previous" leftover
// needs cleaning up next run.
func swapIn(tempDir, assetsDir string) error {
	staleDir := assetsDir + ".previous"
	os.RemoveAll(staleDir) // a leftover from a prior interrupted import, if any

	hadPrevious := false
	if _, err := os.Stat(assetsDir); err == nil {
		if err := os.Rename(assetsDir, staleDir); err != nil {
			return fmt.Errorf("gameassets: moving the previous assets aside: %w", err)
		}
		hadPrevious = true
	}
	if err := os.Rename(tempDir, assetsDir); err != nil {
		if hadPrevious {
			_ = os.Rename(staleDir, assetsDir) // restore: a failed import must not leave the app worse off
		}
		return fmt.Errorf("gameassets: swapping in the new assets: %w", err)
	}
	os.RemoveAll(staleDir)
	return nil
}

func writeJSON(path string, v interface{}) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}
