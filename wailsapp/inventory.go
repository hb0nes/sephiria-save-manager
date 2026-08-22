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

// planSlotCountWrites appends coordinates until the bag holds want slots,
// in the same reading order the game uses. Only _Entity is written: a slot
// that has never held an item carries no companions, which is exactly what
// the fixtures show for untouched coordinates. Shrinking is not possible,
// since removing a slot would mean deleting fields the format has no way
// to express.
func planSlotCountWrites(run *savefile.Document, want int) []ChangeVM {
	_, _, exists := inventoryBounds(run)
	have := len(exists)
	if want > maxSlots {
		want = maxSlots
	}
	out := []ChangeVM{}
	for i := have; i < want; i++ {
		x, y := i%gridWidth, i/gridWidth
		if exists[inventoryCoord{x, y}] {
			continue
		}
		out = append(out, ChangeVM{File: "run", Key: inventoryEntityKey(x, y), Value: "-1"})
	}
	return out
}

// PlanSlotCount returns the writes that grow the active slot's bag to want
// slots, or nothing when it is already that big.
func (a *App) PlanSlotCount(want int) []ChangeVM {
	saveDir, slot := a.target()
	if saveDir == "" || slot == "" {
		return nil
	}
	_, runDoc, err := a.loadLivePair(saveDir, slot)
	if err != nil {
		return nil
	}
	return planSlotCountWrites(runDoc, want)
}
