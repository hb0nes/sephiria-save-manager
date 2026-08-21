package components

import (
	"fmt"
	"testing"
	"time"

	"gioui.org/unit"
)

func testColumns() []Column {
	return []Column{
		{Title: "Taken", Width: 80, Align: AlignStart},
		{Title: "Label", Width: 140, Align: AlignStart},
		{Title: "State", Width: 60, Align: AlignStart},
		{Title: "Stage", Width: 100, Align: AlignStart},
		{Title: "Floor", Width: 50, Align: AlignEnd},
		{Title: "Lv", Width: 40, Align: AlignEnd},
		{Title: "HP", Width: 50, Align: AlignEnd},
		{Title: "Time", Width: 60, Align: AlignEnd},
	}
}

func TestTableNonZeroDimensions(t *testing.T) {
	th := newTestTheme()
	state := NewTableState()
	gtx := newTestGtx(600, 400)

	dims := Table(gtx, th, state, TableSpec{
		Columns:  testColumns(),
		RowCount: 10,
		CellText: func(row, col int) string { return fmt.Sprintf("r%dc%d", row, col) },
	})

	if dims.Size.X <= 0 || dims.Size.Y <= 0 {
		t.Fatalf("table dims not sane: %+v", dims)
	}
}

func TestTableReportsCorrectRowCount(t *testing.T) {
	th := newTestTheme()
	state := NewTableState()
	gtx := newTestGtx(600, 400)

	const rowCount = 2220
	Table(gtx, th, state, TableSpec{
		Columns:  testColumns(),
		RowCount: rowCount,
		CellText: func(row, col int) string { return "x" },
	})

	if state.LastRowCount != rowCount {
		t.Errorf("state.LastRowCount = %d, want %d", state.LastRowCount, rowCount)
	}
}

// TestTableHandles2220RowsQuickly lays out a Table backed by 2,220 rows
// (the editor spec's own number, matching the raw editor tier's field
// count) at a realistic small viewport, and asserts it completes well
// under a second. Table is virtualized over widget.List, so this should
// only ever call CellText for the rows that actually fit in the 400px
// viewport (a couple dozen at most), never all 2,220; the timing bound is
// deliberately generous so this only fails if virtualization regresses to
// an O(RowCount) per frame cost, not on ordinary machine variance.
func TestTableHandles2220RowsQuickly(t *testing.T) {
	th := newTestTheme()
	state := NewTableState()
	gtx := newTestGtx(600, 400)

	var cellTextCalls int
	const rowCount = 2220

	start := time.Now()
	dims := Table(gtx, th, state, TableSpec{
		Columns:  testColumns(),
		RowCount: rowCount,
		CellText: func(row, col int) string {
			cellTextCalls++
			return fmt.Sprintf("%d", row)
		},
	})
	elapsed := time.Since(start)

	if dims.Size.X <= 0 || dims.Size.Y <= 0 {
		t.Fatalf("table dims not sane: %+v", dims)
	}
	if elapsed > 2*time.Second {
		t.Errorf("laying out a 2220 row table took %v, want well under 2s", elapsed)
	}

	maxExpectedRows := 400 // generously more than a 400px viewport at 34dp rows could ever show
	if cellTextCalls > maxExpectedRows*len(testColumns()) {
		t.Errorf("CellText was called %d times for %d rows in a 400px viewport; table is not virtualized (materializing every row)", cellTextCalls, rowCount)
	}
}

func TestTableSelectionAndActivation(t *testing.T) {
	th := newTestTheme()
	state := NewTableState()

	if state.Selected != -1 {
		t.Fatalf("new table state should have no selection, got %d", state.Selected)
	}

	gtx := newTestGtx(600, 400)
	dims := Table(gtx, th, state, TableSpec{
		Columns:  testColumns(),
		RowCount: 5,
		CellText: func(row, col int) string { return "x" },
		OnSelect: func(row int) {},
	})
	if dims.Size.X <= 0 {
		t.Fatalf("table dims not sane: %+v", dims)
	}
	// No pointer events were injected, so selection should still be
	// unset: this just guards against Table forcing a default selection.
	if state.Selected != -1 {
		t.Errorf("selection changed without any click event: %d", state.Selected)
	}
}

