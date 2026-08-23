// Frontend-callable methods. Every mutating method returns an
// ActionResult with a typed Status so the frontend never parses Go error
// strings; simple lookups return (value, error).
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/b0nes/sephiria-save-manager/internal/config"
	"github.com/b0nes/sephiria-save-manager/internal/hotkeys"
	"github.com/b0nes/sephiria-save-manager/internal/profile"
	"github.com/b0nes/sephiria-save-manager/internal/savefile"
	"github.com/b0nes/sephiria-save-manager/internal/snapshot"
	"github.com/b0nes/sephiria-save-manager/internal/winproc"
)

// State returns everything the frontend needs on arrival or after a
// settings change.
func (a *App) State() AppState {
	a.mu.Lock()
	defer a.mu.Unlock()

	st := AppState{
		SaveDir:      a.saveDir,
		SaveDirValid: a.saveDirErr == "" && a.saveDir != "",
		SaveDirError: a.saveDirErr,
		ActiveSlot:   a.activeSlot,
		Theme:        a.ui.Theme,
		Version:      appVersion,
		GameRunning:  a.gameRunning,

		MaxSnapshots:                 a.cfg.MaxSnapshots,
		ConfirmOnRestore:             a.cfg.ConfirmOnRestore,
		AllowRestoreWhileGameRunning: a.cfg.AllowRestoreWhileGameRunning,
		SoundEnabled:                 a.cfg.SoundEnabled,

		WizardSkipped: a.ui.WizardSkipped,
	}
	for _, s := range a.slots {
		st.Slots = append(st.Slots, SlotVM{Name: s.Name, ProfileExists: s.ProfileExists, RunExists: s.RunExists})
	}
	st.Hotkeys = a.hotkeyVMsLocked()
	if a.store != nil && a.activeSlot != "" {
		st.UndoAvailable = a.undoAvailable(a.activeSlot)
		if id, ok, err := a.store.IncompleteRestore(a.activeSlot); err == nil && ok {
			st.IncompleteRestore = id
		}
	}
	return st
}

func (a *App) hotkeyVMsLocked() []HotkeyVM {
	labels := []struct {
		action hotkeys.Action
		label  string
	}{
		{hotkeys.ActionSnapshot, "Snapshot"},
		{hotkeys.ActionRestoreLatest, "Restore latest"},
		{hotkeys.ActionUndo, "Undo restore"},
		{hotkeys.ActionShow, "Show window"},
	}
	var live map[hotkeys.Action]hotkeys.Binding
	if a.hotkeyMgr != nil {
		live = a.hotkeyMgr.Bindings()
	}
	out := make([]HotkeyVM, 0, len(labels))
	for _, l := range labels {
		b, ok := live[l.action]
		binding := ""
		if ok && !b.IsZero() {
			binding = b.String()
		}
		out = append(out, HotkeyVM{Action: string(l.action), Label: l.label, Binding: binding})
	}
	return out
}

// undoAvailable mirrors internal/snapshot's undo target search (pointer
// file first, then a pre-restore trigger scan). The pointer file is store
// data, not API, so this is a deliberate reach documented in
// the frontend notes; a wrong answer only greys a button.
func (a *App) undoAvailable(slot string) bool {
	if a.storeRoot != "" {
		data, err := os.ReadFile(filepath.Join(a.storeRoot, slot, "undo.json"))
		if err == nil {
			var p struct {
				SnapshotID string `json:"snapshotId"`
			}
			if json.Unmarshal(data, &p) == nil && p.SnapshotID != "" {
				if _, err := a.store.Get(slot, p.SnapshotID); err == nil {
					return true
				}
			}
		}
	}
	metas, err := a.store.List(slot)
	if err != nil {
		return false
	}
	for _, m := range metas {
		if m.Trigger == snapshot.TriggerPreRestore {
			return true
		}
	}
	return false
}

// SetActiveSlot switches which slot every action targets, and persists it.
func (a *App) SetActiveSlot(slot string) AppState {
	a.mu.Lock()
	if slotExists(a.slots, slot) {
		a.activeSlot = slot
		a.ui.ActiveSlot = slot
		_ = a.ui.save(uiStateDir())
	}
	a.mu.Unlock()
	return a.State()
}

// Timeline returns the active slot's grouped snapshot history.
func (a *App) Timeline() (TimelineVM, error) {
	_, slot := a.target()
	if a.store == nil || slot == "" {
		return TimelineVM{Slot: slot, Runs: []RunGroupVM{}}, nil
	}
	metas, err := a.store.List(slot)
	if err != nil {
		return TimelineVM{}, fmt.Errorf("listing snapshots: %w", err)
	}
	return groupTimeline(slot, metas), nil
}

