package main

import (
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
