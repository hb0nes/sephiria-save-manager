package main

import (
	"fmt"
	"testing"

	"github.com/b0nes/sephiria-save-manager/internal/savefile"
)

func cellAt(grid InventoryGridVM, x, y int) InventoryCellVM {
	return grid.Cells[y*grid.Width+x]
}

// The early and mid-run fixtures are the same run at two playtimes;
// the grid grew a row between them, so bounds must come
// from the document, never a hardcoded constant.
func TestInventoryBoundsGrowBetweenFixtures(t *testing.T) {
	early := loadFixture(t, "run_early_426.sav")
	mid := loadFixture(t, "run_midrun_504.sav")

	g, ok := buildInventoryGrid(early)
	if !ok {
		t.Fatal("early fixture must expose an inventory grid")
	}
	if g.Width != 6 || g.Height != 6 {
		t.Fatalf("early grid = %dx%d, want 6x6 (no row y=6 yet)", g.Width, g.Height)
	}

	g2, ok := buildInventoryGrid(mid)
	if !ok {
		t.Fatal("mid-run fixture must expose an inventory grid")
	}
	if g2.Width != 6 || g2.Height != 7 {
		t.Fatalf("mid-run grid = %dx%d, want 6x7 (row y=6 exists now)", g2.Width, g2.Height)
	}
	if c := cellAt(g2, 0, 6); !c.Exists || c.Entity != -1 {
		t.Errorf("(0,6) = %+v, want exists, empty", c)
	}
	if c := cellAt(g2, 1, 6); !c.Exists || c.Entity != -1 {
		t.Errorf("(1,6) = %+v, want exists, empty", c)
	}
	for x := 2; x < 6; x++ {
		if c := cellAt(g2, x, 6); c.Exists {
			t.Errorf("(%d,6) exists = true, want false: row 6 is only 2 wide in this fixture", x)
		}
	}
}

// The early fixture holds 15 items, all of which still have a matching
// instance id somewhere in the later, mid-run fixture;
// the run picked up more items in between, so the later fixture's own
// count is higher, not the same 15. Item count must come from real
// _Entity!=-1 cells, never stale echoes.
func TestInventoryItemCountMatchesVerifiedFindings(t *testing.T) {
	cases := []struct {
		name string
		want int
	}{
		{"run_early_426.sav", 15},
		{"run_midrun_504.sav", 25},
	}
	for _, c := range cases {
		doc := loadFixture(t, c.name)
		g, ok := buildInventoryGrid(doc)
		if !ok {
			t.Fatalf("%s: no inventory grid", c.name)
		}
		if g.Items != c.want {
			t.Errorf("%s: Items = %d, want %d", c.name, g.Items, c.want)
		}
	}
}

// A stale echo (an empty slot that still carries an old _InstanceID) must
// still read as empty: Entity is the single source of truth for what is
// where. (0,3) in the early fixture is exactly such a
// slot: Entity=-1 but HasInstanceID=true, echoing the id now sitting on
// the real occupant at (0,5).
func TestInventoryStaleEchoReadsAsEmpty(t *testing.T) {
	doc := loadFixture(t, "run_early_426.sav")
	g, ok := buildInventoryGrid(doc)
	if !ok {
		t.Fatal("no inventory grid")
	}
	stale := cellAt(g, 0, 3)
	if !stale.Exists {
		t.Fatal("(0,3) should exist")
	}
	if stale.Entity != -1 {
		t.Fatalf("(0,3) Entity = %d, want -1 (empty despite the stale instance id)", stale.Entity)
	}
	if !stale.HasInstanceID || stale.InstanceID != 1193050402 {
		t.Fatalf("(0,3) = %+v, want the stale echo instance id 1193050402", stale)
	}

	real := cellAt(g, 0, 5)
	if real.Entity == -1 || !real.HasInstanceID || real.InstanceID != stale.InstanceID {
		t.Fatalf("(0,5) = %+v, want the real occupant carrying the same instance id", real)
	}
}

// A coordinate that has never held an item has no _InstanceID/_Quantity
// fields at all: e.g. (0,2) in both fixtures.
func TestInventoryNeverOccupiedSlotHasNoCompanions(t *testing.T) {
	doc := loadFixture(t, "run_early_426.sav")
	g, ok := buildInventoryGrid(doc)
	if !ok {
		t.Fatal("no inventory grid")
	}
	c := cellAt(g, 0, 2)
	if !c.Exists {
		t.Fatal("(0,2) should exist (has an _Entity field)")
	}
	if c.Entity != -1 {
		t.Fatalf("(0,2) Entity = %d, want -1", c.Entity)
	}
	if c.HasInstanceID {
		t.Fatal("(0,2) must have no _InstanceID field at all, not even a stale one")
	}
}

func TestEditorLoadExposesInventoryAndRegistryCount(t *testing.T) {
	a := newTestApp(t)
	vm, err := a.EditorLoad()
	if err != nil {
		t.Fatal(err)
	}
	if !vm.HasInventory {
		t.Fatal("mid-run fixture must expose an inventory grid in the editor")
	}
	if vm.Inventory.Width != 6 || vm.Inventory.Height != 7 {
		t.Fatalf("editor grid = %dx%d, want 6x7", vm.Inventory.Width, vm.Inventory.Height)
	}
	if vm.IssuedItemInstanceIDCount != 136 {
		t.Errorf("IssuedItemInstanceIDCount = %d, want 136 (fixture)", vm.IssuedItemInstanceIDCount)
	}
}

