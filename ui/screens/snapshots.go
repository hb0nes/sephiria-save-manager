// Package screens holds the real, Gio based screens that plug into
// ui/shell's Screen interface: Snapshots, Editor, and Settings.
//
// This file (snapshots.go) is the Snapshots screen: profile card, action
// row, virtualized snapshot table, row-action buttons, plus construction,
// background-refresh plumbing, and the
// snapshot/restore/undo/rename/pin/delete/reveal/open-in-editor action
// pipeline. See dialogs.go for the modal (confirm / info / error /
// game-running-interlock / rename) state machine, and model.go / format.go
// for the table row source and copy.
//
// Concurrency: disk and syscall work runs off the UI goroutine through
// asyncQueue (async.go), which queues a closure to apply the result on the
// next Layout call. Every field below except slot (see currentSlot/setSlot)
// and selectedForEditor (see SelectedForEditor/setSelectedForEditor) is
// therefore read and written ONLY from inside Layout or a queued apply
// closure -- both of which only ever run on whatever goroutine calls
// Layout, i.e. the UI/render goroutine.
package screens

import (
	"fmt"
	"image"
	"path/filepath"
	"sync"
	"time"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/b0nes/sephiria-save-manager/internal/applog"
	"github.com/b0nes/sephiria-save-manager/internal/config"
	"github.com/b0nes/sephiria-save-manager/internal/notify"
	"github.com/b0nes/sephiria-save-manager/internal/profile"
	"github.com/b0nes/sephiria-save-manager/internal/savefile"
	"github.com/b0nes/sephiria-save-manager/internal/snapshot"
	"github.com/b0nes/sephiria-save-manager/internal/summary"
	"github.com/b0nes/sephiria-save-manager/internal/winproc"
	"github.com/b0nes/sephiria-save-manager/ui/components"
	"github.com/b0nes/sephiria-save-manager/ui/theme"
)

// Table column widths (device independent pixels): sized generously enough
// for the widest realistic value in each column plus its header. Label and
// Stage carry Flex (2 and 1: Label, the free text field, still gets the
// larger share) so slack on a wide viewport splits between the two of them
// instead of piling entirely onto Label -- see components.Column's and
// components.Table's own doc comments. Floor's Width is 70, not narrower:
// Overline's uppercase plus letter tracking (see theme.OverlineText) makes
// "FLOOR" render wider than its five letters alone suggest, matching
// State's own 70dp for the same five letter header shape.
var snapshotTableColumns = []components.Column{
	{Title: "Taken", Width: 90, Align: components.AlignStart},
	{Title: "Label", Width: 220, Align: components.AlignStart, Flex: 2},
	{Title: "State", Width: 70, Align: components.AlignStart},
	{Title: "Stage", Width: 130, Align: components.AlignStart, Flex: 1},
	{Title: "Floor", Width: 70, Align: components.AlignEnd},
	{Title: "Lv", Width: 50, Align: components.AlignEnd},
	{Title: "HP", Width: 70, Align: components.AlignEnd},
	{Title: "Time", Width: 70, Align: components.AlignEnd},
}

// Deps is everything Snapshots needs from outside: the backend
// collaborators, the resolved save directory and slot list, and a way to
// wake the window up after background work completes. Snapshots itself does
// no disk probing at construction time, which keeps it trivial to build
// against a synthetic Deps in a test.
type Deps struct {
	Store    *snapshot.Store
	Config   *config.Config
	Notifier *notify.Notifier
	Logger   *applog.Logger

	SaveDir string
	Slots   []profile.Slot // slots whose profile file exists, SLOT1..3 order
	Slot    string         // initially selected slot; caller has already validated it's in Slots

	// Invalidate wakes the owning window up so a queued background result
	// gets applied on the next frame. See ui/shell.NewWindow/Run: it should
	// be set to the *app.Window's own Invalidate method. Nil-safe -- tests,
	// and any caller that doesn't yet have a window, may omit it.
	Invalidate func()
}

