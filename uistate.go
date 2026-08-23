// UI-only preferences (theme, last active slot). internal/config is
// frozen and has no theme field, so these live in their own ui.json next
// to config.json rather than inside it.
package main

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/b0nes/sephiria-save-manager/internal/config"
)

const uiStateFileName = "ui.json"

var validThemes = map[string]bool{
	"forest": true, "sand": true, "walnut": true, "sapphire": true, "porcelain": true,
}

const defaultTheme = "forest"

type uiState struct {
	Theme      string `json:"theme"`
	ActiveSlot string `json:"activeSlot"`
	// WizardSkipped records that the user dismissed the first-run asset
	// import wizard without importing. The wizard is offered again only
	// from Settings after that, never automatically on a later launch.
	WizardSkipped bool `json:"wizardSkipped"`
}

func loadUIState(dir string) uiState {
	st := uiState{Theme: defaultTheme}
	data, err := os.ReadFile(filepath.Join(dir, uiStateFileName))
	if err != nil {
		return st
	}
	if err := json.Unmarshal(data, &st); err != nil {
		return uiState{Theme: defaultTheme}
	}
	if !validThemes[st.Theme] {
		st.Theme = defaultTheme
	}
	return st
}

func (st uiState) save(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	tmp := filepath.Join(dir, uiStateFileName+".tmp")
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(dir, uiStateFileName))
}

func uiStateDir() string {
	dir, err := config.Dir()
	if err != nil {
		return "."
	}
	return dir
}
