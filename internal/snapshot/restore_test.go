package snapshot

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/b0nes/sephiria-save-manager/internal/savefile"
)

// --- small local helpers (restore.go's own; store_test.go's
// fixturePath/readFixture/newSaveDir/newTestStore are reused directly,
// same package) ---

// readSaveDirFile reads one file out of a fake save directory built by
// newSaveDir, failing the test on error.
func readSaveDirFile(t *testing.T, saveDir, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(saveDir, name))
	if err != nil {
		t.Fatalf("reading %s: %v", name, err)
	}
	return data
}

// writeSaveDirFile overwrites one file in a fake save directory with a
// fixture's bytes, failing the test on error.
func writeSaveDirFile(t *testing.T, saveDir, name, fixture string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(saveDir, name), readFixture(t, fixture), 0o644); err != nil {
		t.Fatalf("writing %s: %v", name, err)
	}
}

// assertBytesEqual fails the test with a descriptive message if got != want.
func assertBytesEqual(t *testing.T, what string, got, want []byte) {
	t.Helper()
	if !bytes.Equal(got, want) {
		t.Errorf("%s: bytes differ (got %d bytes, want %d bytes)", what, len(got), len(want))
	}
}

// stubSephiriaRunning swaps sephiriaRunning for the duration of the test,
// restoring the original (winproc.SephiriaRunning) on cleanup -- so the
// game-running interlock is deterministic in tests instead of depending on
// whether Sephiria.exe happens to be running on the machine executing
// `go test`.
func stubSephiriaRunning(t *testing.T, running bool) {
	t.Helper()
	orig := sephiriaRunning
	sephiriaRunning = func() (bool, error) { return running, nil }
	t.Cleanup(func() { sephiriaRunning = orig })
}

// stubMoveFileFailOnCall swaps moveFile for the duration of the test with
// a version that fails on the failOnCall'th invocation (1-indexed) and
// otherwise behaves exactly like the real platformMoveFile. This is how
// AT-9 (a failure between the atomic pair write's two moves) is exercised
// deterministically, without needing a real filesystem fault.
func stubMoveFileFailOnCall(t *testing.T, failOnCall int) {
	t.Helper()
	orig := moveFile
	calls := 0
	moveFile = func(src, dst string) error {
		calls++
		if calls == failOnCall {
			return errors.New("simulated move failure (test double)")
		}
		return platformMoveFile(src, dst)
	}
	t.Cleanup(func() { moveFile = orig })
}

// --- happy path ---

func TestRestoreHappyPathRestoresBothFilesByteIdentical(t *testing.T) {
	store, _ := newTestStore(t)
	saveDir := newSaveDir(t, "profile_2220.sav", "run_midrun_504.sav")

	target, err := store.Take(saveDir, "SLOT1", TriggerManual, "")
	if err != nil {
		t.Fatalf("Take (target): %v", err)
	}

	// Simulate further play: the run file changes, the profile doesn't.
	writeSaveDirFile(t, saveDir, "SLOT1TMP.sav", "run_early_426.sav")

	if err := store.Restore(saveDir, "SLOT1", target.ID, RestoreOptions{}); err != nil {
		t.Fatalf("Restore: %v", err)
	}

	assertBytesEqual(t, "restored SLOT1.sav",
		readSaveDirFile(t, saveDir, "SLOT1.sav"), readFixture(t, "profile_2220.sav"))
	assertBytesEqual(t, "restored SLOT1TMP.sav",
		readSaveDirFile(t, saveDir, "SLOT1TMP.sav"), readFixture(t, "run_midrun_504.sav"))
}

