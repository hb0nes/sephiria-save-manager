package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/b0nes/sephiria-save-manager/internal/savefile"
)

// withTempAppData points %LocalAppData% (what Dir/Load/Save resolve
// against, via os.UserCacheDir) at a fresh t.TempDir() for the duration of
// the test, so no test ever touches the real
// %LOCALAPPDATA%\SephiriaSaveManager on this machine. t.Setenv restores
// the previous value automatically when the test ends.
func withTempAppData(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("LocalAppData", dir)
	return dir
}

// TestDefaultValues pins down every default named in the build spec, so a
// future change to Default() is a deliberate, visible diff here rather
// than a silent behavior change.
func TestDefaultValues(t *testing.T) {
	c := Default()

	if c.SaveDirOverride != "" {
		t.Errorf("SaveDirOverride = %q, want empty", c.SaveDirOverride)
	}
	if c.AESKeyOverride != "" {
		t.Errorf("AESKeyOverride = %q, want empty", c.AESKeyOverride)
	}
	wantHotkeys := map[string]string{
		"snapshot":       "Ctrl+F5",
		"restore_latest": "Ctrl+F9",
		"undo":           "Ctrl+F10",
		"show":           "Ctrl+F11",
	}
	if len(c.Hotkeys) != len(wantHotkeys) {
		t.Fatalf("Hotkeys = %v, want %v", c.Hotkeys, wantHotkeys)
	}
	for action, binding := range wantHotkeys {
		if got := c.Hotkeys[action]; got != binding {
			t.Errorf("Hotkeys[%q] = %q, want %q", action, got, binding)
		}
	}
	if c.MaxSnapshots != 50 {
		t.Errorf("MaxSnapshots = %d, want 50", c.MaxSnapshots)
	}
	if !c.ConfirmOnRestore {
		t.Errorf("ConfirmOnRestore = false, want true")
	}
	if c.AllowRestoreWhileGameRunning {
		t.Errorf("AllowRestoreWhileGameRunning = true, want false")
	}
	if !c.SoundEnabled {
		t.Errorf("SoundEnabled = false, want true")
	}
}

// TestKeyDefaultsToSavefileDefaultKey checks Key() falls back to
// savefile.DefaultKey() when AESKeyOverride is unset, and returns the
// override's raw bytes when it is set.
func TestKeyDefaultsToSavefileDefaultKey(t *testing.T) {
	c := Default()
	got := c.Key()
	want := savefile.DefaultKey()
	if string(got) != string(want) {
		t.Fatalf("Key() = %q, want savefile.DefaultKey() = %q", got, want)
	}

	c.AESKeyOverride = "OverrideKey123456"
	got = c.Key()
	if string(got) != c.AESKeyOverride {
		t.Fatalf("Key() with override = %q, want %q", got, c.AESKeyOverride)
	}
}

// TestLoadMissingFileReturnsDefaults checks that Load, pointed at an app
// data directory with no config.json at all, returns Default() rather
// than an error.
func TestLoadMissingFileReturnsDefaults(t *testing.T) {
	withTempAppData(t)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() with no config.json: %v", err)
	}

	want := Default()
	if cfg.MaxSnapshots != want.MaxSnapshots ||
		cfg.ConfirmOnRestore != want.ConfirmOnRestore ||
		cfg.AllowRestoreWhileGameRunning != want.AllowRestoreWhileGameRunning ||
		cfg.SoundEnabled != want.SoundEnabled ||
		cfg.SaveDirOverride != want.SaveDirOverride ||
		cfg.AESKeyOverride != want.AESKeyOverride ||
		len(cfg.Hotkeys) != len(want.Hotkeys) {
		t.Fatalf("Load() with no config.json = %+v, want %+v", cfg, want)
	}
}

// TestDirDoesNotCreateAnything checks Dir() is a pure path computation --
// it must not create the directory as a side effect (Save is what creates
// it, deliberately).
func TestDirDoesNotCreateAnything(t *testing.T) {
	appData := withTempAppData(t)

	dir, err := Dir()
	if err != nil {
		t.Fatalf("Dir: %v", err)
	}
	wantDir := filepath.Join(appData, "SephiriaSaveManager")
	if dir != wantDir {
		t.Fatalf("Dir() = %q, want %q", dir, wantDir)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("Dir() must not create the directory; Stat error = %v", err)
	}
}

