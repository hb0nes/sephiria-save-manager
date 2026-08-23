package main

import (
	"fmt"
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

// Capacity is granted by an INVENTORY_SLOT entry in the added-stats list,
// not by the coordinate set. Writing coordinates directly was tried and
// the game ignored them entirely.
func TestPlanAddSlotsAppendsAGrant(t *testing.T) {
	run, err := savefile.Load(filepath.Join("testdata", "run_engraved.sav"), savefile.DefaultKey())
	if err != nil {
		t.Skipf("engraved fixture unavailable: %v", err)
	}
	before := intField(run, addedStatCountKey)

	writes := planAddSlotsWrites(run, 3)
	if len(writes) != 2 {
		t.Fatalf("got %d writes, want 2", len(writes))
	}
	if writes[0].Key != addedStatKey(before) {
		t.Errorf("grant key = %s, want %s", writes[0].Key, addedStatKey(before))
	}
	if writes[0].Value != "INVENTORY_SLOT/3" {
		t.Errorf("grant value = %s, want INVENTORY_SLOT/3", writes[0].Value)
	}
	if writes[1].Value != fmt.Sprint(before+1) {
		t.Errorf("count = %s, want %d", writes[1].Value, before+1)
	}
	for _, w := range writes {
		if !creatableFieldKeyRe.MatchString(w.Key) && !run.Has(w.Key) {
			t.Errorf("%s is neither creatable nor existing, the save will reject it", w.Key)
		}
	}
}

func TestPlanAddSlotsRejectsNonPositiveAndCaps(t *testing.T) {
	run, err := savefile.Load(filepath.Join("testdata", "run_engraved.sav"), savefile.DefaultKey())
	if err != nil {
		t.Skipf("engraved fixture unavailable: %v", err)
	}
	if got := planAddSlotsWrites(run, 0); got != nil {
		t.Errorf("zero produced %d writes, want none", len(got))
	}
	if got := planAddSlotsWrites(run, -4); got != nil {
		t.Errorf("negative produced %d writes, want none", len(got))
	}
	if got := planAddSlotsWrites(run, 999); got[0].Value != fmt.Sprintf("INVENTORY_SLOT/%d", maxAddedSlots) {
		t.Errorf("uncapped grant %s", got[0].Value)
	}
}

// The grant is a string field, not an int. Creating it as int made the
// save fail outright with a parse error, so pin the created type here.
func TestAddSlotsGrantIsCreatedAsAString(t *testing.T) {
	run, err := savefile.Load(filepath.Join("testdata", "run_engraved.sav"), savefile.DefaultKey())
	if err != nil {
		t.Skipf("engraved fixture unavailable: %v", err)
	}
	// Start from a save with no grants at all, the case that failed.
	if err := run.Set(addedStatCountKey, "0"); err != nil {
		t.Fatalf("resetting count: %v", err)
	}
	writes := planAddSlotsWrites(run, 30)
	for _, w := range writes {
		if err := setField(run, w.Key, w.Value); err != nil {
			t.Fatalf("applying %s=%s: %v", w.Key, w.Value, err)
		}
	}
	raw, err := savefile.Encrypt(run.Render(), savefile.DefaultKey())
	if err != nil {
		t.Fatalf("encrypt: %v", err)
	}
	path := filepath.Join(t.TempDir(), "granted.sav")
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	reloaded, err := savefile.Load(path, savefile.DefaultKey())
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	f, ok := reloaded.Get(addedStatKey(0))
	if !ok {
		t.Fatal("grant missing after reload")
	}
	if f.Type != savefile.TypeString {
		t.Errorf("grant type = %s, want string", f.Type)
	}
	if f.Value != "INVENTORY_SLOT/30" {
		t.Errorf("grant value = %q", f.Value)
	}
	if got := intField(reloaded, addedStatCountKey); got != 1 {
		t.Errorf("count = %d, want 1", got)
	}
}

func TestPlanStatGrantsAppendsOnePerStat(t *testing.T) {
	run, err := savefile.Load(filepath.Join("testdata", "run_engraved.sav"), savefile.DefaultKey())
	if err != nil {
		t.Skipf("engraved fixture unavailable: %v", err)
	}
	if err := run.Set(addedStatCountKey, "2"); err != nil {
		t.Fatalf("seeding count: %v", err)
	}
	writes := planStatGrantWrites(run, []StatGrantRequest{
		{Name: "LUCK", Value: 12},
		{Name: "NEGOTIATION", Value: -19}, // the game itself produces negatives
		{Name: "NOT_A_STAT", Value: 5},    // must be dropped
		{Name: "CRITICAL", Value: 0},      // no-op, must be dropped
	})
	if len(writes) != 3 {
		t.Fatalf("got %d writes, want 2 grants plus the count", len(writes))
	}
	if writes[0].Key != addedStatKey(2) || writes[0].Value != "LUCK/12" {
		t.Errorf("first grant = %s=%s", writes[0].Key, writes[0].Value)
	}
	if writes[1].Key != addedStatKey(3) || writes[1].Value != "NEGOTIATION/-19" {
		t.Errorf("second grant = %s=%s", writes[1].Key, writes[1].Value)
	}
	if writes[2].Key != addedStatCountKey || writes[2].Value != "4" {
		t.Errorf("count write = %s=%s, want %s=4", writes[2].Key, writes[2].Value, addedStatCountKey)
	}
}

func TestGrantableStatsCoverTheStatsScreen(t *testing.T) {
	// Every stat the game's Common Stats tab shows must be offerable.
	for _, want := range []string{
		"MAX_HP", "MAX_MP", "MP_REGEN", "DEFENSE", "TOUGHNESS", "EVASION",
		"CRITICAL", "CRITICAL_DAMAGE_RATE", "ATTACK_SPEED", "MOVE_SPEED",
		"DASH_RECOVERY_SPEED", "NEGOTIATION", "LUCK", "EXP_DROP", "LEAF_DROP",
		"LEVEL_UP_HEAL",
	} {
		if !isGrantableStat(want) {
			t.Errorf("%s is missing from the offered stats", want)
		}
	}
}
