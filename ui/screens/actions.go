// This file (actions.go) is the actual snapshot/restore/undo/rename/pin/
// delete/reveal/open-in-editor pipeline: the part of the Snapshots screen
// that touches the store and the live save directory. It has two distinct
// restore paths, and that distinction is deliberate -- do not merge them:
//
//   - The screen paths (row Restore/double-click, and the Restore
//     latest/Undo buttons) show the exact-copy restore confirmation modal
//     (when config.ConfirmOnRestore), and on the game-running interlock
//     show the three-option modal -- the user is at the window, so a modal
//     is something they can actually see and answer.
//   - The hotkey paths (OnHotkeyRestoreLatest/OnHotkeyUndo) skip both: the
//     game is fullscreen, the window is behind it, so the notification IS
//     the confirmation. A hotkey blocked by the game-running interlock just
//     notifies (using the exact CopyGameRunning text) and stops; it never
//     opens a modal the player can't see or answer while playing.
//
// Every entry point does its disk I/O off the render goroutine. Screen
// paths use async (see snapshots.go), which queues their result for the
// next Layout. The snapshot and hotkey-restore/undo paths (takeSnapshot,
// hotkeyRestore) instead report through s.notifier/s.logger directly from
// their own goroutine: those are reachable with no window open, where
// nothing ever drains the apply queue (F1 in the code review). Do not move
// them onto async/the apply queue -- that is the exact bug F1 fixed.
// Prune always runs in its own further goroutine, separate from the
// snapshot that triggered it, so a keypress never blocks on deletion.
package screens

import (
	"errors"
	"time"

	"github.com/b0nes/sephiria-save-manager/internal/snapshot"
	"github.com/b0nes/sephiria-save-manager/internal/winproc"
	"github.com/b0nes/sephiria-save-manager/ui/components"
)

// --- snapshot ---

// OnHotkeySnapshot is the Ctrl+F5 handler. internal/hotkeys.Manager invokes
// registered actions from their own goroutine (see that package's doc
// comment), so this -- like the other OnHotkey* methods -- is safe to call
// from any goroutine: it only ever reads currentSlot() (mutex-guarded) and
// hands off to async.
func (s *Snapshots) OnHotkeySnapshot() {
	s.takeSnapshot(snapshot.TriggerHotkey, "")
}

func (s *Snapshots) onSnapshotClicked() {
	s.takeSnapshot(snapshot.TriggerManual, "")
}

// takeSnapshot captures the current profile+run pair for the current slot
// off the UI goroutine, reports the result, then schedules a prune in its
// own further goroutine -- never inline -- so pruning old snapshots never
// delays the feedback for the snapshot that was just taken.
//
// This runs a plain goroutine, not s.async: handleSnapshotResult reports
// through s.notifier/s.logger directly rather than via the apply queue,
// so a hotkey press (Ctrl+F5) notifies even while no window is open to
// drain that queue (see the file doc comment and F1 in the code review).
func (s *Snapshots) takeSnapshot(trigger snapshot.Trigger, label string) {
	saveDir, slot := s.saveDir, s.currentSlot()
	go func() {
		meta, err := s.store.Take(saveDir, slot, trigger, label)
		s.handleSnapshotResult(meta, err)
		go s.pruneAfterSnapshot(slot)
	}()
}

func (s *Snapshots) handleSnapshotResult(meta *snapshot.Meta, err error) {
	slot := s.currentSlot()
	if err != nil {
		if errors.Is(err, snapshot.ErrNoChange) {
			s.notifier.Info("Snapshot", CopyNothingChanged)
			id := ""
			if meta != nil {
				id = meta.ID
			}
			s.logger.Log("snapshot", slot, id, "no-change", nil)
			s.refreshAfterAction()
			return
		}
		var locked *snapshot.ErrFileLocked
		if errors.As(err, &locked) {
			s.notifier.Error("Snapshot failed", CopyReadFailed(locked.FileName))
			s.logger.Log("snapshot", slot, "", "failed", err)
			return
		}
		s.notifier.Error("Snapshot failed", err.Error())
		s.logger.Log("snapshot", slot, "", "failed", err)
		return
	}

	stage := formatStage(meta.Summary.Run.Stages)
	s.notifier.Success("Snapshot taken", CopySnapshotSuccess(s.snapshotOrdinal(slot), stage, meta.Summary.Run.FloorCount, meta.TakenAt))
	s.logger.Log("snapshot", slot, meta.ID, "ok", nil)
	s.refreshAfterAction()
}

