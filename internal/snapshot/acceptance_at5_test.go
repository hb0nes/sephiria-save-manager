package snapshot

import (
	"errors"
	"testing"

	"github.com/b0nes/sephiria-save-manager/internal/savefile"
)

// TestAT5TownStubSnapshotRestoreSnapshotIdentical is acceptance test AT-5:
// snapshot a town-stub save (no run in progress), restore it, snapshot
// again -- both snapshots must be byte-identical and Summary.Run.InRun
// must be false in both. This closes the one gap left by the Phase D/E
// unit suites, which each cover Take/Restore in isolation (against the
// mid-run fixture) but never compose the full town-stub round trip AT-5
// asks for specifically.
func TestAT5TownStubSnapshotRestoreSnapshotIdentical(t *testing.T) {
	store, _ := newTestStore(t)
	saveDir := newSaveDir(t, "profile_2220.sav", "run_town_stub.sav")

	first, err := store.Take(saveDir, "SLOT1", TriggerManual, "")
	if err != nil {
		t.Fatalf("first Take (town stub): %v", err)
	}
	if first.Summary.Run.InRun {
		t.Errorf("first snapshot: Summary.Run.InRun = true, want false (town stub has no RunStarted field)")
	}
	firstProfilePath, firstRunPath := store.Paths("SLOT1", first.ID)
	firstProfileBytes := mustReadFile(t, firstProfilePath)
	firstRunBytes := mustReadFile(t, firstRunPath)

	if err := store.Restore(saveDir, "SLOT1", first.ID, RestoreOptions{}); err != nil {
		t.Fatalf("Restore: %v", err)
	}

	// saveDir must now hold exactly the town-stub pair, byte-identical to
	// the source fixtures.
	assertBytesEqual(t, "SLOT1.sav after restoring the town stub", readSaveDirFile(t, saveDir, "SLOT1.sav"), readFixture(t, "profile_2220.sav"))
	assertBytesEqual(t, "SLOT1TMP.sav after restoring the town stub", readSaveDirFile(t, saveDir, "SLOT1TMP.sav"), readFixture(t, "run_town_stub.sav"))

	// Snapshot again. Nothing changed since the restore reproduced exactly
	// what was already there, so this is expected to dedupe (ErrNoChange)
	// rather than mint a distinct snapshot -- Take's documented contract is
	// that it still returns a non-nil Meta in that case (the existing
	// snapshot, TakenAt bumped), which is exactly "both identical": it's
	// literally the same stored bytes.
	second, err := store.Take(saveDir, "SLOT1", TriggerManual, "")
	if err != nil && !errors.Is(err, ErrNoChange) {
		t.Fatalf("second Take (after restore): %v", err)
	}
	if second == nil {
		t.Fatalf("second Take (after restore): meta = nil")
	}
	if second.Summary.Run.InRun {
		t.Errorf("second snapshot: Summary.Run.InRun = true, want false (town stub)")
	}

	secondProfilePath, secondRunPath := store.Paths("SLOT1", second.ID)
	assertBytesEqual(t, "stored profile: first vs second snapshot", mustReadFile(t, secondProfilePath), firstProfileBytes)
	assertBytesEqual(t, "stored run file: first vs second snapshot", mustReadFile(t, secondRunPath), firstRunBytes)

	// Belt and braces: decode the town stub straight from the fixture and
	// confirm InRun is false independent of the snapshot pipeline, so this
	// test doesn't just re-assert what summary.Extract already promises.
	doc, err := savefile.Load(fixturePath("run_town_stub.sav"), savefile.DefaultKey())
	if err != nil {
		t.Fatalf("loading run_town_stub.sav directly: %v", err)
	}
	if doc.Has("RunStarted") {
		t.Errorf("run_town_stub.sav unexpectedly has a RunStarted field; AT-5's premise (town stub = no run) does not hold")
	}
}
