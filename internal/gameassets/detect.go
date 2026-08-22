package gameassets

import (
	"fmt"
	"os"
	"path/filepath"
)

// ValidateGameFolder confirms path looks like a Sephiria install --
// Sephiria_Data and its localization JSON both exist -- and returns the
// installed build's Unity engine version (e.g. "6000.3.21f1") so the
// wizard can show what it found. Sephiria_Data/app.info holds only the
// company and product name, not a version, so this reads it out of
// globalgamemanagers.assets's own SerializedFile header instead.
func ValidateGameFolder(path string) (version string, err error) {
	dataDir := filepath.Join(path, "Sephiria_Data")
	if info, statErr := os.Stat(dataDir); statErr != nil || !info.IsDir() {
		return "", fmt.Errorf("gameassets: %s has no Sephiria_Data folder", path)
	}
	locPath := filepath.Join(dataDir, "StreamingAssets", "Localization", "en-US.json")
	if _, statErr := os.Stat(locPath); statErr != nil {
		return "", fmt.Errorf("gameassets: %s is missing its localization data", path)
	}

	raw, err := os.ReadFile(filepath.Join(dataDir, "globalgamemanagers.assets"))
	if err != nil {
		return "", fmt.Errorf("gameassets: reading globalgamemanagers.assets: %w", err)
	}
	sf, err := ParseSerializedFile(raw)
	if err != nil {
		return "", fmt.Errorf("gameassets: %s does not look like a supported Sephiria build: %w", path, err)
	}
	return sf.UnityVersion, nil
}