// TestRestoreCreatesPreRestoreSnapshotAndUndoReturnsToIt covers both "a
// pre-restore snapshot is created by the restore" and "Undo returns the
// save directory to the pre-restore state" in one round trip.
func TestRestoreCreatesPreRestoreSnapshotAndUndoReturnsToIt(t *testing.T) {
	store, _ := newTestStore(t)
	saveDir := newSaveDir(t, "profile_2220.sav", "run_midrun_504.sav")

	target, err := store.Take(saveDir, "SLOT1", TriggerManual, "")
	if err != nil {
		t.Fatalf("Take (target): %v", err)
	}

	// The state in saveDir right before the restore -- this is what a
	// pre-restore snapshot must capture, and what Undo must bring saveDir
	// back to.
	writeSaveDirFile(t, saveDir, "SLOT1TMP.sav", "run_early_426.sav")
	preRestoreProfile := readSaveDirFile(t, saveDir, "SLOT1.sav")
	preRestoreRun := readSaveDirFile(t, saveDir, "SLOT1TMP.sav")

	if err := store.Restore(saveDir, "SLOT1", target.ID, RestoreOptions{}); err != nil {
		t.Fatalf("Restore: %v", err)
	}

	list, err := store.List("SLOT1")
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	var preRestoreMeta *Meta
	for i := range list {
		if list[i].Trigger == TriggerPreRestore {
			preRestoreMeta = &list[i]
			break
		}
	}
	if preRestoreMeta == nil {
		t.Fatalf("List after Restore: no pre-restore snapshot found among %d entries", len(list))
	}
	profilePath, runPath := store.Paths("SLOT1", preRestoreMeta.ID)
	assertBytesEqual(t, "pre-restore snapshot's stored profile", mustReadFile(t, profilePath), preRestoreProfile)
	assertBytesEqual(t, "pre-restore snapshot's stored run file", mustReadFile(t, runPath), preRestoreRun)

	// Sanity: the restore itself did apply the target.
	assertBytesEqual(t, "SLOT1TMP.sav after Restore", readSaveDirFile(t, saveDir, "SLOT1TMP.sav"), readFixture(t, "run_midrun_504.sav"))

	if err := store.Undo(saveDir, "SLOT1", RestoreOptions{}); err != nil {
		t.Fatalf("Undo: %v", err)
	}

	assertBytesEqual(t, "SLOT1.sav after Undo", readSaveDirFile(t, saveDir, "SLOT1.sav"), preRestoreProfile)
	assertBytesEqual(t, "SLOT1TMP.sav after Undo", readSaveDirFile(t, saveDir, "SLOT1TMP.sav"), preRestoreRun)
}

func mustReadFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	return data
}

// TestUndoAfterDedupedPreRestoreRestoresTheDedupedSnapshot is F2: take a
// snapshot (state A), change the save and take another one manually (state
// B, now the newest), then restore A. saveDir's current bytes already
// match state B, so the pre-restore Take inside Restore dedupes into it
// instead of minting a fresh "pre-restore" snapshot. Undo must still
// return to state B, not report "no pre-restore snapshot" or restore
// something else.
func TestUndoAfterDedupedPreRestoreRestoresTheDedupedSnapshot(t *testing.T) {
	store, _ := newTestStore(t)
	saveDir := newSaveDir(t, "profile_2220.sav", "run_midrun_504.sav")

	stateA, err := store.Take(saveDir, "SLOT1", TriggerManual, "")
	if err != nil {
		t.Fatalf("Take (state A): %v", err)
	}

	writeSaveDirFile(t, saveDir, "SLOT1TMP.sav", "run_early_426.sav")
	stateB, err := store.Take(saveDir, "SLOT1", TriggerManual, "")
	if err != nil {
		t.Fatalf("Take (state B): %v", err)
	}
	stateBProfilePath, stateBRunPath := store.Paths("SLOT1", stateB.ID)
	stateBProfile := mustReadFile(t, stateBProfilePath)
	stateBRun := mustReadFile(t, stateBRunPath)

	if err := store.Restore(saveDir, "SLOT1", stateA.ID, RestoreOptions{}); err != nil {
		t.Fatalf("Restore(A): %v", err)
	}
	assertBytesEqual(t, "SLOT1TMP.sav after restoring A",
		readSaveDirFile(t, saveDir, "SLOT1TMP.sav"), readFixture(t, "run_midrun_504.sav"))

	if err := store.Undo(saveDir, "SLOT1", RestoreOptions{}); err != nil {
		t.Fatalf("Undo: %v", err)
	}

	assertBytesEqual(t, "SLOT1.sav after Undo", readSaveDirFile(t, saveDir, "SLOT1.sav"), stateBProfile)
	assertBytesEqual(t, "SLOT1TMP.sav after Undo", readSaveDirFile(t, saveDir, "SLOT1TMP.sav"), stateBRun)
}