// snapshotOrdinal returns how many snapshots slot now holds, for
// CopySnapshotSuccess's leading count -- see that function's doc comment.
// Reads the store directly instead of the screen's cached snapshotCount,
// which is UI-thread-only and therefore unsafe to read from the worker
// goroutine handleSnapshotResult now runs on. Falls back to 1 (this
// snapshot itself) if the list can't be read; the notification still
// reads sensibly, just without an exact count.
func (s *Snapshots) snapshotOrdinal(slot string) int {
	list, err := s.store.List(slot)
	if err != nil || len(list) == 0 {
		return 1
	}
	return len(list)
}

// pruneAfterSnapshot deletes slot's oldest snapshots beyond
// cfg.MaxSnapshots (never pinned or pre-restore ones -- see
// snapshot.Store.Prune). It runs entirely off the UI goroutine and only
// refreshes the list afterward if it actually deleted something.
func (s *Snapshots) pruneAfterSnapshot(slot string) {
	max := s.cfg.MaxSnapshots
	if max <= 0 {
		max = 50
	}
	s.async(func() func(*Snapshots) {
		deleted, err := s.store.Prune(slot, max)
		return func(s *Snapshots) {
			if err == nil && deleted > 0 {
				s.refreshList()
			}
		}
	})
}

// --- restore / undo (screen paths: confirm, then the interlock modal) ---

func (s *Snapshots) onRestoreClicked() {
	m, ok := s.selectedMeta()
	if !ok {
		return
	}
	s.confirmAndRestore(m)
}

// onRestoreLatestClicked looks up the target off the UI goroutine (List's
// own disk read), then acts on the result.
func (s *Snapshots) onRestoreLatestClicked() {
	slot := s.currentSlot()
	s.async(func() func(*Snapshots) {
		metas, err := s.store.List(slot)
		var target *snapshot.Meta
		if err == nil {
			target = pickRestoreTarget(metas, restoreKindLatest)
		}
		return func(s *Snapshots) {
			if target == nil {
				s.showInfo("Restore latest", "No snapshot available to restore.")
				return
			}
			s.confirmAndRestore(*target)
		}
	})
}

func (s *Snapshots) onUndoClicked() {
	slot := s.currentSlot()
	s.async(func() func(*Snapshots) {
		metas, err := s.store.List(slot)
		var target *snapshot.Meta
		if err == nil {
			target = pickRestoreTarget(metas, restoreKindUndo)
		}
		return func(s *Snapshots) {
			if target == nil {
				s.showInfo("Undo", "No pre-restore snapshot to undo.")
				return
			}
			s.confirmAndRestore(*target)
		}
	})
}

// confirmAndRestore shows the exact-copy restore confirmation (unless
// config.ConfirmOnRestore is off) describing the CURRENT run that is about
// to be replaced, then restores m if confirmed.
func (s *Snapshots) confirmAndRestore(m snapshot.Meta) {
	if s.cfg.ConfirmOnRestore {
		stage := formatStage(s.currentSummary.Run.Stages)
		floor := s.currentSummary.Run.FloorCount
		s.modal = &modal{
			kind:        modalConfirm,
			title:       "Restore snapshot",
			body:        CopyRestoreConfirm(m.TakenAt, stage, floor),
			actionLabel: "Restore",
			actionKind:  components.DangerFill,
			onAccept:    func() { s.doRestore(m, snapshot.RestoreOptions{}) },
		}
		return
	}
	s.doRestore(m, snapshot.RestoreOptions{})
}

