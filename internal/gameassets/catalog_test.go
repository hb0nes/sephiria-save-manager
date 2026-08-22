package gameassets

import (
	"os"
	"path/filepath"
	"testing"
)

// defaultGameDataDir is the usual Steam install location, the same
// default tools/itemextract/extract.py used. Tests that need a real,
// installed copy of the game skip themselves when it is not there --
// this package's fixtures never depend on it, this is a bonus check for
// a dev machine that happens to have the game installed.
const defaultGameDataDir = `C:\Program Files (x86)\Steam\steamapps\common\Sephiria\Sephiria_Data`

func requireRealGame(t *testing.T) string {
	t.Helper()
	if _, err := os.Stat(filepath.Join(defaultGameDataDir, "globalgamemanagers.assets")); err != nil {
		t.Skip("no installed copy of Sephiria found at the default Steam path; skipping")
	}
	return defaultGameDataDir
}

// TestBuildCatalogAgainstRealGame is the phase 1 gate: the catalog scan
// must reproduce the Python oracle's item count and get known entries
// right. The exact count drifts with game content patches -- rerun
// tools/itemextract and update this alongside it if the game updates.
func TestBuildCatalogAgainstRealGame(t *testing.T) {
	dir := requireRealGame(t)

	cat, err := BuildCatalog(dir)
	if err != nil {
		t.Fatalf("BuildCatalog: %v", err)
	}

	const wantItems = 477
	if len(cat.Items) != wantItems {
		t.Errorf("len(Items) = %d, want %d (rerun tools/itemextract if the game updated)", len(cat.Items), wantItems)
	}

	entry, ok := cat.Items["1112"]
	if !ok {
		t.Fatalf("item 1112 missing from catalog")
	}
	if entry.Name != "Absolute Ring" {
		t.Errorf("item 1112 Name = %q, want %q", entry.Name, "Absolute Ring")
	}
	if entry.Symbol != "SweepRange_Enhanced" {
		t.Errorf("item 1112 Symbol = %q, want %q", entry.Symbol, "SweepRange_Enhanced")
	}
	if entry.Rarity != 3 {
		t.Errorf("item 1112 Rarity = %d, want 3", entry.Rarity)
	}
	if len(entry.Categories) != 1 || entry.Categories[0] != "STURDY" {
		t.Errorf("item 1112 Categories = %v, want [STURDY]", entry.Categories)
	}

	const wantWeapons = 125
	if len(cat.Weapons) != wantWeapons {
		t.Errorf("len(Weapons) = %d, want %d", len(cat.Weapons), wantWeapons)
	}
	// Player0Weapon in a real save holds a weapon id; 1123 is the one
	// covered by the save-format fixtures.
	if name := cat.Weapons["1123"]; name != "Red Snake Crush" {
		t.Errorf("weapon 1123 = %q, want %q", name, "Red Snake Crush")
	}
}
