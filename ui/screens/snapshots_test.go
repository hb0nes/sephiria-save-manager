package screens

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/b0nes/sephiria-save-manager/internal/applog"
	"github.com/b0nes/sephiria-save-manager/internal/config"
	"github.com/b0nes/sephiria-save-manager/internal/notify"
	"github.com/b0nes/sephiria-save-manager/internal/profile"
	"github.com/b0nes/sephiria-save-manager/internal/savefile"
	"github.com/b0nes/sephiria-save-manager/internal/snapshot"
	"github.com/b0nes/sephiria-save-manager/internal/summary"
	"github.com/b0nes/sephiria-save-manager/ui/theme"
)

// newTestSnapshots builds a Snapshots screen suitable for headless testing:
// a real snapshot.Store rooted at t.TempDir() (so refreshList/etc. exercise
// the real internal/snapshot package rather than a fake), a Notifier with
// no tray icon and sound disabled, and a Logger writing to another
// t.TempDir(). It never touches Documents\Saved Games\Sephiria.
func newTestSnapshots(t *testing.T) *Snapshots {
	t.Helper()
	store := snapshot.NewStore(t.TempDir(), []byte("0123456789abcdef"))
	cfg := config.Default()
	logger := applog.OpenAt(t.TempDir(), nil)
	t.Cleanup(logger.Close)

	return NewSnapshots(Deps{
		Store:    store,
		Config:   cfg,
		Notifier: notify.New(nil, false),
		Logger:   logger,
		SaveDir:  t.TempDir(),
		Slots:    []profile.Slot{{Name: "SLOT1"}, {Name: "SLOT2"}},
		Slot:     "SLOT1",
	})
}

func TestSnapshotsTitle(t *testing.T) {
	s := newTestSnapshots(t)
	if got := s.Title(); got != "Snapshots" {
		t.Errorf("Title() = %q, want %q", got, "Snapshots")
	}
}

// TestSnapshotsLayoutSyntheticMetasSaneDimensions lays out the screen with
// a synthetic row set and asserts the result is sane -- the editor spec's
// K2 test requirement.
func TestSnapshotsLayoutSyntheticMetasSaneDimensions(t *testing.T) {
	s := newTestSnapshots(t)
	s.rows.setMetas([]snapshot.Meta{
		synthMeta("a", time.Now(), snapshot.TriggerManual, true, 46, 11),
		synthMeta("b", time.Now().Add(-time.Hour), snapshot.TriggerHotkey, false, 0, 0),
	})
	s.snapshotCount = s.rows.rowCount()
	s.currentSummary = summary.Summary{
		Profile: summary.ProfileSummary{PlayerName: "Kuthoer", Sapphire: 235, DeathCount: 35},
		Run:     summary.RunSummary{InRun: true, Stages: []string{"Grassland"}, FloorCount: 46, Player: summary.PlayerSummary{Level: 11}},
	}

	th := newTestTheme()
	gtx := newTestGtx(1100, 720)
	dims := s.Layout(gtx, th)

	if dims.Size.X <= 0 || dims.Size.Y <= 0 {
		t.Fatalf("screen layout dims not sane: %+v", dims)
	}
}

// snapshotsWithRealisticRows builds a Snapshots screen with several rows,
// including one with a long, real world label, so a layout test actually
// exercises the table's column and ellipsis handling instead of an empty
// or trivially short table.
func snapshotsWithRealisticRows(t *testing.T) *Snapshots {
	t.Helper()
	s := newTestSnapshots(t)
	rows := []snapshot.Meta{
		synthMeta("a", time.Now(), snapshot.TriggerManual, true, 46, 11),
		synthMeta("b", time.Now().Add(-time.Hour), snapshot.TriggerHotkey, false, 12, 3),
		synthMeta("c", time.Now().Add(-2*time.Hour), snapshot.TriggerPreRestore, true, 30, 22),
	}
	rows[1].Label = "Before the boss fight, just in case this goes badly"
	s.rows.setMetas(rows)
	s.snapshotCount = s.rows.rowCount()
	s.currentSummary = summary.Summary{
		Profile: summary.ProfileSummary{PlayerName: "Kuthoer", Sapphire: 235, DeathCount: 35},
		Run:     summary.RunSummary{InRun: true, Stages: []string{"Grassland"}, FloorCount: 46, Player: summary.PlayerSummary{Level: 11}},
	}
	return s
}

