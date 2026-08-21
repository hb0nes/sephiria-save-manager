//go:build windows

package snapshot

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// lockFileExclusive opens path with dwShareMode = 0 -- no sharing at all
// -- so any other attempt to open it (including this same process's own
// os.ReadFile) fails with ERROR_SHARING_VIOLATION. This is exactly the
// condition Take's retry logic (retry.go) exists to ride out: the game has
// the save file open for writing. The caller must close the returned
// handle to release the lock.
func lockFileExclusive(t *testing.T, path string) windows.Handle {
	t.Helper()
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatalf("UTF16PtrFromString(%s): %v", path, err)
	}
	h, err := windows.CreateFile(p, windows.GENERIC_READ|windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatalf("CreateFile(%s) exclusive: %v", path, err)
	}
	return h
}

// TestReadFileWithRetryReturnsErrFileLockedWhenNeverReleased checks the
// full-exhaustion path: a file that stays locked for longer than every
// retry delay combined must produce an *ErrFileLocked, not hang forever
// or silently give up early.
func TestReadFileWithRetryReturnsErrFileLockedWhenNeverReleased(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "SLOT1TMP.sav")
	if err := os.WriteFile(path, []byte("locked contents"), 0o644); err != nil {
		t.Fatalf("writing %s: %v", path, err)
	}

	h := lockFileExclusive(t, path)
	defer windows.CloseHandle(h)

	start := time.Now()
	_, err := readFileWithRetry(path)
	elapsed := time.Since(start)

	var locked *ErrFileLocked
	if !errors.As(err, &locked) {
		t.Fatalf("readFileWithRetry(locked file): error = %v, want *ErrFileLocked", err)
	}
	if locked.FileName != "SLOT1TMP.sav" {
		t.Errorf("ErrFileLocked.FileName = %q, want %q", locked.FileName, "SLOT1TMP.sav")
	}
	// retryDelays sums to 490ms; allow scheduling slack.
	if elapsed < 480*time.Millisecond {
		t.Errorf("readFileWithRetry returned after %v, want at least ~490ms (all retries exhausted)", elapsed)
	}
}

// TestReadFileWithRetrySucceedsOnceLockReleased checks the recovery path:
// a lock released partway through the retry sequence must let the read
// succeed with the correct bytes, rather than surfacing the transient
// failure to the caller.
func TestReadFileWithRetrySucceedsOnceLockReleased(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "SLOT1.sav")
	want := []byte("released before the final retry")
	if err := os.WriteFile(path, want, 0o644); err != nil {
		t.Fatalf("writing %s: %v", path, err)
	}

	h := lockFileExclusive(t, path)
	go func() {
		time.Sleep(100 * time.Millisecond)
		windows.CloseHandle(h)
	}()

	got, err := readFileWithRetry(path)
	if err != nil {
		t.Fatalf("readFileWithRetry: %v", err)
	}
	if string(got) != string(want) {
		t.Errorf("readFileWithRetry: got %q, want %q", got, want)
	}
}

// --- AT-10: snapshot while the game is actively writing ---
//
// The two tests above prove readFileWithRetry's backoff logic works in
// isolation. These two exercise the same scenario through Store.Take
// itself, which is what AT-10 actually asks about ("snapshot while the
// game is actively writing"): a lock on SLOT{N}TMP.sav held by another
// process (standing in for the game) must produce either a complete, valid
// snapshot (lock released within the retry window) or a clean failure that
// leaves nothing behind (lock held throughout) -- never a corrupt or
// partial one.

// TestAT10TakeSucceedsAfterRunFileLockReleasedMidRetry covers the recovery
// half: the game releases its lock on SLOT1TMP.sav partway through Take's
// retry window, and the resulting snapshot's stored run file must be
// byte-identical to the source fixture -- not a truncated or empty read.
func TestAT10TakeSucceedsAfterRunFileLockReleasedMidRetry(t *testing.T) {
	store, _ := newTestStore(t)
	saveDir := newSaveDir(t, "profile_2220.sav", "run_midrun_504.sav")

	runPath := filepath.Join(saveDir, "SLOT1TMP.sav")
	h := lockFileExclusive(t, runPath)
	go func() {
		time.Sleep(100 * time.Millisecond)
		windows.CloseHandle(h)
	}()

	meta, err := store.Take(saveDir, "SLOT1", TriggerManual, "")
	if err != nil {
		t.Fatalf("Take while the run file was transiently locked: %v", err)
	}

	_, runFilePath := store.Paths("SLOT1", meta.ID)
	gotRun, err := os.ReadFile(runFilePath)
	if err != nil {
		t.Fatalf("reading stored run file: %v", err)
	}
	if want := readFixture(t, "run_midrun_504.sav"); !bytes.Equal(gotRun, want) {
		t.Errorf("stored run file bytes differ from the source fixture -- a corrupt/partial snapshot")
	}
}

// TestAT10TakeFailsCleanlyWhenRunFileLockedTooLong covers the failure
// half: the lock is never released within Take's retry window. Take must
// fail with *ErrFileLocked and must leave no snapshot directory behind at
// all (not a half-written one) -- a clean failure, never a corrupt
// snapshot.
func TestAT10TakeFailsCleanlyWhenRunFileLockedTooLong(t *testing.T) {
	store, root := newTestStore(t)
	saveDir := newSaveDir(t, "profile_2220.sav", "run_midrun_504.sav")

	runPath := filepath.Join(saveDir, "SLOT1TMP.sav")
	h := lockFileExclusive(t, runPath)
	defer windows.CloseHandle(h)

	_, err := store.Take(saveDir, "SLOT1", TriggerManual, "")
	var locked *ErrFileLocked
	if !errors.As(err, &locked) {
		t.Fatalf("Take(run file locked throughout): error = %v, want it to wrap *ErrFileLocked", err)
	}

	slotDir := filepath.Join(root, "SLOT1")
	if entries, statErr := os.ReadDir(slotDir); statErr == nil && len(entries) != 0 {
		t.Errorf("SLOT1 dir has %d entries after a failed Take, want 0 (clean failure, nothing left behind)", len(entries))
	}
}
