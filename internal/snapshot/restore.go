// This file (restore.go) restores a stored snapshot back into the game's
// own save directory, plus Undo. It is the only code in this project that
// writes into %USERPROFILE%\Documents\Saved Games\Sephiria -- see
// the save format notes and the build spec's Phase E section, which this file
// follows exactly. A bug here can destroy a real person's save, so every
// step below is deliberately conservative: refuse rather than guess,
// verify before writing, and never leave the save directory in a state
// this package didn't explicitly intend.
package snapshot

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/b0nes/sephiria-save-manager/internal/winproc"
)

// RestoreOptions controls how Restore (and RestoreLatest / Undo, which
// both delegate to it) behaves around the game-running interlock.
type RestoreOptions struct {
	// Force, when true, proceeds with the restore even though
	// winproc.SephiriaRunning reports Sephiria.exe is currently running.
	// Without it, Restore refuses outright and changes nothing.
	Force bool
}

// ErrGameRunning is returned by Restore, RestoreLatest, and Undo when
// Sephiria.exe is running and opts.Force is false. The UI turns this into
// the "close the game first" dialog (docs spec §5.3). It is returned
// before anything else happens -- no pre-restore snapshot is taken, no
// file in the save directory or the store is touched -- because a restore
// performed while the game is live gets silently overwritten by the
// game's own next autosave, which would make the restore pointless and
// the reported success a lie. Do not soften this check and do not add a
// path that proceeds "if it's probably fine": Force exists so the caller
// makes that call explicitly, not this package.
type ErrGameRunning struct {
	Slot string
}

func (e *ErrGameRunning) Error() string {
	return fmt.Sprintf("snapshot: Sephiria.exe is running -- refusing to restore %s (close the game, or pass RestoreOptions{Force: true})", e.Slot)
}

// ErrHashMismatch is returned by Restore when a stored snapshot's file no
// longer matches the SHA-256 recorded in its meta.json at capture time --
// meaning the stored .sav file was corrupted or modified after Take wrote
// it. Restore refuses outright rather than release possibly-corrupted
// bytes into the live save directory; FileName names exactly which of the
// pair failed.
type ErrHashMismatch struct {
	FileName string
	Got      string
	Want     string
}

func (e *ErrHashMismatch) Error() string {
	return fmt.Sprintf("snapshot: stored %s does not match its recorded SHA-256 (got %s, want %s) -- refusing to restore a possibly corrupted snapshot", e.FileName, e.Got, e.Want)
}

// ErrBackupCleanupFailed is returned by Restore when the atomic pair write
// (the part of a restore that actually matters) succeeded, but deleting
// the game's own now-stale SLOT{N}TMPbackup_*.sav files afterward failed.
// The restore itself is NOT rolled back for this: those files belong to
// the run that was just replaced, so leaving one behind is cosmetic, not
// unsafe. Callers should treat this as a warning to log or display, never
// as a failed restore -- errors.As it apart from a real failure.
type ErrBackupCleanupFailed struct {
	Slot string
	Err  error
}

func (e *ErrBackupCleanupFailed) Error() string {
	return fmt.Sprintf("snapshot: restore succeeded, but deleting %s's old run backups failed: %v", e.Slot, e.Err)
}

func (e *ErrBackupCleanupFailed) Unwrap() error { return e.Err }

// ErrNoSnapshots is returned by RestoreLatest when a slot has no
// snapshot to restore other than (possibly) pre-restore ones, which it
// always excludes.
var ErrNoSnapshots = errors.New("snapshot: no snapshot available to restore")

// ErrNoPreRestoreSnapshot is returned by Undo when a slot has no
// pre-restore snapshot to undo back to.
var ErrNoPreRestoreSnapshot = errors.New("snapshot: no pre-restore snapshot available to undo")