// Live reads the live save pair and returns the "now" panel's state.
// Never an error: an unreadable file is a state to display, not a crash.
func (a *App) Live() LiveVM {
	saveDir, slot := a.target()
	if saveDir == "" || slot == "" {
		return LiveVM{Slot: slot, Available: false, Problem: "No save folder selected."}
	}
	key := a.cfg.Key()
	profileDoc, err := savefile.Load(filepath.Join(saveDir, slot+".sav"), key)
	if err != nil {
		return LiveVM{Slot: slot, Available: false, Problem: fmt.Sprintf("Couldn't read %s.sav right now. The game may be writing to it.", slot)}
	}
	runDoc, err := savefile.Load(filepath.Join(saveDir, slot+"TMP.sav"), key)
	if err != nil {
		return LiveVM{Slot: slot, Available: false, Problem: fmt.Sprintf("Couldn't read %sTMP.sav right now. The game may be writing to it.", slot)}
	}
	return liveVM(slot, profileDoc, runDoc)
}

// GameRunning reports whether Sephiria.exe is running right now.
func (a *App) GameRunning() bool {
	running, err := winproc.SephiriaRunning()
	if err != nil {
		a.mu.Lock()
		running = a.gameRunning
		a.mu.Unlock()
		return running
	}
	a.mu.Lock()
	a.gameRunning = running
	a.mu.Unlock()
	return running
}

// Take captures a snapshot of the active slot from the window.
func (a *App) Take(label string) ActionResult {
	res := a.doTake(snapshot.TriggerManual, label)
	return res
}

// Restore restores snapshot id into the live save directory.
func (a *App) Restore(id string, force bool) ActionResult {
	return a.doRestore(id, force)
}

// RestoreLatest restores the newest non-pre-restore snapshot.
func (a *App) RestoreLatest(force bool) ActionResult {
	return a.doRestoreLatest(force)
}

// Undo restores the pre-restore snapshot the last restore preserved.
func (a *App) Undo(force bool) ActionResult {
	return a.doUndo(force)
}

// RecoverIncomplete finishes an interrupted pair write by restoring the
// journaled snapshot.
func (a *App) RecoverIncomplete(force bool) ActionResult {
	saveDir, slot := a.target()
	id, ok, err := a.store.IncompleteRestore(slot)
	if err != nil {
		return ActionResult{Status: "error", Message: err.Error()}
	}
	if !ok {
		return ActionResult{Status: "error", Message: "No interrupted restore found."}
	}
	res := a.restoreCommon(saveDir, slot, id, force, "restore")
	return res
}

// DeleteSnapshot removes one snapshot permanently.
func (a *App) DeleteSnapshot(id string) error {
	_, slot := a.target()
	if err := a.store.Delete(slot, id); err != nil {
		a.logger.Log("delete", slot, id, "failed", err)
		return err
	}
	a.logger.Log("delete", slot, id, "ok", nil)
	a.emitChanged(slot)
	return nil
}

// SetPinned pins or unpins a snapshot (pinned snapshots are never pruned).
func (a *App) SetPinned(id string, pinned bool) error {
	_, slot := a.target()
	if err := a.store.Pin(slot, id, pinned); err != nil {
		return err
	}
	a.emitChanged(slot)
	return nil
}

// SetLabel renames a snapshot's label.
func (a *App) SetLabel(id, label string) error {
	_, slot := a.target()
	if err := a.store.Rename(slot, id, label); err != nil {
		return err
	}
	a.emitChanged(slot)
	return nil
}


// selection turns a request from the frontend into a store selection,
// resolving OlderThanHours against now.
func (r BulkDeleteRequest) selection(now time.Time) snapshot.DeleteSelection {
	sel := snapshot.DeleteSelection{
		IDs:        r.IDs,
		KeepPinned: r.KeepPinned,
		All:        r.All,
	}
	if r.OlderThanHours > 0 {
		sel.Before = now.Add(-time.Duration(r.OlderThanHours) * time.Hour)
	}
	return sel
}