func TestTableEnsureClicksGrowsWithoutLosingCapacity(t *testing.T) {
	state := NewTableState()
	state.ensureClicks(5)
	if len(state.clicks) != 5 {
		t.Fatalf("ensureClicks(5): len(clicks) = %d, want 5", len(state.clicks))
	}
	state.ensureClicks(3)
	if len(state.clicks) != 5 {
		t.Errorf("ensureClicks(3) after ensureClicks(5) should not shrink: len(clicks) = %d, want 5", len(state.clicks))
	}
	state.ensureClicks(2220)
	if len(state.clicks) != 2220 {
		t.Errorf("ensureClicks(2220): len(clicks) = %d, want 2220", len(state.clicks))
	}
}

// --- columnWidths: the design spec's "the window opens too narrow" fix ---

// testColumnsWithFlex mirrors testColumns' shape (same eight columns, same
// Width values, so minTotal stays 580) but marks Label as the flexed
// column, matching the real snapshotTableColumns/rawTableColumns shape of
// exactly one flexed column absorbing slack/pressure.
func testColumnsWithFlex() []Column {
	cols := testColumns()
	cols[1].Flex = 1 // Label
	return cols
}

func TestColumnWidthsGivesSlackToFlexColumn(t *testing.T) {
	gtx := newTestGtx(800, 400)
	cols := testColumnsWithFlex()

	widths, total := columnWidths(gtx, cols, 800)

	if total != 800 {
		t.Errorf("total = %d, want 800 (available, since there is a flexed column to absorb the slack)", total)
	}
	for i, c := range cols {
		if c.Flex > 0 {
			continue
		}
		if want := gtx.Dp(c.Width); widths[i] != want {
			t.Errorf("column %d (%s, not flexed) width = %d, want its configured Width %d unchanged", i, c.Title, widths[i], want)
		}
	}
	wantLabel := gtx.Dp(cols[1].Width) + (800 - 580) // minTotal is 580, see testColumnsWithFlex
	if widths[1] != wantLabel {
		t.Errorf("Label (flexed) width = %d, want %d (its own Width plus all the slack)", widths[1], wantLabel)
	}
	sum := 0
	for _, w := range widths {
		sum += w
	}
	if sum != 800 {
		t.Errorf("sum(widths) = %d, want exactly 800 (available)", sum)
	}
}

func TestColumnWidthsShrinksFlexColumnFirstWhenTight(t *testing.T) {
	gtx := newTestGtx(500, 400)
	cols := testColumnsWithFlex()
	// minTotal is 580 (see testColumnsWithFlex); available (500) is short
	// of that, but Label giving up its own Width down to 60 (well above
	// minFlexColumnWidth's 32) covers the whole shortfall on its own.
	const available = 500

	widths, total := columnWidths(gtx, cols, available)

	if total != available {
		t.Errorf("total = %d, want %d", total, available)
	}
	for i, c := range cols {
		if c.Flex > 0 {
			continue
		}
		if want := gtx.Dp(c.Width); widths[i] != want {
			t.Errorf("column %d (%s, not flexed) width = %d, want its full configured Width %d: only the flexed column should give ground while there's room for it to alone absorb the shortfall", i, c.Title, widths[i], want)
		}
	}
	nonFlexMin := 0
	for _, c := range cols {
		if c.Flex <= 0 {
			nonFlexMin += gtx.Dp(c.Width)
		}
	}
	wantLabel := available - nonFlexMin
	if widths[1] != wantLabel {
		t.Errorf("Label (flexed) width = %d, want %d (available minus every non flexed column's full Width)", widths[1], wantLabel)
	}
}

func TestColumnWidthsFallsBackToUniformShrinkWhenFlexFloorDoesNotFit(t *testing.T) {
	gtx := newTestGtx(400, 400)
	cols := testColumnsWithFlex()
	// minTotal is 580; the seven non flexed columns alone already total
	// 440, more than the 400 available here, so even shrinking Label to
	// nothing would not be enough: every column must give ground, not
	// just the flexed one.
	const available = 400

	widths, total := columnWidths(gtx, cols, available)

	sum := 0
	for i, w := range widths {
		if w < 1 {
			t.Errorf("column %d (%s) width = %d, want at least 1 (no column should collapse to nothing)", i, cols[i].Title, w)
		}
		sum += w
	}
	if sum > available {
		t.Errorf("sum(widths) = %d, exceeds available %d", sum, available)
	}
	if total < available {
		t.Errorf("total = %d, want at least %d (available)", total, available)
	}
	// Every column should have given up roughly the same fraction of its
	// own configured Width -- not just the flexed one, since even Label
	// giving up everything wouldn't have been enough here. Spot check
	// Taken (not flexed): it must have shrunk below its own Width.
	if want := gtx.Dp(cols[0].Width); widths[0] >= want {
		t.Errorf("Taken (not flexed) width = %d, want less than its configured Width %d: every column must give ground once even the flexed column's floor isn't enough", widths[0], want)
	}
}

