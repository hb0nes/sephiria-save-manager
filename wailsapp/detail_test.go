package main

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/b0nes/sephiria-save-manager/internal/savefile"
)

const fixtureDir = "../internal/savefile/testdata"

func loadFixture(t *testing.T, name string) *savefile.Document {
	t.Helper()
	doc, err := savefile.Load(filepath.Join(fixtureDir, name), savefile.DefaultKey())
	if err != nil {
		t.Fatalf("loading fixture %s: %v", name, err)
	}
	return doc
}

func TestDetailFromDocsMidRun(t *testing.T) {
	profile := loadFixture(t, "profile_2220.sav")
	run := loadFixture(t, "run_midrun_504.sav")

	d := detailFromDocs("SLOT1", "id1", profile, run)
	if !d.HasInventory {
		t.Fatal("mid-run fixture must expose an inventory grid")
	}
	// the save format notes: this fixture's real shape is 6 wide, 7 tall (row y=6
	// exists at x=0,1 only), not the 6x6 the old code assumed.
	if d.Inventory.Width != 6 || d.Inventory.Height != 7 {
		t.Fatalf("grid = %dx%d, want 6x7", d.Inventory.Width, d.Inventory.Height)
	}
	if len(d.Inventory.Cells) != d.Inventory.Width*d.Inventory.Height {
		t.Fatalf("cells = %d, want %d", len(d.Inventory.Cells), d.Inventory.Width*d.Inventory.Height)
	}
	var row6 int
	for _, c := range d.Inventory.Cells {
		if c.Y == 6 && c.Exists {
			row6++
		}
	}
	if row6 != 2 {
		t.Errorf("row y=6 has %d real slots, want 2 (x=0 and x=1 only)", row6)
	}
	if d.ItemCount == 0 {
		t.Error("mid-run inventory should hold at least one item")
	}
	if d.WeaponID == 0 {
		t.Error("mid-run fixture should carry a weapon id")
	}
	if d.SeedHex == "" {
		t.Error("in-run detail must include the seed in hex")
	}
	if d.FloorCount != 46 {
		t.Errorf("FloorCount = %d, want 46", d.FloorCount)
	}
}

func TestDetailFromDocsTownStub(t *testing.T) {
	profile := loadFixture(t, "profile_2220.sav")
	run := loadFixture(t, "run_town_stub.sav")

	d := detailFromDocs("SLOT1", "id1", profile, run)
	if d.HasInventory {
		t.Error("town stub has no inventory grid")
	}
	if d.SeedHex != "" {
		t.Error("town stub has no seed")
	}
	if d.ProfileFieldCount == 0 || d.RunFieldCount != 3 {
		t.Errorf("field counts = %d/%d, want >0 and exactly 3", d.ProfileFieldCount, d.RunFieldCount)
	}
}

// The run file carries a SteamID and a player GUID; neither may ever reach
// the frontend (the save format notes marks SteamID as PII).
func TestDetailNeverLeaksIdentity(t *testing.T) {
	profile := loadFixture(t, "profile_2220.sav")
	run := loadFixture(t, "run_midrun_504.sav")

	steamID := ""
	if f, ok := run.Get("Player0SteamID"); ok {
		steamID = f.Value
	}
	guid := ""
	if f, ok := run.Get("Player0Guid"); ok {
		guid = f.Value
	}
	if steamID == "" || guid == "" {
		t.Skip("fixture lacks identity fields")
	}

	d := detailFromDocs("SLOT1", "id1", profile, run)
	blob, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(blob), steamID) {
		t.Error("DetailVM leaks Player0SteamID")
	}
	if strings.Contains(string(blob), guid) {
		t.Error("DetailVM leaks Player0Guid")
	}
}

func TestLiveVMMidRun(t *testing.T) {
	profile := loadFixture(t, "profile_2220.sav")
	run := loadFixture(t, "run_midrun_504.sav")

	vm := liveVM("SLOT1", profile, run)
	if !vm.Available || !vm.InRun {
		t.Fatalf("vm = %+v", vm)
	}
	if vm.Stage == "" || vm.PlayTime == "" || vm.Level == 0 {
		t.Errorf("missing run facts: %+v", vm)
	}
	if vm.PlayerName == "" {
		t.Error("profile side missing")
	}
}

func TestLiveVMTown(t *testing.T) {
	profile := loadFixture(t, "profile_2220.sav")
	run := loadFixture(t, "run_town_stub.sav")

	vm := liveVM("SLOT1", profile, run)
	if vm.InRun {
		t.Error("town stub must report InRun=false: presence of RunStarted decides, never file existence")
	}
	if vm.PlayTime != "" {
		t.Error("town state has no play time")
	}
}