// PreviewBulkDelete reports what BulkDelete would remove for the same
// request, without touching anything, so the confirmation can name a real
// count and size rather than a guess.
func (a *App) PreviewBulkDelete(req BulkDeleteRequest) (BulkDeleteVM, error) {
	_, slot := a.target()
	if slot == "" {
		return BulkDeleteVM{}, errors.New("no save slot is selected")
	}
	rep, err := a.store.Preview(slot, req.selection(time.Now()))
	if err != nil {
		return BulkDeleteVM{}, err
	}
	total, err := a.store.List(slot)
	if err != nil {
		return BulkDeleteVM{}, err
	}
	return BulkDeleteVM{
		Count:      rep.Count,
		Bytes:      rep.Bytes,
		KeptPinned: rep.KeptPinned,
		Remaining:  len(total) - rep.Count,
	}, nil
}

// BulkDelete permanently removes every snapshot the request covers. It is
// the only delete path that can take more than one snapshot at a time, and
// there is no undo for it: the confirmation in front of it is the safety.
func (a *App) BulkDelete(req BulkDeleteRequest) (BulkDeleteVM, error) {
	_, slot := a.target()
	if slot == "" {
		return BulkDeleteVM{}, errors.New("no save slot is selected")
	}

	rep, err := a.store.DeleteMany(slot, req.selection(time.Now()))
	if err != nil {
		a.logger.Log("bulk-delete", slot, "", "failed", err)
		// A partial delete still changed the store, so the timeline has
		// to be told even on the error path.
		if rep.Count > 0 {
			a.emitChanged(slot)
		}
		return BulkDeleteVM{}, err
	}

	a.logger.Log("bulk-delete", slot, fmt.Sprintf("%d snapshots", rep.Count), "ok", nil)
	if rep.Count > 0 {
		a.emitChanged(slot)
	}

	total, err := a.store.List(slot)
	if err != nil {
		return BulkDeleteVM{}, err
	}
	return BulkDeleteVM{
		Count:      rep.Count,
		Bytes:      rep.Bytes,
		KeptPinned: rep.KeptPinned,
		Remaining:  len(total),
	}, nil
}
// Detail loads a stored snapshot pair and decodes the full moment view.
func (a *App) Detail(id string) (DetailVM, error) {
	_, slot := a.target()
	profilePath, runPath := a.store.Paths(slot, id)
	key := a.cfg.Key()
	profileDoc, err := savefile.Load(profilePath, key)
	if err != nil {
		return DetailVM{}, fmt.Errorf("reading stored profile: %w", err)
	}
	runDoc, err := savefile.Load(runPath, key)
	if err != nil {
		return DetailVM{}, fmt.Errorf("reading stored run: %w", err)
	}
	return detailFromDocs(slot, id, profileDoc, runDoc), nil
}

// --- action cores, shared by bindings, hotkeys and the tray ---

func (a *App) doTake(trigger snapshot.Trigger, label string) ActionResult {
	saveDir, slot := a.target()
	if a.store == nil || saveDir == "" || slot == "" {
		return ActionResult{Status: "error", Message: "No save folder selected."}
	}
	meta, err := a.store.Take(saveDir, slot, trigger, label)
	if err != nil {
		if errors.Is(err, snapshot.ErrNoChange) {
			a.logger.Log("snapshot", slot, metaID(meta), "no-change", nil)
			res := ActionResult{Status: "unchanged", Message: copyNothingChanged}
			if meta != nil {
				vm := snapshotVM(*meta)
				res.Snapshot = &vm
			}
			a.emitChanged(slot)
			return res
		}
		a.logger.Log("snapshot", slot, "", "failed", err)
		return ActionResult{Status: "error", Message: friendlyError(err)}
	}

	// Prune beyond the configured cap; failure is non-fatal.
	if _, err := a.store.Prune(slot, a.cfg.MaxSnapshots); err != nil {
		a.logger.Log("prune", slot, "", "failed", err)
	}

	count := 0
	if metas, err := a.store.List(slot); err == nil {
		count = len(metas)
	}
	a.logger.Log("snapshot", slot, meta.ID, "ok", nil)

	vm := snapshotVM(*meta)
	msg := ""
	if vm.InRun {
		msg = copySnapshotSuccess(count, vm.Stage, vm.Floor, meta.TakenAt)
	} else {
		msg = fmt.Sprintf("Snapshot %d - in town, %s", count, formatClock(meta.TakenAt))
	}
	a.emitChanged(slot)
	return ActionResult{Status: "ok", Message: msg, Snapshot: &vm}
}

func (a *App) doRestore(id string, force bool) ActionResult {
	saveDir, slot := a.target()
	return a.restoreCommon(saveDir, slot, id, force, "restore")
}