func TestColumnWidthsNoSlackNoFlexKeepsConfiguredWidths(t *testing.T) {
	gtx := newTestGtx(800, 400)
	cols := testColumns() // no Flex set anywhere

	widths, total := columnWidths(gtx, cols, 800)

	if total != 580 {
		t.Errorf("total = %d, want 580 (minTotal: no flexed column to hand the extra 220 to)", total)
	}
	for i, c := range cols {
		if want := gtx.Dp(c.Width); widths[i] != want {
			t.Errorf("column %d width = %d, want its configured Width %d unchanged", i, widths[i], want)
		}
	}
}

func TestColumnWidthsNonPositiveAvailableFallsBackToMinimums(t *testing.T) {
	gtx := newTestGtx(800, 400)
	cols := testColumnsWithFlex()

	widths, total := columnWidths(gtx, cols, 0)

	if total != 580 {
		t.Errorf("total = %d, want 580 (every column's configured minimum)", total)
	}
	for i, c := range cols {
		if want := gtx.Dp(c.Width); widths[i] != want {
			t.Errorf("column %d width = %d, want its configured Width %d", i, widths[i], want)
		}
	}
}

// TestTableAtNarrowWidthFitsContainer is the rendering level companion to
// the columnWidths tests above: it lays out a real Table, with a flexed
// column, at a width narrower than every column's combined minimum (the
// same regime TestColumnWidthsFallsBackToUniformShrinkWhenFlexFloorDoesNotFit
// exercises directly) and checks the table's own rendered width never
// exceeds -- in fact exactly fills -- the viewport it was given, which is
// the actual the design spec "the window opens too narrow" bug: before
// Column gained Flex and columnWidths resolved widths against the real
// viewport, Table always laid every column out at its full fixed Width
// regardless of what it was given, so a narrow viewport like this one
// would have produced a row wider than its container instead.
func TestTableAtNarrowWidthFitsContainer(t *testing.T) {
	th := newTestTheme()
	state := NewTableState()
	const narrowWidth = 400
	gtx := newTestGtx(narrowWidth, 300)

	dims := Table(gtx, th, state, TableSpec{
		Columns:  testColumnsWithFlex(),
		RowCount: 5,
		CellText: func(row, col int) string {
			return fmt.Sprintf("row %d value for column %d, a fairly long cell value", row, col)
		},
	})

	if dims.Size.X != narrowWidth {
		t.Errorf("Table dims.Size.X = %d, want exactly %d (must not paint past its container)", dims.Size.X, narrowWidth)
	}
	if dims.Size.Y <= 0 {
		t.Fatalf("table dims not sane: %+v", dims)
	}
}

// --- columnWidths: the design spec's "snapshot table columns are badly
// distributed" fix -- more than one flexed column sharing slack ---

// testColumnsMultiFlex mirrors testColumns' shape but marks two columns
// flexed at unequal weights (Label at 2, Stage at 1), matching the real,
// fixed snapshotTableColumns shape: slack on a wide viewport should split
// between them roughly 2:1, not pile entirely onto Label the way a single
// flexed column did before the fix.
func testColumnsMultiFlex() []Column {
	cols := testColumns()
	cols[1].Flex = 2 // Label
	cols[3].Flex = 1 // Stage
	return cols
}

