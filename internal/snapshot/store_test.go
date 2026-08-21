package snapshot

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/b0nes/sephiria-save-manager/internal/savefile"
)

// fixturePath returns the path to a fixture in internal/savefile/testdata,
// the shared fixture set every package in this repo reuses rather than
// keeping its own copies.
func fixturePath(name string) string {
	return filepath.Join("..", "savefile", "testdata", name)
}

// readFixture reads a fixture's raw (encrypted) bytes, failing the test on
// error.
func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(fixturePath(name))
	if err != nil {
		t.Fatalf("reading fixture %s: %v", name, err)
	}
	return data
}

// newSaveDir builds a fake save directory containing SLOT1.sav and
// SLOT1TMP.sav, copied verbatim from the named profile and run fixtures --
// exactly the pairing the build spec's Phase D tests call for.
func newSaveDir(t *testing.T, profileFixture, runFixture string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "SLOT1.sav"), readFixture(t, profileFixture), 0o644); err != nil {
		t.Fatalf("writing SLOT1.sav: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "SLOT1TMP.sav"), readFixture(t, runFixture), 0o644); err != nil {
		t.Fatalf("writing SLOT1TMP.sav: %v", err)
	}
	return dir
}

// newTestStore returns a Store rooted at a fresh temp directory, using the
// real Sephiria AES key (the fixtures are encrypted with it).
func newTestStore(t *testing.T) (*Store, string) {
	t.Helper()
	root := t.TempDir()
	return NewStore(root, savefile.DefaultKey()), root
}

func TestTakeCapturesBothFilesAndSummary(t *testing.T) {
	store, _ := newTestStore(t)
	saveDir := newSaveDir(t, "profile_2220.sav", "run_midrun_504.sav")

	meta, err := store.Take(saveDir, "SLOT1", TriggerManual, "")
	if err != nil {
		t.Fatalf("Take: %v", err)
	}

	profilePath, runPath := store.Paths("SLOT1", meta.ID)
	for _, p := range []string{profilePath, runPath} {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("expected file %s to exist: %v", p, err)
		}
	}
	metaPath := filepath.Join(filepath.Dir(profilePath), metaFileName)
	if _, err := os.Stat(metaPath); err != nil {
		t.Errorf("expected meta.json to exist: %v", err)
	}

	if !meta.Summary.Run.InRun {
		t.Errorf("Summary.Run.InRun = false, want true")
	}
	if meta.Summary.Run.FloorCount != 46 {
		t.Errorf("Summary.Run.FloorCount = %d, want 46", meta.Summary.Run.FloorCount)
	}
	if meta.Summary.Run.Player.Level != 11 {
		t.Errorf("Summary.Run.Player.Level = %d, want 11", meta.Summary.Run.Player.Level)
	}
	if meta.Summary.Run.Player.Money != 97642 {
		t.Errorf("Summary.Run.Player.Money = %d, want 97642", meta.Summary.Run.Player.Money)
	}
}

func TestTakeStoresBytesVerbatim(t *testing.T) {
	store, _ := newTestStore(t)
	saveDir := newSaveDir(t, "profile_2220.sav", "run_midrun_504.sav")

	meta, err := store.Take(saveDir, "SLOT1", TriggerManual, "")
	if err != nil {
		t.Fatalf("Take: %v", err)
	}

	profilePath, runPath := store.Paths("SLOT1", meta.ID)

	gotProfile, err := os.ReadFile(profilePath)
	if err != nil {
		t.Fatalf("reading stored profile: %v", err)
	}
	if wantProfile := readFixture(t, "profile_2220.sav"); !bytes.Equal(gotProfile, wantProfile) {
		t.Errorf("stored profile bytes differ from source fixture")
	}

	gotRun, err := os.ReadFile(runPath)
	if err != nil {
		t.Fatalf("reading stored run file: %v", err)
	}
	if wantRun := readFixture(t, "run_midrun_504.sav"); !bytes.Equal(gotRun, wantRun) {
		t.Errorf("stored run bytes differ from source fixture")
	}
}

