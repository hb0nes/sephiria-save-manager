// Snapshot detail extraction: the full "moment in a run" view, decoded
// from a stored pair's parsed documents. Pure functions over
// *savefile.Document; disk access lives in bindings.go.
//
// Player0Guid and Player0SteamID are deliberately never included in any
// view model (the save format notes marks SteamID as PII).
package main

import (
	"strconv"

	"github.com/b0nes/sephiria-save-manager/internal/savefile"
	"github.com/b0nes/sephiria-save-manager/internal/summary"
)

// DetailVM is everything the expanded snapshot view shows beyond its
// timeline row.
type DetailVM struct {
	ID   string `json:"id"`
	Slot string `json:"slot"`

	SeedHex       string `json:"seedHex"`
	EXP           int    `json:"exp"`
	RerollDice    int    `json:"rerollDice"`
	Miracles      int    `json:"miracles"`
	SapphireInRun int    `json:"sapphireInRun"`
	Costume       string `json:"costume"`
	WeaponID      int    `json:"weaponId"`

	// Inventory's bounds are derived fresh from the document every time;
	// the grid is not a fixed rectangle.
	HasInventory bool            `json:"hasInventory"`
	Inventory    InventoryGridVM `json:"inventory"`
	ItemCount    int             `json:"itemCount"`

	Stages     []string `json:"stages"`
	FloorCount int      `json:"floorCount"`

	SaveDate          string `json:"saveDate"`
	ProfileFieldCount int    `json:"profileFieldCount"`
	RunFieldCount     int    `json:"runFieldCount"`

	// Profile side, for the same moment.
	Sapphire   int `json:"sapphire"`
	DeathCount int `json:"deathCount"`
}

func detailFromDocs(slot, id string, profile, run *savefile.Document) DetailVM {
	s := summary.Extract(profile, run)
	d := DetailVM{
		ID:                id,
		Slot:              slot,
		EXP:               intField(run, "Player0EXP"),
		RerollDice:        intField(run, "Player0RerollDice"),
		Miracles:          intField(run, "Player0MiracleCount"),
		SapphireInRun:     intField(run, "Player0SapphireInRun"),
		Costume:           strField(run, "Player0Costume"),
		WeaponID:          intField(run, "Player0Weapon"),
		Stages:            s.Run.Stages,
		FloorCount:        s.Run.FloorCount,
		SaveDate:          strField(run, "SaveDate"),
		ProfileFieldCount: len(profile.Fields),
		RunFieldCount:     len(run.Fields),
		Sapphire:          s.Profile.Sapphire,
		DeathCount:        s.Profile.DeathCount,
	}
	if s.Run.InRun {
		d.SeedHex = seedHex(s.Run.Seed)
		if grid, ok := buildInventoryGrid(run); ok {
			d.Inventory = grid
			d.HasInventory = true
			d.ItemCount = grid.Items
		}
	}
	return d
}

func intField(d *savefile.Document, key string) int {
	f, ok := d.Get(key)
	if !ok {
		return 0
	}
	v, err := strconv.Atoi(f.Value)
	if err != nil {
		return 0
	}
	return v
}

func strField(d *savefile.Document, key string) string {
	f, ok := d.Get(key)
	if !ok {
		return ""
	}
	return f.Value
}

// liveVM builds the "now" panel's view from freshly parsed live documents.
func liveVM(slot string, profile, run *savefile.Document) LiveVM {
	s := summary.Extract(profile, run)
	vm := LiveVM{
		Slot:        slot,
		Available:   true,
		InRun:       s.Run.InRun,
		Stage:       lastStage(s.Run.Stages),
		Stages:      s.Run.Stages,
		Floor:       s.Run.FloorCount,
		Level:       s.Run.Player.Level,
		HP:          s.Run.Player.HP,
		MP:          s.Run.Player.MP,
		Gold:        s.Run.Player.Money,
		Seed:        s.Run.Seed,
		Ordinal:     s.Run.CurrentGame,
		PlayerName:  s.Profile.PlayerName,
		Sapphire:    s.Profile.Sapphire,
		DeathCount:  s.Profile.DeathCount,
		GameVersion: s.Profile.GameVersion,
		SaveVersion: s.Profile.SaveVersion,
		Multiplayer: s.Run.MultiplayerWarning,
	}
	if vm.InRun {
		vm.PlayTime = summary.FormatPlayTime(s.Run.PlayTimeSec)
	}
	return vm
}
