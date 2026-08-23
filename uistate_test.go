package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestUIStateRoundTrip(t *testing.T) {
	dir := t.TempDir()
	st := uiState{Theme: "sapphire", ActiveSlot: "SLOT2"}
	if err := st.save(dir); err != nil {
		t.Fatal(err)
	}
	got := loadUIState(dir)
	if got != st {
		t.Errorf("got %+v, want %+v", got, st)
	}
}

// TestUIStateWizardSkippedPersists is part of the phase 4 gate: skipping
// the asset import wizard must be respected across restarts, i.e. must
// survive a save/load round trip through ui.json exactly like Theme and
// ActiveSlot already do.
func TestUIStateWizardSkippedPersists(t *testing.T) {
	dir := t.TempDir()
	st := uiState{Theme: defaultTheme, WizardSkipped: true}
	if err := st.save(dir); err != nil {
		t.Fatal(err)
	}
	got := loadUIState(dir)
	if !got.WizardSkipped {
		t.Errorf("WizardSkipped did not survive a save/load round trip: got %+v", got)
	}
}

func TestUIStateMissingFileDefaults(t *testing.T) {
	got := loadUIState(t.TempDir())
	if got.Theme != defaultTheme || got.ActiveSlot != "" {
		t.Errorf("got %+v", got)
	}
}

func TestUIStateInvalidThemeFallsBack(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, uiStateFileName), []byte(`{"theme":"neon","activeSlot":"SLOT1"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	got := loadUIState(dir)
	if got.Theme != defaultTheme {
		t.Errorf("invalid theme must fall back, got %q", got.Theme)
	}
}

func TestUIStateCorruptFileDefaults(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, uiStateFileName), []byte("{nope"), 0o644); err != nil {
		t.Fatal(err)
	}
	got := loadUIState(dir)
	if got.Theme != defaultTheme {
		t.Errorf("corrupt file must fall back, got %+v", got)
	}
}
