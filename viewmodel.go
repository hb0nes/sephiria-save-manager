// View models the frontend consumes, plus the pure mapping from
// snapshot.Meta and summary.Summary into them. No disk I/O here.
package main

import (
	"fmt"
	"time"

	"github.com/b0nes/sephiria-save-manager/internal/snapshot"
	"github.com/b0nes/sephiria-save-manager/internal/summary"
)

// SnapshotVM is one snapshot as the timeline shows it: a moment in a run.
type SnapshotVM struct {
	ID        string `json:"id"`
	Slot      string `json:"slot"`
	TakenAt   string `json:"takenAt"`   // RFC3339
	TakenUnix int64  `json:"takenUnix"` // ms since epoch, for relative time
	Trigger   string `json:"trigger"`
	Label     string `json:"label"`
	Pinned    bool   `json:"pinned"`

	InRun       bool    `json:"inRun"`
	Stage       string  `json:"stage"` // most recent stage, "" in town
	Floor       int     `json:"floor"`
	Level       int     `json:"level"`
	HP          float64 `json:"hp"`
	MP          int     `json:"mp"`
	Gold        int     `json:"gold"`
	PlayTime    string  `json:"playTime"` // formatted, "" in town
	PlayTimeSec float64 `json:"playTimeSec"`
	Seed        int     `json:"seed"`
	Ordinal     int     `json:"ordinal"` // CurrentGame

	PlayerName  string `json:"playerName"`
	GameVersion string `json:"gameVersion"`
	SaveVersion int    `json:"saveVersion"`
	Multiplayer bool   `json:"multiplayer"`
	SizeBytes   int64  `json:"sizeBytes"`
}

// RunGroupVM is a consecutive stretch of snapshots that belong to the same
// run (same seed and run ordinal), or to time in town.
type RunGroupVM struct {
	Kind      string       `json:"kind"` // "run" | "town"
	Seed      int          `json:"seed"`
	Ordinal   int          `json:"ordinal"`
	Stages    []string     `json:"stages"` // chain from the newest snapshot in the group
	Snapshots []SnapshotVM `json:"snapshots"`
}

// TimelineVM is one slot's full snapshot history, grouped and newest first.
type TimelineVM struct {
	Slot       string       `json:"slot"`
	Runs       []RunGroupVM `json:"runs"`
	TotalCount int          `json:"totalCount"`
	TotalBytes int64        `json:"totalBytes"`
}

// LiveVM is the live save directory's current state: the "now" panel.
type LiveVM struct {
	Slot        string   `json:"slot"`
	Available   bool     `json:"available"` // false: file locked or unreadable right now
	Problem     string   `json:"problem"`   // human reason when Available is false
	InRun       bool     `json:"inRun"`
	Stage       string   `json:"stage"`
	Stages      []string `json:"stages"`
	Floor       int      `json:"floor"`
	Level       int      `json:"level"`
	HP          float64  `json:"hp"`
	MP          int      `json:"mp"`
	Gold        int      `json:"gold"`
	PlayTime    string   `json:"playTime"`
	Seed        int      `json:"seed"`
	Ordinal     int      `json:"ordinal"`
	PlayerName  string   `json:"playerName"`
	Sapphire    int      `json:"sapphire"`
	DeathCount  int      `json:"deathCount"`
	GameVersion string   `json:"gameVersion"`
	SaveVersion int      `json:"saveVersion"`
	Multiplayer bool     `json:"multiplayer"`
}

// SlotVM is one save slot the app can operate on.
type SlotVM struct {
	Name          string `json:"name"`
	ProfileExists bool   `json:"profileExists"`
	RunExists     bool   `json:"runExists"`
}

// HotkeyVM is one action's current binding for display and rebinding.
type HotkeyVM struct {
	Action  string `json:"action"` // "snapshot" | "restore_latest" | "undo" | "show"
	Label   string `json:"label"`
	Binding string `json:"binding"` // "Ctrl+F5", "" when unbound
}

// AppState is everything the frontend needs on arrival.
type AppState struct {
	SaveDir      string     `json:"saveDir"`
	SaveDirValid bool       `json:"saveDirValid"`
	SaveDirError string     `json:"saveDirError"`
	Slots        []SlotVM   `json:"slots"`
	ActiveSlot   string     `json:"activeSlot"`
	GameRunning  bool       `json:"gameRunning"`
	Theme        string     `json:"theme"`
	Hotkeys      []HotkeyVM `json:"hotkeys"`
	Version      string     `json:"version"`

	MaxSnapshots                 int  `json:"maxSnapshots"`
	ConfirmOnRestore             bool `json:"confirmOnRestore"`
	AllowRestoreWhileGameRunning bool `json:"allowRestoreWhileGameRunning"`
	SoundEnabled                 bool `json:"soundEnabled"`

	UndoAvailable     bool   `json:"undoAvailable"`
	IncompleteRestore string `json:"incompleteRestore"` // snapshot ID, "" when none

	// WizardSkipped is whether the user already dismissed the first-run
	// asset import wizard; the frontend uses this (together with
	// AssetsCatalog's Imported flag) to decide whether to show it again.
	WizardSkipped bool `json:"wizardSkipped"`
}