func TestColumnWidthsSplitsSlackAcrossMultipleFlexColumns(t *testing.T) {
	gtx := newTestGtx(800, 400)
	cols := testColumnsMultiFlex()

	widths, total := columnWidths(gtx, cols, 800)

	if total != 800 {
		t.Fatalf("total = %d, want 800 (available, fully claimed between the two flexed columns)", total)
	}

	minTotal := 0
	for _, c := range testColumns() {
		minTotal += gtx.Dp(c.Width)
	}
	slack := 800 - minTotal // 220

	// Exact expected split, mirroring distributeExtra's own integer
	// division plus "any rounding remainder goes to the first flexed
	// column" rule: Label (index 1, flex 2) is listed before Stage
	// (index 3, flex 1), so it also absorbs the remainder pixel, if any.
	labelShare := slack * 2 / 3
	stageShare := slack * 1 / 3
	given := labelShare + stageShare
	if rem := slack - given; rem > 0 {
		labelShare += rem
	}
	wantLabel := gtx.Dp(cols[1].Width) + labelShare
	wantStage := gtx.Dp(cols[3].Width) + stageShare

	if widths[1] != wantLabel {
		t.Errorf("Label width = %d, want %d (2/3 of the 220px slack, on top of its own configured width)", widths[1], wantLabel)
	}
	if widths[3] != wantStage {
		t.Errorf("Stage width = %d, want %d (1/3 of the 220px slack, on top of its own configured width)", widths[3], wantStage)
	}

	// The actual reported bug: with only Label flexed, it alone would have
	// grown to its own Width plus the FULL 220px of slack. Assert it did
	// not: Stage must have visibly grown too.
	labelWidthIfItAloneAbsorbedEverything := gtx.Dp(cols[1].Width) + slack
	if widths[1] >= labelWidthIfItAloneAbsorbedEverything {
		t.Errorf("Label width = %d, grew as if it alone absorbed all %dpx of slack -- Stage should have taken a share", widths[1], slack)
	}
	if widths[3] <= gtx.Dp(cols[3].Width) {
		t.Errorf("Stage width = %d, did not grow past its own configured width %d -- it should share the slack with Label", widths[3], gtx.Dp(cols[3].Width))
	}

	// Every column, and the row as a whole, must still land exactly on
	// the container: nothing clipped, no unclaimed trailing gap either.
	sum := 0
	for i, w := range widths {
		if w <= 0 {
			t.Errorf("column %d (%s) width = %d, want > 0", i, cols[i].Title, w)
		}
		sum += w
	}
	if sum != 800 {
		t.Errorf("sum(widths) = %d, want exactly 800 (available)", sum)
	}
}

// TestRealSnapshotColumnsLastColumnFlushWithContainer lays out the actual
// shape ui/screens.snapshotTableColumns ships (eight columns, Label and
// Stage flexed) at a realistic default-window table width and asserts the
// last column's right edge -- the sum of every resolved width -- lands
// exactly on the container's own edge: nothing clipped past it (the "14m
// clipped at the window edge" half of the design spec's bug report) and no
// slack left unclaimed either. ui/screens can't be imported here (this
// package must not depend outward on it), so the column shape is
// reproduced directly; ui/screens/snapshots_test.go separately asserts
// this same property against the real snapshotTableColumns value via
// TableState.ColumnWidths.
func TestRealSnapshotColumnsLastColumnFlushWithContainer(t *testing.T) {
	cols := []Column{
		{Title: "Taken", Width: 90, Align: AlignStart},
		{Title: "Label", Width: 220, Align: AlignStart, Flex: 2},
		{Title: "State", Width: 70, Align: AlignStart},
		{Title: "Stage", Width: 130, Align: AlignStart, Flex: 1},
		{Title: "Floor", Width: 70, Align: AlignEnd},
		{Title: "Lv", Width: 50, Align: AlignEnd},
		{Title: "HP", Width: 70, Align: AlignEnd},
		{Title: "Time", Width: 70, Align: AlignEnd},
	}
	const containerWidth = 1000 // a realistic table card interior width
	gtx := newTestGtx(containerWidth, 400)

	widths, total := columnWidths(gtx, cols, containerWidth)

	if total != containerWidth {
		t.Fatalf("total = %d, want exactly %d", total, containerWidth)
	}
	rightEdge := 0
	for _, w := range widths {
		rightEdge += w
	}
	if rightEdge != containerWidth {
		t.Errorf("last column's right edge (sum of every width) = %d, want exactly %d: the last column must be fully visible with nothing clipped and no unclaimed trailing gap", rightEdge, containerWidth)
	}
}

// --- resizable columns (draggable header dividers) ---

func TestEnsureDividersGrowsWithoutLosingCapacity(t *testing.T) {
	state := NewTableState()
	state.ensureDividers(4) // 3 dividers, 4 column width overrides
	if len(state.dividers) != 3 {
		t.Fatalf("ensureDividers(4): len(dividers) = %d, want 3", len(state.dividers))
	}
	if len(state.colWidths) != 4 {
		t.Fatalf("ensureDividers(4): len(colWidths) = %d, want 4", len(state.colWidths))
	}

	state.colWidths[2] = 123
	state.ensureDividers(2) // fewer columns: must not shrink or lose data
	if len(state.dividers) != 3 || len(state.colWidths) != 4 {
		t.Errorf("ensureDividers(2) after ensureDividers(4) shrank: dividers=%d colWidths=%d", len(state.dividers), len(state.colWidths))
	}
	if state.colWidths[2] != 123 {
		t.Errorf("colWidths[2] = %v after a smaller ensureDividers call, want 123 preserved", state.colWidths[2])
	}

	state.ensureDividers(8)
	if len(state.dividers) != 7 || len(state.colWidths) != 8 {
		t.Errorf("ensureDividers(8): dividers=%d colWidths=%d, want 7 and 8", len(state.dividers), len(state.colWidths))
	}
	if state.colWidths[2] != 123 {
		t.Errorf("colWidths[2] = %v after growing further, want 123 preserved", state.colWidths[2])
	}
}