// --- refusals ---

func TestRestoreRefusesOnHashMismatch(t *testing.T) {
	store, _ := newTestStore(t)
	saveDir := newSaveDir(t, "profile_2220.sav", "run_midrun_504.sav")

	target, err := store.Take(saveDir, "SLOT1", TriggerManual, "")
	if err != nil {
		t.Fatalf("Take: %v", err)
	}

	// Corrupt the stored profile file directly, without touching
	// meta.json's recorded hash -- simulating on-disk corruption after
	// Take completed.
	profilePath, _ := store.Paths("SLOT1", target.ID)
	corrupted := mustReadFile(t, profilePath)
	corrupted[0] ^= 0xFF
	if err := os.WriteFile(profilePath, corrupted, 0o644); err != nil {
		t.Fatalf("corrupting stored profile: %v", err)
	}

	profileBefore := readSaveDirFile(t, saveDir, "SLOT1.sav")
	runBefore := readSaveDirFile(t, saveDir, "SLOT1TMP.sav")

	err = store.Restore(saveDir, "SLOT1", target.ID, RestoreOptions{})
	if err == nil {
		t.Fatalf("Restore(corrupted snapshot): expected error, got nil")
	}
	var mismatch *ErrHashMismatch
	if !errors.As(err, &mismatch) {
		t.Fatalf("Restore(corrupted snapshot): error = %v, want *ErrHashMismatch", err)
	}
	if mismatch.FileName != "SLOT1.sav" {
		t.Errorf("ErrHashMismatch.FileName = %q, want %q", mismatch.FileName, "SLOT1.sav")
	}

	assertBytesEqual(t, "SLOT1.sav after refused restore", readSaveDirFile(t, saveDir, "SLOT1.sav"), profileBefore)
	assertBytesEqual(t, "SLOT1TMP.sav after refused restore", readSaveDirFile(t, saveDir, "SLOT1TMP.sav"), runBefore)
}

func TestRestoreAbortsWhenPreRestoreSnapshotCannotBeWritten(t *testing.T) {
	root := t.TempDir()
	// Make the store root a regular FILE, not a directory, so Take's
	// os.MkdirAll (and even its dedupe os.ReadDir) fails deterministically
	// on every platform -- avoids relying on OS permission semantics that
	// may not apply to the account running the test (e.g. an admin on
	// Windows can often write through read-only ACLs).
	blockedRoot := filepath.Join(root, "blocked-root")
	if err := os.WriteFile(blockedRoot, []byte("not a directory"), 0o644); err != nil {
		t.Fatalf("creating blocked root: %v", err)
	}
	store := NewStore(blockedRoot, savefile.DefaultKey())
	saveDir := newSaveDir(t, "profile_2220.sav", "run_midrun_504.sav")

	profileBefore := readSaveDirFile(t, saveDir, "SLOT1.sav")
	runBefore := readSaveDirFile(t, saveDir, "SLOT1TMP.sav")

	err := store.Restore(saveDir, "SLOT1", "irrelevant-id", RestoreOptions{})
	if err == nil {
		t.Fatalf("Restore with an unwritable store root: expected error, got nil")
	}

	assertBytesEqual(t, "SLOT1.sav after aborted restore", readSaveDirFile(t, saveDir, "SLOT1.sav"), profileBefore)
	assertBytesEqual(t, "SLOT1TMP.sav after aborted restore", readSaveDirFile(t, saveDir, "SLOT1TMP.sav"), runBefore)
}

// --- AT-9: rollback on a failure between the two moves ---

