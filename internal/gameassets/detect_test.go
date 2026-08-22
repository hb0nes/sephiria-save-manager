package gameassets

import (
	"os"
	"path/filepath"
	"testing"
)

// writeMinimalGameFolder builds the smallest folder ValidateGameFolder
// accepts: Sephiria_Data with a localization file and a well-formed
// (but empty -- no objects) v22 globalgamemanagers.assets.
func writeMinimalGameFolder(t *testing.T, root string) {
	t.Helper()
	dataDir := filepath.Join(root, "Sephiria_Data")
	locDir := filepath.Join(dataDir, "StreamingAssets", "Localization")
	if err := os.MkdirAll(locDir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(filepath.Join(locDir, "en-US.json"), []byte(`{}`), 0o644); err != nil {
		t.Fatalf("writing en-US.json: %v", err)
	}
	raw := buildV22(t, nil, nil)
	if err := os.WriteFile(filepath.Join(dataDir, "globalgamemanagers.assets"), raw, 0o644); err != nil {
		t.Fatalf("writing globalgamemanagers.assets: %v", err)
	}
}

func TestValidateGameFolderAccepts(t *testing.T) {
	root := t.TempDir()
	writeMinimalGameFolder(t, root)

	version, err := ValidateGameFolder(root)
	if err != nil {
		t.Fatalf("ValidateGameFolder: %v", err)
	}
	if version != "6000.3.21f1" {
		t.Errorf("version = %q, want 6000.3.21f1", version)
	}
}

func TestValidateGameFolderRejectsMissingDataFolder(t *testing.T) {
	if _, err := ValidateGameFolder(t.TempDir()); err == nil {
		t.Fatal("expected an error for a folder with no Sephiria_Data")
	}
}

func TestValidateGameFolderRejectsMissingLocalization(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "Sephiria_Data"), 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if _, err := ValidateGameFolder(root); err == nil {
		t.Fatal("expected an error for a Sephiria_Data with no localization file")
	}
}

func TestValidateGameFolderRejectsCorruptContainer(t *testing.T) {
	root := t.TempDir()
	dataDir := filepath.Join(root, "Sephiria_Data")
	locDir := filepath.Join(dataDir, "StreamingAssets", "Localization")
	if err := os.MkdirAll(locDir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.WriteFile(filepath.Join(locDir, "en-US.json"), []byte(`{}`), 0o644); err != nil {
		t.Fatalf("writing en-US.json: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, "globalgamemanagers.assets"), []byte("not a serialized file"), 0o644); err != nil {
		t.Fatalf("writing globalgamemanagers.assets: %v", err)
	}
	if _, err := ValidateGameFolder(root); err == nil {
		t.Fatal("expected an error for a corrupt globalgamemanagers.assets")
	}
}