func TestTakeTwiceNoChangeReturnsErrNoChange(t *testing.T) {
	store, root := newTestStore(t)
	saveDir := newSaveDir(t, "profile_2220.sav", "run_midrun_504.sav")

	first, err := store.Take(saveDir, "SLOT1", TriggerManual, "")
	if err != nil {
		t.Fatalf("first Take: %v", err)
	}

	second, err := store.Take(saveDir, "SLOT1", TriggerManual, "")
	if !errors.Is(err, ErrNoChange) {
		t.Fatalf("second Take: err = %v, want wrapping ErrNoChange", err)
	}
	if second == nil {
		t.Fatalf("second Take: meta = nil, want the existing snapshot")
	}
	if second.ID != first.ID {
		t.Errorf("second Take: ID = %q, want %q (should reuse the existing snapshot)", second.ID, first.ID)
	}

	entries, err := os.ReadDir(filepath.Join(root, "SLOT1"))
	if err != nil {
		t.Fatalf("reading slot dir: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("slot dir has %d entries, want 1 (no duplicate snapshot created)", len(entries))
	}
}

func TestTakeAfterChangeCreatesSecondSnapshotNewestFirst(t *testing.T) {
	store, _ := newTestStore(t)
	saveDir := newSaveDir(t, "profile_2220.sav", "run_midrun_504.sav")

	first, err := store.Take(saveDir, "SLOT1", TriggerManual, "")
	if err != nil {
		t.Fatalf("first Take: %v", err)
	}

	// Swap in a different run file -- same run, earlier snapshot -- so
	// the hash changes.
	if err := os.WriteFile(filepath.Join(saveDir, "SLOT1TMP.sav"), readFixture(t, "run_early_426.sav"), 0o644); err != nil {
		t.Fatalf("swapping SLOT1TMP.sav: %v", err)
	}

	second, err := store.Take(saveDir, "SLOT1", TriggerManual, "")
	if err != nil {
		t.Fatalf("second Take: %v", err)
	}
	if second.ID == first.ID {
		t.Fatalf("second Take reused the first snapshot's ID; want a distinct new snapshot")
	}

	list, err := store.List("SLOT1")
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) != 2 {
		t.Fatalf("List returned %d snapshots, want 2", len(list))
	}
	if list[0].ID != second.ID {
		t.Errorf("List[0].ID = %q, want %q (newest first)", list[0].ID, second.ID)
	}
	if list[1].ID != first.ID {
		t.Errorf("List[1].ID = %q, want %q", list[1].ID, first.ID)
	}
}

func TestListIgnoresDirectoryWithoutMeta(t *testing.T) {
	store, root := newTestStore(t)
	saveDir := newSaveDir(t, "profile_2220.sav", "run_midrun_504.sav")

	good, err := store.Take(saveDir, "SLOT1", TriggerManual, "")
	if err != nil {
		t.Fatalf("Take: %v", err)
	}

	// Simulate a Take that was interrupted after writing both .sav files
	// but before meta.json -- the crash-safety case AT-11 covers.
	incompleteDir := filepath.Join(root, "SLOT1", "20260101-000000-dead")
	if err := os.MkdirAll(incompleteDir, 0o755); err != nil {
		t.Fatalf("creating incomplete snapshot dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(incompleteDir, "SLOT1.sav"), readFixture(t, "profile_2220.sav"), 0o644); err != nil {
		t.Fatalf("writing incomplete SLOT1.sav: %v", err)
	}
	if err := os.WriteFile(filepath.Join(incompleteDir, "SLOT1TMP.sav"), readFixture(t, "run_midrun_504.sav"), 0o644); err != nil {
		t.Fatalf("writing incomplete SLOT1TMP.sav: %v", err)
	}

	list, err := store.List("SLOT1")
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) != 1 {
		t.Fatalf("List returned %d snapshots, want 1 (incomplete dir must be ignored)", len(list))
	}
	if list[0].ID != good.ID {
		t.Errorf("List[0].ID = %q, want %q", list[0].ID, good.ID)
	}
}

// index.json is gone: List always scans the slot
// directory directly, so there is no cache left to rebuild or corrupt.
// TestListIgnoresDirectoryWithoutMeta above covers the crash-safety
// property that used to be framed around it.