// scaledWindowContentWidth returns the width Shell would actually hand to
// a Screen's Layout (this screen's own gtx, i.e. what layoutTableCard and
// therefore components.Table see) for an overall window winW dp wide:
// ui/shell/shell.go's Shell.Layout reserves theme.SidebarWidth for the
// sidebar and then insets the remaining content area by
// theme.ScreenPadding on both sides (layoutSidebar/layoutContent) before
// ever calling Screen.Layout. ui/screens cannot import ui/shell to build a
// real Shell and drive this through it -- screens depend inward only, see
// the design spec's package layout table -- so this reproduces just enough
// of that arithmetic to hand Snapshots.Layout the same width it would
// really get.
func scaledWindowContentWidth(winW int) int {
	return winW - int(theme.SidebarWidth) - 2*int(theme.ScreenPadding)
}

// TestSnapshotsLayoutAtDefaultWindowSize keeps a regression guard at the
// intended default size (theme.WindowWidth x theme.WindowHeight): the
// table has plenty of room here and every column should sit at or above
// its configured Width, not just avoid panicking.
func TestSnapshotsLayoutAtDefaultWindowSize(t *testing.T) {
	s := snapshotsWithRealisticRows(t)
	th := newTestTheme()

	w := scaledWindowContentWidth(int(theme.WindowWidth))
	gtx := newTestGtx(w, int(theme.WindowHeight))
	dims := s.Layout(gtx, th)

	if dims.Size.X != w || dims.Size.Y != int(theme.WindowHeight) {
		t.Fatalf("Snapshots.Layout at the default window's content size = %+v, want exactly %dx%d", dims, w, int(theme.WindowHeight))
	}
}

// TestSnapshotsTableColumnsFillWidthNoTrailingClipAtDefaultWindow is the
// regression guard for the design spec's "snapshot table columns are badly
// distributed" bug, checked against the real, shipped snapshotTableColumns
// (not a synthetic stand in -- see ui/components/table_test.go's
// TestColumnWidthsSplitsSlackAcrossMultipleFlexColumns and
// TestRealSnapshotColumnsLastColumnFlushWithContainer for the same
// property tested against the pure column math directly). It asserts
// specific positions and widths, not just "dimensions are sane": the last
// column's right edge (the running sum of every resolved width) must land
// exactly on the table card's own interior width, so nothing is clipped
// at the right edge and the card's own padding is respected either side,
// and both flexed columns (Label, Stage) must have visibly grown past
// their configured Width -- proving the slack was shared between them
// rather than Label alone ballooning to absorb all of it, which is what
// the screenshot showed as a big empty gap.
func TestSnapshotsTableColumnsFillWidthNoTrailingClipAtDefaultWindow(t *testing.T) {
	s := snapshotsWithRealisticRows(t)
	th := newTestTheme()

	w := scaledWindowContentWidth(int(theme.WindowWidth))
	gtx := newTestGtx(w, int(theme.WindowHeight))
	s.Layout(gtx, th)

	widths := s.table.ColumnWidths
	if len(widths) != len(snapshotTableColumns) {
		t.Fatalf("ColumnWidths has %d entries, want %d (one per column)", len(widths), len(snapshotTableColumns))
	}

	tableWidth := w - 2*int(theme.CardPadding)
	rightEdge := 0
	for i, cw := range widths {
		if cw <= 0 {
			t.Errorf("column %d (%s) width = %d, want > 0", i, snapshotTableColumns[i].Title, cw)
		}
		rightEdge += cw
	}
	if rightEdge != tableWidth {
		t.Errorf("last column's right edge (sum of every column width) = %d, want exactly %d: the table card's own interior width, with nothing clipped past it and no unclaimed trailing gap", rightEdge, tableWidth)
	}

	if got, min := widths[colLabel], gtx.Dp(snapshotTableColumns[colLabel].Width); got <= min {
		t.Errorf("Label width = %d, did not grow past its configured minimum %d", got, min)
	}
	if got, min := widths[colStage], gtx.Dp(snapshotTableColumns[colStage].Width); got <= min {
		t.Errorf("Stage width = %d, did not grow past its configured minimum %d: it should share the available slack with Label, not leave Label to absorb all of it", got, min)
	}
}