func TestRestoreAT9RollsBackProfileWhenSecondMoveFails(t *testing.T) {
	store, _ := newTestStore(t)
	saveDir := newSaveDir(t, "profile_2220.sav", "run_midrun_504.sav")

	target, err := store.Take(saveDir, "SLOT1", TriggerManual, "")
	if err != nil {
		t.Fatalf("Take (target): %v", err)
	}

	// Change both files so the restore actually has work to do, and
	// capture this as the state the rollback must return saveDir to.
	writeSaveDirFile(t, saveDir, "SLOT1.sav", "profile_2218.sav")
	writeSaveDirFile(t, saveDir, "SLOT1TMP.sav", "run_early_426.sav")
	preRestoreProfile := readSaveDirFile(t, saveDir, "SLOT1.sav")
	preRestoreRun := readSaveDirFile(t, saveDir, "SLOT1TMP.sav")

	// Fail on the 2nd moveFile call: atomicPairWrite calls moveFile once
	// for the profile (call 1, succeeds) and once for the run file (call
	// 2, fails here) -- exactly "a failure between the two moves". The
	// rollback path's own move (call 3) is left to succeed.
	stubMoveFileFailOnCall(t, 2)

	err = store.Restore(saveDir, "SLOT1", target.ID, RestoreOptions{})
	if err == nil {
		t.Fatalf("Restore: expected error from the simulated AT-9 failure, got nil")
	}

	// The profile file must have been rolled back to its pre-restore
	// bytes (NOT left as the target snapshot's profile, and NOT the
	// pre-restore run file's now-mismatched partner).
	assertBytesEqual(t, "SLOT1.sav after AT-9 rollback", readSaveDirFile(t, saveDir, "SLOT1.sav"), preRestoreProfile)
	// The run file's move never happened at all, so it must be untouched.
	assertBytesEqual(t, "SLOT1TMP.sav after AT-9 rollback", readSaveDirFile(t, saveDir, "SLOT1TMP.sav"), preRestoreRun)

	assertNoLeftoverTmpFiles(t, saveDir)

	// F5: the rollback fully restored saveDir to a coherent pair, so the
	// restore journal must be cleared -- no incomplete restore to detect.
	if _, ok, err := store.IncompleteRestore("SLOT1"); err != nil || ok {
		t.Errorf("IncompleteRestore after a successful rollback = (ok=%v, err=%v), want (false, nil)", ok, err)
	}
}

func TestRestoreAT9ReportsBothFailuresWhenRollbackAlsoFails(t *testing.T) {
	store, _ := newTestStore(t)
	saveDir := newSaveDir(t, "profile_2220.sav", "run_midrun_504.sav")

	target, err := store.Take(saveDir, "SLOT1", TriggerManual, "")
	if err != nil {
		t.Fatalf("Take (target): %v", err)
	}
	writeSaveDirFile(t, saveDir, "SLOT1TMP.sav", "run_early_426.sav")

	// Fail both the run file's move (call 2) and the rollback's move
	// (call 3): the error must say so, and must not claim the save
	// directory was returned to a consistent state.
	orig := moveFile
	calls := 0
	moveFile = func(src, dst string) error {
		calls++
		if calls >= 2 {
			return errors.New("simulated move failure (test double)")
		}
		return platformMoveFile(src, dst)
	}
	t.Cleanup(func() { moveFile = orig })

	err = store.Restore(saveDir, "SLOT1", target.ID, RestoreOptions{})
	if err == nil {
		t.Fatalf("Restore: expected error, got nil")
	}
	if !strings.Contains(err.Error(), "INCONSISTENT") {
		t.Errorf("Restore error = %q, want it to warn the save directory is INCONSISTENT", err.Error())
	}

	assertNoLeftoverTmpFiles(t, saveDir)

	// F5: the save directory really is inconsistent now, and nothing ran to
	// completion to clear the journal -- IncompleteRestore must say so,
	// naming the pre-restore snapshot atomicPairWrite journaled right
	// before its two moves.
	id, ok, ierr := store.IncompleteRestore("SLOT1")
	if ierr != nil {
		t.Fatalf("IncompleteRestore: %v", ierr)
	}
	if !ok {
		t.Fatalf("IncompleteRestore after AT-9's rollback-also-fails case: ok = false, want true (a crash here would be invisible)")
	}
	list, err := store.List("SLOT1")
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	var wantPreRestoreID string
	for _, m := range list {
		if m.Trigger == TriggerPreRestore {
			wantPreRestoreID = m.ID
			break
		}
	}
	if wantPreRestoreID == "" {
		t.Fatalf("no pre-restore snapshot found in the store to compare against")
	}
	if id != wantPreRestoreID {
		t.Errorf("IncompleteRestore snapshot ID = %q, want %q (the pre-restore snapshot)", id, wantPreRestoreID)
	}
}