// sephiriaRunning defaults to winproc.SephiriaRunning. It is a
// package-level variable -- not called directly -- solely so tests can
// substitute a deterministic answer: winproc.SephiriaRunning gives a real
// answer based on the actual machine's running processes, which would
// otherwise make the game-running interlock's tests flaky (or outright
// untestable in the "game is running" branch) depending on whether
// Sephiria happens to be running while `go test` executes.
var sephiriaRunning = winproc.SephiriaRunning

// moveFile performs the move-with-replace step of the atomic pair write:
// atomically replace dst with the contents of src, which must already
// exist on the same volume as dst. The real implementation
// (platformMoveFile, see restore_windows.go / restore_other.go) uses
// windows.MoveFileEx with MOVEFILE_REPLACE_EXISTING|MOVEFILE_WRITE_THROUGH
// on Windows. It is a package-level variable -- not called directly --
// solely so a test can substitute a version that fails on a specific call
// (e.g. the second of the two moves in atomicPairWrite) to exercise the
// AT-9 rollback path deterministically, without needing a real filesystem
// fault.
var moveFile = platformMoveFile

// Restore replaces slot's live profile and run files in saveDir with the
// ones stored in snapshot id, following the sequence in the build spec's
// Phase E section. The order below IS the safety property; do not
// rearrange it:
//
//  1. Refuse if Sephiria.exe is running and opts.Force is false.
//  2. Snapshot saveDir's CURRENT state first ("pre-restore"), so a bad
//     restore is itself undoable. If this fails, abort entirely -- never
//     destroy state that could not first be preserved.
//  3. Verify the source snapshot's two files still match the SHA-256
//     meta.json recorded for them.
//  4. Atomic pair write into saveDir.
//  5. Delete the game's own now-stale SLOT{N}TMPbackup_*.sav files
//     (non-fatal on failure).
func (s *Store) Restore(saveDir, slot, id string, opts RestoreOptions) error {
	// Held for the whole restore (see Store's own doc comment on mu): step
	// 2 calls s.take, the lock-free counterpart of Take, specifically so
	// this doesn't deadlock trying to re-lock a mutex it already holds.
	s.mu.Lock()
	defer s.mu.Unlock()

	// 1. The interlock. Nothing below this point may run until it passes.
	if err := s.checkInterlock(slot, opts); err != nil {
		return err
	}

	// 2. Preserve current state before doing anything destructive. Take
	// returning a wrapped ErrNoChange means saveDir's current bytes
	// already match the slot's newest snapshot -- that snapshot IS the
	// pre-restore state, and is a success for this purpose. Any other
	// error means the current state could not be captured at all, so the
	// whole restore aborts here, before touching anything else.
	preRestore, err := s.take(saveDir, slot, TriggerPreRestore, "")
	if err != nil && !errors.Is(err, ErrNoChange) {
		return fmt.Errorf("snapshot: Restore(%s/%s): aborting -- could not preserve the current state first: %w", slot, id, err)
	}

	// 3. Load the source snapshot and verify its stored bytes still match
	// what meta.json recorded when Take captured them.
	srcMeta, err := s.Get(slot, id)
	if err != nil {
		return fmt.Errorf("snapshot: Restore(%s/%s): loading snapshot metadata: %w", slot, id, err)
	}
	profileSrcPath, runSrcPath := s.Paths(slot, id)

	profileRaw, err := os.ReadFile(profileSrcPath)
	if err != nil {
		return fmt.Errorf("snapshot: Restore(%s/%s): reading stored profile file: %w", slot, id, err)
	}
	runRaw, err := os.ReadFile(runSrcPath)
	if err != nil {
		return fmt.Errorf("snapshot: Restore(%s/%s): reading stored run file: %w", slot, id, err)
	}

	if got := sha256Hex(profileRaw); got != srcMeta.Profile.SHA256 {
		return &ErrHashMismatch{FileName: filepath.Base(profileSrcPath), Got: got, Want: srcMeta.Profile.SHA256}
	}
	if got := sha256Hex(runRaw); got != srcMeta.Run.SHA256 {
		return &ErrHashMismatch{FileName: filepath.Base(runSrcPath), Got: got, Want: srcMeta.Run.SHA256}
	}

	// 4. Atomic pair write into the live save directory.
	if err := s.atomicPairWrite(saveDir, slot, profileRaw, runRaw, preRestore); err != nil {
		return fmt.Errorf("snapshot: Restore(%s/%s): %w", slot, id, err)
	}

	// Record the undo target: preRestore is exactly the state this restore
	// just overwrote, whether Take created it fresh or its dedupe path
	// returned the snapshot that already matched it. Best effort -- see
	// writeUndoPointer.
	_ = s.writeUndoPointer(slot, preRestore.ID)

	// 5. Clean up the game's own stale run backups. Non-fatal: the
	// restore itself already succeeded by this point.
	if err := deleteRunBackups(saveDir, slot); err != nil {
		return &ErrBackupCleanupFailed{Slot: slot, Err: err}
	}
	return nil
}

