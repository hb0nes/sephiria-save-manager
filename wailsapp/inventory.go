// Inventory grid: bounds derivation and the view models shared by the
// read-only snapshot detail view (detail.go) and the live inventory editor
// (editor.go). See the save format's "Inventory grid" section: the grid is
// not a fixed rectangle, so bounds are derived from whichever
// Player0Inventory{x},{y}_Entity keys the document actually has.
package main

import (
	"fmt"
	"regexp"
	"strconv"

	"github.com/b0nes/sephiria-save-manager/internal/savefile"
)

var inventoryEntityKeyRe = regexp.MustCompile(`^Player0Inventory(\d+),(\d+)_Entity$`)

type inventoryCoord struct{ x, y int }

func inventoryEntityKey(x, y int) string { return fmt.Sprintf("Player0Inventory%d,%d_Entity", x, y) }
func inventoryInstanceIDKey(x, y int) string {
	return fmt.Sprintf("Player0Inventory%d,%d_InstanceID", x, y)
}
func inventoryQuantityKey(x, y int) string {
	return fmt.Sprintf("Player0Inventory%d,%d_Quantity", x, y)
}

// inventoryBounds scans run's fields for every Player0Inventory{x},{y}_Entity
// key and returns the smallest rectangle containing them, plus the set of
// coordinates that actually have an _Entity key. A coordinate inside the
// rectangle with no entry in exists is not a real slot, e.g. the run
// fixture's row y=6 only defines x=0 and x=1, not a full row, so callers
// must check exists per cell rather than assume the rectangle is solid.
func inventoryBounds(run *savefile.Document) (width, height int, exists map[inventoryCoord]bool) {
	exists = map[inventoryCoord]bool{}
	maxX, maxY := -1, -1
	for _, f := range run.Fields {
		m := inventoryEntityKeyRe.FindStringSubmatch(f.Key)
		if m == nil {
			continue
		}
		x, errX := strconv.Atoi(m[1])
		y, errY := strconv.Atoi(m[2])
		if errX != nil || errY != nil {
			continue
		}
		exists[inventoryCoord{x, y}] = true
		if x > maxX {
			maxX = x
		}
		if y > maxY {
			maxY = y
		}
	}
	if maxX < 0 {
		return 0, 0, exists
	}
	return maxX + 1, maxY + 1, exists
}

// InventoryCellVM is one grid slot. Exists is false when the save has no
// Player0Inventory{x},{y}_Entity key at all for this coordinate (a
// coordinate inside the bounding rectangle but never defined by the save,
// e.g. most of row y=6 in the mid-run fixture), Entity/Quantity/
// InstanceID are meaningless when Exists is false. HasInstanceID is false
// when the slot has never held an item, so no _InstanceID field exists yet
// (the save format notes: the triplet's companions are not always present).
type InventoryCellVM struct {
	X             int  `json:"x"`
	Y             int  `json:"y"`
	Exists        bool `json:"exists"`
	Entity        int  `json:"entity"`
	Quantity      int  `json:"quantity"`
	InstanceID    int  `json:"instanceId"`
	HasInstanceID bool `json:"hasInstanceId"`
	Level         int  `json:"level"`
}

// InventoryGridVM is a run's whole inventory grid, row-major (index =
// y*Width+x), bounds derived fresh from the document every time, the
// same run can gain a row between two playtimes.
type InventoryGridVM struct {
	Width  int               `json:"width"`
	Height int               `json:"height"`
	Cells  []InventoryCellVM `json:"cells"`
	Items  int               `json:"items"`
	Slots  int               `json:"slots"`
}

// buildInventoryGrid reads run's inventory grid. ok is false when the run
// file has no inventory keys at all (a town stub).
func buildInventoryGrid(run *savefile.Document) (grid InventoryGridVM, ok bool) {
	width, height, exists := inventoryBounds(run)
	if width == 0 {
		return InventoryGridVM{}, false
	}
	grid.Width, grid.Height = width, height
	grid.Slots = len(exists)
	levels := slotLevels(run)
	grid.Cells = make([]InventoryCellVM, 0, width*height)
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			cell := InventoryCellVM{X: x, Y: y, Entity: -1, Level: levels[inventoryCoord{x, y}]}
			if exists[inventoryCoord{x, y}] {
				cell.Exists = true
				cell.Entity = intField(run, inventoryEntityKey(x, y))
				cell.Quantity = intField(run, inventoryQuantityKey(x, y))
				if f, present := run.Get(inventoryInstanceIDKey(x, y)); present {
					cell.HasInstanceID = true
					if v, err := strconv.Atoi(f.Value); err == nil {
						cell.InstanceID = v
					}
				}
				if cell.Entity != -1 {
					grid.Items++
				}
			}
			grid.Cells = append(grid.Cells, cell)
		}
	}
	return grid, true
}

// gridWidth is the fixed column count the game lays the bag out in. Rows
// fill left to right and the last row may be partial, which is how the
// game itself grows capacity.
const gridWidth = 6

// maxSlots caps what the editor will create. The real ceiling is unknown,
// so this is a sanity bound rather than a game rule.
const maxSlots = 60

