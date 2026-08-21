// This file (editor.go) is the Editor screen itself: a ui/shell.Screen
// implementation -- the source selector, load orchestration, and the save
// flow. See editor_doc.go for the pure document-editing core this drives,
// editor_curated.go for the Curated tier, and editor_raw.go for the Raw
// tier.
//
// Concurrency follows the same asyncQueue pattern ui/screens/snapshots.go
// uses (see async.go): disk work runs off the UI goroutine and hands its
// result back through a small queued closure applied on the next Layout
// call. Every field below is otherwise touched only from Layout or a queued
// apply closure, i.e. only ever from the UI/render goroutine -- this screen
// registers no hotkey callback, so unlike Snapshots it has no field that a
// second goroutine ever touches directly.
package screens

import (
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/b0nes/sephiria-save-manager/internal/applog"
	"github.com/b0nes/sephiria-save-manager/internal/config"
	"github.com/b0nes/sephiria-save-manager/internal/notify"
	"github.com/b0nes/sephiria-save-manager/internal/profile"
	"github.com/b0nes/sephiria-save-manager/internal/savefile"
	"github.com/b0nes/sephiria-save-manager/internal/schema"
	"github.com/b0nes/sephiria-save-manager/internal/snapshot"
	"github.com/b0nes/sephiria-save-manager/internal/winproc"
	"github.com/b0nes/sephiria-save-manager/ui/components"
	"github.com/b0nes/sephiria-save-manager/ui/theme"
)

// editorSourceKind identifies where the loaded document pair came from.
type editorSourceKind int

const (
	editorSourceLive editorSourceKind = iota
	editorSourceSnapshot
)

// editorTab selects which of the Editor screen's two tiers is showing.
type editorTab int

const (
	editorTabCurated editorTab = iota
	editorTabRaw
)

// EditorDeps is everything the Editor screen needs from outside: the
// backend collaborators (the same shapes ui/screens.Deps gives Snapshots),
// the resolved save directory and slot list, and a way to pull the
// snapshot most recently chosen via Snapshots' "Open in editor" row action:
// the Editor screen calls SelectedForEditor() after being navigated to (see
// checkIncomingSelection). SelectedForEditor is nil-safe -- a test, or a
// caller that hasn't wired a Snapshots screen up yet, may omit it.
type EditorDeps struct {
	Store    *snapshot.Store
	Config   *config.Config
	Notifier *notify.Notifier
	Logger   *applog.Logger

	SaveDir string
	Slots   []profile.Slot
	Slot    string

	SelectedForEditor func() (snapshot.Meta, bool)
	Invalidate        func()
}

// Editor is the Editor screen: a ui/shell.Screen implementation. The zero
// value is not usable; construct with NewEditor.
type Editor struct {
	store    *snapshot.Store
	cfg      *config.Config
	notifier *notify.Notifier
	logger   *applog.Logger

	saveDir           string
	slots             []profile.Slot
	selectedForEditor func() (snapshot.Meta, bool)

	asyncQ asyncQueue[*Editor]

	loaded             bool
	loadPending        bool // true while an async loadSource is in flight, so checkIncomingSelection's Live fallback doesn't re-trigger it every frame
	sourceKind         editorSourceKind
	slot               string
	profile            *loadedDoc
	run                *loadedDoc
	lastSnapshotMeta   *snapshot.Meta
	snapshotLabel      string
	consumedSnapshotID string

	tab editorTab

	// Top bar.
	slotClicks               []widget.Clickable
	snapshotBtn              widget.Clickable
	reloadBtn                widget.Clickable
	saveBtn                  widget.Clickable
	curatedTabBtn, rawTabBtn widget.Clickable

	// Curated tier -- see editor_curated.go.
	curatedList         widget.List
	curatedGroupHeights []int // measured heights cache; see layoutCuratedScrollList
	curatedRows         map[string]*curatedRow
	curatedGroups       []curatedGroupSpec

	// Raw tier -- see editor_raw.go.
	rawFile           editorFile
	rawFileProfileBtn widget.Clickable
	rawFileRunBtn     widget.Clickable
	rawFilter         widget.Editor
	rawFilterFocused  bool
	rawTable          *components.TableState
	rawRows           *rawRows
	rawSelectedKey    string
	rawAddBtn         widget.Clickable
	rawDeleteBtn      widget.Clickable

	editBool      widget.Bool
	editText      widget.Editor
	editTextFocus bool
	editMultiline widget.Editor
	editFormatBtn widget.Clickable
	editApplyBtn  widget.Clickable
	editRevertBtn widget.Clickable

	modal *editorModal
}