// RestoreLatest restores the newest snapshot for slot, excluding
// "pre-restore" entries -- otherwise pressing the "restore latest" hotkey
// right after a restore would restore the safety copy that restore just
// made of the state being replaced, which is never what the user means.
func (s *Store) RestoreLatest(saveDir, slot string, opts RestoreOptions) error {
	// Check the interlock before even looking at the store, so a restore
	// attempted while the game is running (Force=false) never touches
	// anything -- not saveDir, not the store's own index -- consistent
	// with Restore's own step 1.
	if err := s.checkInterlock(slot, opts); err != nil {
		return err
	}

	metas, err := s.List(slot) // newest first
	if err != nil {
		return fmt.Errorf("snapshot: RestoreLatest(%s): %w", slot, err)
	}
	for _, m := range metas {
		if m.Trigger == TriggerPreRestore {
			continue
		}
		return s.Restore(saveDir, slot, m.ID, opts)
	}
	return fmt.Errorf("snapshot: RestoreLatest(%s): %w", slot, ErrNoSnapshots)
}

// Undo restores the most recent "pre-restore" snapshot for slot -- i.e.
// undoes the effect of the most recent Restore (or RestoreLatest, which is
// the same operation). It prefers the undo.json pointer Restore records
// (see writeUndoPointer); a trigger scan below is the fallback for a store
// written before that pointer existed, or one whose pointed-to snapshot
// was since deleted.
func (s *Store) Undo(saveDir, slot string, opts RestoreOptions) error {
	if err := s.checkInterlock(slot, opts); err != nil {
		return err
	}

	if id, ok, _ := s.readUndoPointer(slot); ok {
		if _, err := s.Get(slot, id); err == nil {
			return s.Restore(saveDir, slot, id, opts)
		}
	}

	metas, err := s.List(slot) // newest first
	if err != nil {
		return fmt.Errorf("snapshot: Undo(%s): %w", slot, err)
	}
	for _, m := range metas {
		if m.Trigger == TriggerPreRestore {
			return s.Restore(saveDir, slot, m.ID, opts)
		}
	}
	return fmt.Errorf("snapshot: Undo(%s): %w", slot, ErrNoPreRestoreSnapshot)
}

// checkInterlock reports *ErrGameRunning if Sephiria.exe is running and
// opts.Force is false; otherwise nil. It wraps a plain error if the
// running-process check itself fails (e.g. the Toolhelp32 snapshot call
// erroring), which is treated as "cannot proceed" rather than "assume not
// running" -- guessing wrong in the unsafe direction is not acceptable
// here.
func (s *Store) checkInterlock(slot string, opts RestoreOptions) error {
	running, err := sephiriaRunning()
	if err != nil {
		return fmt.Errorf("snapshot: checking whether Sephiria.exe is running: %w", err)
	}
	if running && !opts.Force {
		return &ErrGameRunning{Slot: slot}
	}
	return nil
}