func (a *App) doRestoreLatest(force bool) ActionResult {
	saveDir, slot := a.target()
	if a.store == nil || saveDir == "" || slot == "" {
		return ActionResult{Status: "error", Message: "No save folder selected."}
	}
	// Mirror RestoreLatest's own selection (newest non-pre-restore) so the
	// result message can name what was restored.
	metas, err := a.store.List(slot)
	if err != nil {
		return ActionResult{Status: "error", Message: friendlyError(err)}
	}
	for _, m := range metas {
		if m.Trigger == snapshot.TriggerPreRestore {
			continue
		}
		return a.restoreCommon(saveDir, slot, m.ID, force, "restore")
	}
	return ActionResult{Status: "error", Message: "No snapshots to restore yet. Press the snapshot hotkey during a run first."}
}

func (a *App) doUndo(force bool) ActionResult {
	saveDir, slot := a.target()
	if a.store == nil || saveDir == "" || slot == "" {
		return ActionResult{Status: "error", Message: "No save folder selected."}
	}
	err := a.store.Undo(saveDir, slot, snapshot.RestoreOptions{Force: force})
	if err != nil {
		return a.mapRestoreErr(slot, "undo", err)
	}
	a.logger.Log("undo", slot, "", "ok", nil)
	a.emitChanged(slot)
	live := a.Live()
	msg := "Restore undone."
	if live.Available && live.InRun {
		msg = fmt.Sprintf("Restore undone - back to %s, floor %d, level %d.", live.Stage, live.Floor, live.Level)
	}
	return ActionResult{Status: "ok", Message: msg}
}

func (a *App) restoreCommon(saveDir, slot, id string, force bool, action string) ActionResult {
	if a.store == nil || saveDir == "" || slot == "" {
		return ActionResult{Status: "error", Message: "No save folder selected."}
	}
	meta, err := a.store.Get(slot, id)
	if err != nil {
		return ActionResult{Status: "error", Message: friendlyError(err)}
	}
	if err := a.store.Restore(saveDir, slot, id, snapshot.RestoreOptions{Force: force}); err != nil {
		return a.mapRestoreErr(slot, action, err)
	}
	a.logger.Log(action, slot, id, "ok", nil)
	a.emitChanged(slot)

	vm := snapshotVM(*meta)
	msg := ""
	if vm.InRun {
		msg = copyRestoreDone(meta.TakenAt, vm.Stage, vm.Floor, vm.Level)
	} else {
		msg = fmt.Sprintf("Restored %s - in town. Undo available.", formatClock(meta.TakenAt))
	}
	return ActionResult{Status: "ok", Message: msg, Snapshot: &vm}
}

func (a *App) mapRestoreErr(slot, action string, err error) ActionResult {
	var gameRunning *snapshot.ErrGameRunning
	if errors.As(err, &gameRunning) {
		a.logger.Log(action, slot, "", "blocked", err)
		return ActionResult{Status: "blocked", Message: copyGameRunning}
	}
	a.logger.Log(action, slot, "", "failed", err)
	return ActionResult{Status: "error", Message: friendlyError(err)}
}

// friendlyError turns backend sentinel errors into UI copy and leaves the
// rest as they are (backend messages are already written for people).
func friendlyError(err error) string {
	switch {
	case errors.Is(err, snapshot.ErrNoSnapshots):
		return "No snapshots to restore yet. Press the snapshot hotkey during a run first."
	case errors.Is(err, snapshot.ErrNoPreRestoreSnapshot):
		return "Nothing to undo - no restore has happened yet."
	}
	var locked *snapshot.ErrFileLocked
	if errors.As(err, &locked) {
		return fmt.Sprintf("Couldn't read %s - the game is writing to it. Try again in a moment.", locked.FileName)
	}
	return err.Error()
}

func metaID(m *snapshot.Meta) string {
	if m == nil {
		return ""
	}
	return m.ID
}

// --- settings ---