// assertNoLeftoverTmpFiles fails the test if any .tmp-{pid} file (from the
// atomic pair write) survives in saveDir.
func assertNoLeftoverTmpFiles(t *testing.T, saveDir string) {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(saveDir, "*.tmp-*"))
	if err != nil {
		t.Fatalf("globbing for leftover tmp files: %v", err)
	}
	if len(matches) != 0 {
		t.Errorf("leftover .tmp-{pid} files after restore: %v", matches)
	}
}

// --- game-running interlock ---

func TestRestoreInterlockRefusesWhenRunningWithoutForce(t *testing.T) {
	store, _ := newTestStore(t)
	saveDir := newSaveDir(t, "profile_2220.sav", "run_midrun_504.sav")

	target, err := store.Take(saveDir, "SLOT1", TriggerManual, "")
	if err != nil {
		t.Fatalf("Take: %v", err)
	}
	writeSaveDirFile(t, saveDir, "SLOT1TMP.sav", "run_early_426.sav")
	profileBefore := readSaveDirFile(t, saveDir, "SLOT1.sav")
	runBefore := readSaveDirFile(t, saveDir, "SLOT1TMP.sav")

	stubSephiriaRunning(t, true)

	err = store.Restore(saveDir, "SLOT1", target.ID, RestoreOptions{Force: false})
	var gameRunning *ErrGameRunning
	if !errors.As(err, &gameRunning) {
		t.Fatalf("Restore while running, Force=false: error = %v, want *ErrGameRunning", err)
	}
	if gameRunning.Slot != "SLOT1" {
		t.Errorf("ErrGameRunning.Slot = %q, want %q", gameRunning.Slot, "SLOT1")
	}

	assertBytesEqual(t, "SLOT1.sav after refused restore", readSaveDirFile(t, saveDir, "SLOT1.sav"), profileBefore)
	assertBytesEqual(t, "SLOT1TMP.sav after refused restore", readSaveDirFile(t, saveDir, "SLOT1TMP.sav"), runBefore)

	// Zero side effects at all: no pre-restore snapshot should have been
	// created in the store either.
	list, err := store.List("SLOT1")
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) != 1 {
		t.Errorf("List after refused restore = %d snapshots, want 1 (no pre-restore snapshot created)", len(list))
	}
}

func TestRestoreInterlockProceedsWhenRunningWithForce(t *testing.T) {
	store, _ := newTestStore(t)
	saveDir := newSaveDir(t, "profile_2220.sav", "run_midrun_504.sav")

	target, err := store.Take(saveDir, "SLOT1", TriggerManual, "")
	if err != nil {
		t.Fatalf("Take: %v", err)
	}
	writeSaveDirFile(t, saveDir, "SLOT1TMP.sav", "run_early_426.sav")

	stubSephiriaRunning(t, true)

	if err := store.Restore(saveDir, "SLOT1", target.ID, RestoreOptions{Force: true}); err != nil {
		t.Fatalf("Restore while running, Force=true: unexpected error: %v", err)
	}

	assertBytesEqual(t, "SLOT1TMP.sav after forced restore", readSaveDirFile(t, saveDir, "SLOT1TMP.sav"), readFixture(t, "run_midrun_504.sav"))
}

// --- RestoreLatest ---