func (s *Snapshots) doRestore(m snapshot.Meta, opts snapshot.RestoreOptions) {
	saveDir, slot := s.saveDir, s.currentSlot()
	s.async(func() func(*Snapshots) {
		err := s.store.Restore(saveDir, slot, m.ID, opts)
		return func(s *Snapshots) {
			s.handleRestoreResult(m, opts, err)
		}
	})
}

// restoreLogAction reports whether m represents a "restore" or an "undo"
// for logging purposes -- m.Trigger carries the answer unambiguously:
// restoring a pre-restore snapshot IS what "Undo" means.
func restoreLogAction(m snapshot.Meta) string {
	if m.Trigger == snapshot.TriggerPreRestore {
		return "undo"
	}
	return "restore"
}

func (s *Snapshots) handleRestoreResult(m snapshot.Meta, opts snapshot.RestoreOptions, err error) {
	action := restoreLogAction(m)
	slot := s.currentSlot()

	if err == nil {
		s.logger.Log(action, slot, m.ID, "ok", nil)
		s.afterRestoreSuccess(m)
		return
	}

	var gameRunning *snapshot.ErrGameRunning
	if errors.As(err, &gameRunning) {
		s.logger.Log(action, slot, m.ID, "blocked", err)
		s.handleGameRunningInterlock(m, opts)
		return
	}

	var backupCleanup *snapshot.ErrBackupCleanupFailed
	if errors.As(err, &backupCleanup) {
		// The restore itself succeeded; only cleaning up the game's own
		// stale run-backup files failed. Not a failed restore.
		s.logger.Log(action, slot, m.ID, "ok (backup cleanup failed)", err)
		s.afterRestoreSuccess(m)
		s.notifier.Info("Restore", "Restore succeeded, but cleaning up old backup files failed.")
		return
	}

	s.logger.Log(action, slot, m.ID, "failed", err)
	s.showError("Restore failed", err.Error())
}

// handleGameRunningInterlock handles Store.Restore's *snapshot.ErrGameRunning
// for a screen-initiated restore. If config.AllowRestoreWhileGameRunning is
// set, it skips the modal and forces the restore, but still shows a
// non-blocking warning notification; otherwise it shows the three-option
// modal.
func (s *Snapshots) handleGameRunningInterlock(m snapshot.Meta, opts snapshot.RestoreOptions) {
	if s.cfg.AllowRestoreWhileGameRunning {
		opts.Force = true
		s.notifier.Info("Restoring while Sephiria is running", CopyGameRunning)
		s.doRestore(m, opts)
		return
	}

	s.modal = &modal{
		kind:  modalGameRunning,
		title: "Sephiria is running",
		body:  CopyGameRunning,
		onChoice: func(choice int) {
			switch choice {
			case 0: // Close game and restore
				s.closeGameAndRestore(m, opts)
			case 1: // Restore anyway
				opts.Force = true
				s.doRestore(m, opts)
			default: // Cancel
			}
		},
	}
}

// closeGameAndRestore posts WM_CLOSE to Sephiria's windows and waits up to
// 10s for it to exit (see closegame_windows.go), then restores only if it
// actually exited. It never force-kills, and if the game doesn't close in
// time it does nothing else -- no restore, no forced close.
func (s *Snapshots) closeGameAndRestore(m snapshot.Meta, opts snapshot.RestoreOptions) {
	s.async(func() func(*Snapshots) {
		exited, err := closeSephiriaWindows(10 * time.Second)
		return func(s *Snapshots) {
			if err != nil {
				s.showError("Couldn't close Sephiria", err.Error())
				return
			}
			if !exited {
				s.showError("Sephiria didn't close",
					"Sephiria did not exit within 10 seconds. Nothing was restored - close it yourself and try again.")
				s.refreshRunningStatus() // it's still running -- reflect that immediately
				return
			}
			// opts.Force stays false: the interlock will pass on its own
			// now that the game is confirmed gone.
			s.doRestore(m, opts)
		}
	})
}

