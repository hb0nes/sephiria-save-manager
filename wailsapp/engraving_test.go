package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/b0nes/sephiria-save-manager/internal/savefile"
)

// The engraved fixture is a real run with four tablets placed. These
// levels were read off the game's own inventory screen, so they pin the
// sum-of-Param model against observed behaviour, not just against itself.
func TestSlotLevelsMatchObservedGameState(t *testing.T) {
	run, err := savefile.Load(filepath.Join("testdata", "run_engraved.sav"), savefile.DefaultKey())
	if err != nil {
		t.Skipf("engraved fixture unavailable: %v", err)
	}
	levels := slotLevels(run)

	want := map[inventoryCoord]int{
		{0, 0}: 1, // Past
		{1, 0}: 1, // Past
		{2, 0}: 3, // Past 1 + Desire 2
		{2, 1}: 2, // Past 1 + Hope 1
		{1, 2}: 1, // Preparation
		{3, 4}: 2, // Preparation
	}
	for c, w := range want {
		if levels[c] != w {
			t.Errorf("level at (%d,%d) = %d, want %d", c.x, c.y, levels[c], w)
		}
	}
	for c, got := range levels {
		if _, ok := want[c]; !ok && got != 0 {
			t.Errorf("unexpected level %d at (%d,%d)", got, c.x, c.y)
		}
	}
}

// A plan must reproduce exactly the levels it was asked for, which is the
// only property that matters once the list is normalised.
func TestPlanEngravingWritesRoundTrips(t *testing.T) {
	run, err := savefile.Load(filepath.Join("testdata", "run_engraved.sav"), savefile.DefaultKey())
	if err != nil {
		t.Skipf("engraved fixture unavailable: %v", err)
	}
	desired := map[inventoryCoord]int{
		{0, 1}: 2,
		{2, 0}: 1, // lowered from 3
		{5, 5}: 7, // a slot no tablet ever touched
	}
	for _, ch := range planEngravingWrites(desired) {
		if err := setField(run, ch.Key, ch.Value); err != nil {
			t.Fatalf("applying %s: %v", ch.Key, err)
		}
	}
	got := slotLevels(run)
	for c, w := range desired {
		if got[c] != w {
			t.Errorf("after plan, level at (%d,%d) = %d, want %d", c.x, c.y, got[c], w)
		}
	}
	// Everything previously levelled and not asked for must fall to zero.
	for _, c := range []inventoryCoord{{0, 0}, {1, 0}, {2, 1}, {1, 2}, {3, 4}} {
		if got[c] != 0 {
			t.Errorf("level at (%d,%d) = %d, want 0 after normalising", c.x, c.y, got[c])
		}
	}
}

func TestPlanEngravingWritesClearsToNothing(t *testing.T) {
	run, err := savefile.Load(filepath.Join("testdata", "run_engraved.sav"), savefile.DefaultKey())
	if err != nil {
		t.Skipf("engraved fixture unavailable: %v", err)
	}
	for _, ch := range planEngravingWrites(map[inventoryCoord]int{}) {
		if err := setField(run, ch.Key, ch.Value); err != nil {
			t.Fatalf("applying %s: %v", ch.Key, err)
		}
	}
	if n := len(slotLevels(run)); n != 0 {
		t.Errorf("levels remain after clearing: %d", n)
	}
}

// The fixture's engraving 0 carries 4 effects, so a plan needing more than
// that must create Effect4 and beyond. The first version of this feature
// failed in the app precisely here: Document.Set only updates existing
// fields, and engraving keys were missing from the creatable allowlist.
func TestPlanEngravingWritesGrowsBeyondExistingEffectCount(t *testing.T) {
	run, err := savefile.Load(filepath.Join("testdata", "run_engraved.sav"), savefile.DefaultKey())
	if err != nil {
		t.Skipf("engraved fixture unavailable: %v", err)
	}
	before := intField(run, engravingEffectCountKey(0))
	if before > 4 {
		t.Fatalf("fixture already has %d effects, test assumes fewer", before)
	}

	desired := map[inventoryCoord]int{}
	for i := 0; i < 9; i++ {
		desired[inventoryCoord{i % 6, i / 6}] = i%maxSlotLevel + 1
	}
	for _, ch := range planEngravingWrites(desired) {
		if err := setField(run, ch.Key, ch.Value); err != nil {
			t.Fatalf("applying %s: %v", ch.Key, err)
		}
	}
	// setField appends to Fields without refreshing the lookup index, so
	// new fields are only visible after a render and reload. That is what
	// EditorSave does before it verifies, so mirror it here.
	raw, err := savefile.Encrypt(run.Render(), savefile.DefaultKey())
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	path := filepath.Join(t.TempDir(), "out.sav")
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	reloaded, err := savefile.Load(path, savefile.DefaultKey())
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if got := intField(reloaded, engravingEffectCountKey(0)); got != len(desired) {
		t.Errorf("EffectCount = %d, want %d", got, len(desired))
	}
	levels := slotLevels(reloaded)
	for c, w := range desired {
		if levels[c] != w {
			t.Errorf("level at (%d,%d) = %d, want %d", c.x, c.y, levels[c], w)
		}
	}
}