func TestRestoreLatestSkipsPreRestoreSnapshots(t *testing.T) {
	store, _ := newTestStore(t)
	saveDir := newSaveDir(t, "profile_2220.sav", "run_midrun_504.sav")

	if _, err := store.Take(saveDir, "SLOT1", TriggerManual, ""); err != nil {
		t.Fatalf("Take (oldest): %v", err)
	}

	writeSaveDirFile(t, saveDir, "SLOT1TMP.sav", "run_early_426.sav")
	if _, err := store.Take(saveDir, "SLOT1", TriggerManual, ""); err != nil {
		t.Fatalf("Take (newest, non-pre-restore): %v", err)
	}

	// A third, chronologically-newest snapshot, forced to Trigger =
	// pre-restore directly (bypassing Restore, same package) with content
	// distinct from `newest`'s -- if RestoreLatest picked this one instead
	// of skipping it, the assertion below would catch it.
	writeSaveDirFile(t, saveDir, "SLOT1TMP.sav", "run_town_stub.sav")
	fakePreRestore, err := store.Take(saveDir, "SLOT1", TriggerManual, "")
	if err != nil {
		t.Fatalf("Take (to relabel as pre-restore): %v", err)
	}
	if err := store.updateMeta("SLOT1", fakePreRestore.ID, func(m *Meta) { m.Trigger = TriggerPreRestore }); err != nil {
		t.Fatalf("relabeling as pre-restore: %v", err)
	}

	if err := store.RestoreLatest(saveDir, "SLOT1", RestoreOptions{}); err != nil {
		t.Fatalf("RestoreLatest: %v", err)
	}

	assertBytesEqual(t, "SLOT1TMP.sav after RestoreLatest", readSaveDirFile(t, saveDir, "SLOT1TMP.sav"), readFixture(t, "run_early_426.sav"))
}

// --- backup file cleanup ---

func TestRestoreDeletesRunBackupsButNotProfileBackups(t *testing.T) {
	store, _ := newTestStore(t)
	saveDir := newSaveDir(t, "profile_2220.sav", "run_midrun_504.sav")

	target, err := store.Take(saveDir, "SLOT1", TriggerManual, "")
	if err != nil {
		t.Fatalf("Take: %v", err)
	}

	runBackupPath := filepath.Join(saveDir, "SLOT1TMPbackup_20260101_000000.sav")
	profileBackupPath := filepath.Join(saveDir, "SLOT1backup_20260101_000000.sav")
	if err := os.WriteFile(runBackupPath, []byte("game-authored run backup"), 0o644); err != nil {
		t.Fatalf("writing fake run backup: %v", err)
	}
	if err := os.WriteFile(profileBackupPath, []byte("game-authored profile backup"), 0o644); err != nil {
		t.Fatalf("writing fake profile backup: %v", err)
	}

	if err := store.Restore(saveDir, "SLOT1", target.ID, RestoreOptions{}); err != nil {
		t.Fatalf("Restore: %v", err)
	}

	if _, err := os.Stat(runBackupPath); !os.IsNotExist(err) {
		t.Errorf("SLOT1TMPbackup_*.sav still exists after restore (stat err = %v), want it deleted", err)
	}
	if _, err := os.Stat(profileBackupPath); err != nil {
		t.Errorf("SLOT1backup_*.sav was removed or is unreadable after restore (err = %v), want it untouched", err)
	} else {
		got := mustReadFile(t, profileBackupPath)
		assertBytesEqual(t, "SLOT1backup_*.sav contents", got, []byte("game-authored profile backup"))
	}
}

// --- F5: IncompleteRestore edge cases ---

func TestIncompleteRestoreFalseWhenNoJournal(t *testing.T) {
	store, _ := newTestStore(t)
	saveDir := newSaveDir(t, "profile_2220.sav", "run_midrun_504.sav")
	if _, err := store.Take(saveDir, "SLOT1", TriggerManual, ""); err != nil {
		t.Fatalf("Take: %v", err)
	}

	if _, ok, err := store.IncompleteRestore("SLOT1"); err != nil || ok {
		t.Errorf("IncompleteRestore with no journal = (ok=%v, err=%v), want (false, nil)", ok, err)
	}
}