// atomicPairWrite is the atomic pair write at the heart of Restore, and (via
// the exported WritePair) the editor's save:
//
//  1. write  {saveDir}/SLOT{N}.sav.tmp-{pid}     -> Sync() -> Close()
//  2. write  {saveDir}/SLOT{N}TMP.sav.tmp-{pid}  -> Sync() -> Close()
//  3. verify BOTH staged files decrypt and parse
//  4. journal this write (see journal.go) -- from here on a crash leaves
//     saveDir in a state only the journal can explain
//  5. moveFile(profile tmp -> real)
//  6. moveFile(run tmp -> real)
//  7. if step 6 fails after step 5 succeeded: roll the profile file back
//     to rollbackFrom's stored copy, then report both what failed and
//     whether the rollback worked (AT-9)
//  8. clear the journal once saveDir is a coherent pair again (full
//     success, or a successful rollback) -- left in place if the rollback
//     also failed, so a restart can still detect the inconsistency (F5)
//
// Every .tmp-{pid} file this creates is removed on every exit path via
// defer, whether atomicPairWrite succeeds or fails.
func (s *Store) atomicPairWrite(saveDir, slot string, profileRaw, runRaw []byte, rollbackFrom *Meta) error {
	profileDst := filepath.Join(saveDir, slot+".sav")
	runDst := filepath.Join(saveDir, slot+"TMP.sav")

	pid := os.Getpid()
	profileTmp := fmt.Sprintf("%s.tmp-%d", profileDst, pid)
	runTmp := fmt.Sprintf("%s.tmp-%d", runDst, pid)

	// Leftover .tmp-{pid} files must never survive a failed (or even a
	// successful) restore: once a temp file has been moved into place its
	// path is free, and if it was never moved this cleans it up.
	defer os.Remove(profileTmp)
	defer os.Remove(runTmp)

	if err := writeSyncedFile(profileTmp, profileRaw); err != nil {
		return fmt.Errorf("staging %s: %w", filepath.Base(profileTmp), err)
	}
	if err := writeSyncedFile(runTmp, runRaw); err != nil {
		return fmt.Errorf("staging %s: %w", filepath.Base(runTmp), err)
	}

	// Verify BOTH staged files -- read back from disk, not the in-memory
	// bytes -- decrypt and parse before either is moved into place.
	if err := verifyStagedFile(profileTmp, s.key, filepath.Base(profileDst)); err != nil {
		return fmt.Errorf("verifying staged profile file: %w", err)
	}
	if err := verifyStagedFile(runTmp, s.key, filepath.Base(runDst)); err != nil {
		return fmt.Errorf("verifying staged run file: %w", err)
	}

	// Both files are staged and verified; saveDir's live pair is about to
	// change. Journal it (best effort) so a crash between the two moves
	// below is detectable at next launch instead of invisible.
	if rollbackFrom != nil {
		_ = s.writeRestoreJournal(slot, rollbackFrom.ID)
	}

	if err := moveFile(profileTmp, profileDst); err != nil {
		return fmt.Errorf("replacing %s: %w", filepath.Base(profileDst), err)
	}

	if err := moveFile(runTmp, runDst); err != nil {
		runMoveErr := err
		// The profile file was already replaced but the run file was not:
		// saveDir now holds an inconsistent pair (the NEW profile next to
		// the OLD run file). Roll the profile back to match the run file,
		// restoring saveDir to the state it was in before this write, as a
		// whole. Reusing profileTmp's path is safe: it was freed the
		// moment the move above succeeded.
		if rbErr := s.stageAndMove(saveDir, slot, rollbackFrom, profileTmp); rbErr != nil {
			return fmt.Errorf("replacing %s failed (%v), AND rolling the profile file back ALSO failed (%v) -- the save directory is now INCONSISTENT (new profile paired with the old run file); recover manually from the snapshot saved before this write", filepath.Base(runDst), runMoveErr, rbErr)
		}
		s.clearRestoreJournal(slot)
		return fmt.Errorf("replacing %s failed (%v); rolled the profile file back to its state before this write, so the save directory is unchanged overall", filepath.Base(runDst), runMoveErr)
	}

	s.clearRestoreJournal(slot)
	return nil
}