// Snapshots is the Snapshots screen: a ui/shell.Screen implementation. The
// zero value is not usable; construct with NewSnapshots.
type Snapshots struct {
	store    *snapshot.Store
	cfg      *config.Config
	notifier *notify.Notifier
	logger   *applog.Logger

	saveDir string
	slots   []profile.Slot

	// slot is read from both the UI/render goroutine and whatever goroutine
	// internal/hotkeys.Manager invokes OnHotkeySnapshot/OnHotkeyRestoreLatest/
	// OnHotkeyUndo from, so unlike the rest of this struct it gets its own
	// mutex (the one field a non-UI-thread caller touches).
	slotMu sync.Mutex
	slot   string

	asyncQ asyncQueue[*Snapshots]

	ticker *time.Ticker

	// Navigate switches the owning shell's active screen; set by whoever
	// wires the shell together (main.go) to the *shell.Shell's own Navigate
	// method. EditorIndex is which shell screen index that is. Both are
	// nil/zero-safe: "Open in editor" simply stores the selection without
	// switching screens if this hasn't been wired up (e.g. a unit test).
	Navigate    func(index int)
	EditorIndex int

	editorSelMu       sync.Mutex
	selectedForEditor *snapshot.Meta

	// Everything below is touched only from Layout or a queued apply
	// closure -- see the package doc comment.

	rows              snapshotRows
	table             *components.TableState
	currentSummary    summary.Summary
	gameRunning       bool
	snapshotCount     int
	storeSize         int64
	warnedSaveVersion bool

	slotClicks                                                                           []widget.Clickable
	btnSnapshot, btnRestoreLatest, btnUndo                                               widget.Clickable
	btnRowRestore, btnRowRename, btnRowPin, btnRowDelete, btnRowOpenEditor, btnRowReveal widget.Clickable

	modal *modal
}

// NewSnapshots builds a Snapshots screen from deps. It does not touch disk
// or start any background work -- call Start once the screen (and, in
// production, the owning window) is ready for that.
func NewSnapshots(deps Deps) *Snapshots {
	s := &Snapshots{
		store:      deps.Store,
		cfg:        deps.Config,
		notifier:   deps.Notifier,
		logger:     deps.Logger,
		saveDir:    deps.SaveDir,
		slots:      deps.Slots,
		slot:       deps.Slot,
		table:      components.NewTableState(),
		slotClicks: make([]widget.Clickable, len(deps.Slots)),
	}
	s.asyncQ.Invalidate = deps.Invalidate
	return s
}

// Title implements ui/shell.Screen.
func (s *Snapshots) Title() string { return "Snapshots" }

// Start kicks off the initial refresh and the periodic (every 5s)
// game-running/header refresh. Call it once, after construction; calling it
// more than once is a no-op for the ticker (the initial refresh does
// re-run, harmlessly). Not started implicitly by NewSnapshots so a test can
// construct a Snapshots, inject synthetic state, and lay it out
// deterministically without a stray background goroutine racing it.
func (s *Snapshots) Start() {
	s.refreshAll()
	if s.ticker != nil {
		return
	}
	s.ticker = time.NewTicker(5 * time.Second)
	go func() {
		for range s.ticker.C {
			s.refreshRunningStatus()
			s.refreshHeader()
		}
	}()
}

// Stop stops the periodic refresh ticker started by Start. Call it on a
// real application quit; harmless to call without a prior Start.
func (s *Snapshots) Stop() {
	if s.ticker != nil {
		s.ticker.Stop()
	}
}

// StatusLeft, StatusRight, and GameRunningState feed ui/shell.Shell's
// status strip and sidebar footer with this screen's live state (which
// profile, and whether the game is running). Snapshots does not import
// ui/shell (screens must not depend on the shell that hosts them), so the
// caller wiring the shell together (main.go) is expected to copy these into
// the *shell.Shell's StatusLeft/StatusRight/GameRunning fields, e.g. once
// per frame right before calling Shell.Layout.
func (s *Snapshots) StatusLeft() string     { return formatRunningStatus(s.currentSlot(), s.gameRunning) }
func (s *Snapshots) StatusRight() string    { return formatCountSize(s.snapshotCount, s.storeSize) }
func (s *Snapshots) GameRunningState() bool { return s.gameRunning }

// SelectedForEditor returns the snapshot most recently chosen via "Open in
// editor," if any. The Editor screen reads this (after Navigate switches to
// it) to know which snapshot to load. Safe to call from any goroutine, same
// as setSelectedForEditor (see the Snapshots struct doc comment on why it
// gets its own mutex).
func (s *Snapshots) SelectedForEditor() (snapshot.Meta, bool) {
	s.editorSelMu.Lock()
	defer s.editorSelMu.Unlock()
	if s.selectedForEditor == nil {
		return snapshot.Meta{}, false
	}
	return *s.selectedForEditor, true
}

