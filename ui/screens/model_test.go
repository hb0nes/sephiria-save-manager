package screens

import (
	"testing"
	"time"

	"github.com/b0nes/sephiria-save-manager/internal/snapshot"
	"github.com/b0nes/sephiria-save-manager/internal/summary"
)

func synthMeta(id string, takenAt time.Time, trigger snapshot.Trigger, inRun bool, floor, level int) snapshot.Meta {
	return snapshot.Meta{
		ID:      id,
		Slot:    "SLOT1",
		TakenAt: takenAt,
		Trigger: trigger,
		Summary: summary.Summary{
			Run: summary.RunSummary{
				InRun:       inRun,
				Stages:      []string{"Grassland"},
				FloorCount:  floor,
				PlayTimeSec: 1500,
				Player:      summary.PlayerSummary{Level: level, HP: 21.7510757},
			},
		},
	}
}

func TestSnapshotRows_RowCountAndCellText(t *testing.T) {
	base := mustTime(t, "2026-08-20T21:00:00")
	var r snapshotRows

	if got := r.rowCount(); got != 0 {
		t.Fatalf("rowCount on empty rows = %d, want 0", got)
	}

	metas := []snapshot.Meta{
		synthMeta("a", base.Add(-10*time.Minute), snapshot.TriggerManual, true, 46, 10),
		synthMeta("b", base, snapshot.TriggerManual, true, 46, 11),
		synthMeta("c", base.Add(-5*time.Minute), snapshot.TriggerHotkey, false, 0, 0),
	}
	r.setMetas(metas)

	if got := r.rowCount(); got != 3 {
		t.Fatalf("rowCount = %d, want 3", got)
	}

	// Newest first, always: "b" (base) is newest, then "c" (-5m), then "a"
	// (-10m), regardless of the input slice's order.
	wantOrder := []string{"b", "c", "a"}
	for i, wantID := range wantOrder {
		got, ok := r.metaAt(i)
		if !ok {
			t.Fatalf("metaAt(%d) not ok", i)
		}
		if got.ID != wantID {
			t.Errorf("row %d: ID = %q, want %q", i, got.ID, wantID)
		}
	}

	// Spot-check cellText for row 0 ("b": in run, floor 46, level 11) across
	// every column.
	if got := r.cellText(0, colTaken); got != formatClock(base) {
		t.Errorf("cellText(0, colTaken) = %q, want %q", got, formatClock(base))
	}
	if got := r.cellText(0, colLabel); got != placeholder {
		t.Errorf("cellText(0, colLabel) = %q, want placeholder (no label set)", got)
	}
	if got := r.cellText(0, colState); got != "● run" {
		t.Errorf("cellText(0, colState) = %q, want %q", got, "● run")
	}
	if got := r.cellText(0, colStage); got != "Grassland" {
		t.Errorf("cellText(0, colStage) = %q, want %q", got, "Grassland")
	}
	if got := r.cellText(0, colFloor); got != "46" {
		t.Errorf("cellText(0, colFloor) = %q, want %q", got, "46")
	}
	if got := r.cellText(0, colLevel); got != "11" {
		t.Errorf("cellText(0, colLevel) = %q, want %q", got, "11")
	}
	if got := r.cellText(0, colHP); got != "21.8" {
		t.Errorf("cellText(0, colHP) = %q, want %q", got, "21.8")
	}
	if got := r.cellText(0, colTime); got != "25m" {
		t.Errorf("cellText(0, colTime) = %q, want %q", got, "25m")
	}

	// Row 1 ("c") is a town snapshot -- every run-specific column shows the
	// placeholder, never a bogus zero value.
	if got := r.cellText(1, colState); got != "○ town" {
		t.Errorf("cellText(1, colState) = %q, want %q", got, "○ town")
	}
	if got := r.cellText(1, colFloor); got != placeholder {
		t.Errorf("cellText(1, colFloor) = %q, want placeholder", got)
	}
	if got := r.cellText(1, colLevel); got != placeholder {
		t.Errorf("cellText(1, colLevel) = %q, want placeholder", got)
	}
	if got := r.cellText(1, colHP); got != placeholder {
		t.Errorf("cellText(1, colHP) = %q, want placeholder", got)
	}
	if got := r.cellText(1, colTime); got != placeholder {
		t.Errorf("cellText(1, colTime) = %q, want placeholder", got)
	}
}