// NewEditor builds an Editor screen from deps. It does not touch disk;
// loading is lazy, deferred until Layout first runs (the Editor screen only
// loads once it has actually been navigated to).
func NewEditor(deps EditorDeps) *Editor {
	e := &Editor{
		store:             deps.Store,
		cfg:               deps.Config,
		notifier:          deps.Notifier,
		logger:            deps.Logger,
		saveDir:           deps.SaveDir,
		slots:             deps.Slots,
		selectedForEditor: deps.SelectedForEditor,
		slot:              deps.Slot,
		slotClicks:        make([]widget.Clickable, len(deps.Slots)),
		rawTable:          components.NewTableState(),
		rawRows:           newRawRows(),
	}
	e.asyncQ.Invalidate = deps.Invalidate
	e.curatedGroups = buildCuratedGroups()
	e.curatedRows = make(map[string]*curatedRow, len(schema.Catalog()))
	for _, g := range e.curatedGroups {
		for _, spec := range g.specs {
			e.curatedRows[spec.Key] = &curatedRow{spec: spec, file: fileForGroup(spec.Group)}
		}
	}
	e.rawFilter.SingleLine = true
	e.rawFilter.Submit = false
	e.editText.SingleLine = true
	e.editText.Submit = true
	return e
}

// Title implements ui/shell.Screen.
func (e *Editor) Title() string { return "Editor" }

// --- async plumbing: see asyncQueue in async.go, shared with Snapshots ---

func (e *Editor) async(work func() func(*Editor)) { e.asyncQ.run(work) }
func (e *Editor) drainPending()                   { e.asyncQ.drain(e) }

// --- source loading ---

// docFor resolves which loadedDoc a given file belongs to. Safe to call
// before anything is loaded (returns nil).
func (e *Editor) docFor(f editorFile) *loadedDoc {
	if f == fileRun {
		return e.run
	}
	return e.profile
}

// changedTotal is the combined change count across both loaded files.
func (e *Editor) changedTotal() int {
	if !e.loaded {
		return 0
	}
	return e.profile.changedCount() + e.run.changedCount()
}

// checkIncomingSelection pulls a fresh "Open in editor" selection, if any.
// Layout is only ever called on the shell's currently active screen (see
// ui/shell/shell.go's layoutContent), so being called at all is this
// screen's "just became visible" signal, checked every frame it stays
// visible. A snapshot ID is only ever consumed once (consumedSnapshotID),
// and the very first time this screen is shown with nothing loaded yet, it
// falls back to loading the live pair.
func (e *Editor) checkIncomingSelection() {
	if e.selectedForEditor != nil {
		if meta, ok := e.selectedForEditor(); ok && meta.ID != e.consumedSnapshotID {
			e.consumedSnapshotID = meta.ID
			e.loadSource(editorSourceSnapshot, &meta)
			return
		}
	}
	if !e.loaded && !e.loadPending {
		e.loadSource(editorSourceLive, nil)
	}
}

// loadSource loads a document pair -- either the live SLOT{N} pair
// (kind == editorSourceLive, using slotOverride if non-empty, else e.slot)
// or a stored snapshot's pair (editorSourceSnapshot) -- off the UI
// goroutine, then populates every widget from it. If unsaved edits exist,
// it confirms discarding them first.
func (e *Editor) loadSource(kind editorSourceKind, meta *snapshot.Meta) {
	if e.loaded && e.changedTotal() > 0 {
		n := e.changedTotal()
		e.modal = &editorModal{
			kind:        editorModalConfirm,
			title:       "Discard changes?",
			body:        fmt.Sprintf("Loading a different source will discard %d unsaved change(s) that haven't been saved. Continue?", n),
			actionLabel: "Discard and load",
			actionKind:  components.DangerFill,
			onAccept:    func() { e.startLoad(kind, meta) },
		}
		return
	}
	e.startLoad(kind, meta)
}