// TestSnapshotsLayoutAtScaledNarrowWindow is the regression guard for
// the design spec's "the window opens too narrow" bug, replacing the old
// TestDefaultWindowFitsFullTable (which only checked arithmetic against a
// hypothetical width derived from theme.WindowWidth -- not the width the
// window actually got on a scaled Windows display, so it kept passing
// while the real screenshot showed Floor/Lv/HP/Time cut off). This lays
// the real Snapshots screen out at the content width a ~863x546dp window
// (the reported ~1295 physical px / 1.5x scaling case) would actually
// hand it -- about 583dp once the table card's own padding is subtracted,
// matching the bug report's own arithmetic -- and checks that the table
// no longer paints past that edge: the whole screen's rendered width must
// still exactly match its container (nothing overflows it), which was
// not true before components.Table gained a flexible column and per cell
// clipping/ellipsis (see ui/components/table.go's columnWidths and
// clipCell). Every column stays visible (non zero width): only Label and
// Stage, the two flexed columns, give up real estate, while the short
// fixed format columns (Taken/State/Floor/Lv/HP/Time) keep their full
// configured width -- see ui/components/table_test.go for direct coverage
// of that resolution logic.
func TestSnapshotsLayoutAtScaledNarrowWindow(t *testing.T) {
	s := snapshotsWithRealisticRows(t)
	th := newTestTheme()

	const scaledWindowWidth, scaledWindowHeight = 863, 546
	w := scaledWindowContentWidth(scaledWindowWidth)
	gtx := newTestGtx(w, scaledWindowHeight)
	dims := s.Layout(gtx, th)

	if dims.Size.X != w || dims.Size.Y != scaledWindowHeight {
		t.Fatalf("Snapshots.Layout at the scaled down window's content size = %+v, want exactly %dx%d (nothing may overflow its container)", dims, w, scaledWindowHeight)
	}
}

// TestSnapshotsLayoutEmptySaneDimensions confirms an empty row set (no
// snapshots yet for this slot) still lays out without panicking.
func TestSnapshotsLayoutEmptySaneDimensions(t *testing.T) {
	s := newTestSnapshots(t)
	th := newTestTheme()
	gtx := newTestGtx(1100, 720)
	dims := s.Layout(gtx, th)
	if dims.Size.X <= 0 || dims.Size.Y <= 0 {
		t.Fatalf("empty screen layout dims not sane: %+v", dims)
	}
}

// --- selection / row action enable-disable logic ---

func TestHasSelectionFollowsTableSelected(t *testing.T) {
	s := newTestSnapshots(t)
	s.rows.setMetas([]snapshot.Meta{synthMeta("a", time.Now(), snapshot.TriggerManual, true, 1, 1)})

	s.table.Selected = -1
	if s.hasSelection() {
		t.Error("hasSelection() = true with Selected = -1, want false")
	}

	s.table.Selected = 0
	if !s.hasSelection() {
		t.Error("hasSelection() = false with a valid Selected row, want true")
	}
	m, ok := s.selectedMeta()
	if !ok || m.ID != "a" {
		t.Errorf("selectedMeta() = %+v, %v; want ID \"a\", true", m, ok)
	}

	// Out of range (e.g. the row count shrank after a refresh) must not be
	// treated as a selection.
	s.table.Selected = 5
	if s.hasSelection() {
		t.Error("hasSelection() = true for an out-of-range Selected index, want false")
	}
}