// addedStatKey is one entry in the per-run list of granted stats, each
// "NAME/VALUE". Inventory capacity is granted here, not implied by the
// grid: an upgrade appends INVENTORY_SLOT/N and the game materialises the
// coordinates itself when it needs them. Writing coordinates directly does
// nothing, which an earlier version of this got wrong.
func addedStatKey(n int) string {
	return fmt.Sprintf("Player0AddedStatsInSession%d", n)
}

const addedStatCountKey = "Player0AddedStatsInSessionCount"

// maxAddedSlots caps a single grant. The real ceiling is unknown.
const maxAddedSlots = 30

// planAddSlotsWrites appends one INVENTORY_SLOT grant worth n slots.
// Grants accumulate rather than merging, which is exactly what the game
// does when two upgrades are bought in one run.
func planAddSlotsWrites(run *savefile.Document, n int) []ChangeVM {
	if n <= 0 {
		return nil
	}
	if n > maxAddedSlots {
		n = maxAddedSlots
	}
	count := intField(run, addedStatCountKey)
	return []ChangeVM{
		{File: "run", Key: addedStatKey(count), Value: fmt.Sprintf("INVENTORY_SLOT/%d", n)},
		{File: "run", Key: addedStatCountKey, Value: fmt.Sprint(count + 1)},
	}
}

// PlanAddSlots returns the writes granting n more inventory slots to the
// active save.
func (a *App) PlanAddSlots(n int) []ChangeVM {
	saveDir, slot := a.target()
	if saveDir == "" || slot == "" {
		return nil
	}
	_, runDoc, err := a.loadLivePair(saveDir, slot)
	if err != nil {
		return nil
	}
	return planAddSlotsWrites(runDoc, n)
}

// StatGrantVM is one grantable stat: the enum name the save stores and a
// label matching what the game's own stats screen calls it.
type StatGrantVM struct {
	Name  string `json:"name"`
	Label string `json:"label"`
	Hint  string `json:"hint"`
}

// grantableStats mirrors the game's Common Stats screen, in its order.
// The names come from the enum in resources.assets; the labels come from
// the localization, which is why Barter maps to NEGOTIATION.
var grantableStats = []StatGrantVM{
	{"MAX_HP", "Max HP", ""},
	{"MAX_MP", "Max MP", ""},
	{"MP_REGEN", "MP regeneration", ""},
	{"DEFENSE", "Defense", ""},
	{"TOUGHNESS", "Toughness", ""},
	{"EVASION", "Evasion", ""},
	{"CRITICAL", "Critical chance", "shown as a percentage in game"},
	{"CRITICAL_DAMAGE_RATE", "Critical damage", "shown as a percentage in game"},
	{"ATTACK_SPEED", "Attack speed", "shown as a percentage in game"},
	{"MOVE_SPEED", "Move speed", "shown as a percentage in game"},
	{"DASH_RECOVERY_SPEED", "Dash recovery speed", "shown as a percentage in game"},
	{"NEGOTIATION", "Barter", ""},
	{"LUCK", "Luck", ""},
	{"EXP_DROP", "Experience drop", "shown as a percentage in game"},
	{"LEAF_DROP", "Leaf drop", "shown as a percentage in game"},
	{"LEVEL_UP_HEAL", "HP restored on level up", "shown as a percentage in game"},
	{"MAX_DICE", "Max dice", ""},
	{"DASH_COUNT", "Dash count", ""},
	{"STARTING_MONEY", "Starting leaf", ""},
	{"SUB_BAG_SLOT", "Sub bag slots", ""},
}

// GrantableStats lists the stats the editor offers.
func (a *App) GrantableStats() []StatGrantVM { return grantableStats }

// planStatGrantWrites appends one grant per requested stat, exactly as an
// in-game pickup does. Values may be negative, which the game itself
// produces (a Barter of -19 was observed on a real save).
func planStatGrantWrites(run *savefile.Document, grants []StatGrantRequest) []ChangeVM {
	count := intField(run, addedStatCountKey)
	out := []ChangeVM{}
	for _, g := range grants {
		if g.Value == 0 || !isGrantableStat(g.Name) {
			continue
		}
		out = append(out, ChangeVM{
			File:  "run",
			Key:   addedStatKey(count),
			Value: fmt.Sprintf("%s/%d", g.Name, g.Value),
		})
		count++
	}
	if len(out) == 0 {
		return nil
	}
	return append(out, ChangeVM{File: "run", Key: addedStatCountKey, Value: fmt.Sprint(count)})
}

func isGrantableStat(name string) bool {
	for _, s := range grantableStats {
		if s.Name == name {
			return true
		}
	}
	return false
}

// StatGrantRequest is one requested stat change from the frontend.
type StatGrantRequest struct {
	Name  string `json:"name"`
	Value int    `json:"value"`
}

// PlanStatGrants returns the writes granting the requested stat changes.
func (a *App) PlanStatGrants(grants []StatGrantRequest) []ChangeVM {
	saveDir, slot := a.target()
	if saveDir == "" || slot == "" {
		return nil
	}
	_, runDoc, err := a.loadLivePair(saveDir, slot)
	if err != nil {
		return nil
	}
	return planStatGrantWrites(runDoc, grants)
}