func (e *Editor) startLoad(kind editorSourceKind, meta *snapshot.Meta) {
	var slot, profilePath, runPath string
	if kind == editorSourceSnapshot && meta != nil {
		slot = meta.Slot
		profilePath, runPath = e.store.Paths(meta.Slot, meta.ID)
	} else {
		kind = editorSourceLive
		slot = e.slot
		profilePath = filepath.Join(e.saveDir, slot+".sav")
		runPath = filepath.Join(e.saveDir, slot+"TMP.sav")
	}
	key := e.cfg.Key()
	metaCopy := meta
	e.loadPending = true

	e.async(func() func(*Editor) {
		profileDoc, profileErr := savefile.Load(profilePath, key)
		runDoc, runErr := savefile.Load(runPath, key)
		return func(e *Editor) {
			e.loadPending = false
			if profileErr != nil {
				e.showError("Editor", "Couldn't load "+filepath.Base(profilePath)+": "+profileErr.Error())
				return
			}
			if runErr != nil {
				e.showError("Editor", "Couldn't load "+filepath.Base(runPath)+": "+runErr.Error())
				return
			}
			e.loaded = true
			e.sourceKind = kind
			e.slot = slot
			e.profile = newLoadedDoc(slot+".sav", profileDoc)
			e.run = newLoadedDoc(slot+"TMP.sav", runDoc)
			if kind == editorSourceSnapshot && metaCopy != nil {
				m := *metaCopy
				e.lastSnapshotMeta = &m
				e.snapshotLabel = fmt.Sprintf("Snapshot %s (%s)", formatClock(m.TakenAt), m.Slot)
			}
			e.populateAfterLoad()
		}
	})
}

// populateAfterLoad refreshes every widget from the freshly loaded
// e.profile/e.run. UI-thread only.
func (e *Editor) populateAfterLoad() {
	e.populateCuratedRows()
	// A different document can show a different subset of a group's
	// fields (see populateCuratedRows' visible flag), which changes that
	// group's rendered height -- drop the cached heights layoutCuratedScrollList
	// measured against the PREVIOUS document rather than let them go
	// stale until each group happens to scroll back into view.
	e.curatedGroupHeights = nil
	e.rawFile = fileProfile
	e.rawRows.setDoc(e.docFor(e.rawFile))
	e.clearRawSelection()
}

func (e *Editor) onSlotPicked(slot string) {
	if e.loaded && e.sourceKind == editorSourceLive && slot == e.slot {
		return
	}
	e.slot = slot
	e.loadSource(editorSourceLive, nil)
}

func (e *Editor) onSnapshotSourcePicked() {
	if e.lastSnapshotMeta == nil {
		return
	}
	if e.loaded && e.sourceKind == editorSourceSnapshot {
		return
	}
	m := *e.lastSnapshotMeta
	e.loadSource(editorSourceSnapshot, &m)
}

func (e *Editor) onReloadClicked() {
	if !e.loaded {
		return
	}
	if e.sourceKind == editorSourceSnapshot && e.lastSnapshotMeta != nil {
		m := *e.lastSnapshotMeta
		e.loadSource(editorSourceSnapshot, &m)
		return
	}
	e.loadSource(editorSourceLive, nil)
}

// --- field edit commit path ---

// errEditCanceled is returned internally by finalizeFieldEdit's Danger path
// bookkeeping; callers of commitFieldEdit never see it directly since a
// Danger confirmation is asynchronous here (Gio has no blocking modal) --
// see commitFieldEdit's doc comment.
var errEditCanceled = errors.New("screens: edit canceled")

