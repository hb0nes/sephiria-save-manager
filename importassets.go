// The import pipeline itself: detecting the game folder, validating a
// candidate, and running the actual import (internal/gameassets does
// the real work; this file is the Wails-bound wrapper around it, plus
// app-log recording and progress events for the wizard/Settings UI in
// views/*.svelte).
package main

import (
	"fmt"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/b0nes/sephiria-save-manager/internal/gameassets"
)

// DetectResultVM is what the wizard's game-folder step shows: the
// auto-detected path (empty if nothing validated) and every
// steamapps\common\Sephiria candidate considered, valid or not.
type DetectResultVM struct {
	Found      string   `json:"found"`
	Candidates []string `json:"candidates"`
}

// DetectGameFolder looks for an installed copy of Sephiria via Steam's
// library folders.
func (a *App) DetectGameFolder() DetectResultVM {
	found, candidates := gameassets.DetectGameFolder()
	return DetectResultVM{Found: found, Candidates: candidates}
}

// ValidateGameFolderVM is whether a candidate game folder validated, and
// what it reported.
type ValidateGameFolderVM struct {
	Valid       bool   `json:"valid"`
	GameVersion string `json:"gameVersion"`
	Error       string `json:"error"`
}

// ValidateGameFolder checks whether path looks like a Sephiria install
// and, if so, what version it is: the wizard's "is this folder right?"
// step, also used when a user browses to a folder by hand.
func (a *App) ValidateGameFolder(path string) ValidateGameFolderVM {
	version, err := gameassets.ValidateGameFolder(path)
	if err != nil {
		return ValidateGameFolderVM{Error: err.Error()}
	}
	return ValidateGameFolderVM{Valid: true, GameVersion: version}
}

// ImportProgressVM mirrors gameassets.ImportProgress for the
// "import-progress" event.
type ImportProgressVM struct {
	Stage string `json:"stage"`
	Done  int    `json:"done"`
	Total int    `json:"total"`
}

// ImportAssets runs the asset import pipeline from gamePath, emitting
// "import-progress" events as it goes so the wizard/Settings can show a
// real progress bar and a live decoded-icon count. The swap into
// %LOCALAPPDATA%\SephiriaSaveManager\assets\ is atomic (see
// gameassets.ImportAssets): a failure here never touches whatever was
// previously imported. The frontend should call AssetsCatalog again
// once this resolves either way, to pick up the new catalog on success
// or confirm the previous one survived on failure.
func (a *App) ImportAssets(gamePath string) error {
	res, err := gameassets.ImportAssets(gamePath, assetsDir(), func(p gameassets.ImportProgress) {
		if a.ctx != nil {
			runtime.EventsEmit(a.ctx, "import-progress", ImportProgressVM{Stage: p.Stage, Done: p.Done, Total: p.Total})
		}
	})
	if err != nil {
		a.logger.Log("import", "", gamePath, "failed", err)
		return err
	}

	withIcon := 0
	for _, e := range res.Catalog.Items {
		if e.Icon {
			withIcon++
		}
	}
	a.logger.Log("import", "", fmt.Sprintf("%s: %d items, %d icons, game %s", gamePath, len(res.Catalog.Items), withIcon, res.GameVersion), "ok", nil)
	return nil
}

// BrowseGameFolder opens a directory picker for choosing the Sephiria
// game install folder, the wizard/Settings' fallback for when
// detection finds nothing or picks the wrong one. Returns "" (not an
// error) if the user cancels.
func (a *App) BrowseGameFolder(startingDir string) (string, error) {
	dir, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title:            "Select your Sephiria game folder (contains Sephiria.exe and Sephiria_Data)",
		DefaultDirectory: startingDir,
	})
	if err != nil {
		return "", err
	}
	return dir, nil
}

// SkipAssetsWizard records that the user dismissed the first-run wizard
// without importing, so it does not reappear on a later launch; the
// Settings entry point remains the only way back into the import flow.
func (a *App) SkipAssetsWizard() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.ui.WizardSkipped = true
	return a.ui.save(uiStateDir())
}