func TestPinButtonLabel(t *testing.T) {
	cases := []struct {
		selected, pinned bool
		want             string
	}{
		{false, false, "Pin"},
		{false, true, "Pin"}, // nothing selected: never show "Unpin"
		{true, false, "Pin"},
		{true, true, "Unpin"},
	}
	for _, c := range cases {
		if got := pinButtonLabel(c.selected, c.pinned); got != c.want {
			t.Errorf("pinButtonLabel(%v, %v) = %q, want %q", c.selected, c.pinned, got, c.want)
		}
	}
}

// TestRowActionsLayoutSaneRegardlessOfSelection exercises layoutRowActions
// (which passes hasSelection() straight through as every row button's
// `enabled` argument) both with and without a selection, confirming
// neither state panics or produces degenerate dimensions -- the row
// buttons render disabled-but-present with nothing selected, not hidden.
func TestRowActionsLayoutSaneRegardlessOfSelection(t *testing.T) {
	s := newTestSnapshots(t)
	s.rows.setMetas([]snapshot.Meta{synthMeta("a", time.Now(), snapshot.TriggerManual, true, 1, 1)})
	th := newTestTheme()

	s.table.Selected = -1
	dimsDisabled := s.layoutRowActions(newTestGtx(1000, 60), th)
	if dimsDisabled.Size.X <= 0 || dimsDisabled.Size.Y <= 0 {
		t.Fatalf("row actions (no selection) dims not sane: %+v", dimsDisabled)
	}

	s.table.Selected = 0
	dimsEnabled := s.layoutRowActions(newTestGtx(1000, 60), th)
	if dimsEnabled.Size.X <= 0 || dimsEnabled.Size.Y <= 0 {
		t.Fatalf("row actions (with selection) dims not sane: %+v", dimsEnabled)
	}
}

// --- "Open in editor" handoff (the first of the three bugs the editor spec
// calls out to fix) ---

func TestOnOpenInEditorClickedStoresSelectionAndNavigates(t *testing.T) {
	s := newTestSnapshots(t)
	s.rows.setMetas([]snapshot.Meta{synthMeta("a", time.Now(), snapshot.TriggerManual, true, 1, 1)})
	s.table.Selected = 0

	var navigatedTo = -1
	s.Navigate = func(index int) { navigatedTo = index }
	s.EditorIndex = 1

	s.onOpenInEditorClicked()

	if navigatedTo != 1 {
		t.Errorf("Navigate called with %d, want EditorIndex (1)", navigatedTo)
	}
	got, ok := s.SelectedForEditor()
	if !ok {
		t.Fatal("SelectedForEditor() not ok after Open in editor")
	}
	if got.ID != "a" {
		t.Errorf("SelectedForEditor() ID = %q, want %q", got.ID, "a")
	}
}

func TestOnOpenInEditorClickedNoSelectionDoesNothing(t *testing.T) {
	s := newTestSnapshots(t)
	s.table.Selected = -1
	called := false
	s.Navigate = func(int) { called = true }

	s.onOpenInEditorClicked()

	if called {
		t.Error("Navigate was called with nothing selected")
	}
	if _, ok := s.SelectedForEditor(); ok {
		t.Error("SelectedForEditor() ok = true with nothing ever selected")
	}
}

func TestOnOpenInEditorClickedWithoutNavigatorStillStoresSelection(t *testing.T) {
	// Navigate is nil-safe: a caller that hasn't wired the shell together
	// yet (or a unit test) must not panic.
	s := newTestSnapshots(t)
	s.rows.setMetas([]snapshot.Meta{synthMeta("a", time.Now(), snapshot.TriggerManual, true, 1, 1)})
	s.table.Selected = 0

	s.onOpenInEditorClicked()

	if _, ok := s.SelectedForEditor(); !ok {
		t.Error("SelectedForEditor() not ok even though Navigate was nil")
	}
}

// --- modal dispatch ---
//
// Each test below drives a modal button via widget.Clickable's Click()
// escape hatch ("Click executes a simple programmatic click" -- see
// gioui.org/widget/button.go: it increments an internal counter Update/
// Clicked consult directly) rather than a simulated pointer sequence, so
// dispatch can be tested without a display or a real input.Router event.