func (s *Snapshots) setSelectedForEditor(m snapshot.Meta) {
	s.editorSelMu.Lock()
	s.selectedForEditor = &m
	s.editorSelMu.Unlock()
}

// currentSlot/setSlot guard the one other cross-goroutine field -- see the
// Snapshots struct doc comment.
func (s *Snapshots) currentSlot() string {
	s.slotMu.Lock()
	defer s.slotMu.Unlock()
	return s.slot
}

func (s *Snapshots) setSlot(v string) {
	s.slotMu.Lock()
	s.slot = v
	s.slotMu.Unlock()
}

// --- async plumbing: see asyncQueue in async.go, shared with Editor ---

func (s *Snapshots) async(work func() func(*Snapshots)) { s.asyncQ.run(work) }
func (s *Snapshots) drainPending()                      { s.asyncQ.drain(s) }

// --- refresh ---

// refreshAll refreshes the snapshot list, the profile card, and the
// game-running status. Called once at Start and after switching the
// selected slot.
func (s *Snapshots) refreshAll() {
	s.refreshList()
	s.refreshHeader()
	s.refreshRunningStatus()
}

// refreshAfterAction is refreshAll under another name, called after a
// snapshot/restore/undo completes: "Refresh the game-running state on a
// timer... and after every action".
func (s *Snapshots) refreshAfterAction() {
	s.refreshList()
	s.refreshHeader()
	s.refreshRunningStatus()
}

// refreshList re-lists the current slot's snapshots and total on-disk size
// from the store, off the UI goroutine.
func (s *Snapshots) refreshList() {
	slot := s.currentSlot()
	s.async(func() func(*Snapshots) {
		metas, err := s.store.List(slot)
		size, sizeErr := s.store.TotalSize(slot)
		return func(s *Snapshots) {
			if slot != s.currentSlot() {
				return // the selected slot changed while this was in flight
			}
			if err != nil {
				s.notifier.Error("Snapshots", fmt.Sprintf("Could not list snapshots for %s: %v", slot, err))
				return
			}
			s.rows.setMetas(metas)
			s.snapshotCount = s.rows.rowCount()
			if sizeErr == nil {
				s.storeSize = size
			}
		}
	})
}

// refreshHeader re-reads the live profile and run files (best-effort: a
// read failure just means the profile card doesn't update this time, not
// an error the user needs to see) and updates the cached summary the
// profile card renders from. The first time it sees a SaveVersion that
// doesn't match what this app was built for, it warns once via
// CopyWrongSaveVersion.
func (s *Snapshots) refreshHeader() {
	slot := s.currentSlot()
	key := s.cfg.Key()
	saveDir := s.saveDir
	s.async(func() func(*Snapshots) {
		sum := loadCurrentSummary(saveDir, slot, key)
		return func(s *Snapshots) {
			if slot != s.currentSlot() {
				return
			}
			s.currentSummary = sum
			if !s.warnedSaveVersion && sum.Profile.SaveVersion != 0 && sum.Profile.SaveVersion != builtForSaveVersion {
				s.warnedSaveVersion = true
				s.showInfo("Save version", CopyWrongSaveVersion(sum.Profile.SaveVersion))
			}
		}
	})
}

// loadCurrentSummary reads and decrypts slot's live profile and run files
// from saveDir and extracts a summary.Summary. Either file failing to load
// (missing, or mid-write) yields that half's zero value rather than an
// error -- summary.Extract already tolerates a nil Document -- since this
// is a best-effort informational read, not a snapshot or restore.
func loadCurrentSummary(saveDir, slot string, key []byte) summary.Summary {
	var profileDoc, runDoc *savefile.Document
	if d, err := savefile.Load(filepath.Join(saveDir, slot+".sav"), key); err == nil {
		profileDoc = d
	}
	if d, err := savefile.Load(filepath.Join(saveDir, slot+"TMP.sav"), key); err == nil {
		runDoc = d
	}
	return summary.Extract(profileDoc, runDoc)
}

// refreshRunningStatus re-checks whether Sephiria.exe is running, off the
// UI goroutine.
func (s *Snapshots) refreshRunningStatus() {
	s.async(func() func(*Snapshots) {
		running, err := winproc.SephiriaRunning()
		return func(s *Snapshots) {
			if err == nil {
				s.gameRunning = running
			}
		}
	})
}