func TestApplyWidthOverridesSubstitutesWidthAndClearsFlex(t *testing.T) {
	cols := testColumnsMultiFlex()
	overrides := make([]unit.Dp, len(cols))
	overrides[1] = 400 // user dragged Label wider

	out := applyWidthOverrides(cols, overrides)

	if out[1].Width != 400 {
		t.Errorf("overridden column Width = %v, want 400", out[1].Width)
	}
	if out[1].Flex != 0 {
		t.Errorf("overridden column Flex = %d, want 0 (a manually sized column must not also stretch)", out[1].Flex)
	}
	// Every other column, including the other flexed one (Stage), must
	// pass through completely unchanged.
	for i, c := range cols {
		if i == 1 {
			continue
		}
		if out[i] != c {
			t.Errorf("column %d changed without an override: got %+v, want %+v", i, out[i], c)
		}
	}
}

func TestApplyWidthOverridesNoOverridesReturnsInputUnchanged(t *testing.T) {
	cols := testColumnsMultiFlex()
	out := applyWidthOverrides(cols, nil)
	for i, c := range cols {
		if out[i] != c {
			t.Errorf("column %d = %+v with no overrides at all, want unchanged %+v", i, out[i], c)
		}
	}
}

// TestGrowColumnClampsToMinimumFloor drives growColumn with a huge
// negative delta (as if the user dragged a divider far to the left) and
// confirms the resulting override never goes below minFlexColumnWidth --
// the same floor a flexed column already respects under shrink pressure.
func TestGrowColumnClampsToMinimumFloor(t *testing.T) {
	state := NewTableState()
	state.ensureDividers(2)
	gtx := newTestGtx(800, 400)

	state.growColumn(gtx, 0, 220, -10000)

	floor := gtx.Dp(minFlexColumnWidth)
	got := gtx.Dp(state.colWidths[0])
	if got < floor {
		t.Errorf("column width after an extreme negative drag = %dpx, want at least the %dpx floor", got, floor)
	}
	if got != floor {
		t.Errorf("column width after an extreme negative drag = %dpx, want exactly the %dpx floor", got, floor)
	}
}

// TestGrowColumnAccumulatesFromPreviousOverride confirms a second resize
// starts from the column's already overridden width, not its original
// configured Width -- i.e. dragging a divider twice is cumulative within
// one drag-release-drag sequence, matching how a real multi step drag
// would be processed as several small deltas rather than one big one.
func TestGrowColumnAccumulatesFromPreviousOverride(t *testing.T) {
	state := NewTableState()
	state.ensureDividers(2)
	gtx := newTestGtx(800, 400)

	state.growColumn(gtx, 0, 100, 20)
	first := gtx.Dp(state.colWidths[0])
	if want := 120; first != want {
		t.Fatalf("after +20px: column width = %d, want %d", first, want)
	}

	state.growColumn(gtx, 0, 100, 20)
	second := gtx.Dp(state.colWidths[0])
	if want := 140; second != want {
		t.Errorf("after a second +20px: column width = %d, want %d (cumulative on the prior override, not the original Width)", second, want)
	}
}

// TestTableRespectsColumnWidthOverride confirms Table itself, not just
// applyWidthOverrides in isolation, honours a pre existing colWidths
// override when it resolves a real frame's ColumnWidths.
func TestTableRespectsColumnWidthOverride(t *testing.T) {
	th := newTestTheme()
	state := NewTableState()
	cols := testColumnsMultiFlex()
	gtx := newTestGtx(800, 400)

	// Seed an override as if a prior frame's drag had already set it,
	// bypassing the pointer plumbing entirely (this test is about Table
	// honouring state.colWidths, not about driving a drag gesture).
	state.ensureDividers(len(cols))
	state.colWidths[0] = 250 // Taken, normally 80

	Table(gtx, th, state, TableSpec{
		Columns:  cols,
		RowCount: 3,
		CellText: func(row, col int) string { return "x" },
	})

	if got := gtx.Dp(unit.Dp(250)); state.ColumnWidths[0] != got {
		t.Errorf("Taken (overridden) width = %d, want the override's %d honoured verbatim", state.ColumnWidths[0], got)
	}
}
