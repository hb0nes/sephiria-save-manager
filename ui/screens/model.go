package screens

import (
	"sort"

	"github.com/b0nes/sephiria-save-manager/internal/snapshot"
)

// Snapshots table column indexes, in display order: Taken · Label · State ·
// Stage · Floor · Lv · HP · Time (the build spec's Phase G spec).
const (
	colTaken = iota
	colLabel
	colState
	colStage
	colFloor
	colLevel
	colHP
	colTime
	colCount
)

// snapshotRows is the Snapshots table's row source: a plain, always
// newest-first slice of snapshot.Meta, plus a pure function turning (row,
// col) into the display string components.Table lays out.
//
// This implements no interface: components.Table takes a RowCount int and a
// CellText func directly (see ui/components/table.go's TableSpec), and only
// visible rows ever have CellText called, so there is nothing more to
// satisfy for virtualization.
type snapshotRows struct {
	metas []snapshot.Meta
}

// setMetas replaces the rows' contents with a copy of metas, sorted
// newest-first. The input slice is not retained or mutated.
func (r *snapshotRows) setMetas(metas []snapshot.Meta) {
	sorted := make([]snapshot.Meta, len(metas))
	copy(sorted, metas)
	sortNewestFirst(sorted)
	r.metas = sorted
}

// rowCount is components.TableSpec.RowCount for this row source.
func (r *snapshotRows) rowCount() int {
	return len(r.metas)
}

// metaAt returns the snapshot backing row, and whether row was in range.
func (r *snapshotRows) metaAt(row int) (snapshot.Meta, bool) {
	if row < 0 || row >= len(r.metas) {
		return snapshot.Meta{}, false
	}
	return r.metas[row], true
}

// cellText is components.TableSpec.CellText for this row source: it
// returns the already-formatted display string for row/col (see format.go),
// including an empty placeholder for an out-of-range row/col so a stale row
// index (e.g. one captured just before a filter shrinks the row count)
// never panics.
func (r *snapshotRows) cellText(row, col int) string {
	m, ok := r.metaAt(row)
	if !ok {
		return ""
	}
	run := m.Summary.Run

	switch col {
	case colTaken:
		return formatClock(m.TakenAt)
	case colLabel:
		return formatLabel(m)
	case colState:
		return formatState(run.InRun)
	case colStage:
		return formatStage(run.Stages)
	case colFloor:
		return formatFloor(run.InRun, run.FloorCount)
	case colLevel:
		return formatLevel(run.InRun, run.Player.Level)
	case colHP:
		return formatHP(run.InRun, run.Player.HP)
	case colTime:
		return formatRunTime(run.InRun, run.PlayTimeSec)
	default:
		return ""
	}
}

// sortNewestFirst sorts metas in place, newest TakenAt first, breaking ties
// by ID (which embeds a timestamp) so the order is deterministic even when
// two snapshots share a TakenAt value. Mirrors internal/snapshot's own
// unexported sortNewestFirst, duplicated here rather than exported from
// that package for this UI-only sort.
func sortNewestFirst(metas []snapshot.Meta) {
	sort.Slice(metas, func(i, j int) bool {
		if !metas[i].TakenAt.Equal(metas[j].TakenAt) {
			return metas[i].TakenAt.After(metas[j].TakenAt)
		}
		return metas[i].ID > metas[j].ID
	})
}

// restoreKind selects which snapshot pickRestoreTarget (and the Restore
// latest / Undo actions) act on.
type restoreKind int

const (
	restoreKindLatest restoreKind = iota
	restoreKindUndo
)

// pickRestoreTarget finds, in metas (as returned by Store.List, newest
// first), the snapshot that store.RestoreLatest (kind == restoreKindLatest)
// or store.Undo (kind == restoreKindUndo) would act on: the newest
// non-pre-restore snapshot, or the newest pre-restore snapshot,
// respectively. Returns nil if there is none.
func pickRestoreTarget(metas []snapshot.Meta, kind restoreKind) *snapshot.Meta {
	for i := range metas {
		switch kind {
		case restoreKindLatest:
			if metas[i].Trigger != snapshot.TriggerPreRestore {
				return &metas[i]
			}
		case restoreKindUndo:
			if metas[i].Trigger == snapshot.TriggerPreRestore {
				return &metas[i]
			}
		}
	}
	return nil
}