// commitFieldEdit is the single path both the Curated and Raw tiers use to
// commit a field's new value: schema-level validation (bounds, format) for
// any key that has a catalog entry, then either an immediate commit or --
// for a Danger field whose value is actually changing -- a confirmation
// modal whose acceptance performs the same commit. revert is called
// immediately on a validation failure (there is nothing to confirm) and,
// asynchronously, if a Danger confirmation is declined -- it resets
// whatever widget displayed the tentative value back to what's actually
// committed in the document.
func (e *Editor) commitFieldEdit(ld *loadedDoc, key, newValue string, revert func()) {
	if spec, ok := schema.Lookup(key); ok {
		if err := spec.Validate(newValue); err != nil {
			e.showError("Edit field", spec.Label+": "+err.Error())
			if revert != nil {
				revert()
			}
			return
		}
		if spec.Danger {
			cur, _ := ld.doc.Get(key)
			if cur.Value != newValue {
				e.modal = &editorModal{
					kind:        editorModalConfirm,
					title:       "Confirm risky edit",
					body:        "Edit " + spec.Label + "?\n\n" + spec.Help + "\n\nApply this change anyway?",
					actionLabel: "Apply",
					actionKind:  components.DangerFill,
					onAccept:    func() { e.finalizeFieldEdit(ld, key, newValue) },
					onCancel:    revert,
				}
				return
			}
		}
	}
	e.finalizeFieldEdit(ld, key, newValue)
}

func (e *Editor) finalizeFieldEdit(ld *loadedDoc, key, newValue string) {
	if err := ld.setValue(key, newValue); err != nil {
		e.showError("Edit field", err.Error())
		return
	}
	if ld == e.docFor(e.rawFile) {
		e.rawRows.refresh()
	}
}

// --- focus / navigation on a save-validation failure ---

// focusField switches to whichever tier shows key (Curated, if it's a
// catalog field; Raw otherwise, clearing the filter and switching the file
// selector if needed) so the save flow's "focus the first offender" step
// is visible to the user.
func (e *Editor) focusField(key string, file editorFile) {
	if _, ok := e.curatedRows[key]; ok {
		e.tab = editorTabCurated
		return
	}
	e.tab = editorTabRaw
	if e.rawFile != file {
		e.rawFile = file
		e.rawRows.setDoc(e.docFor(e.rawFile))
	}
	if e.rawFilter.Text() != "" {
		e.rawFilter.SetText("")
		e.rawRows.setFilter("")
	}
	if row, ok := e.rawRows.RowForKey(key); ok {
		e.rawTable.Selected = row
		e.selectRawRow(row)
	}
}

// --- Save flow (the editor spec: "Save flow, order matters") ---
//
//  1. Validate every changed field against its FieldSpec. Refuse on any
//     failure and focus the first offender.
//  2. Check the game-running interlock.
//  3. Take a pre-edit snapshot via the store.
//  4. Render, encrypt, and write both files atomically -- always both,
//     even if only one changed, so a no-op Save exercises the identical
//     path FR-10 requires.
//  5. Read the file back, decrypt, and confirm the changed fields hold the
//     intended values. Only then report success.

func (e *Editor) onSaveClicked() {
	if !e.loaded {
		return
	}
	runChanges := e.run.changes()
	profileChanges := e.profile.changes()

	if key, verr := validateChanges(runChanges); verr != nil {
		e.focusField(key, fileRun)
		e.showError("Can't save", verr.Error())
		return
	}
	if key, verr := validateChanges(profileChanges); verr != nil {
		e.focusField(key, fileProfile)
		e.showError("Can't save", verr.Error())
		return
	}
	e.doSave(false)
}

// errEditorGameRunning signals that saveIO refused (step 2) because
// Sephiria.exe is running and force was false.
type errEditorGameRunning struct{}

func (errEditorGameRunning) Error() string {
	return "Sephiria is running -- refusing to save (close the game, or choose to save anyway)"
}