// TestIncompleteRestoreFalseWhenPointedSnapshotMissing guards the defensive
// half of IncompleteRestore: a journal left over from a write whose own
// clearRestoreJournal call failed, pointing at a snapshot that has since
// been deleted, must not report a healthy slot as broken.
func TestIncompleteRestoreFalseWhenPointedSnapshotMissing(t *testing.T) {
	store, _ := newTestStore(t)
	if err := store.writeRestoreJournal("SLOT1", "no-such-snapshot-id"); err != nil {
		t.Fatalf("writeRestoreJournal: %v", err)
	}

	if _, ok, err := store.IncompleteRestore("SLOT1"); err != nil || ok {
		t.Errorf("IncompleteRestore pointing at a missing snapshot = (ok=%v, err=%v), want (false, nil)", ok, err)
	}
}

// --- F4: WritePair, the atomic pair machinery for callers other than Restore ---

func TestWritePairMovesBothFilesAndVerifiesFirst(t *testing.T) {
	store, _ := newTestStore(t)
	saveDir := newSaveDir(t, "profile_2220.sav", "run_midrun_504.sav")

	preEdit, err := store.Take(saveDir, "SLOT1", TriggerPreEdit, "")
	if err != nil {
		t.Fatalf("Take (pre-edit): %v", err)
	}

	newProfile := readFixture(t, "profile_2218.sav")
	newRun := readFixture(t, "run_early_426.sav")
	if err := store.WritePair(saveDir, "SLOT1", newProfile, newRun, preEdit); err != nil {
		t.Fatalf("WritePair: %v", err)
	}

	assertBytesEqual(t, "SLOT1.sav after WritePair", readSaveDirFile(t, saveDir, "SLOT1.sav"), newProfile)
	assertBytesEqual(t, "SLOT1TMP.sav after WritePair", readSaveDirFile(t, saveDir, "SLOT1TMP.sav"), newRun)
	assertNoLeftoverTmpFiles(t, saveDir)

	if _, ok, err := store.IncompleteRestore("SLOT1"); err != nil || ok {
		t.Errorf("IncompleteRestore after a clean WritePair = (ok=%v, err=%v), want (false, nil)", ok, err)
	}
}

// TestWritePairRollsBackWhenSecondMoveFails is WritePair's own AT-9: the
// same rollback and journal guarantees Restore gets, for a caller (the
// editor) that isn't Restore.
func TestWritePairRollsBackWhenSecondMoveFails(t *testing.T) {
	store, _ := newTestStore(t)
	saveDir := newSaveDir(t, "profile_2220.sav", "run_midrun_504.sav")

	preEdit, err := store.Take(saveDir, "SLOT1", TriggerPreEdit, "")
	if err != nil {
		t.Fatalf("Take (pre-edit): %v", err)
	}
	preEditProfile := readSaveDirFile(t, saveDir, "SLOT1.sav")
	preEditRun := readSaveDirFile(t, saveDir, "SLOT1TMP.sav")

	stubMoveFileFailOnCall(t, 2)

	err = store.WritePair(saveDir, "SLOT1", readFixture(t, "profile_2218.sav"), readFixture(t, "run_early_426.sav"), preEdit)
	if err == nil {
		t.Fatalf("WritePair: expected an error from the simulated second-move failure, got nil")
	}

	assertBytesEqual(t, "SLOT1.sav after WritePair rollback", readSaveDirFile(t, saveDir, "SLOT1.sav"), preEditProfile)
	assertBytesEqual(t, "SLOT1TMP.sav after WritePair rollback", readSaveDirFile(t, saveDir, "SLOT1TMP.sav"), preEditRun)
	assertNoLeftoverTmpFiles(t, saveDir)

	if _, ok, err := store.IncompleteRestore("SLOT1"); err != nil || ok {
		t.Errorf("IncompleteRestore after a successful WritePair rollback = (ok=%v, err=%v), want (false, nil)", ok, err)
	}
}