// ActionResult is the outcome of a snapshot, restore or undo triggered
// from the window. Status is "ok", "unchanged", "blocked" or "error";
// the frontend never has to parse Go error strings.
type ActionResult struct {
	Status   string      `json:"status"`
	Message  string      `json:"message"`
	Snapshot *SnapshotVM `json:"snapshot"`
}

func snapshotVM(m snapshot.Meta) SnapshotVM {
	s := m.Summary
	vm := SnapshotVM{
		ID:          m.ID,
		Slot:        m.Slot,
		TakenAt:     m.TakenAt.Format(time.RFC3339),
		TakenUnix:   m.TakenAt.UnixMilli(),
		Trigger:     string(m.Trigger),
		Label:       m.Label,
		Pinned:      m.Pinned,
		InRun:       s.Run.InRun,
		Stage:       lastStage(s.Run.Stages),
		Floor:       s.Run.FloorCount,
		Level:       s.Run.Player.Level,
		HP:          s.Run.Player.HP,
		MP:          s.Run.Player.MP,
		Gold:        s.Run.Player.Money,
		PlayTimeSec: s.Run.PlayTimeSec,
		Seed:        s.Run.Seed,
		Ordinal:     s.Run.CurrentGame,
		PlayerName:  s.Profile.PlayerName,
		GameVersion: m.GameVersion,
		SaveVersion: m.SaveVersion,
		Multiplayer: s.Run.MultiplayerWarning,
		SizeBytes:   m.Profile.Bytes + m.Run.Bytes,
	}
	if vm.InRun {
		vm.PlayTime = summary.FormatPlayTime(s.Run.PlayTimeSec)
	}
	return vm
}

func lastStage(stages []string) string {
	if len(stages) == 0 {
		return ""
	}
	return stages[len(stages)-1]
}

// groupTimeline groups a newest-first snapshot list into runs: consecutive
// in-run snapshots sharing seed and ordinal form one group, consecutive
// in-town snapshots form one "town" group.
func groupTimeline(slot string, metas []snapshot.Meta) TimelineVM {
	tl := TimelineVM{Slot: slot, Runs: []RunGroupVM{}}
	var cur *RunGroupVM
	for _, m := range metas {
		vm := snapshotVM(m)
		tl.TotalCount++
		tl.TotalBytes += vm.SizeBytes

		kind := "town"
		if vm.InRun {
			kind = "run"
		}
		sameGroup := cur != nil && cur.Kind == kind &&
			(kind == "town" || (cur.Seed == vm.Seed && cur.Ordinal == vm.Ordinal))
		if !sameGroup {
			tl.Runs = append(tl.Runs, RunGroupVM{
				Kind:    kind,
				Seed:    vm.Seed,
				Ordinal: vm.Ordinal,
				Stages:  stagesOf(m),
			})
			cur = &tl.Runs[len(tl.Runs)-1]
		}
		cur.Snapshots = append(cur.Snapshots, vm)
	}
	return tl
}

func stagesOf(m snapshot.Meta) []string {
	if !m.Summary.Run.InRun {
		return nil
	}
	out := make([]string, len(m.Summary.Run.Stages))
	copy(out, m.Summary.Run.Stages)
	return out
}

// seedHex renders a run seed the way players share them: uppercase hex of
// the unsigned 32-bit pattern.
func seedHex(seed int) string {
	return fmt.Sprintf("%08X", uint32(int32(seed)))
}

// BulkDeleteRequest is one bulk delete as the frontend asks for it, used
// both to preview and to commit. The two paths take the same request so
// what the user was shown is exactly what runs.
//
// IDs and OlderThanHours compose: with both set, only the named snapshots
// older than the cutoff go. With neither, the request covers the whole
// slot, which App.BulkDelete refuses unless All is set.
type BulkDeleteRequest struct {
	// IDs, when non-empty, restricts the delete to these snapshots.
	IDs []string `json:"ids"`

	// OlderThanHours, when above zero, restricts the delete to snapshots
	// taken more than that many hours ago. Hours rather than days so the
	// UI can offer "6 hours" alongside "30 days" without a second field.
	OlderThanHours int `json:"olderThanHours"`

	// KeepPinned spares pinned snapshots. The UI defaults it on for an
	// age sweep and off for an explicit selection, since naming a
	// snapshot is already the user overriding the pin.
	KeepPinned bool `json:"keepPinned"`

	// All is the explicit "yes, the entire slot" acknowledgement needed
	// when neither IDs nor OlderThanHours narrows anything.
	All bool `json:"all"`
}

// BulkDeleteVM is what a bulk delete removed, or what previewing one says
// it would remove.
type BulkDeleteVM struct {
	Count      int   `json:"count"`
	Bytes      int64 `json:"bytes"`
	KeptPinned int   `json:"keptPinned"`

	// Remaining is how many snapshots the slot holds after the delete.
	// On a preview it is what would be left.
	Remaining int `json:"remaining"`
}