func (e *Editor) doSave(force bool) {
	slot, saveDir, key := e.slot, e.saveDir, e.cfg.Key()
	profileDoc, runDoc := e.profile.doc, e.run.doc
	profileChanges, runChanges := e.profile.changes(), e.run.changes()

	if !force && e.cfg.AllowRestoreWhileGameRunning {
		force = true
		if running, _ := winproc.SephiriaRunning(); running {
			e.notifier.Info("Saving while Sephiria is running", CopyGameRunning)
		}
	}

	e.async(func() func(*Editor) {
		preEditID, err := e.saveIO(force, saveDir, slot, key, profileDoc, runDoc, profileChanges, runChanges)
		return func(e *Editor) { e.handleSaveResult(preEditID, err) }
	})
}

// saveIO performs the actual off-UI-thread work for steps 2-5.
func (e *Editor) saveIO(force bool, saveDir, slot string, key []byte, profileDoc, runDoc *savefile.Document, profileChanges, runChanges []fieldChange) (preEditID string, err error) {
	if !force {
		running, err := winproc.SephiriaRunning()
		if err != nil {
			return "", fmt.Errorf("checking whether Sephiria is running: %w", err)
		}
		if running {
			return "", errEditorGameRunning{}
		}
	}

	preEditMeta, err := e.store.Take(saveDir, slot, snapshot.TriggerPreEdit, "")
	if err != nil && !errors.Is(err, snapshot.ErrNoChange) {
		return "", fmt.Errorf("could not preserve the current state first: %w", err)
	}
	if preEditMeta != nil {
		preEditID = preEditMeta.ID
	}

	profilePath := filepath.Join(saveDir, slot+".sav")
	runPath := filepath.Join(saveDir, slot+"TMP.sav")

	profileRaw, err := encryptDoc(profileDoc, key)
	if err != nil {
		return preEditID, fmt.Errorf("encoding %s.sav: %w", slot, err)
	}
	runRaw, err := encryptDoc(runDoc, key)
	if err != nil {
		return preEditID, fmt.Errorf("encoding %sTMP.sav: %w", slot, err)
	}

	// Same staged/verified/moved-together sequence Restore uses
	// (internal/snapshot's atomic pair write), rolling back if the second
	// move fails, so an interrupted save can't leave a mixed pair.
	if err := e.store.WritePair(saveDir, slot, profileRaw, runRaw, preEditMeta); err != nil {
		return preEditID, fmt.Errorf("saving %s: %w", slot, err)
	}

	reloadedProfile, err := savefile.Load(profilePath, key)
	if err != nil {
		return preEditID, fmt.Errorf("re-reading %s.sav after saving: %w", slot, err)
	}
	reloadedRun, err := savefile.Load(runPath, key)
	if err != nil {
		return preEditID, fmt.Errorf("re-reading %sTMP.sav after saving: %w", slot, err)
	}
	if err := verifyChangesApplied(reloadedProfile, profileChanges); err != nil {
		return preEditID, fmt.Errorf("save verification failed: %w", err)
	}
	if err := verifyChangesApplied(reloadedRun, runChanges); err != nil {
		return preEditID, fmt.Errorf("save verification failed: %w", err)
	}
	return preEditID, nil
}

func (e *Editor) handleSaveResult(preEditID string, err error) {
	if err == nil {
		e.logger.Log("edit-save", e.slot, preEditID, "ok", nil)
		e.profile.resetBaseline()
		e.run.resetBaseline()
		e.rawRows.refresh()
		e.notifier.Success("Saved", fmt.Sprintf("%s and %sTMP.sav saved.", e.slot, e.slot))
		go e.pruneAfterSave(e.slot)
		return
	}

	var running errEditorGameRunning
	if errors.As(err, &running) {
		e.logger.Log("edit-save", e.slot, preEditID, "blocked", err)
		e.handleGameRunning()
		return
	}
	e.logger.Log("edit-save", e.slot, preEditID, "failed", err)
	e.showError("Save failed", err.Error())
}