// showInfo/showError open a plain single-button modal -- see dialogs.go.
func (s *Snapshots) showInfo(title, body string) {
	s.modal = &modal{kind: modalInfo, title: title, body: body}
}

func (s *Snapshots) showError(title, body string) {
	s.modal = &modal{kind: modalError, title: title, body: body}
}

// --- selection ---

func (s *Snapshots) selectedMeta() (snapshot.Meta, bool) {
	if s.table == nil {
		return snapshot.Meta{}, false
	}
	return s.rows.metaAt(s.table.Selected)
}

func (s *Snapshots) hasSelection() bool {
	_, ok := s.selectedMeta()
	return ok
}

// --- Layout ---

// Layout implements ui/shell.Screen.
func (s *Snapshots) Layout(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	s.drainPending()
	s.handleInput(gtx)

	return layout.Stack{}.Layout(gtx,
		layout.Stacked(func(gtx layout.Context) layout.Dimensions {
			return s.layoutBody(gtx, th)
		}),
		layout.Expanded(func(gtx layout.Context) layout.Dimensions {
			if s.modal == nil {
				return layout.Dimensions{}
			}
			return s.layoutModal(gtx, th)
		}),
	)
}

// handleInput checks every top-level Clickable this screen owns and
// dispatches whatever action it represents, following the same
// "check Clicked, then draw" order ui/shell/sidebar.go's navItem uses.
// Table row selection/activation is handled by components.Table itself
// (see layoutTableCard's OnActivate) rather than here, since Table already
// owns that click handling internally.
func (s *Snapshots) handleInput(gtx layout.Context) {
	for i := range s.slots {
		if s.slotClicks[i].Clicked(gtx) {
			s.onProfileChanged(s.slots[i].Name)
		}
	}
	if s.btnSnapshot.Clicked(gtx) {
		s.onSnapshotClicked()
	}
	if s.btnRestoreLatest.Clicked(gtx) {
		s.onRestoreLatestClicked()
	}
	if s.btnUndo.Clicked(gtx) {
		s.onUndoClicked()
	}
	if s.btnRowRestore.Clicked(gtx) {
		s.onRestoreClicked()
	}
	if s.btnRowRename.Clicked(gtx) {
		s.onRenameClicked()
	}
	if s.btnRowPin.Clicked(gtx) {
		s.onPinClicked()
	}
	if s.btnRowDelete.Clicked(gtx) {
		s.onDeleteClicked()
	}
	if s.btnRowOpenEditor.Clicked(gtx) {
		s.onOpenInEditorClicked()
	}
	if s.btnRowReveal.Clicked(gtx) {
		s.onRevealClicked()
	}
	s.handleModalInput(gtx)
}

// onProfileChanged handles the slot picker's selection changing to a
// different slot: switches the current slot and refreshes everything (the
// table, the profile card, the status strip) against it.
func (s *Snapshots) onProfileChanged(newSlot string) {
	if newSlot == s.currentSlot() {
		return
	}
	s.setSlot(newSlot)
	s.warnedSaveVersion = false
	s.table.Selected = -1
	s.refreshAll()
}

func (s *Snapshots) layoutBody(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return s.layoutProfileCard(gtx, th) }),
		layout.Rigid(layout.Spacer{Height: theme.CardGap}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return s.layoutActionRow(gtx, th) }),
		layout.Rigid(layout.Spacer{Height: theme.CardGap}.Layout),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return s.layoutTableCard(gtx, th) }),
	)
}

func (s *Snapshots) layoutProfileCard(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	return components.Card(gtx, th, 0, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return s.layoutSlotPicker(gtx, th) }),
			layout.Rigid(layout.Spacer{Height: theme.Space8}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				lbl := material.Label(th.Material, th.Tokens.Body.Size, formatProfileSummaryLine(s.currentSummary))
				lbl.Font.Weight = th.Tokens.Body.Weight
				lbl.Color = th.Tokens.Ink
				return lbl.Layout(gtx)
			}),
			layout.Rigid(layout.Spacer{Height: theme.Space8}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return s.layoutRunState(gtx, th) }),
		)
	})
}

