// Inventory slot levels. The run file stores no per-slot level; a slot's
// level is the sum of Param over every engraving effect targeting its
// coordinate. Verified in game against 12 slots and 4 tablets, including
// effects on empty slots and a Param of 2.
package main

import (
	"fmt"
	"math/rand"
	"sort"

	"github.com/b0nes/sephiria-save-manager/internal/savefile"
)

// levelTabletEntity is the entity id written for the single canonical
// engraving entry the editor produces. Which tablet an entry names is
// decorative: only the effects are summed, so the list is normalised
// rather than preserving which tablets were really placed.
const levelTabletEntity = 2039

func engravingCountKey() string { return "Player0Inventory_FixedEngraving_Count" }
func engravingEntityKey(n int) string {
	return fmt.Sprintf("Player0Inventory_FixedEngraving%d_Entity", n)
}
func engravingInstanceKey(n int) string {
	return fmt.Sprintf("Player0Inventory_FixedEngraving%d_Instance", n)
}
func engravingEffectCountKey(n int) string {
	return fmt.Sprintf("Player0Inventory_FixedEngraving%d_EffectCount", n)
}
func engravingEffectKey(n, m int, part string) string {
	return fmt.Sprintf("Player0Inventory_FixedEngraving%d_Effect%d_%s", n, m, part)
}

// slotLevels sums every engraving effect's Param onto the coordinate it
// targets. Entries past FixedEngraving_Count are ignored, which is what
// lets the writer shrink the list without deleting fields.
func slotLevels(run *savefile.Document) map[inventoryCoord]int {
	levels := map[inventoryCoord]int{}
	count := intField(run, engravingCountKey())
	for n := 0; n < count; n++ {
		effects := intField(run, engravingEffectCountKey(n))
		for m := 0; m < effects; m++ {
			if _, ok := run.Get(engravingEffectKey(n, m, "X")); !ok {
				continue
			}
			c := inventoryCoord{
				x: intField(run, engravingEffectKey(n, m, "X")),
				y: intField(run, engravingEffectKey(n, m, "Y")),
			}
			levels[c] += intField(run, engravingEffectKey(n, m, "Param"))
		}
	}
	return levels
}

// planEngravingWrites renders desired as one canonical engraving entry:
// entry 0 carrying one effect per levelled slot, with Count set to 1 (or 0
// when nothing is levelled). Higher-numbered entries from the previous
// list are left in the file as orphans, ignored because Count no longer
// reaches them, the same way the game leaves stale slot instance ids.
func planEngravingWrites(desired map[inventoryCoord]int) []ChangeVM {
	coords := make([]inventoryCoord, 0, len(desired))
	for c, lvl := range desired {
		if lvl > 0 {
			coords = append(coords, c)
		}
	}
	sort.Slice(coords, func(i, j int) bool {
		if coords[i].y != coords[j].y {
			return coords[i].y < coords[j].y
		}
		return coords[i].x < coords[j].x
	})

	if len(coords) == 0 {
		return []ChangeVM{{File: "run", Key: engravingCountKey(), Value: "0"}}
	}

	out := []ChangeVM{
		{File: "run", Key: engravingEntityKey(0), Value: fmt.Sprint(levelTabletEntity)},
		{File: "run", Key: engravingInstanceKey(0), Value: fmt.Sprint(1 + rand.Int31())},
		{File: "run", Key: engravingEffectCountKey(0), Value: fmt.Sprint(len(coords))},
	}
	for m, c := range coords {
		out = append(out,
			ChangeVM{File: "run", Key: engravingEffectKey(0, m, "Type"), Value: "1"},
			ChangeVM{File: "run", Key: engravingEffectKey(0, m, "Param"), Value: fmt.Sprint(desired[c])},
			ChangeVM{File: "run", Key: engravingEffectKey(0, m, "X"), Value: fmt.Sprint(c.x)},
			ChangeVM{File: "run", Key: engravingEffectKey(0, m, "Y"), Value: fmt.Sprint(c.y)},
		)
	}
	out = append(out, ChangeVM{File: "run", Key: engravingCountKey(), Value: "1"})
	return out
}

// SlotLevelVM is one slot's desired level, as the frontend sends it.
type SlotLevelVM struct {
	X     int `json:"x"`
	Y     int `json:"y"`
	Level int `json:"level"`
}

// maxSlotLevel caps what the editor will write. The game tolerates levels
// above an item's own maximum, so this is a sanity bound, not a game rule.
const maxSlotLevel = 9

// PlanSlotLevels turns the complete set of desired slot levels into the
// field writes that produce them. The list must cover every slot that
// should end up levelled, not just the changed ones, because the engraving
// list is rewritten wholesale rather than amended.
func (a *App) PlanSlotLevels(levels []SlotLevelVM) []ChangeVM {
	desired := map[inventoryCoord]int{}
	for _, l := range levels {
		if l.Level <= 0 {
			continue
		}
		if l.Level > maxSlotLevel {
			l.Level = maxSlotLevel
		}
		desired[inventoryCoord{l.X, l.Y}] = l.Level
	}
	return planEngravingWrites(desired)
}
