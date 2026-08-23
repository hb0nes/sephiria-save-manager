package snapshot

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// seedSnapshots takes n snapshots in slot SLOT1, alternating the run
// fixture so each Take produces a genuinely new snapshot rather than
// deduping against the previous one, and back-dates them one hour apart:
// ids[0] is the oldest, ids[n-1] the newest, and ids[i] was taken
// (n-1-i) hours before now.
func seedSnapshots(t *testing.T, store *Store, n int) (ids []string, now time.Time) {
	t.Helper()
	saveDir := newSaveDir(t, "profile_2220.sav", "run_midrun_504.sav")
	runFixtures := []string{"run_midrun_504.sav", "run_early_426.sav"}

	now = time.Now()
	for i := 0; i < n; i++ {
		rf := runFixtures[i%len(runFixtures)]
		if err := os.WriteFile(filepath.Join(saveDir, "SLOT1TMP.sav"), readFixture(t, rf), 0o644); err != nil {
			t.Fatalf("swapping SLOT1TMP.sav: %v", err)
		}
		m, err := store.Take(saveDir, "SLOT1", TriggerManual, "")
		if err != nil {
			t.Fatalf("Take %d: %v", i, err)
		}
		ids = append(ids, m.ID)
	}

	for i, id := range ids {
		age := time.Duration(n-1-i) * time.Hour
		takenAt := now.Add(-age)
		if err := store.updateMeta("SLOT1", id, func(m *Meta) { m.TakenAt = takenAt }); err != nil {
			t.Fatalf("back-dating %s: %v", id, err)
		}
	}
	return ids, now
}

func idSet(t *testing.T, store *Store) map[string]bool {
	t.Helper()
	list, err := store.List("SLOT1")
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	out := make(map[string]bool, len(list))
	for _, m := range list {
		out[m.ID] = true
	}
	return out
}

func TestDeleteManyByIDsRemovesExactlyThose(t *testing.T) {
	store, _ := newTestStore(t)
	ids, _ := seedSnapshots(t, store, 5)

	rep, err := store.DeleteMany("SLOT1", DeleteSelection{IDs: []string{ids[1], ids[3]}})
	if err != nil {
		t.Fatalf("DeleteMany: %v", err)
	}
	if rep.Count != 2 {
		t.Fatalf("deleted %d, want 2", rep.Count)
	}
	if rep.Bytes <= 0 {
		t.Fatalf("Bytes = %d, want the freed profile+run bytes", rep.Bytes)
	}

	left := idSet(t, store)
	if len(left) != 3 {
		t.Fatalf("%d snapshots left, want 3", len(left))
	}
	for _, gone := range []string{ids[1], ids[3]} {
		if left[gone] {
			t.Errorf("%s should have been deleted", gone)
		}
	}
	for _, kept := range []string{ids[0], ids[2], ids[4]} {
		if !left[kept] {
			t.Errorf("%s should have survived", kept)
		}
	}
}

func TestDeleteManyIgnoresUnknownIDs(t *testing.T) {
	store, _ := newTestStore(t)
	ids, _ := seedSnapshots(t, store, 3)

	// A selection built from a stale timeline: one real id, one that has
	// already been deleted elsewhere.
	rep, err := store.DeleteMany("SLOT1", DeleteSelection{IDs: []string{ids[0], "20200101-000000-dead"}})
	if err != nil {
		t.Fatalf("DeleteMany: %v", err)
	}
	if rep.Count != 1 {
		t.Fatalf("deleted %d, want 1", rep.Count)
	}
	if len(idSet(t, store)) != 2 {
		t.Fatalf("want 2 snapshots left")
	}
}

func TestDeleteManyBeforeRemovesOnlyOlder(t *testing.T) {
	store, _ := newTestStore(t)
	ids, now := seedSnapshots(t, store, 5)
	// ids[i] was taken (4-i) hours ago, so ids[0..1] are 4h and 3h old
	// and ids[2..4] are 2h, 1h and 0h old.
	cutoff := now.Add(-150 * time.Minute) // between ids[1] (3h) and ids[2] (2h)

	rep, err := store.DeleteMany("SLOT1", DeleteSelection{Before: cutoff})
	if err != nil {
		t.Fatalf("DeleteMany: %v", err)
	}
	if rep.Count != 2 {
		t.Fatalf("deleted %d, want 2 (the 4h and 3h old ones)", rep.Count)
	}

	left := idSet(t, store)
	for _, gone := range []string{ids[0], ids[1]} {
		if left[gone] {
			t.Errorf("%s is older than the cutoff and should be gone", gone)
		}
	}
	for _, kept := range []string{ids[2], ids[3], ids[4]} {
		if !left[kept] {
			t.Errorf("%s is newer than the cutoff and should have survived", kept)
		}
	}
}

func TestDeleteManyKeepPinnedSpares(t *testing.T) {
	store, _ := newTestStore(t)
	ids, now := seedSnapshots(t, store, 4)
	if err := store.Pin("SLOT1", ids[0], true); err != nil {
		t.Fatalf("Pin: %v", err)
	}

	// Everything is older than an instant in the future, so without
	// KeepPinned this selection would take all four.
	sel := DeleteSelection{Before: now.Add(time.Hour), KeepPinned: true}
	rep, err := store.DeleteMany("SLOT1", sel)
	if err != nil {
		t.Fatalf("DeleteMany: %v", err)
	}
	if rep.Count != 3 {
		t.Fatalf("deleted %d, want 3", rep.Count)
	}
	if rep.KeptPinned != 1 {
		t.Fatalf("KeptPinned = %d, want 1", rep.KeptPinned)
	}
	left := idSet(t, store)
	if len(left) != 1 || !left[ids[0]] {
		t.Fatalf("only the pinned snapshot should remain, got %v", left)
	}
}