// layoutSlotPicker draws the profile card's slot selector. It used to
// render each slot as a components.Button, Primary for whichever one was
// selected -- on screen that read as a large filled accent block sitting
// right above "Snapshot now" and competing with it for attention, even
// though it is a selector, not a primary action. the design spec's fix:
// Card fill, a LineStrong border, Ink text and a caret, so it reads as a
// picker instead of a button. Each slot keeps its own s.slotClicks[i]
// Clickable (handleInput still owns dispatching a click to
// onProfileChanged), so switching slots behaves exactly as before; only
// the visual treatment changed.
func (s *Snapshots) layoutSlotPicker(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	if len(s.slots) == 0 {
		return layout.Dimensions{}
	}
	slot := s.currentSlot()
	height := gtx.Dp(th.Tokens.ButtonHeight)
	radius := gtx.Dp(th.Tokens.RadiusButton)

	return layout.Stack{}.Layout(gtx,
		layout.Expanded(func(gtx layout.Context) layout.Dimensions {
			size := gtx.Constraints.Min
			drawSlotPickerBackground(gtx, th, size, radius)
			return layout.Dimensions{Size: size}
		}),
		layout.Stacked(func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.Y = height
			// Right only: the design spec's "slot picker misaligned" bug was
			// this inset's Left side, which pushed the slot options 12dp
			// further right than the card's own content edge -- the summary
			// line and the In run chip beneath the picker sit flush against
			// that same edge, with no inset of their own, since they are
			// plain Rigid children of the profile card's Flex. Dropping Left
			// puts the picker's own content back on that same edge; Right is
			// kept so the caret still has breathing room from the picker's
			// border.
			return layout.Inset{Right: theme.Space12}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				children := make([]layout.FlexChild, 0, len(s.slots)*2+2)
				for i := range s.slots {
					i := i
					selected := s.slots[i].Name == slot
					children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return s.layoutSlotOption(gtx, th, i, selected)
					}))
					if i != len(s.slots)-1 {
						children = append(children, layout.Rigid(layout.Spacer{Width: theme.Space16}.Layout))
					}
				}
				children = append(children,
					layout.Flexed(1, layout.Spacer{}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions { return slotPickerCaret(gtx, th) }),
				)
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
			})
		}),
	)
}

// layoutSlotOption draws one slot name inside the picker: Ink and Medium
// weight when selected, InkSoft otherwise. Still backed by
// s.slotClicks[i], the same Clickable handleInput already checks.
func (s *Snapshots) layoutSlotOption(gtx layout.Context, th *theme.Theme, i int, selected bool) layout.Dimensions {
	clk := &s.slotClicks[i]
	textColor := th.Tokens.InkSoft
	weight := th.Tokens.Body.Weight
	switch {
	case selected:
		textColor = th.Tokens.Ink
		weight = font.Medium
	case clk.Hovered():
		textColor = th.Tokens.Ink
	}
	return clk.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		lbl := material.Label(th.Material, th.Tokens.Body.Size, s.slots[i].Name)
		lbl.Font.Weight = weight
		lbl.Color = textColor
		lbl.MaxLines = 1
		return lbl.Layout(gtx)
	})
}

// drawSlotPickerBackground paints the picker's Card fill and 1dp
// LineStrong border, the same hairline technique components.Card uses for
// its own border, but with LineStrong rather than Line: the design spec
// calls for the stronger of the two hairline tokens here specifically, the
// same one input outlines use, since this reads as a control to interact
// with rather than a static panel.
func drawSlotPickerBackground(gtx layout.Context, th *theme.Theme, size image.Point, radius int) {
	if size.X <= 0 || size.Y <= 0 {
		return
	}
	full := clip.RRect{Rect: image.Rectangle{Max: size}, NE: radius, NW: radius, SE: radius, SW: radius}
	paint.FillShape(gtx.Ops, th.Tokens.LineStrong, full.Op(gtx.Ops))

	hair := 1
	innerMax := size.Sub(image.Pt(hair, hair))
	if innerMax.X < 0 {
		innerMax.X = 0
	}
	if innerMax.Y < 0 {
		innerMax.Y = 0
	}
	innerRadius := radius - hair
	if innerRadius < 0 {
		innerRadius = 0
	}
	inner := clip.RRect{
		Rect: image.Rectangle{Min: image.Pt(hair, hair), Max: innerMax},
		NE:   innerRadius, NW: innerRadius, SE: innerRadius, SW: innerRadius,
	}
	paint.FillShape(gtx.Ops, th.Tokens.Card, inner.Op(gtx.Ops))
}