// TestSaveLoadRoundTrip writes a modified Config, reloads it, and checks
// every field survives, including the Hotkeys map and both overrides.
func TestSaveLoadRoundTrip(t *testing.T) {
	withTempAppData(t)

	c := Default()
	c.SaveDirOverride = `C:\Custom\Save\Dir`
	c.AESKeyOverride = "CustomKey1234567"
	c.Hotkeys["snapshot"] = "Ctrl+Shift+F5"
	c.MaxSnapshots = 12
	c.ConfirmOnRestore = false
	c.AllowRestoreWhileGameRunning = true
	c.SoundEnabled = false

	if err := c.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}

	// The file must actually exist where Dir() says it should.
	dir, err := Dir()
	if err != nil {
		t.Fatalf("Dir: %v", err)
	}
	path := filepath.Join(dir, "config.json")
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("config.json not created at %s: %v", path, err)
	}

	// No stray temp files left behind.
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("reading %s: %v", dir, err)
	}
	if len(entries) != 1 {
		t.Fatalf("app dir has %d entries after Save, want 1: %v", len(entries), entries)
	}

	got, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if got.SaveDirOverride != c.SaveDirOverride {
		t.Errorf("SaveDirOverride round trip = %q, want %q", got.SaveDirOverride, c.SaveDirOverride)
	}
	if got.AESKeyOverride != c.AESKeyOverride {
		t.Errorf("AESKeyOverride round trip = %q, want %q", got.AESKeyOverride, c.AESKeyOverride)
	}
	if got.Hotkeys["snapshot"] != "Ctrl+Shift+F5" {
		t.Errorf("Hotkeys[snapshot] round trip = %q, want %q", got.Hotkeys["snapshot"], "Ctrl+Shift+F5")
	}
	if got.Hotkeys["undo"] != "Ctrl+F10" {
		t.Errorf("Hotkeys[undo] round trip = %q, want unchanged default %q", got.Hotkeys["undo"], "Ctrl+F10")
	}
	if got.MaxSnapshots != 12 {
		t.Errorf("MaxSnapshots round trip = %d, want 12", got.MaxSnapshots)
	}
	if got.ConfirmOnRestore {
		t.Errorf("ConfirmOnRestore round trip = true, want false")
	}
	if !got.AllowRestoreWhileGameRunning {
		t.Errorf("AllowRestoreWhileGameRunning round trip = false, want true")
	}
	if got.SoundEnabled {
		t.Errorf("SoundEnabled round trip = true, want false")
	}
}

// TestLoadIgnoresUnknownFields checks that a config.json with fields this
// version of Config doesn't know about (e.g. written by a future version)
// still loads successfully, and known fields load correctly alongside the
// unknown ones.
func TestLoadIgnoresUnknownFields(t *testing.T) {
	withTempAppData(t)

	dir, err := Dir()
	if err != nil {
		t.Fatalf("Dir: %v", err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}

	const raw = `{
		"maxSnapshots": 7,
		"soundEnabled": false,
		"fromTheFuture": {"nested": true, "value": 42},
		"anotherUnknownField": "surprise"
	}`
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(raw), 0o644); err != nil {
		t.Fatalf("writing config.json: %v", err)
	}

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() with unknown fields present: %v", err)
	}
	if cfg.MaxSnapshots != 7 {
		t.Errorf("MaxSnapshots = %d, want 7", cfg.MaxSnapshots)
	}
	if cfg.SoundEnabled {
		t.Errorf("SoundEnabled = true, want false")
	}
	// Fields absent from this JSON must keep their defaults.
	if !cfg.ConfirmOnRestore {
		t.Errorf("ConfirmOnRestore (absent from JSON) = false, want default true")
	}
	if len(cfg.Hotkeys) != 4 {
		t.Errorf("Hotkeys (absent from JSON) = %v, want the 4 defaults", cfg.Hotkeys)
	}
}

// TestLoadMissingIndividualFieldsKeepsDefaults checks that a config.json
// which only sets a subset of fields -- including a partial "hotkeys"
// object -- leaves every other field, and every other hotkey action, at
// its default rather than zeroing them.
func TestLoadMissingIndividualFieldsKeepsDefaults(t *testing.T) {
	withTempAppData(t)

	dir, err := Dir()
	if err != nil {
		t.Fatalf("Dir: %v", err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}

	const raw = `{"hotkeys": {"snapshot": "Ctrl+F6"}}`
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte(raw), 0o644); err != nil {
		t.Fatalf("writing config.json: %v", err)
	}

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.Hotkeys["snapshot"] != "Ctrl+F6" {
		t.Errorf("Hotkeys[snapshot] = %q, want %q", cfg.Hotkeys["snapshot"], "Ctrl+F6")
	}
	if cfg.Hotkeys["restore_latest"] != "Ctrl+F9" {
		t.Errorf("Hotkeys[restore_latest] = %q, want default %q", cfg.Hotkeys["restore_latest"], "Ctrl+F9")
	}
	if cfg.Hotkeys["undo"] != "Ctrl+F10" {
		t.Errorf("Hotkeys[undo] = %q, want default %q", cfg.Hotkeys["undo"], "Ctrl+F10")
	}
	if cfg.Hotkeys["show"] != "Ctrl+F11" {
		t.Errorf("Hotkeys[show] = %q, want default %q", cfg.Hotkeys["show"], "Ctrl+F11")
	}
	if cfg.MaxSnapshots != 50 {
		t.Errorf("MaxSnapshots (absent) = %d, want default 50", cfg.MaxSnapshots)
	}
}

// TestLoadCorruptJSONErrors checks that a config.json which exists but
// isn't valid JSON is an error, unlike a missing file.
func TestLoadCorruptJSONErrors(t *testing.T) {
	withTempAppData(t)

	dir, err := Dir()
	if err != nil {
		t.Fatalf("Dir: %v", err)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.json"), []byte("{not valid json"), 0o644); err != nil {
		t.Fatalf("writing corrupt config.json: %v", err)
	}

	if _, err := Load(); err == nil {
		t.Fatalf("Load() with corrupt config.json: expected error, got nil")
	}
}
