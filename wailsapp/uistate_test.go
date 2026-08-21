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