func TestDeleteManyWithoutKeepPinnedDeletesPinned(t *testing.T) {
	store, _ := newTestStore(t)
	ids, _ := seedSnapshots(t, store, 3)
	if err := store.Pin("SLOT1", ids[0], true); err != nil {
		t.Fatalf("Pin: %v", err)
	}

	// An explicit selection is the user naming the snapshot; pinning does
	// not veto that, unlike Prune.
	rep, err := store.DeleteMany("SLOT1", DeleteSelection{IDs: []string{ids[0]}})
	if err != nil {
		t.Fatalf("DeleteMany: %v", err)
	}
	if rep.Count != 1 {
		t.Fatalf("deleted %d, want 1", rep.Count)
	}
	if idSet(t, store)[ids[0]] {
		t.Fatal("the pinned snapshot was explicitly selected and should be gone")
	}
}

func TestDeleteManyRefusesUnconstrainedSelection(t *testing.T) {
	store, _ := newTestStore(t)
	seedSnapshots(t, store, 3)

	if _, err := store.DeleteMany("SLOT1", DeleteSelection{}); err == nil {
		t.Fatal("an unconstrained selection must be refused without All")
	}
	if len(idSet(t, store)) != 3 {
		t.Fatal("a refused selection must not delete anything")
	}

	rep, err := store.DeleteMany("SLOT1", DeleteSelection{All: true})
	if err != nil {
		t.Fatalf("DeleteMany(All): %v", err)
	}
	if rep.Count != 3 {
		t.Fatalf("deleted %d, want 3", rep.Count)
	}
	if len(idSet(t, store)) != 0 {
		t.Fatal("All should have emptied the slot")
	}
}

func TestPreviewMatchesDeleteManyAndDeletesNothing(t *testing.T) {
	store, _ := newTestStore(t)
	ids, now := seedSnapshots(t, store, 5)
	if err := store.Pin("SLOT1", ids[0], true); err != nil {
		t.Fatalf("Pin: %v", err)
	}
	sel := DeleteSelection{Before: now.Add(-90 * time.Minute), KeepPinned: true}

	preview, err := store.Preview("SLOT1", sel)
	if err != nil {
		t.Fatalf("Preview: %v", err)
	}
	if len(idSet(t, store)) != 5 {
		t.Fatal("Preview must not delete anything")
	}

	done, err := store.DeleteMany("SLOT1", sel)
	if err != nil {
		t.Fatalf("DeleteMany: %v", err)
	}
	if done.Count != preview.Count {
		t.Errorf("Count: preview said %d, delete did %d", preview.Count, done.Count)
	}
	if done.Bytes != preview.Bytes {
		t.Errorf("Bytes: preview said %d, delete did %d", preview.Bytes, done.Bytes)
	}
	if done.KeptPinned != preview.KeptPinned {
		t.Errorf("KeptPinned: preview said %d, delete did %d", preview.KeptPinned, done.KeptPinned)
	}
}

func TestPreviewIDsAreNewestFirst(t *testing.T) {
	store, _ := newTestStore(t)
	ids, now := seedSnapshots(t, store, 4)

	rep, err := store.Preview("SLOT1", DeleteSelection{Before: now.Add(time.Hour)})
	if err != nil {
		t.Fatalf("Preview: %v", err)
	}
	if len(rep.IDs) != 4 {
		t.Fatalf("got %d ids, want 4", len(rep.IDs))
	}
	// ids is oldest first, so the preview should be its reverse.
	for i, got := range rep.IDs {
		want := ids[len(ids)-1-i]
		if got != want {
			t.Errorf("IDs[%d] = %s, want %s", i, got, want)
		}
	}
}

func TestDeleteManyEmptySelectionIsNoOp(t *testing.T) {
	store, _ := newTestStore(t)
	seedSnapshots(t, store, 3)

	// A constrained selection that happens to match nothing is fine; it
	// is only an unconstrained one that needs All.
	rep, err := store.DeleteMany("SLOT1", DeleteSelection{IDs: []string{"20200101-000000-dead"}})
	if err != nil {
		t.Fatalf("DeleteMany: %v", err)
	}
	if rep.Count != 0 {
		t.Fatalf("deleted %d, want 0", rep.Count)
	}
	if len(idSet(t, store)) != 3 {
		t.Fatal("nothing should have been deleted")
	}
}

func TestDeleteManySurvivesUndoTarget(t *testing.T) {
	store, _ := newTestStore(t)
	ids, now := seedSnapshots(t, store, 3)
	// Point undo at the oldest, then sweep it away by age. Undo falls back
	// to a trigger scan when its pointer is stale, so this must not error.
	if err := store.writeUndoPointer("SLOT1", ids[0]); err != nil {
		t.Fatalf("writeUndoPointer: %v", err)
	}

	if _, err := store.DeleteMany("SLOT1", DeleteSelection{Before: now.Add(-90 * time.Minute)}); err != nil {
		t.Fatalf("DeleteMany: %v", err)
	}
	if id, ok, err := store.readUndoPointer("SLOT1"); err != nil {
		t.Fatalf("readUndoPointer: %v", err)
	} else if ok && id == ids[0] {
		if _, err := store.Get("SLOT1", id); err == nil {
			t.Fatal("the undo target should be gone from disk")
		}
	}
}
