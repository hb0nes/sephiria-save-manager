package gameassets

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// writeFullSyntheticGameFolder builds a complete synthetic game install:
// every file BuildCatalogAndIcons expects to find, each a well-formed
// v22 container. resources.assets carries one item definition (with no
// icon reference, the simplest case) so the pipeline has something to
// scan and decode; the rest are empty. Enough to exercise the whole
// ImportAssets pipeline without a real game install.
func writeFullSyntheticGameFolder(t *testing.T, root string) {
	t.Helper()
	writeMinimalGameFolder(t, root) // Sephiria_Data + localization + globalgamemanagers.assets
	dataDir := filepath.Join(root, "Sephiria_Data")

	itemBody := buildItemBody("9001_Synthetic", "Item_Synthetic_Name", "", []string{"TEST"}, 0, 9001, 0, 0)
	withOneItem := buildV22(t, []testObj{{pathID: 1, classID: classMonoBehaviour, data: itemBody}}, nil)
	empty := buildV22(t, nil, nil)

	for _, name := range gameFiles {
		switch name {
		case "globalgamemanagers.assets":
			continue // already written by writeMinimalGameFolder
		case "resources.assets":
			if err := os.WriteFile(filepath.Join(dataDir, name), withOneItem, 0o644); err != nil {
				t.Fatalf("writing %s: %v", name, err)
			}
		default:
			if err := os.WriteFile(filepath.Join(dataDir, name), empty, 0o644); err != nil {
				t.Fatalf("writing %s: %v", name, err)
			}
		}
	}
}

func TestImportAssetsFullRoundTrip(t *testing.T) {
	gameRoot := t.TempDir()
	writeFullSyntheticGameFolder(t, gameRoot)
	assetsDir := filepath.Join(t.TempDir(), "assets")

	var stages []string
	res, err := ImportAssets(gameRoot, assetsDir, func(p ImportProgress) {
		stages = append(stages, p.Stage)
	})
	if err != nil {
		t.Fatalf("ImportAssets: %v", err)
	}
	entry, ok := res.Catalog.Items["9001"]
	if !ok || entry.Name != "Synthetic" || entry.Icon {
		t.Errorf("Items[9001] = %+v, ok=%v, want a name-only entry with no icon", entry, ok)
	}
	if len(res.Issues) != 1 || res.Issues[0].Reason != "no icon reference" {
		t.Errorf("Issues = %v, want one \"no icon reference\" entry", res.Issues)
	}
	if res.GameVersion != "6000.3.21f1" {
		t.Errorf("GameVersion = %q", res.GameVersion)
	}
	if res.GamePath != gameRoot {
		t.Errorf("GamePath = %q, want %q", res.GamePath, gameRoot)
	}

	for _, name := range []string{"catalog.json", "weapons.json", "meta.json"} {
		if _, err := os.Stat(filepath.Join(assetsDir, name)); err != nil {
			t.Errorf("%s missing after import: %v", name, err)
		}
	}
	if info, err := os.Stat(filepath.Join(assetsDir, "items")); err != nil || !info.IsDir() {
		t.Errorf("items/ directory missing after import")
	}

	metaData, err := os.ReadFile(filepath.Join(assetsDir, "meta.json"))
	if err != nil {
		t.Fatalf("reading meta.json: %v", err)
	}
	var meta metaFile
	if err := json.Unmarshal(metaData, &meta); err != nil {
		t.Fatalf("parsing meta.json: %v", err)
	}
	if meta.GamePath != gameRoot || meta.GameVersion != "6000.3.21f1" || meta.ItemCount != 1 {
		t.Errorf("meta.json = %+v", meta)
	}

	wantStages := map[string]bool{"scanning": false, "parsing catalog": false, "decoding icons": false, "finishing": false}
	for _, s := range stages {
		wantStages[s] = true
	}
	for s, seen := range wantStages {
		if !seen {
			t.Errorf("progress never reported stage %q (got %v)", s, stages)
		}
	}

	// No stale swap leftovers.
	if _, err := os.Stat(assetsDir + ".previous"); !os.IsNotExist(err) {
		t.Errorf("a .previous leftover exists after a clean import: %v", err)
	}
}

// TestImportAssetsMidImportFailureLeavesPreviousIntact is the phase 3
// gate: a forced mid-import failure (here, one of the eight required
// game files goes missing after ValidateGameFolder's lighter check
// already passed) must never touch a previously-imported assetsDir.
func TestImportAssetsMidImportFailureLeavesPreviousIntact(t *testing.T) {
	gameRoot := t.TempDir()
	writeFullSyntheticGameFolder(t, gameRoot)
	if err := os.Remove(filepath.Join(gameRoot, "Sephiria_Data", "level2")); err != nil {
		t.Fatalf("removing level2 to force a mid-import failure: %v", err)
	}

	assetsDir := filepath.Join(t.TempDir(), "assets")
	if err := os.MkdirAll(assetsDir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	const sentinel = `{"sentinel":"previous import, must survive"}`
	if err := os.WriteFile(filepath.Join(assetsDir, "catalog.json"), []byte(sentinel), 0o644); err != nil {
		t.Fatalf("writing sentinel catalog.json: %v", err)
	}

	_, err := ImportAssets(gameRoot, assetsDir, nil)
	if err == nil {
		t.Fatal("expected an error when a required game file is missing")
	}

	got, err := os.ReadFile(filepath.Join(assetsDir, "catalog.json"))
	if err != nil {
		t.Fatalf("reading catalog.json after the failed import: %v", err)
	}
	if string(got) != sentinel {
		t.Errorf("catalog.json = %q after a failed import, want the untouched sentinel %q", got, sentinel)
	}
	if _, err := os.Stat(assetsDir + ".previous"); !os.IsNotExist(err) {
		t.Errorf("a .previous leftover exists after a failed import: %v", err)
	}
}