// WritePair performs the same atomic pair write Restore uses -- stage both
// files, verify both, move both into saveDir, roll the profile file back if
// the run file's move fails after the profile file's already moved -- for a
// caller other than Restore. The editor uses this so an interrupted save
// cannot leave saveDir holding a mixed pair. rollbackFrom
// is the snapshot to roll the profile file back to, and to journal (F5), if
// the run file's move fails: the caller's own "state before this write"
// snapshot (Restore passes its pre-restore snapshot; the editor passes its
// pre-edit snapshot).
func (s *Store) WritePair(saveDir, slot string, profileRaw, runRaw []byte, rollbackFrom *Meta) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.atomicPairWrite(saveDir, slot, profileRaw, runRaw, rollbackFrom)
}

// stageAndMove reads slot's profile file bytes out of rollbackFrom, stages
// them at tmpPath, and moves them into saveDir's live profile file. It is
// the AT-9 rollback path: taken only when the run file's move fails after
// the profile file's move already succeeded.
func (s *Store) stageAndMove(saveDir, slot string, rollbackFrom *Meta, tmpPath string) error {
	if rollbackFrom == nil {
		return errors.New("no snapshot available to roll back from")
	}
	profileSrc, _ := s.Paths(slot, rollbackFrom.ID)
	raw, err := os.ReadFile(profileSrc)
	if err != nil {
		return fmt.Errorf("reading pre-restore profile file: %w", err)
	}
	if err := writeSyncedFile(tmpPath, raw); err != nil {
		return fmt.Errorf("staging rollback file: %w", err)
	}
	profileDst := filepath.Join(saveDir, slot+".sav")
	if err := moveFile(tmpPath, profileDst); err != nil {
		return fmt.Errorf("moving rollback file into place: %w", err)
	}
	return nil
}

// writeSyncedFile writes data to path, fsyncs it, and closes it: the
// "write -> Sync() -> Close()" staging step the atomic pair write performs
// for each temp file before either is moved into place, and Take (store.go)
// uses for its two stored copies so meta.json's completion marker is never
// written over data that isn't actually on disk yet (F8). A package-level
// variable, like moveFile, so a test can observe which paths it's called
// with.
var writeSyncedFile = writeSyncedFileImpl

func writeSyncedFileImpl(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return fmt.Errorf("creating %s: %w", path, err)
	}

	cleanup := true
	defer func() {
		if cleanup {
			f.Close()
		}
	}()

	if _, err := f.Write(data); err != nil {
		return fmt.Errorf("writing %s: %w", path, err)
	}
	if err := f.Sync(); err != nil {
		return fmt.Errorf("fsync %s: %w", path, err)
	}
	cleanup = false
	if err := f.Close(); err != nil {
		return fmt.Errorf("closing %s: %w", path, err)
	}
	return nil
}

// verifyStagedFile reads path back from disk and confirms it decrypts and
// parses as a valid Sephiria save, wrapping any failure as an
// *ErrInvalidSave naming name.
func verifyStagedFile(path string, key []byte, name string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("reading staged %s: %w", name, err)
	}
	if _, err := decodeSave(raw, key, name); err != nil {
		return err
	}
	return nil
}

// deleteRunBackups removes the game's own SLOT{N}TMPbackup_*.sav files
// from saveDir: per the save format notes exactly one is kept at a time, and it
// belongs to the run just replaced by this restore, not the one just
// restored. The glob is deliberately anchored on "TMPbackup_" so it can
// never match SLOT{N}backup_*.sav (the unrelated PROFILE backup family),
// which restore must leave alone.
func deleteRunBackups(saveDir, slot string) error {
	pattern := filepath.Join(saveDir, slot+"TMPbackup_*.sav")
	matches, err := filepath.Glob(pattern)
	if err != nil {
		return fmt.Errorf("globbing %s: %w", pattern, err)
	}
	var errs []error
	for _, m := range matches {
		if err := os.Remove(m); err != nil {
			errs = append(errs, err)
		}
	}
	if len(errs) > 0 {
		return errors.Join(errs...)
	}
	return nil
}