func (s *Snapshots) afterRestoreSuccess(m snapshot.Meta) {
	stage := formatStage(m.Summary.Run.Stages)
	s.notifier.Success("Restored", CopyRestoreDone(m.TakenAt, stage, m.Summary.Run.FloorCount, m.Summary.Run.Player.Level))
	s.refreshAfterAction()
}

// --- restore / undo (hotkey paths: no confirm, no modal -- see the file
// doc comment) ---

func (s *Snapshots) OnHotkeyRestoreLatest() { s.hotkeyRestore(restoreKindLatest) }
func (s *Snapshots) OnHotkeyUndo()          { s.hotkeyRestore(restoreKindUndo) }

// hotkeyRestore restores the current slot's latest snapshot (or undoes to
// its latest pre-restore snapshot), bypassing the confirmation modal and,
// on the game-running interlock, bypassing the three-option modal too --
// see the file doc comment. It looks up the target snapshot BEFORE
// restoring purely so the success notification can name it
// (CopyRestoreDone); a small TOCTOU race against that lookup only risks a
// slightly stale notification, never an incorrect restore, since
// store.RestoreLatest/Undo independently pick their own target at restore
// time.
//
// A plain goroutine, not s.async: handleHotkeyRestoreResult (and the
// "restoring while running" notice below) report through s.notifier
// directly, not the apply queue, so Ctrl+F9/Ctrl+F10 notify even while no
// window is open -- see takeSnapshot's doc comment and F1 in
// the code review.
func (s *Snapshots) hotkeyRestore(kind restoreKind) {
	saveDir, slot := s.saveDir, s.currentSlot()
	allowWhileRunning := s.cfg.AllowRestoreWhileGameRunning
	go func() {
		metas, listErr := s.store.List(slot)
		var target *snapshot.Meta
		if listErr == nil {
			target = pickRestoreTarget(metas, kind)
		}

		opts := snapshot.RestoreOptions{Force: allowWhileRunning}
		if allowWhileRunning {
			// config.AllowRestoreWhileGameRunning skips the interlock modal
			// entirely (there'd be nothing to skip here anyway -- see the
			// file doc comment), but still owes a non-blocking warning,
			// delivered immediately rather than only once the whole
			// restore has finished.
			if running, _ := winproc.SephiriaRunning(); running {
				s.notifier.Info("Restoring while Sephiria is running", CopyGameRunning)
			}
		}
		var err error
		switch kind {
		case restoreKindLatest:
			err = s.store.RestoreLatest(saveDir, slot, opts)
		case restoreKindUndo:
			err = s.store.Undo(saveDir, slot, opts)
		}

		s.handleHotkeyRestoreResult(kind, target, err)
	}()
}

func (s *Snapshots) handleHotkeyRestoreResult(kind restoreKind, target *snapshot.Meta, err error) {
	label := "Restore latest"
	action := "restore"
	if kind == restoreKindUndo {
		label = "Undo"
		action = "undo"
	}
	slot := s.currentSlot()
	id := ""
	if target != nil {
		id = target.ID
	}

	if err == nil {
		if target != nil {
			s.logger.Log(action, slot, id, "ok", nil)
			s.afterRestoreSuccess(*target)
		} else {
			s.logger.Log(action, slot, id, "ok", nil)
			s.notifier.Success(label, "Restored. Undo available.")
			s.refreshAfterAction()
		}
		return
	}

	var gameRunning *snapshot.ErrGameRunning
	if errors.As(err, &gameRunning) {
		s.logger.Log(action, slot, id, "blocked", err)
		s.notifier.Error(label+" blocked", CopyGameRunning)
		return
	}
	if errors.Is(err, snapshot.ErrNoSnapshots) {
		s.logger.Log(action, slot, id, "no-snapshot", err)
		s.notifier.Info(label, "No snapshot available to restore.")
		return
	}
	if errors.Is(err, snapshot.ErrNoPreRestoreSnapshot) {
		s.logger.Log(action, slot, id, "no-snapshot", err)
		s.notifier.Info(label, "No pre-restore snapshot to undo.")
		return
	}
	var backupCleanup *snapshot.ErrBackupCleanupFailed
	if errors.As(err, &backupCleanup) {
		s.logger.Log(action, slot, id, "ok (backup cleanup failed)", err)
		if target != nil {
			s.afterRestoreSuccess(*target)
		}
		s.notifier.Info(label, "Restore succeeded, but cleaning up old backup files failed.")
		return
	}

	s.logger.Log(action, slot, id, "failed", err)
	s.notifier.Error(label+" failed", err.Error())
}

