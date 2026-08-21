// Package config reads and writes SephiriaSaveManager's own settings file,
// %LOCALAPPDATA%\SephiriaSaveManager\config.json -- distinct from anything
// under internal/savefile, which is the *game's* save data. Nothing here
// touches the game's save directory.
package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/b0nes/sephiria-save-manager/internal/savefile"
)

// appDirName is the subdirectory of %LOCALAPPDATA% this app owns.
const appDirName = "SephiriaSaveManager"

// fileName is the config file's name within Dir().
const fileName = "config.json"

// Config is SephiriaSaveManager's persisted settings. Every field has a
// sane default (see Default) so a missing file, a missing field, or an
// entirely absent config.json is never an error -- only a corrupt JSON
// document is.
type Config struct {
	// SaveDirOverride, when non-empty, is used instead of the
	// auto-resolved (profile.SaveDir) location.
	SaveDirOverride string `json:"saveDirOverride"`

	// AESKeyOverride, when non-empty, is used instead of
	// savefile.DefaultKey(). This exists because a game patch could change
	// the key; a config override beats rebuilding the app.
	AESKeyOverride string `json:"aesKeyOverride"`

	// Hotkeys maps an action name (e.g. "snapshot") to its key binding
	// (e.g. "Ctrl+F5"). See Default for the four built-in actions.
	Hotkeys map[string]string `json:"hotkeys"`

	// MaxSnapshots is how many snapshots the store keeps per slot before
	// pruning the oldest (never pinned or pre-restore ones).
	MaxSnapshots int `json:"maxSnapshots"`

	// ConfirmOnRestore gates whether a restore asks for confirmation
	// first.
	ConfirmOnRestore bool `json:"confirmOnRestore"`

	// AllowRestoreWhileGameRunning, when false (the default), makes the
	// game-running interlock refuse a restore outright rather than warn.
	AllowRestoreWhileGameRunning bool `json:"allowRestoreWhileGameRunning"`

	// SoundEnabled gates the sound cue on notifications, independent of
	// the balloon/toast itself.
	SoundEnabled bool `json:"soundEnabled"`
}

// Default returns a Config populated with the built-in defaults: no
// directory or key override, the four default hotkey bindings, 50 max
// snapshots, confirm-on-restore and sound on, restore-while-running off.
func Default() *Config {
	return &Config{
		SaveDirOverride: "",
		AESKeyOverride:  "",
		Hotkeys: map[string]string{
			"snapshot":       "Ctrl+F5",
			"restore_latest": "Ctrl+F9",
			"undo":           "Ctrl+F10",
			"show":           "Ctrl+F11",
		},
		MaxSnapshots:                 50,
		ConfirmOnRestore:             true,
		AllowRestoreWhileGameRunning: false,
		SoundEnabled:                 true,
	}
}

// Dir returns the app's data root, %LOCALAPPDATA%\SephiriaSaveManager.
// It does not create the directory -- see Save, which does.
func Dir() (string, error) {
	base, err := os.UserCacheDir() // %LocalAppData% on Windows
	if err != nil {
		return "", fmt.Errorf("config: Dir: %w", err)
	}
	return filepath.Join(base, appDirName), nil
}

// Load reads config.json from Dir(). A missing file is not an error --
// it returns Default() unmodified, since a first run has no config.json
// yet. A field absent from the JSON (or an entirely absent config.json)
// keeps its default value; unknown JSON fields are ignored rather than
// rejected, so an older manager version can still open a config.json
// written by a newer one.
//
// Only a config.json that exists but fails to parse as JSON is an error.
func Load() (*Config, error) {
	dir, err := Dir()
	if err != nil {
		return nil, err
	}
	path := filepath.Join(dir, fileName)

	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return Default(), nil
		}
		return nil, fmt.Errorf("config: Load: reading %s: %w", path, err)
	}

	cfg := Default()
	if err := json.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("config: Load: parsing %s: %w", path, err)
	}
	// Guard against a config.json that explicitly sets "hotkeys": null (or
	// an empty object with keys later expected) -- json.Unmarshal leaves a
	// nil map nil if the JSON value is null, and callers should always be
	// able to range over Hotkeys without a nil check.
	if cfg.Hotkeys == nil {
		cfg.Hotkeys = Default().Hotkeys
	}
	return cfg, nil
}

// Save writes c to config.json under Dir(), creating the directory if
// needed, atomically: it writes a temp file in the same directory, syncs
// it, then renames it over the destination so a crash or power loss never
// leaves a partially-written config.json.
func (c *Config) Save() error {
	dir, err := Dir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("config: Save: creating %s: %w", dir, err)
	}

	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return fmt.Errorf("config: Save: encoding JSON: %w", err)
	}

	path := filepath.Join(dir, fileName)
	tmp, err := os.CreateTemp(dir, ".config-tmp-*")
	if err != nil {
		return fmt.Errorf("config: Save: creating temp file: %w", err)
	}
	tmpPath := tmp.Name()

	cleanup := true
	defer func() {
		if cleanup {
			tmp.Close()
			os.Remove(tmpPath)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		return fmt.Errorf("config: Save: writing temp file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		return fmt.Errorf("config: Save: fsync temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("config: Save: closing temp file: %w", err)
	}

	if err := os.Rename(tmpPath, path); err != nil {
		return fmt.Errorf("config: Save: renaming temp file into place: %w", err)
	}
	cleanup = false
	return nil
}

// Key returns the AES-128 key to use for save file crypto: the raw bytes
// of AESKeyOverride if set, otherwise savefile.DefaultKey().
func (c *Config) Key() []byte {
	if c.AESKeyOverride == "" {
		return savefile.DefaultKey()
	}
	return []byte(c.AESKeyOverride)
}