// TestSnapshotRows_TriggerLabels confirms automatic snapshots always show
// their trigger in the LABEL column, regardless of any Label they carry, so
// they're never mistaken for a deliberate checkpoint -- the editor spec's
// K2 section calls this out explicitly.
func TestSnapshotRows_TriggerLabels(t *testing.T) {
	var r snapshotRows
	r.setMetas([]snapshot.Meta{
		{ID: "a", TakenAt: time.Now(), Trigger: snapshot.TriggerPreRestore, Label: "ignored"},
		{ID: "b", TakenAt: time.Now().Add(-1 * time.Minute), Trigger: snapshot.TriggerPreEdit, Label: "ignored"},
		{ID: "c", TakenAt: time.Now().Add(-2 * time.Minute), Trigger: snapshot.TriggerManual, Label: "before Q fight"},
	})

	if got := r.cellText(0, colLabel); got != "auto · pre-restore" {
		t.Errorf("pre-restore row LABEL = %q, want %q", got, "auto · pre-restore")
	}
	if got := r.cellText(1, colLabel); got != "auto · pre-edit" {
		t.Errorf("pre-edit row LABEL = %q, want %q", got, "auto · pre-edit")
	}
	if got := r.cellText(2, colLabel); got != "before Q fight" {
		t.Errorf("manual row LABEL = %q, want the given label", got)
	}
}

func TestSnapshotRows_CellTextOutOfRange(t *testing.T) {
	var r snapshotRows
	r.setMetas([]snapshot.Meta{synthMeta("a", time.Now(), snapshot.TriggerManual, false, 0, 0)})

	if got := r.cellText(-1, colTaken); got != "" {
		t.Errorf("cellText(-1, ...) = %q, want empty string", got)
	}
	if got := r.cellText(5, colTaken); got != "" {
		t.Errorf("cellText(5, ...) = %q, want empty string", got)
	}
	if _, ok := r.metaAt(5); ok {
		t.Errorf("metaAt(5) ok = true, want false")
	}
}

func TestSnapshotRows_SetMetasCopiesInput(t *testing.T) {
	var r snapshotRows
	input := []snapshot.Meta{synthMeta("a", time.Now(), snapshot.TriggerManual, false, 0, 0)}
	r.setMetas(input)

	input[0].ID = "mutated"

	got, ok := r.metaAt(0)
	if !ok {
		t.Fatal("metaAt(0) not ok")
	}
	if got.ID != "a" {
		t.Errorf("rows retained a reference to caller's slice: ID = %q, want %q", got.ID, "a")
	}
}

func TestPickRestoreTarget(t *testing.T) {
	base := mustTime(t, "2026-08-20T21:00:00")
	metas := []snapshot.Meta{
		synthMeta("pre-restore-new", base, snapshot.TriggerPreRestore, true, 46, 11),
		synthMeta("manual", base.Add(-1*time.Minute), snapshot.TriggerManual, true, 46, 11),
		synthMeta("pre-restore-old", base.Add(-2*time.Minute), snapshot.TriggerPreRestore, true, 46, 10),
	}
	sortNewestFirst(metas)

	latest := pickRestoreTarget(metas, restoreKindLatest)
	if latest == nil || latest.ID != "manual" {
		t.Errorf("pickRestoreTarget(latest) = %+v, want ID \"manual\"", latest)
	}

	undo := pickRestoreTarget(metas, restoreKindUndo)
	if undo == nil || undo.ID != "pre-restore-new" {
		t.Errorf("pickRestoreTarget(undo) = %+v, want ID \"pre-restore-new\"", undo)
	}

	none := pickRestoreTarget(nil, restoreKindLatest)
	if none != nil {
		t.Errorf("pickRestoreTarget(nil) = %+v, want nil", none)
	}
}