func TestCreatableKeysCoverEngravingFields(t *testing.T) {
	for _, k := range []string{
		"Player0Inventory_FixedEngraving0_Effect4_Type",
		"Player0Inventory_FixedEngraving0_Effect12_Param",
		"Player0Inventory_FixedEngraving3_EffectCount",
		"Player0Inventory_FixedEngraving2_Entity",
		"Player0Inventory_FixedEngraving2_Instance",
	} {
		if !creatableFieldKeyRe.MatchString(k) {
			t.Errorf("%s must be creatable", k)
		}
	}
	// The count itself always exists, and arbitrary keys must stay barred.
	for _, k := range []string{"Player0Inventory_FixedEngraving0_Nonsense", "Player0Money"} {
		if creatableFieldKeyRe.MatchString(k) {
			t.Errorf("%s must not be creatable", k)
		}
	}
}

func TestPlanSlotCountAppendsInReadingOrder(t *testing.T) {
	run, err := savefile.Load(filepath.Join("testdata", "run_engraved.sav"), savefile.DefaultKey())
	if err != nil {
		t.Skipf("engraved fixture unavailable: %v", err)
	}
	_, _, exists := inventoryBounds(run)
	have := len(exists)

	writes := planSlotCountWrites(run, have+4)
	if len(writes) != 4 {
		t.Fatalf("got %d writes, want 4", len(writes))
	}
	for i, w := range writes {
		idx := have + i
		wantKey := inventoryEntityKey(idx%gridWidth, idx/gridWidth)
		if w.Key != wantKey {
			t.Errorf("write %d key = %s, want %s", i, w.Key, wantKey)
		}
		if w.Value != "-1" {
			t.Errorf("write %d value = %s, want -1 (empty)", i, w.Value)
		}
		if !creatableFieldKeyRe.MatchString(w.Key) {
			t.Errorf("%s must be creatable or the save will be rejected", w.Key)
		}
	}

	// Applying them must actually widen the grid the reader reports.
	for _, w := range writes {
		if err := setField(run, w.Key, w.Value); err != nil {
			t.Fatalf("applying %s: %v", w.Key, err)
		}
	}
	raw, err := savefile.Encrypt(run.Render(), savefile.DefaultKey())
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	path := filepath.Join(t.TempDir(), "grown.sav")
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	reloaded, err := savefile.Load(path, savefile.DefaultKey())
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	grid, ok := buildInventoryGrid(reloaded)
	if !ok {
		t.Fatal("grid did not build after growing")
	}
	if grid.Slots != have+4 {
		t.Errorf("slots = %d, want %d", grid.Slots, have+4)
	}
}

func TestPlanSlotCountNeverShrinksOrExceedsMax(t *testing.T) {
	run, err := savefile.Load(filepath.Join("testdata", "run_engraved.sav"), savefile.DefaultKey())
	if err != nil {
		t.Skipf("engraved fixture unavailable: %v", err)
	}
	_, _, exists := inventoryBounds(run)
	have := len(exists)

	if got := planSlotCountWrites(run, have-5); len(got) != 0 {
		t.Errorf("shrinking produced %d writes, want none", len(got))
	}
	if got := planSlotCountWrites(run, 10_000); len(got) != maxSlots-have {
		t.Errorf("growing past the cap produced %d writes, want %d", len(got), maxSlots-have)
	}
}