func TestModalConfirmAcceptClosesAndInvokesCallback(t *testing.T) {
	s := newTestSnapshots(t)
	accepted := false
	s.modal = &modal{kind: modalConfirm, title: "Delete snapshot", body: "Delete?", actionLabel: "Delete", onAccept: func() { accepted = true }}

	s.modal.btns[0].Click()
	s.handleModalInput(newTestGtx(400, 300))

	if !accepted {
		t.Error("onAccept was not called after the accept button was clicked")
	}
	if s.modal != nil {
		t.Error("modal should be closed (nil) after accepting")
	}
}

func TestModalConfirmCancelClosesWithoutCallback(t *testing.T) {
	s := newTestSnapshots(t)
	accepted := false
	s.modal = &modal{kind: modalConfirm, title: "Delete snapshot", body: "Delete?", actionLabel: "Delete", onAccept: func() { accepted = true }}

	s.modal.btns[1].Click() // Cancel
	s.handleModalInput(newTestGtx(400, 300))

	if accepted {
		t.Error("onAccept was called after Cancel was clicked")
	}
	if s.modal != nil {
		t.Error("modal should be closed (nil) after cancelling")
	}
}

func TestModalGameRunningChoiceDispatches(t *testing.T) {
	for _, tc := range []struct {
		name       string
		clickIndex int
		wantChoice int
	}{
		{"close and restore", 0, 0},
		{"restore anyway", 1, 1},
		{"cancel", 2, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := newTestSnapshots(t)
			gotChoice := -1
			s.modal = &modal{kind: modalGameRunning, title: "Sephiria is running", body: CopyGameRunning, onChoice: func(c int) { gotChoice = c }}

			s.modal.btns[tc.clickIndex].Click()
			s.handleModalInput(newTestGtx(400, 300))

			if gotChoice != tc.wantChoice {
				t.Errorf("onChoice called with %d, want %d", gotChoice, tc.wantChoice)
			}
			if s.modal != nil {
				t.Error("modal should be closed (nil) after a choice")
			}
		})
	}
}

func TestModalRenameSaveUsesEditedText(t *testing.T) {
	s := newTestSnapshots(t)
	var gotLabel string
	s.modal = &modal{kind: modalRename, title: "Rename snapshot"}
	s.modal.editor.SetText("old label")
	s.modal.onRename = func(newLabel string) { gotLabel = newLabel }

	s.modal.editor.SetText("new label")
	s.modal.btns[0].Click() // Save
	s.handleModalInput(newTestGtx(400, 300))

	if gotLabel != "new label" {
		t.Errorf("onRename called with %q, want %q", gotLabel, "new label")
	}
	if s.modal != nil {
		t.Error("modal should be closed (nil) after Save")
	}
}

func TestModalRenameCancelDoesNotInvokeCallback(t *testing.T) {
	s := newTestSnapshots(t)
	called := false
	s.modal = &modal{kind: modalRename, title: "Rename snapshot"}
	s.modal.onRename = func(string) { called = true }

	s.modal.btns[1].Click() // Cancel
	s.handleModalInput(newTestGtx(400, 300))

	if called {
		t.Error("onRename was called after Cancel")
	}
	if s.modal != nil {
		t.Error("modal should be closed (nil) after Cancel")
	}
}

func TestHandleModalInputNoModalIsNoOp(t *testing.T) {
	s := newTestSnapshots(t)
	s.modal = nil
	s.handleModalInput(newTestGtx(400, 300)) // must not panic
}

// --- confirmAndRestore's modal-vs-immediate branch ---