// slotPickerCaret draws a small solid down-pointing triangle marking the
// slot picker as a selector. Drawn as a filled path rather than a text
// glyph so it never depends on the embedded fonts happening to carry a
// caret/triangle character.
func slotPickerCaret(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	w, h := gtx.Dp(8), gtx.Dp(5)
	var p clip.Path
	p.Begin(gtx.Ops)
	p.MoveTo(f32.Pt(0, 0))
	p.LineTo(f32.Pt(float32(w), 0))
	p.LineTo(f32.Pt(float32(w)/2, float32(h)))
	p.Close()
	paint.FillShape(gtx.Ops, th.Tokens.InkFaint, clip.Outline{Path: p.End()}.Op())
	return layout.Dimensions{Size: image.Pt(w, h)}
}

func (s *Snapshots) layoutRunState(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	kind := components.ChipTown
	label := "In town"
	if s.currentSummary.Run.InRun {
		kind = components.ChipRun
		label = "In run"
	}
	detail := runStateDetail(s.currentSummary)

	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return components.Chip(gtx, th, kind, label)
		}),
	}
	if detail != "" {
		children = append(children,
			layout.Rigid(layout.Spacer{Width: theme.Space8}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				lbl := material.Label(th.Material, th.Tokens.Label.Size, detail)
				lbl.Font.Weight = th.Tokens.Label.Weight
				lbl.Color = th.Tokens.InkSoft
				return lbl.Layout(gtx)
			}),
		)
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
}

func (s *Snapshots) layoutActionRow(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	return components.Card(gtx, th, 0, func(gtx layout.Context) layout.Dimensions {
		gap := layout.Rigid(layout.Spacer{Width: theme.Space8}.Layout)
		return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return components.Button(gtx, th, &s.btnSnapshot, components.Primary, "Snapshot now (Ctrl+F5)", true)
			}),
			gap,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return components.Button(gtx, th, &s.btnRestoreLatest, components.Danger, "Restore latest (Ctrl+F9)", true)
			}),
			gap,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return components.Button(gtx, th, &s.btnUndo, components.Secondary, "Undo (Ctrl+F10)", true)
			}),
		)
	})
}

func (s *Snapshots) layoutTableCard(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	return components.Card(gtx, th, 0, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return components.Table(gtx, th, s.table, components.TableSpec{
					Columns:  snapshotTableColumns,
					RowCount: s.rows.rowCount(),
					CellText: s.rows.cellText,
					OnActivate: func(row int) {
						// Double-clicking a row restores it, through the
						// same confirmation as the row Restore button.
						if m, ok := s.rows.metaAt(row); ok {
							s.confirmAndRestore(m)
						}
					},
				})
			}),
			layout.Rigid(layout.Spacer{Height: theme.Space12}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return s.layoutRowActions(gtx, th) }),
		)
	})
}

// layoutRowActions draws the row-action buttons -- Restore, Rename, Pin,
// Delete, Open in editor, Reveal in Explorer -- disabled together whenever
// nothing is selected, with Pin's label swapping to "Unpin" for an
// already-pinned selection. Recomputed from the current selection every
// frame; there is no state to keep in sync.
func (s *Snapshots) layoutRowActions(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	m, ok := s.selectedMeta()
	pinLabel := pinButtonLabel(ok, m.Pinned)

	button := func(label string, btn *widget.Clickable, kind components.ButtonKind) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return components.Button(gtx, th, btn, kind, label, ok)
		})
	}
	gap := layout.Rigid(layout.Spacer{Width: theme.Space8}.Layout)

	return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
		button("Restore", &s.btnRowRestore, components.Secondary), gap,
		button("Rename", &s.btnRowRename, components.Secondary), gap,
		button(pinLabel, &s.btnRowPin, components.Secondary), gap,
		button("Delete", &s.btnRowDelete, components.Danger), gap,
		button("Open in editor", &s.btnRowOpenEditor, components.Secondary), gap,
		button("Reveal in Explorer", &s.btnRowReveal, components.Secondary),
	)
}

// pinButtonLabel is the row-action Pin button's label: "Unpin" only when a
// row is selected and it is already pinned, "Pin" otherwise (including when
// nothing is selected, where the button is disabled anyway). Factored out
// of layoutRowActions as a pure function so the selection-driven label
// logic is testable without laying anything out.
func pinButtonLabel(selected, pinned bool) string {
	if selected && pinned {
		return "Unpin"
	}
	return "Pin"
}