func TestPruneRespectsMaxAndProtectsPinnedAndPreRestore(t *testing.T) {
	store, _ := newTestStore(t)
	saveDir := newSaveDir(t, "profile_2220.sav", "run_midrun_504.sav")

	// Five distinct snapshots: alternate the run fixture each time so
	// every Take produces a genuinely new snapshot rather than deduping.
	runFixtures := []string{
		"run_midrun_504.sav", "run_early_426.sav", "run_midrun_504.sav",
		"run_early_426.sav", "run_midrun_504.sav",
	}
	var ids []string
	for _, rf := range runFixtures {
		if err := os.WriteFile(filepath.Join(saveDir, "SLOT1TMP.sav"), readFixture(t, rf), 0o644); err != nil {
			t.Fatalf("swapping SLOT1TMP.sav: %v", err)
		}
		m, err := store.Take(saveDir, "SLOT1", TriggerManual, "")
		if err != nil {
			t.Fatalf("Take: %v", err)
		}
		ids = append(ids, m.ID)
	}
	// ids[0] is the oldest, ids[4] the newest.

	if err := store.Pin("SLOT1", ids[0], true); err != nil {
		t.Fatalf("Pin: %v", err)
	}
	if err := store.updateMeta("SLOT1", ids[1], func(m *Meta) { m.Trigger = TriggerPreRestore }); err != nil {
		t.Fatalf("marking pre-restore: %v", err)
	}

	// max=4: only one snapshot needs to go, and it must be the oldest
	// *unprotected* one (ids[2]) -- ids[0] and ids[1] are exempt despite
	// being older.
	deleted, err := store.Prune("SLOT1", 4)
	if err != nil {
		t.Fatalf("Prune(max=4): %v", err)
	}
	if deleted != 1 {
		t.Fatalf("Prune(max=4) deleted %d, want 1", deleted)
	}

	list, err := store.List("SLOT1")
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) != 4 {
		t.Fatalf("List after Prune(max=4) = %d snapshots, want 4", len(list))
	}
	remaining := make(map[string]bool, len(list))
	for _, m := range list {
		remaining[m.ID] = true
	}
	if !remaining[ids[0]] || !remaining[ids[1]] {
		t.Errorf("Prune deleted a protected (pinned or pre-restore) snapshot; remaining = %v", remaining)
	}
	if remaining[ids[2]] {
		t.Errorf("Prune did not delete the oldest unprotected snapshot %s", ids[2])
	}

	// max=1: both protected snapshots must survive even though that
	// leaves 2 > 1 -- an unavoidable consequence of protection, never a
	// violation of it. Both remaining unprotected ones must go.
	deleted2, err := store.Prune("SLOT1", 1)
	if err != nil {
		t.Fatalf("Prune(max=1): %v", err)
	}
	if deleted2 != 2 {
		t.Fatalf("Prune(max=1) deleted %d, want 2", deleted2)
	}

	list2, err := store.List("SLOT1")
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list2) != 2 {
		t.Fatalf("List after Prune(max=1) = %d snapshots, want 2 (both protected)", len(list2))
	}
	for _, m := range list2 {
		if m.ID != ids[0] && m.ID != ids[1] {
			t.Errorf("unexpected snapshot %s survived Prune(max=1)", m.ID)
		}
	}
}

// takePreRestore takes a snapshot and immediately relabels it TriggerPreRestore,
// standing in for the pre-restore Take a real Restore performs internally,
// without needing a full Restore (game-running interlock, a target snapshot,
// etc). Alternating fixtures across calls keeps every Take genuinely new
// content instead of deduping into the previous one.
func takePreRestore(t *testing.T, store *Store, saveDir, runFixture string) string {
	t.Helper()
	if err := os.WriteFile(filepath.Join(saveDir, "SLOT1TMP.sav"), readFixture(t, runFixture), 0o644); err != nil {
		t.Fatalf("swapping SLOT1TMP.sav: %v", err)
	}
	m, err := store.Take(saveDir, "SLOT1", TriggerManual, "")
	if err != nil {
		t.Fatalf("Take: %v", err)
	}
	if err := store.updateMeta("SLOT1", m.ID, func(meta *Meta) { meta.Trigger = TriggerPreRestore }); err != nil {
		t.Fatalf("marking pre-restore: %v", err)
	}
	return m.ID
}