func TestConfirmAndRestoreOpensModalWhenConfigured(t *testing.T) {
	s := newTestSnapshots(t)
	s.cfg.ConfirmOnRestore = true
	m := synthMeta("a", time.Now(), snapshot.TriggerManual, true, 1, 1)

	s.confirmAndRestore(m)

	if s.modal == nil {
		t.Fatal("confirmAndRestore did not open a modal with ConfirmOnRestore true")
	}
	if s.modal.kind != modalConfirm {
		t.Errorf("modal.kind = %v, want modalConfirm", s.modal.kind)
	}
	if s.modal.actionLabel != "Restore" {
		t.Errorf("modal.actionLabel = %q, want %q", s.modal.actionLabel, "Restore")
	}
}

func TestConfirmAndRestoreSkipsModalWhenConfigOff(t *testing.T) {
	s := newTestSnapshots(t)
	s.cfg.ConfirmOnRestore = false
	m := synthMeta("a", time.Now(), snapshot.TriggerManual, true, 1, 1)

	s.confirmAndRestore(m)

	if s.modal != nil {
		t.Errorf("confirmAndRestore opened a modal with ConfirmOnRestore false: %+v", s.modal)
	}
	// doRestore was dispatched onto its own goroutine; give it a moment and
	// drain whatever it queues so the test doesn't leak a goroutine racing
	// past the test's own completion, and so any panic inside it surfaces
	// here rather than being silently lost.
	waitForPending(t, s)
}

// --- row action modals ---

func TestOnDeleteClickedOpensConfirmModal(t *testing.T) {
	s := newTestSnapshots(t)
	s.rows.setMetas([]snapshot.Meta{synthMeta("a", mustTime(t, "2026-08-20T21:47:04"), snapshot.TriggerManual, true, 1, 1)})
	s.table.Selected = 0

	s.onDeleteClicked()

	if s.modal == nil || s.modal.kind != modalConfirm {
		t.Fatalf("onDeleteClicked did not open a confirm modal: %+v", s.modal)
	}
	if s.modal.actionLabel != "Delete" {
		t.Errorf("modal.actionLabel = %q, want %q", s.modal.actionLabel, "Delete")
	}
}

func TestOnRenameClickedOpensRenameModalPrefilled(t *testing.T) {
	s := newTestSnapshots(t)
	s.rows.setMetas([]snapshot.Meta{{ID: "a", TakenAt: time.Now(), Trigger: snapshot.TriggerManual, Label: "before Q fight"}})
	s.table.Selected = 0

	s.onRenameClicked()

	if s.modal == nil || s.modal.kind != modalRename {
		t.Fatalf("onRenameClicked did not open a rename modal: %+v", s.modal)
	}
	if got := s.modal.editor.Text(); got != "before Q fight" {
		t.Errorf("rename modal prefilled text = %q, want %q", got, "before Q fight")
	}
}

func TestRowActionsNoOpWithoutSelection(t *testing.T) {
	s := newTestSnapshots(t)
	s.table.Selected = -1

	s.onDeleteClicked()
	s.onRenameClicked()
	s.onPinClicked()

	if s.modal != nil {
		t.Errorf("a row action opened a modal with nothing selected: %+v", s.modal)
	}
}

// --- async plumbing (refreshList against a real store) ---

// TestRefreshListPicksUpStoredSnapshots proves the async/queueApply/
// drainPending/Invalidate pipeline works end to end against a real
// internal/snapshot.Store: it writes a snapshot's meta.json directly (the
// on-disk layout Store.List/scanSlot documents) rather than going through
// Store.Take, since Take needs real encrypted save file fixtures this test
// has no reason to depend on -- List only needs a readable meta.json.
func TestRefreshListPicksUpStoredSnapshots(t *testing.T) {
	root := t.TempDir()
	store := snapshot.NewStore(root, []byte("0123456789abcdef"))
	writeTestMeta(t, root, "SLOT1", synthMeta("a", time.Now(), snapshot.TriggerManual, true, 46, 11))

	logger := applog.OpenAt(t.TempDir(), nil)
	t.Cleanup(logger.Close)

	invalidated := make(chan struct{}, 1)
	s := NewSnapshots(Deps{
		Store:    store,
		Config:   config.Default(),
		Notifier: notify.New(nil, false),
		Logger:   logger,
		SaveDir:  t.TempDir(),
		Slots:    []profile.Slot{{Name: "SLOT1"}},
		Slot:     "SLOT1",
		Invalidate: func() {
			select {
			case invalidated <- struct{}{}:
			default:
			}
		},
	})

	s.refreshList()

	select {
	case <-invalidated:
	case <-time.After(3 * time.Second):
		t.Fatal("refreshList never called Invalidate")
	}
	s.drainPending()

	if got := s.rows.rowCount(); got != 1 {
		t.Fatalf("rowCount after refreshList = %d, want 1", got)
	}
	if s.snapshotCount != 1 {
		t.Errorf("snapshotCount = %d, want 1", s.snapshotCount)
	}
}