// Writing a slot's triplet through EditorSave must land all three fields,
// including minting _InstanceID/_Quantity fields that did not previously
// exist for a never-occupied slot, the inventory editor's whole point.
func TestEditorSaveWritesInventoryTripletIntoNeverOccupiedSlot(t *testing.T) {
	a := newTestApp(t)

	// (0,2) has an _Entity field ("-1") but no _InstanceID/_Quantity yet.
	res := a.EditorSave([]ChangeVM{
		{File: "run", Key: "Player0Inventory0,2_Entity", Value: "1234"},
		{File: "run", Key: "Player0Inventory0,2_Quantity", Value: "1"},
		{File: "run", Key: "Player0Inventory0,2_InstanceID", Value: "555555555"},
	})
	if res.Status != "ok" {
		t.Fatalf("editor save: %+v", res)
	}

	saveDir, slot := a.target()
	runDoc, err := savefile.Load(saveDir+"/"+slot+"TMP.sav", a.cfg.Key())
	if err != nil {
		t.Fatal(err)
	}
	g, ok := buildInventoryGrid(runDoc)
	if !ok {
		t.Fatal("no inventory grid after save")
	}
	c := cellAt(g, 0, 2)
	if c.Entity != 1234 || c.Quantity != 1 || !c.HasInstanceID || c.InstanceID != 555555555 {
		t.Fatalf("(0,2) after save = %+v, want entity 1234 qty 1 instance 555555555", c)
	}
}

// Clearing a slot sets only _Entity to -1 and leaves stale companions
// alone, exactly what the game itself does.
func TestEditorSaveClearingSlotLeavesCompanionsAlone(t *testing.T) {
	a := newTestApp(t)

	saveDir, slot := a.target()
	before, err := savefile.Load(saveDir+"/"+slot+"TMP.sav", a.cfg.Key())
	if err != nil {
		t.Fatal(err)
	}
	beforeIID, _ := before.Get("Player0Inventory0,0_InstanceID")
	beforeQty, _ := before.Get("Player0Inventory0,0_Quantity")

	res := a.EditorSave([]ChangeVM{{File: "run", Key: "Player0Inventory0,0_Entity", Value: "-1"}})
	if res.Status != "ok" {
		t.Fatalf("editor save: %+v", res)
	}

	after, err := savefile.Load(saveDir+"/"+slot+"TMP.sav", a.cfg.Key())
	if err != nil {
		t.Fatal(err)
	}
	c, _ := buildInventoryGrid(after)
	cell := cellAt(c, 0, 0)
	if cell.Entity != -1 {
		t.Fatalf("(0,0) Entity = %d, want -1 after clearing", cell.Entity)
	}
	afterIID, _ := after.Get("Player0Inventory0,0_InstanceID")
	afterQty, _ := after.Get("Player0Inventory0,0_Quantity")
	if afterIID.Value != beforeIID.Value || afterQty.Value != beforeQty.Value {
		t.Errorf("clearing a slot must not touch its stale companions: instance %q->%q qty %q->%q",
			beforeIID.Value, afterIID.Value, beforeQty.Value, afterQty.Value)
	}
}

// The IssuedItemInstanceID registry toggle: appending a
// new entry and bumping the count is a normal EditorSave batch once the
// frontend decides to touch it, exercising the same setField fallback.
func TestEditorSaveCanAppendIssuedRegistryEntry(t *testing.T) {
	a := newTestApp(t)
	vm, err := a.EditorLoad()
	if err != nil {
		t.Fatal(err)
	}
	newIndex := vm.IssuedItemInstanceIDCount

	res := a.EditorSave([]ChangeVM{
		{File: "run", Key: fmt.Sprintf("IssuedItemInstanceID%d", newIndex), Value: "999999999"},
		{File: "run", Key: "IssuedItemInstanceIDCount", Value: fmt.Sprintf("%d", newIndex+1)},
	})
	if res.Status != "ok" {
		t.Fatalf("editor save: %+v", res)
	}

	saveDir, slot := a.target()
	runDoc, err := savefile.Load(saveDir+"/"+slot+"TMP.sav", a.cfg.Key())
	if err != nil {
		t.Fatal(err)
	}
	f, ok := runDoc.Get(fmt.Sprintf("IssuedItemInstanceID%d", newIndex))
	if !ok || f.Value != "999999999" {
		t.Fatalf("new registry entry missing or wrong: %+v ok=%v", f, ok)
	}
	countF, _ := runDoc.Get("IssuedItemInstanceIDCount")
	if countF.Value != fmt.Sprintf("%d", newIndex+1) {
		t.Fatalf("IssuedItemInstanceIDCount = %q, want %d", countF.Value, newIndex+1)
	}
}

// setField must refuse to create a field for a key outside the narrow
// creatable allow-list, so a typo in the raw "All fields" editor still
// fails loudly instead of quietly minting a new field.
func TestSetFieldRefusesArbitraryNewKeys(t *testing.T) {
	doc := loadFixture(t, "run_midrun_504.sav")
	if err := setField(doc, "Player0TotallyMadeUpField", "1"); err == nil {
		t.Fatal("setField must refuse to create an arbitrary new key")
	}
}