// SetTheme persists the chosen theme token set.
func (a *App) SetTheme(theme string) error {
	if !validThemes[theme] {
		return fmt.Errorf("unknown theme %q", theme)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.ui.Theme = theme
	return a.ui.save(uiStateDir())
}

// SetSound toggles the notification sound cue.
func (a *App) SetSound(on bool) error {
	a.mu.Lock()
	a.cfg.SoundEnabled = on
	err := a.cfg.Save()
	a.mu.Unlock()
	if a.notifier != nil {
		a.notifier.SetSoundEnabled(on)
	}
	return err
}

// SetMaxSnapshots sets the per-slot prune cap.
func (a *App) SetMaxSnapshots(n int) error {
	if n < 1 {
		return fmt.Errorf("at least 1 snapshot must be kept")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.cfg.MaxSnapshots = n
	return a.cfg.Save()
}

// SetConfirmOnRestore toggles the restore confirmation dialog.
func (a *App) SetConfirmOnRestore(on bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.cfg.ConfirmOnRestore = on
	return a.cfg.Save()
}

// SetAllowForce toggles whether the interlock dialog offers "restore
// anyway" while the game is running.
func (a *App) SetAllowForce(on bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.cfg.AllowRestoreWhileGameRunning = on
	return a.cfg.Save()
}

// Rebind changes one action's global hotkey and persists it.
func (a *App) Rebind(action, bindingStr string) (HotkeyVM, error) {
	b, err := hotkeys.ParseBinding(bindingStr)
	if err != nil {
		return HotkeyVM{}, fmt.Errorf("%q is not a valid binding: %w", bindingStr, err)
	}
	act := hotkeys.Action(action)
	if err := a.hotkeyMgr.Rebind(act, b); err != nil {
		var taken *hotkeys.ErrBindingTaken
		if errors.As(err, &taken) {
			return HotkeyVM{}, fmt.Errorf("%s is already taken by another application", b.String())
		}
		return HotkeyVM{}, err
	}
	a.mu.Lock()
	if a.cfg.Hotkeys == nil {
		a.cfg.Hotkeys = map[string]string{}
	}
	a.cfg.Hotkeys[action] = b.String()
	err = a.cfg.Save()
	a.mu.Unlock()
	if err != nil {
		return HotkeyVM{}, err
	}
	return HotkeyVM{Action: action, Binding: b.String()}, nil
}

// ChooseSaveDir opens a directory picker, validates the choice, persists
// it and reloads slots. Returns the refreshed state either way.
func (a *App) ChooseSaveDir() (AppState, error) {
	current, _ := a.target()
	dir, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title:            "Select your Sephiria save folder (contains SLOT1.sav, SLOT2.sav, or SLOT3.sav)",
		DefaultDirectory: current,
	})
	if err != nil {
		return a.State(), err
	}
	if dir == "" {
		return a.State(), nil // cancelled
	}
	if err := profile.Validate(dir); err != nil {
		return a.State(), fmt.Errorf("that doesn't look like a Sephiria save folder: %w", err)
	}
	a.mu.Lock()
	a.applySaveDirLocked(dir)
	a.cfg.SaveDirOverride = dir
	saveErr := a.cfg.Save()
	a.mu.Unlock()
	if saveErr != nil {
		return a.State(), saveErr
	}
	return a.State(), nil
}

// ResetSaveDir clears the override and re-resolves automatically.
func (a *App) ResetSaveDir() AppState {
	a.mu.Lock()
	a.cfg.SaveDirOverride = ""
	_ = a.cfg.Save()
	a.mu.Unlock()
	a.resolveSaveDir()
	return a.State()
}

// SnapshotUsage reports the active slot's store footprint.
func (a *App) SnapshotUsage() (map[string]interface{}, error) {
	_, slot := a.target()
	count := 0
	if metas, err := a.store.List(slot); err == nil {
		count = len(metas)
	}
	size, err := a.store.TotalSize(slot)
	if err != nil {
		return nil, err
	}
	return map[string]interface{}{"count": count, "bytes": size}, nil
}

// OpenSnapshotsFolder opens the store's directory in Explorer.
func (a *App) OpenSnapshotsFolder() error {
	root, err := snapshot.DefaultRoot()
	if err != nil {
		return err
	}
	return exec.Command("explorer.exe", root).Start()
}

// OpenLogFolder opens the applog directory in Explorer.
func (a *App) OpenLogFolder() error {
	dir, err := config.Dir()
	if err != nil {
		return err
	}
	return exec.Command("explorer.exe", filepath.Join(dir, "log")).Start()
}

// HideWindow hides the window to the tray (the custom titlebar close).
func (a *App) HideWindow() {
	if a.ctx != nil {
		runtime.WindowHide(a.ctx)
	}
}

// MinimiseWindow minimises the window.
func (a *App) MinimiseWindow() {
	if a.ctx != nil {
		runtime.WindowMinimise(a.ctx)
	}
}

// ToggleMaximise toggles the window's maximised state.
func (a *App) ToggleMaximise() {
	if a.ctx != nil {
		runtime.WindowToggleMaximise(a.ctx)
	}
}

// Quit exits the whole app deliberately (Settings' quit button).
func (a *App) Quit() {
	a.quit()
}
