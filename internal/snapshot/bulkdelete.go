package snapshot

import (
	"fmt"
	"time"
)

// DeleteSelection describes which of a slot's snapshots a bulk delete
// covers.
//
// The zero value covers every snapshot in the slot. That is deliberate --
// it composes, so IDs and Before can each narrow independently -- but it
// makes "delete everything" the accidental outcome of forgetting to set a
// field, so Store.DeleteMany refuses a selection that names no constraint
// at all unless All is set. Say what you mean.
type DeleteSelection struct {
	// IDs, when non-empty, narrows the selection to exactly these
	// snapshots. An id that no longer exists in the slot is ignored
	// rather than failing the whole call, so a selection built from a
	// timeline the user has been looking at for a while still works
	// after a prune or a delete from another window.
	IDs []string

	// Before, when non-zero, narrows the selection to snapshots taken
	// strictly before it.
	Before time.Time

	// KeepPinned excludes pinned snapshots. They are reported in
	// DeleteReport.KeptPinned instead of being deleted.
	KeepPinned bool

	// All permits a selection with neither IDs nor Before, which covers
	// the whole slot. Without it such a selection is an error.
	All bool
}

// isConstrained reports whether sel narrows the slot at all.
func (sel DeleteSelection) isConstrained() bool {
	return len(sel.IDs) > 0 || !sel.Before.IsZero()
}

// DeleteReport is what a bulk delete removed, or -- from Preview -- what
// it would remove. Bytes counts the profile and run files only, matching
// TotalSize.
type DeleteReport struct {
	IDs        []string
	Count      int
	Bytes      int64
	KeptPinned int
}

// Preview reports what DeleteMany would remove for the same selection,
// without deleting anything, so the user can be shown the damage before
// agreeing to it. IDs come back newest first.
//
// A snapshot taken between Preview and DeleteMany is never silently
// swept up: an id selection is exact, and a Before selection only ever
// covers snapshots older than a fixed instant.
func (s *Store) Preview(slot string, sel DeleteSelection) (DeleteReport, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	res, err := s.matchLocked(slot, sel)
	if err != nil {
		return DeleteReport{}, fmt.Errorf("snapshot: Preview(%s): %w", slot, err)
	}
	return res.public(), nil
}

// DeleteMany permanently removes every snapshot sel covers and reports
// what it removed. Deletion is oldest first, so an interrupted run leaves
// the newest snapshots (the ones most likely to still matter) intact.
//
// Unlike Prune, this is the user asking directly: a pre-restore snapshot
// is not exempt, and neither is a pinned one unless sel.KeepPinned says
// so. Undo survives losing its target -- it falls back to scanning for
// the newest pre-restore snapshot (see Undo).
//
// On the first failure it stops and returns what it managed to delete
// along with the error, rather than pressing on through a store that is
// evidently not writable.
func (s *Store) DeleteMany(slot string, sel DeleteSelection) (DeleteReport, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !sel.isConstrained() && !sel.All {
		return DeleteReport{}, fmt.Errorf("snapshot: DeleteMany(%s): selection covers the whole slot; set All to mean that", slot)
	}

	matched, err := s.matchLocked(slot, sel)
	if err != nil {
		return DeleteReport{}, fmt.Errorf("snapshot: DeleteMany(%s): %w", slot, err)
	}

	done := DeleteReport{KeptPinned: matched.KeptPinned}
	// matched.IDs is newest first; walk it backwards to delete oldest first.
	for i := len(matched.IDs) - 1; i >= 0; i-- {
		id := matched.IDs[i]
		if err := s.delete(slot, id); err != nil {
			return done, fmt.Errorf("snapshot: DeleteMany(%s): %w", slot, err)
		}
		done.IDs = append(done.IDs, id)
		done.Count++
		done.Bytes += matched.bytesByID[id]
	}
	return done, nil
}

// matchLocked resolves sel against slot's snapshots. Caller holds s.mu.
func (s *Store) matchLocked(slot string, sel DeleteSelection) (matchResult, error) {
	metas, err := s.list(slot) // newest first
	if err != nil {
		return matchResult{}, err
	}

	var wanted map[string]bool
	if len(sel.IDs) > 0 {
		wanted = make(map[string]bool, len(sel.IDs))
		for _, id := range sel.IDs {
			wanted[id] = true
		}
	}

	res := matchResult{bytesByID: make(map[string]int64, len(metas))}
	for _, m := range metas {
		if wanted != nil && !wanted[m.ID] {
			continue
		}
		if !sel.Before.IsZero() && !m.TakenAt.Before(sel.Before) {
			continue
		}
		if m.Pinned && sel.KeepPinned {
			res.KeptPinned++
			continue
		}
		size := m.Profile.Bytes + m.Run.Bytes
		res.IDs = append(res.IDs, m.ID)
		res.Count++
		res.Bytes += size
		res.bytesByID[m.ID] = size
	}
	return res, nil
}

// matchResult is matchLocked's output: a DeleteReport plus the per-id
// sizes DeleteMany needs to total up only what it actually deleted.
type matchResult struct {
	IDs        []string
	Count      int
	Bytes      int64
	KeptPinned int
	bytesByID  map[string]int64
}

func (m matchResult) public() DeleteReport {
	return DeleteReport{IDs: m.IDs, Count: m.Count, Bytes: m.Bytes, KeptPinned: m.KeptPinned}
}