// pruneAfterSave deletes slot's oldest snapshots beyond cfg.MaxSnapshots,
// mirroring Snapshots.pruneAfterSnapshot -- kept as its own small method
// (rather than shared) since the two screens have no reference to each
// other, per this phase's screen-decoupled architecture.
func (e *Editor) pruneAfterSave(slot string) {
	max := e.cfg.MaxSnapshots
	if max <= 0 {
		max = 50
	}
	_, _ = e.store.Prune(slot, max)
}

func (e *Editor) handleGameRunning() {
	if e.cfg.AllowRestoreWhileGameRunning {
		e.notifier.Info("Saving while Sephiria is running", CopyGameRunning)
		e.doSave(true)
		return
	}
	e.modal = &editorModal{
		kind:  editorModalGameRunning,
		title: "Sephiria is running",
		body:  CopyGameRunning,
		onChoice: func(choice int) {
			switch choice {
			case 0: // Close game and save
				e.closeGameAndSave()
			case 1: // Save anyway
				e.doSave(true)
			default: // Cancel
			}
		},
	}
}

func (e *Editor) closeGameAndSave() {
	e.async(func() func(*Editor) {
		exited, err := closeSephiriaWindows(10 * time.Second)
		return func(e *Editor) {
			if err != nil {
				e.showError("Couldn't close Sephiria", err.Error())
				return
			}
			if !exited {
				e.showError("Sephiria didn't close",
					"Sephiria did not exit within 10 seconds. Nothing was saved - close it yourself and try again.")
				return
			}
			e.doSave(false)
		}
	})
}

func (e *Editor) showError(title, body string) {
	e.modal = &editorModal{kind: editorModalError, title: title, body: body}
}

// --- Layout ---

// Layout implements ui/shell.Screen.
func (e *Editor) Layout(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	e.drainPending()
	e.checkIncomingSelection()
	e.handleInput(gtx)

	return layout.Stack{}.Layout(gtx,
		layout.Stacked(func(gtx layout.Context) layout.Dimensions {
			return e.layoutBody(gtx, th)
		}),
		layout.Expanded(func(gtx layout.Context) layout.Dimensions {
			if e.modal == nil {
				return layout.Dimensions{}
			}
			return e.layoutModal(gtx, th)
		}),
	)
}

func (e *Editor) handleInput(gtx layout.Context) {
	for i := range e.slots {
		if e.slotClicks[i].Clicked(gtx) {
			e.onSlotPicked(e.slots[i].Name)
		}
	}
	if e.snapshotBtn.Clicked(gtx) {
		e.onSnapshotSourcePicked()
	}
	if e.reloadBtn.Clicked(gtx) {
		e.onReloadClicked()
	}
	if e.saveBtn.Clicked(gtx) {
		e.onSaveClicked()
	}
	if e.curatedTabBtn.Clicked(gtx) {
		e.tab = editorTabCurated
	}
	if e.rawTabBtn.Clicked(gtx) {
		e.tab = editorTabRaw
	}
	e.handleCuratedInput(gtx)
	e.handleRawInput(gtx)
	e.handleModalInput(gtx)
}

func (e *Editor) layoutBody(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	if !e.loaded {
		return components.Card(gtx, th, 0, func(gtx layout.Context) layout.Dimensions {
			lbl := material.Label(th.Material, th.Tokens.Body.Size, "Loading...")
			lbl.Color = th.Tokens.InkSoft
			return lbl.Layout(gtx)
		})
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return e.layoutSourceCard(gtx, th) }),
		layout.Rigid(layout.Spacer{Height: theme.CardGap}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return e.layoutTabPicker(gtx, th) }),
		layout.Rigid(layout.Spacer{Height: theme.Space8}.Layout),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			if e.tab == editorTabRaw {
				return e.layoutRawTab(gtx, th)
			}
			return e.layoutCuratedTab(gtx, th)
		}),
		layout.Rigid(layout.Spacer{Height: theme.CardGap}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return e.layoutSaveBar(gtx, th) }),
	)
}