// TestPrunePreRestoreCapsAtMaxPreRestoreKeep is an earlier review finding: unlike
// every other trigger, pre-restore snapshots never age out of Prune's
// ordinary max-count pass, so left alone they accumulate one per restore
// forever. Prune must still cap them, keeping only the most recent
// maxPreRestoreKeep (the oldest ones beyond that are exactly the ones Undo
// can never point to, since undo.json always names the newest).
func TestPrunePreRestoreCapsAtMaxPreRestoreKeep(t *testing.T) {
	store, _ := newTestStore(t)
	saveDir := newSaveDir(t, "profile_2220.sav", "run_midrun_504.sav")

	fixtures := []string{"run_midrun_504.sav", "run_early_426.sav"}
	var ids []string
	for i := 0; i < maxPreRestoreKeep+2; i++ {
		ids = append(ids, takePreRestore(t, store, saveDir, fixtures[i%2]))
	}
	// ids is oldest to newest; the newest maxPreRestoreKeep must survive.
	oldest, newest := ids[:len(ids)-maxPreRestoreKeep], ids[len(ids)-maxPreRestoreKeep:]

	deleted, err := store.Prune("SLOT1", 1000) // max large enough that only the pre-restore cap can act
	if err != nil {
		t.Fatalf("Prune: %v", err)
	}
	if deleted != len(oldest) {
		t.Fatalf("Prune deleted %d, want %d", deleted, len(oldest))
	}

	list, err := store.List("SLOT1")
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) != maxPreRestoreKeep {
		t.Fatalf("List after Prune = %d snapshots, want %d", len(list), maxPreRestoreKeep)
	}
	remaining := make(map[string]bool, len(list))
	for _, m := range list {
		remaining[m.ID] = true
	}
	for _, id := range newest {
		if !remaining[id] {
			t.Errorf("Prune deleted recent pre-restore snapshot %s, which should have survived", id)
		}
	}
	for _, id := range oldest {
		if remaining[id] {
			t.Errorf("Prune kept pre-restore snapshot %s beyond maxPreRestoreKeep", id)
		}
	}
}

// TestPrunePreRestorePinnedSurvivesBeyondCap confirms Pin still exempts a
// pre-restore snapshot from the F10 cap, same as it does from Prune's
// ordinary max-count pass.
func TestPrunePreRestorePinnedSurvivesBeyondCap(t *testing.T) {
	store, _ := newTestStore(t)
	saveDir := newSaveDir(t, "profile_2220.sav", "run_midrun_504.sav")

	fixtures := []string{"run_midrun_504.sav", "run_early_426.sav"}
	oldestID := takePreRestore(t, store, saveDir, fixtures[0])
	if err := store.Pin("SLOT1", oldestID, true); err != nil {
		t.Fatalf("Pin: %v", err)
	}
	for i := 1; i < maxPreRestoreKeep+2; i++ {
		takePreRestore(t, store, saveDir, fixtures[i%2])
	}

	if _, err := store.Prune("SLOT1", 1000); err != nil {
		t.Fatalf("Prune: %v", err)
	}

	list, err := store.List("SLOT1")
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	for _, m := range list {
		if m.ID == oldestID {
			return
		}
	}
	t.Errorf("Prune deleted pinned pre-restore snapshot %s despite it being pinned", oldestID)
}

func TestTakeRejectsCorruptRunFile(t *testing.T) {
	store, root := newTestStore(t)
	saveDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(saveDir, "SLOT1.sav"), readFixture(t, "profile_2220.sav"), 0o644); err != nil {
		t.Fatalf("writing SLOT1.sav: %v", err)
	}
	if err := os.WriteFile(filepath.Join(saveDir, "SLOT1TMP.sav"), []byte("this is not a valid save file, just garbage bytes"), 0o644); err != nil {
		t.Fatalf("writing corrupt SLOT1TMP.sav: %v", err)
	}

	_, err := store.Take(saveDir, "SLOT1", TriggerManual, "")
	if err == nil {
		t.Fatalf("Take(corrupt run file): expected error, got nil")
	}
	var invalid *ErrInvalidSave
	if !errors.As(err, &invalid) {
		t.Errorf("Take(corrupt run file): error = %v, want *ErrInvalidSave", err)
	}

	// Nothing should have been stored -- not even the slot directory.
	slotDir := filepath.Join(root, "SLOT1")
	if entries, statErr := os.ReadDir(slotDir); statErr == nil && len(entries) != 0 {
		t.Errorf("SLOT1 dir has %d entries after a failed Take, want 0", len(entries))
	}
}

