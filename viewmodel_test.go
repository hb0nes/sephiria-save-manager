package main

import (
	"testing"
	"time"

	"github.com/b0nes/sephiria-save-manager/internal/snapshot"
	"github.com/b0nes/sephiria-save-manager/internal/summary"
)

func runMeta(id string, seed, ordinal int, stage string, takenAt time.Time) snapshot.Meta {
	return snapshot.Meta{
		ID: id, Slot: "SLOT1", TakenAt: takenAt, Trigger: snapshot.TriggerHotkey,
		Summary: summary.Summary{
			Run: summary.RunSummary{
				InRun: true, Seed: seed, CurrentGame: ordinal,
				Stages: []string{"Rabbittown", stage}, FloorCount: 12,
				PlayTimeSec: 90, Player: summary.PlayerSummary{Level: 4, HP: 20.5, MP: 30, Money: 500},
			},
		},
	}
}

func townMeta(id string, takenAt time.Time) snapshot.Meta {
	return snapshot.Meta{
		ID: id, Slot: "SLOT1", TakenAt: takenAt, Trigger: snapshot.TriggerManual,
		Summary: summary.Summary{Run: summary.RunSummary{InRun: false}},
	}
}

func TestGroupTimelineSplitsRunsAndTown(t *testing.T) {
	base := time.Date(2026, 8, 20, 21, 0, 0, 0, time.UTC)
	metas := []snapshot.Meta{
		runMeta("s6", 42, 3, "Moleland", base.Add(5*time.Minute)),
		runMeta("s5", 42, 3, "Moleland", base.Add(4*time.Minute)),
		townMeta("s4", base.Add(3*time.Minute)),
		townMeta("s3", base.Add(2*time.Minute)),
		runMeta("s2", 7, 2, "Cavern", base.Add(time.Minute)),
		runMeta("s1", 42, 1, "Cavern", base),
	}
	tl := groupTimeline("SLOT1", metas)

	if got, want := len(tl.Runs), 4; got != want {
		t.Fatalf("groups = %d, want %d", got, want)
	}
	if tl.Runs[0].Kind != "run" || len(tl.Runs[0].Snapshots) != 2 {
		t.Errorf("group 0 = %s x%d, want run x2", tl.Runs[0].Kind, len(tl.Runs[0].Snapshots))
	}
	if tl.Runs[1].Kind != "town" || len(tl.Runs[1].Snapshots) != 2 {
		t.Errorf("group 1 = %s x%d, want town x2", tl.Runs[1].Kind, len(tl.Runs[1].Snapshots))
	}
	// Same seed as group 0 but a different ordinal: must not merge.
	if tl.Runs[3].Kind != "run" || tl.Runs[3].Ordinal != 1 {
		t.Errorf("group 3 = %s ordinal %d, want run ordinal 1", tl.Runs[3].Kind, tl.Runs[3].Ordinal)
	}
	if tl.TotalCount != 6 {
		t.Errorf("TotalCount = %d, want 6", tl.TotalCount)
	}
}

func TestGroupTimelineSeedChangeSplitsGroups(t *testing.T) {
	base := time.Now()
	metas := []snapshot.Meta{
		runMeta("b", 2, 5, "Moleland", base.Add(time.Minute)),
		runMeta("a", 1, 5, "Moleland", base),
	}
	tl := groupTimeline("SLOT1", metas)
	if len(tl.Runs) != 2 {
		t.Fatalf("groups = %d, want 2 (seed change must split)", len(tl.Runs))
	}
}

func TestSnapshotVMInRun(t *testing.T) {
	at := time.Date(2026, 8, 20, 21, 47, 4, 0, time.Local)
	vm := snapshotVM(runMeta("x", -211524131, 30, "Moleland", at))
	if !vm.InRun || vm.Stage != "Moleland" || vm.Floor != 12 || vm.Level != 4 {
		t.Errorf("vm = %+v", vm)
	}
	if vm.PlayTime == "" {
		t.Error("in-run snapshot must have a formatted play time")
	}
	if vm.TakenUnix != at.UnixMilli() {
		t.Errorf("TakenUnix = %d, want %d", vm.TakenUnix, at.UnixMilli())
	}
}

func TestSnapshotVMTown(t *testing.T) {
	vm := snapshotVM(townMeta("x", time.Now()))
	if vm.InRun || vm.Stage != "" || vm.PlayTime != "" {
		t.Errorf("town vm = %+v", vm)
	}
}

func TestSeedHex(t *testing.T) {
	if got := seedHex(-211524131); got != "F36465DD" {
		t.Errorf("seedHex(-211524131) = %s, want F36465DD", got)
	}
	if got := seedHex(1); got != "00000001" {
		t.Errorf("seedHex(1) = %s, want 00000001", got)
	}
}