func (e *Editor) layoutSourceCard(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	return components.Card(gtx, th, 0, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return e.layoutSourcePicker(gtx, th) }),
			layout.Rigid(layout.Spacer{Height: theme.Space8}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				lbl := material.Label(th.Material, th.Tokens.Caption.Size, e.sourceDetail())
				lbl.Color = th.Tokens.InkFaint
				return lbl.Layout(gtx)
			}),
		)
	})
}

func (e *Editor) sourceDetail() string {
	if e.sourceKind == editorSourceSnapshot {
		return fmt.Sprintf("%s + %sTMP.sav - SNAPSHOT: Save will overwrite the LIVE save directory with this (edited) content.", e.slot, e.slot)
	}
	return fmt.Sprintf("%s + %sTMP.sav - LIVE: Save writes directly into the save directory.", e.slot, e.slot)
}

func (e *Editor) layoutSourcePicker(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	var children []layout.FlexChild
	for i := range e.slots {
		i := i
		kind := components.Secondary
		if e.sourceKind == editorSourceLive && e.slots[i].Name == e.slot {
			kind = components.Primary
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return components.Button(gtx, th, &e.slotClicks[i], kind, "Live "+e.slots[i].Name, true)
		}), layout.Rigid(layout.Spacer{Width: theme.Space8}.Layout))
	}
	if e.snapshotLabel != "" {
		kind := components.Secondary
		if e.sourceKind == editorSourceSnapshot {
			kind = components.Primary
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return components.Button(gtx, th, &e.snapshotBtn, kind, e.snapshotLabel, true)
		}), layout.Rigid(layout.Spacer{Width: theme.Space8}.Layout))
	}
	children = append(children,
		layout.Flexed(1, layout.Spacer{}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return components.Button(gtx, th, &e.reloadBtn, components.Secondary, "Reload", true)
		}),
	)
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
}

func (e *Editor) layoutTabPicker(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	curatedKind := components.Secondary
	rawKind := components.Secondary
	if e.tab == editorTabCurated {
		curatedKind = components.Primary
	} else {
		rawKind = components.Primary
	}
	return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return components.Button(gtx, th, &e.curatedTabBtn, curatedKind, "Curated", true)
		}),
		layout.Rigid(layout.Spacer{Width: theme.Space8}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return components.Button(gtx, th, &e.rawTabBtn, rawKind, "Raw", true)
		}),
	)
}

func (e *Editor) layoutSaveBar(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	return components.Card(gtx, th, 0, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				lbl := material.Label(th.Material, th.Tokens.Body.Size, fmt.Sprintf("%d changed", e.changedTotal()))
				lbl.Color = th.Tokens.InkSoft
				return lbl.Layout(gtx)
			}),
			layout.Flexed(1, layout.Spacer{}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return components.Button(gtx, th, &e.saveBtn, components.Primary, "Save", true)
			}),
		)
	})
}

// --- modal ---

type editorModalKind int

const (
	editorModalConfirm editorModalKind = iota
	editorModalError
	editorModalGameRunning
	editorModalAddField
)

// editorModal is the Editor screen's single active modal, if any -- the
// same one-dialog-at-a-time shape ui/screens/dialogs.go's modal uses for
// Snapshots, kept as a distinct type since the two screens share no state.
type editorModal struct {
	kind  editorModalKind
	title string
	body  string

	actionLabel string
	actionKind  components.ButtonKind
	onAccept    func()
	onCancel    func()

	onChoice func(choice int)

	// editorModalAddField only.
	keyEditor    widget.Editor
	valueEditor  widget.Editor
	typeClicks   [4]widget.Clickable
	typeSelected int
	onAdd        func(key string, typ savefile.ValueType, value string)

	blocker widget.Clickable
	btns    [3]widget.Clickable
}

var addFieldTypeLabels = [4]string{"string", "int", "float", "bool"}
var addFieldTypeValues = [4]savefile.ValueType{savefile.TypeString, savefile.TypeInt, savefile.TypeFloat, savefile.TypeBool}