func TestPinRenameDeleteTotalSizePersistAcrossFreshStore(t *testing.T) {
	root := t.TempDir()
	store := NewStore(root, savefile.DefaultKey())
	saveDir := newSaveDir(t, "profile_2220.sav", "run_midrun_504.sav")

	meta, err := store.Take(saveDir, "SLOT1", TriggerManual, "")
	if err != nil {
		t.Fatalf("Take: %v", err)
	}

	if err := store.Pin("SLOT1", meta.ID, true); err != nil {
		t.Fatalf("Pin: %v", err)
	}
	if err := store.Rename("SLOT1", meta.ID, "before the boss"); err != nil {
		t.Fatalf("Rename: %v", err)
	}

	wantSize := int64(len(readFixture(t, "profile_2220.sav")) + len(readFixture(t, "run_midrun_504.sav")))
	sizeBefore, err := store.TotalSize("SLOT1")
	if err != nil {
		t.Fatalf("TotalSize: %v", err)
	}
	if sizeBefore != wantSize {
		t.Errorf("TotalSize = %d, want %d", sizeBefore, wantSize)
	}

	// A fresh Store instance over the same root must see the same state --
	// nothing here should be in-memory-only.
	fresh := NewStore(root, savefile.DefaultKey())
	got, err := fresh.Get("SLOT1", meta.ID)
	if err != nil {
		t.Fatalf("Get on fresh store: %v", err)
	}
	if !got.Pinned {
		t.Errorf("fresh store: Pinned = false, want true")
	}
	if got.Label != "before the boss" {
		t.Errorf("fresh store: Label = %q, want %q", got.Label, "before the boss")
	}

	freshSize, err := fresh.TotalSize("SLOT1")
	if err != nil {
		t.Fatalf("TotalSize on fresh store: %v", err)
	}
	if freshSize != wantSize {
		t.Errorf("fresh store TotalSize = %d, want %d", freshSize, wantSize)
	}

	if err := fresh.Delete("SLOT1", meta.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := fresh.Get("SLOT1", meta.ID); err == nil {
		t.Errorf("Get after Delete: expected error, got nil")
	}

	anotherFresh := NewStore(root, savefile.DefaultKey())
	list, err := anotherFresh.List("SLOT1")
	if err != nil {
		t.Fatalf("List after delete: %v", err)
	}
	if len(list) != 0 {
		t.Errorf("List after delete = %d entries, want 0", len(list))
	}
}

// TestTakeNoChangeDoesNotBumpTakenAt guards a real defect: Take used to
// rewrite the existing snapshot's TakenAt when it deduped, so pressing the
// snapshot hotkey against unchanged save files made the row's timestamp jump
// to the present. That read as though the previous snapshot had been silently
// replaced, when in fact nothing had been captured at all. TakenAt records
// when the content was captured and must not move while the content is the
// same.
func TestTakeNoChangeDoesNotBumpTakenAt(t *testing.T) {
	store, _ := newTestStore(t)
	saveDir := newSaveDir(t, "profile_2220.sav", "run_midrun_504.sav")

	first, err := store.Take(saveDir, "SLOT1", TriggerManual, "original")
	if err != nil {
		t.Fatalf("first Take: %v", err)
	}
	want := first.TakenAt

	time.Sleep(10 * time.Millisecond)

	again, err := store.Take(saveDir, "SLOT1", TriggerHotkey, "")
	if !errors.Is(err, ErrNoChange) {
		t.Fatalf("second Take err = %v, want ErrNoChange", err)
	}
	if !again.TakenAt.Equal(want) {
		t.Errorf("TakenAt moved on dedupe: got %v, want %v (unchanged)", again.TakenAt, want)
	}

	// And it must not have been persisted either.
	reloaded, err := store.Get("SLOT1", first.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if !reloaded.TakenAt.Equal(want) {
		t.Errorf("persisted TakenAt moved: got %v, want %v", reloaded.TakenAt, want)
	}
}

// --- F3: mutual exclusion between concurrent Store operations ---

// TestConcurrentTakeDuringRestoreNeverStoresAMixedPair is F3's regression
// test. It pauses Restore's atomicPairWrite deterministically between its
// two moveFile calls -- the exact window where saveDir holds one file from
// the new pair and one from the old -- and fires a concurrent Take right
// then. Without mutual exclusion on Store, Take's unsynchronized reads of
// SLOT1.sav and SLOT1TMP.sav land inside that window and capture the mixed
// pair as if it were a real, coherent state. With it, Take blocks until
// Restore (holding the lock for its whole duration) finishes, so it only
// ever observes one of the two real, coherent pairs.
func TestConcurrentTakeDuringRestoreNeverStoresAMixedPair(t *testing.T) {
	store, _ := newTestStore(t)
	saveDir := newSaveDir(t, "profile_2220.sav", "run_midrun_504.sav")
	oldProfileHash := sha256Hex(readFixture(t, "profile_2220.sav"))
	oldRunHash := sha256Hex(readFixture(t, "run_midrun_504.sav"))

	// Build a second, fully distinct pair (different profile AND different
	// run bytes) as the restore target, then reset saveDir back to "old".
	writeSaveDirFile(t, saveDir, "SLOT1.sav", "profile_2218.sav")
	writeSaveDirFile(t, saveDir, "SLOT1TMP.sav", "run_early_426.sav")
	target, err := store.Take(saveDir, "SLOT1", TriggerManual, "")
	if err != nil {
		t.Fatalf("Take (target): %v", err)
	}
	targetProfileHash := sha256Hex(readFixture(t, "profile_2218.sav"))
	targetRunHash := sha256Hex(readFixture(t, "run_early_426.sav"))
	writeSaveDirFile(t, saveDir, "SLOT1.sav", "profile_2220.sav")
	writeSaveDirFile(t, saveDir, "SLOT1TMP.sav", "run_midrun_504.sav")

	// Pause moveFile's first call (the profile move) right after it
	// completes, so saveDir briefly holds {target profile, old run} -- a
	// pair that matches neither "old" nor "target" as a whole.
	firstMoveDone := make(chan struct{})
	releaseSecondMove := make(chan struct{})
	orig := moveFile
	var callsMu sync.Mutex
	calls := 0
	moveFile = func(src, dst string) error {
		callsMu.Lock()
		calls++
		n := calls
		callsMu.Unlock()
		if n != 1 {
			return orig(src, dst)
		}
		if err := orig(src, dst); err != nil {
			return err
		}
		close(firstMoveDone)
		<-releaseSecondMove
		return nil
	}
	t.Cleanup(func() { moveFile = orig })

	var takeMeta *Meta
	var takeErr error
	takeDone := make(chan struct{})
	go func() {
		<-firstMoveDone
		takeMeta, takeErr = store.Take(saveDir, "SLOT1", TriggerHotkey, "")
		close(takeDone)
	}()

	restoreDone := make(chan error, 1)
	go func() {
		restoreDone <- store.Restore(saveDir, "SLOT1", target.ID, RestoreOptions{})
	}()

	<-firstMoveDone
	// Give the concurrent Take a moment to run (and, unprotected, finish
	// reading the mid-flight mixed pair) before letting the second move
	// proceed.
	time.Sleep(150 * time.Millisecond)
	close(releaseSecondMove)

	if err := <-restoreDone; err != nil {
		t.Fatalf("Restore: %v", err)
	}
	<-takeDone
	if takeErr != nil && !errors.Is(takeErr, ErrNoChange) {
		t.Fatalf("concurrent Take: %v", takeErr)
	}
	if takeMeta == nil {
		t.Fatalf("concurrent Take: meta = nil")
	}

	isOld := takeMeta.Profile.SHA256 == oldProfileHash && takeMeta.Run.SHA256 == oldRunHash
	isTarget := takeMeta.Profile.SHA256 == targetProfileHash && takeMeta.Run.SHA256 == targetRunHash
	if !isOld && !isTarget {
		t.Fatalf("concurrent Take stored a MIXED pair: profile sha256=%s run sha256=%s -- matches neither the pre-restore state nor the restored target",
			takeMeta.Profile.SHA256, takeMeta.Run.SHA256)
	}
}

// --- F8: the two stored copies are fsynced before meta.json is written ---

// TestTakeFsyncsBothCopiesBeforeWritingMeta asserts Take routes its two
// stored copies through writeSyncedFile (write, fsync, close) rather than a
// plain os.WriteFile -- the fix for F8, where a power loss could otherwise
// leave meta.json (the completion marker) on disk over payload bytes that
// never made it past the OS cache.
func TestTakeFsyncsBothCopiesBeforeWritingMeta(t *testing.T) {
	store, _ := newTestStore(t)
	saveDir := newSaveDir(t, "profile_2220.sav", "run_midrun_504.sav")

	var mu sync.Mutex
	synced := map[string]bool{}
	orig := writeSyncedFile
	writeSyncedFile = func(path string, data []byte) error {
		mu.Lock()
		synced[path] = true
		mu.Unlock()
		return orig(path, data)
	}
	t.Cleanup(func() { writeSyncedFile = orig })

	meta, err := store.Take(saveDir, "SLOT1", TriggerManual, "")
	if err != nil {
		t.Fatalf("Take: %v", err)
	}

	profileDst, runDst := store.Paths("SLOT1", meta.ID)
	if !synced[profileDst] {
		t.Errorf("Take did not fsync the stored profile copy (%s) via writeSyncedFile", profileDst)
	}
	if !synced[runDst] {
		t.Errorf("Take did not fsync the stored run copy (%s) via writeSyncedFile", runDst)
	}
}