// --- row actions: rename, pin, delete, open in editor, reveal ---

func (s *Snapshots) onRenameClicked() {
	m, ok := s.selectedMeta()
	if !ok {
		return
	}
	md := &modal{kind: modalRename, title: "Rename snapshot"}
	md.editor.SingleLine = true
	md.editor.SetText(m.Label)
	md.onRename = func(newLabel string) {
		s.doRename(m.ID, newLabel)
	}
	s.modal = md
}

func (s *Snapshots) doRename(id, newLabel string) {
	slot := s.currentSlot()
	s.async(func() func(*Snapshots) {
		err := s.store.Rename(slot, id, newLabel)
		return func(s *Snapshots) {
			if err != nil {
				s.showError("Rename failed", err.Error())
				return
			}
			s.refreshList()
		}
	})
}

func (s *Snapshots) onPinClicked() {
	m, ok := s.selectedMeta()
	if !ok {
		return
	}
	slot := s.currentSlot()
	pin := !m.Pinned
	s.async(func() func(*Snapshots) {
		err := s.store.Pin(slot, m.ID, pin)
		return func(s *Snapshots) {
			if err != nil {
				s.showError("Pin failed", err.Error())
				return
			}
			s.refreshList()
		}
	})
}

func (s *Snapshots) onDeleteClicked() {
	m, ok := s.selectedMeta()
	if !ok {
		return
	}
	s.modal = &modal{
		kind:        modalConfirm,
		title:       "Delete snapshot",
		body:        "Delete the " + formatClock(m.TakenAt) + " snapshot permanently? This cannot be undone.",
		actionLabel: "Delete",
		actionKind:  components.DangerFill,
		onAccept:    func() { s.doDelete(m.ID) },
	}
}

func (s *Snapshots) doDelete(id string) {
	slot := s.currentSlot()
	s.async(func() func(*Snapshots) {
		err := s.store.Delete(slot, id)
		return func(s *Snapshots) {
			if err != nil {
				s.showError("Delete failed", err.Error())
				return
			}
			s.refreshList()
		}
	})
}

// onOpenInEditorClicked stores the selected snapshot for the Editor screen
// (see SelectedForEditor/setSelectedForEditor) and switches the shell to it
// via the shell's own Navigate (the Navigate field main.go wires up).
func (s *Snapshots) onOpenInEditorClicked() {
	m, ok := s.selectedMeta()
	if !ok {
		return
	}
	s.setSelectedForEditor(m)
	if s.Navigate != nil {
		s.Navigate(s.EditorIndex)
	}
}

// onRevealClicked opens Windows Explorer with the selected snapshot's
// profile file pre-selected, then raises the resulting Explorer window --
// see reveal_windows.go. Runs entirely on its own goroutine: it can take up
// to ~2s to find and raise the window, which must never block the UI.
func (s *Snapshots) onRevealClicked() {
	m, ok := s.selectedMeta()
	if !ok {
		return
	}
	profilePath, _ := s.store.Paths(s.currentSlot(), m.ID)
	go revealInExplorer(profilePath)
}