func (e *Editor) handleModalInput(gtx layout.Context) {
	m := e.modal
	if m == nil {
		return
	}
	switch m.kind {
	case editorModalConfirm:
		if m.btns[0].Clicked(gtx) {
			accept := m.onAccept
			e.modal = nil
			if accept != nil {
				accept()
			}
			return
		}
		if m.btns[1].Clicked(gtx) {
			cancel := m.onCancel
			e.modal = nil
			if cancel != nil {
				cancel()
			}
		}
	case editorModalError:
		if m.btns[0].Clicked(gtx) {
			e.modal = nil
		}
	case editorModalGameRunning:
		for i := 0; i < 3; i++ {
			if m.btns[i].Clicked(gtx) {
				choice := m.onChoice
				e.modal = nil
				if choice != nil {
					choice(i)
				}
				return
			}
		}
	case editorModalAddField:
		for i := range m.typeClicks {
			if m.typeClicks[i].Clicked(gtx) {
				m.typeSelected = i
			}
		}
		if m.btns[0].Clicked(gtx) {
			key := m.keyEditor.Text()
			value := m.valueEditor.Text()
			typ := addFieldTypeValues[m.typeSelected]
			onAdd := m.onAdd
			e.modal = nil
			if onAdd != nil {
				onAdd(key, typ, value)
			}
			return
		}
		if m.btns[1].Clicked(gtx) {
			e.modal = nil
		}
	}
}

func (e *Editor) layoutModal(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	m := e.modal
	switch m.kind {
	case editorModalConfirm:
		return components.Modal(gtx, th, &m.blocker, m.title, modalBodyLabel(th, m.body), []components.ModalButton{
			{Label: m.actionLabel, Button: &m.btns[0], Kind: m.actionKind, Enabled: true},
			{Label: "Cancel", Button: &m.btns[1], Kind: components.Ghost, Enabled: true},
		})
	case editorModalError:
		return components.Modal(gtx, th, &m.blocker, m.title, modalBodyLabel(th, m.body), []components.ModalButton{
			{Label: "OK", Button: &m.btns[0], Kind: components.DangerFill, Enabled: true},
		})
	case editorModalGameRunning:
		return components.Modal(gtx, th, &m.blocker, m.title, modalBodyLabel(th, m.body), []components.ModalButton{
			{Label: "Close game and save", Button: &m.btns[0], Kind: components.Primary, Enabled: true},
			{Label: "Save anyway", Button: &m.btns[1], Kind: components.DangerFill, Enabled: true},
			{Label: "Cancel", Button: &m.btns[2], Kind: components.Secondary, Enabled: true},
		})
	case editorModalAddField:
		return components.Modal(gtx, th, &m.blocker, m.title, func(gtx layout.Context) layout.Dimensions {
			return e.layoutAddFieldForm(gtx, th, m)
		}, []components.ModalButton{
			{Label: "Add", Button: &m.btns[0], Kind: components.Primary, Enabled: true},
			{Label: "Cancel", Button: &m.btns[1], Kind: components.Ghost, Enabled: true},
		})
	default:
		return layout.Dimensions{}
	}
}

func (e *Editor) layoutAddFieldForm(gtx layout.Context, th *theme.Theme, m *editorModal) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return boxedTextField(gtx, th, "Key", "", &m.keyEditor)
		}),
		layout.Rigid(layout.Spacer{Height: theme.Space8}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return components.Field(gtx, th, "Type", "", func(gtx layout.Context) layout.Dimensions {
				children := make([]layout.FlexChild, 0, len(addFieldTypeLabels)*2)
				for i, label := range addFieldTypeLabels {
					i, label := i, label
					kind := components.Secondary
					if m.typeSelected == i {
						kind = components.Primary
					}
					children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return components.Button(gtx, th, &m.typeClicks[i], kind, label, true)
					}))
					if i != len(addFieldTypeLabels)-1 {
						children = append(children, layout.Rigid(layout.Spacer{Width: theme.Space8}.Layout))
					}
				}
				return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, children...)
			})
		}),
		layout.Rigid(layout.Spacer{Height: theme.Space8}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return boxedTextField(gtx, th, "Value", "", &m.valueEditor)
		}),
	)
}