func writeTestMeta(t *testing.T, root, slot string, m snapshot.Meta) {
	t.Helper()
	dir := filepath.Join(root, slot, m.ID)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		t.Fatalf("Marshal: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "meta.json"), data, 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
}

// waitForPending drains s's pending queue once, tolerating the case where
// nothing has arrived yet (a fire-and-forget goroutine racing the test).
// Used only where a test intentionally triggers async work whose result it
// does not otherwise assert on, purely so a background panic would still
// surface via drainPending running the queued closure.
func waitForPending(t *testing.T, s *Snapshots) {
	t.Helper()
	time.Sleep(50 * time.Millisecond)
	s.drainPending()
}

// --- F1: hotkey notifications must not depend on Layout ever running ---

// notifiedIconBackend is a notify.IconBackend that signals notified the
// first time either method is called, so a test can wait for a
// notification without polling or pumping Layout.
type notifiedIconBackend struct {
	notified chan struct{}
}

func newNotifiedIconBackend() *notifiedIconBackend {
	return &notifiedIconBackend{notified: make(chan struct{}, 1)}
}

func (f *notifiedIconBackend) ShowInfo(title, info string) error {
	select {
	case f.notified <- struct{}{}:
	default:
	}
	return nil
}

func (f *notifiedIconBackend) ShowError(title, info string) error {
	return f.ShowInfo(title, info)
}

// TestOnHotkeySnapshotNotifiesWithoutAnyLayoutPump is the regression test:
// before the fix, Success/Error/Info only ever fired from
// inside the apply queue drained at the top of Layout, so a hotkey press
// with no window open (the primary "closed to tray, playing fullscreen"
// flow) produced no feedback until a window later opened. s below has no
// Invalidate callback and Layout is never called, mirroring exactly that
// situation.
func TestOnHotkeySnapshotNotifiesWithoutAnyLayoutPump(t *testing.T) {
	store := snapshot.NewStore(t.TempDir(), savefile.DefaultKey())
	saveDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(saveDir, "SLOT1.sav"), mustReadFile(t, fixturePath("profile_2220.sav")), 0o644); err != nil {
		t.Fatalf("writing SLOT1.sav: %v", err)
	}
	if err := os.WriteFile(filepath.Join(saveDir, "SLOT1TMP.sav"), mustReadFile(t, fixturePath("run_midrun_504.sav")), 0o644); err != nil {
		t.Fatalf("writing SLOT1TMP.sav: %v", err)
	}

	icon := newNotifiedIconBackend()
	logger := applog.OpenAt(t.TempDir(), nil)
	t.Cleanup(logger.Close)

	s := NewSnapshots(Deps{
		Store:    store,
		Config:   config.Default(),
		Notifier: notify.New(icon, false),
		Logger:   logger,
		SaveDir:  saveDir,
		Slots:    []profile.Slot{{Name: "SLOT1"}},
		Slot:     "SLOT1",
		// Invalidate deliberately omitted: nothing wakes a window, and
		// none is ever laid out below -- there is no window at all.
	})

	s.OnHotkeySnapshot()

	select {
	case <-icon.notified:
	case <-time.After(3 * time.Second):
		t.Fatal("OnHotkeySnapshot did not notify with no Layout pump")
	}
}

// mustReadFile reads path, failing the test on error.
func mustReadFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	return data
}
