package components

import (
	"image"

	"gioui.org/gesture"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/b0nes/sephiria-save-manager/ui/theme"
)

// ColumnAlign selects a column's horizontal text alignment.
type ColumnAlign int

const (
	AlignStart ColumnAlign = iota
	AlignEnd
)

// Column describes one Table column: its header title, a minimum width in
// device independent pixels, its alignment, and an optional flex weight.
// Numeric columns must be AlignEnd regardless of role.
//
// Width is a floor, not a fixed size: see columnWidths for how a column
// can end up wider (there is slack and Flex is set) or narrower (there is
// not enough room even for every column's Width) than it. Flex marks a
// column as one that should grow first when there is space to spare and
// shrink first when there is not, so the table adapts to whatever width it
// actually gets instead of laying every column out at a fixed width
// regardless of the viewport (the design spec's "the window opens too
// narrow" bug: at a scaled down window, snapshotTableColumns' fixed widths
// summed to more than the visible width and the right hand columns painted
// past the window edge). Zero means the column never grows past Width and
// is the last to give up space.
//
// More than one column may carry Flex: columnWidths splits slack (or
// shrink pressure) across every flexed column in proportion to its own
// weight, not just the first one. The editor's raw table still sets Flex
// on exactly one column (Value); the snapshot table sets it on two (Label
// and Stage) so a wide window's slack does not all pile onto Label alone
// (the design spec's "snapshot table columns are badly distributed" bug:
// Label ballooning to absorb 100% of the slack read as one big empty gap
// followed by every short column crammed against the right edge, not as a
// table).
type Column struct {
	Title string
	Width unit.Dp
	Align ColumnAlign
	Flex  int
}

// TableState is the persistent, per table state that must survive across
// frames: scroll position (via the embedded widget.List), one
// widget.Clickable per row so double clicks are detected correctly even
// though only visible rows are ever laid out, and which row (if any) is
// selected. Zero value is not usable; construct with NewTableState.
type TableState struct {
	List widget.List

	clicks []widget.Clickable
	// Selected is the selected row index, or -1 if nothing is selected.
	Selected int
	// LastRowCount is the RowCount most recently passed to Table, kept so
	// callers (and tests) can confirm the table is aware of the full
	// logical row count even though it only ever lays out the rows
	// currently visible in the viewport.
	LastRowCount int
	// ColumnWidths holds every column's fully resolved width in device
	// pixels from the most recently laid out frame, in column order --
	// e.g. so a test can confirm a real, shipped column set (not just a
	// synthetic one built for columnWidths' own tests) distributes width
	// the way it is supposed to: no single column absorbing all of a wide
	// viewport's slack, the last column's right edge landing exactly at
	// the container's edge with nothing clipped. Same "expose it so
	// callers and tests can confirm" precedent as LastRowCount.
	ColumnWidths []int

	// colWidths holds one user chosen width override per column, in dp;
	// zero means no override yet, so that column's Width/Flex are used
	// exactly as configured. Set by dragging a header divider (see
	// handleColumnResize) and, like every other field here, persisted for
	// this TableState's whole lifetime: there is no on disk settings store
	// for column widths, so living on TableState -- already this package's
	// "survives across frames" state -- is exactly what "persisted for the
	// session" needs.
	colWidths []unit.Dp
	// dividers is one gesture.Drag per gap between adjacent columns
	// (len(colWidths)-1 of them); dividerLastX is the last seen local
	// pointer X (px) for whichever divider is mid drag. handleColumnResize
	// turns successive Drag events into width deltas the same way
	// gioui.org/widget.Scrollbar itself tracks a drag (its own
	// oldDragPos/delta pair).
	dividers     []gesture.Drag
	dividerLastX []float32
}

// NewTableState returns a ready to use TableState with no row selected.
func NewTableState() *TableState {
	s := &TableState{Selected: -1}
	s.List.List.Axis = layout.Vertical
	return s
}

// ensureClicks grows state.clicks to at least n entries, preserving
// existing entries (and their click/hover history) so a row's identity
// survives a row count change such as a filter being applied.
func (s *TableState) ensureClicks(n int) {
	if len(s.clicks) >= n {
		return
	}
	grown := make([]widget.Clickable, n)
	copy(grown, s.clicks)
	s.clicks = grown
}

// ensureDividers grows state.dividers/dividerLastX (nCols-1 dividers
// between nCols columns) and state.colWidths (nCols entries) as needed,
// preserving existing entries the same way ensureClicks does for rows.
func (s *TableState) ensureDividers(nCols int) {
	n := nCols - 1
	if n < 0 {
		n = 0
	}
	if len(s.dividers) < n {
		grownDividers := make([]gesture.Drag, n)
		copy(grownDividers, s.dividers)
		s.dividers = grownDividers
		grownX := make([]float32, n)
		copy(grownX, s.dividerLastX)
		s.dividerLastX = grownX
	}
	if len(s.colWidths) < nCols {
		grown := make([]unit.Dp, nCols)
		copy(grown, s.colWidths)
		s.colWidths = grown
	}
}

// growColumn applies a raw pixel delta (from this frame's own gtx.Metric)
// to column i's width override, floored at minFlexColumnWidth so a
// divider can never drag a column down to nothing -- reusing the same
// floor the width resolution algorithm below already applies to a flexed
// column under shrink pressure, rather than inventing a second constant.
func (s *TableState) growColumn(gtx layout.Context, i int, defaultWidth unit.Dp, deltaPx float32) {
	if i < 0 || i >= len(s.colWidths) {
		return
	}
	basePx := gtx.Dp(defaultWidth)
	if s.colWidths[i] > 0 {
		basePx = gtx.Dp(s.colWidths[i])
	}
	newPx := float32(basePx) + deltaPx
	if minPx := float32(gtx.Dp(minFlexColumnWidth)); newPx < minPx {
		newPx = minPx
	}
	s.colWidths[i] = gtx.Metric.PxToDp(int(newPx + 0.5))
}

// applyWidthOverrides returns a copy of cols with any user resized column
// (state.colWidths[i] > 0, set by dragging that column's header divider)
// substituted for its configured Width, Flex cleared so a manually sized
// column stays exactly where the user left it instead of also stretching
// to absorb slack. A column with no override passes through unchanged --
// Column.Width/Flex stay the default until the user actually drags
// something, per this feature's "Width as the default, resize as an
// override" contract.
func applyWidthOverrides(cols []Column, overrides []unit.Dp) []Column {
	if len(overrides) == 0 {
		return cols
	}
	out := make([]Column, len(cols))
	copy(out, cols)
	for i := range out {
		if i < len(overrides) && overrides[i] > 0 {
			out[i].Width = overrides[i]
			out[i].Flex = 0
		}
	}
	return out
}

// handleColumnResize drains every divider's pending drag events and
// updates state.colWidths before this frame resolves column widths -- the
// same drain-input-before-deriving-visual-state discipline
// ui/shell/sidebar.go's navItem was fixed to follow (see its own doc
// comment): a resize must show in the very frame it happens in, not wait
// for a later redraw. Position tracking mirrors gioui.org/widget.
// Scrollbar's own drag handling: a divider's local X is only meaningful
// relative to its own last seen value, since the divider's screen position
// moves as the column resizes mid drag.
func handleColumnResize(gtx layout.Context, state *TableState, cols []Column) {
	for i := range state.dividers {
		if i+1 >= len(cols) {
			continue
		}
		d := &state.dividers[i]
		for {
			ev, ok := d.Update(gtx.Metric, gtx.Source, gesture.Horizontal)
			if !ok {
				break
			}
			switch ev.Kind {
			case pointer.Press:
				state.dividerLastX[i] = ev.Position.X
			case pointer.Drag:
				delta := ev.Position.X - state.dividerLastX[i]
				state.dividerLastX[i] = ev.Position.X
				state.growColumn(gtx, i, cols[i].Width, delta)
			}
		}
	}
}

// dividerHitDp is how far either side of a header divider's boundary the
// pointer area (and its pointer.CursorColResize) extends: wide enough to
// grab reliably without overlapping a neighbouring column's own text by
// much.
const dividerHitDp unit.Dp = 4

// layoutColumnDividers registers one draggable, cursor changing hit area
// per gap between adjacent columns, positioned from this frame's already
// resolved colsPx -- see handleColumnResize for the drag side of this
// feature. Gio has no built in column resizer (the same "hand roll it"
// precedent CLAUDE.md documents for ui/tray and ui/folderpicker), so this
// is a small hand rolled hit test plus gesture.Drag, the same primitives
// gioui.org/widget.Scrollbar itself is built from. While a divider is
// being dragged its boundary is also highlighted with a thin Accent bar,
// so the drag has some visual feedback beyond the cursor shape alone.
func layoutColumnDividers(gtx layout.Context, th *theme.Theme, state *TableState, colsPx []int, rowHeightPx int) {
	hitPx := gtx.Dp(dividerHitDp)
	boundary := 0
	for i := 0; i < len(colsPx)-1 && i < len(state.dividers); i++ {
		boundary += colsPx[i]
		left := boundary - hitPx
		if left < 0 {
			left = 0
		}
		area := image.Rectangle{Min: image.Pt(left, 0), Max: image.Pt(boundary+hitPx, rowHeightPx)}
		region := clip.Rect(area).Push(gtx.Ops)
		pointer.CursorColResize.Add(gtx.Ops)
		state.dividers[i].Add(gtx.Ops)
		if state.dividers[i].Dragging() {
			bar := image.Rectangle{Min: image.Pt(boundary-1, 0), Max: image.Pt(boundary+1, rowHeightPx)}
			paint.FillShape(gtx.Ops, th.Tokens.Accent, clip.Rect(bar).Op())
		}
		region.Pop()
	}
}

// TableSpec describes the columns and data for one Table call. CellText
// is called only for rows actually laid out (the visible viewport plus a
// small overscan Gio's list adds internally), never for all RowCount rows
// at once: that is what makes Table handle thousands of rows without
// materializing them.
type TableSpec struct {
	Columns  []Column
	RowCount int
	CellText func(row, col int) string
	// OnSelect is called with a row index on a single click.
	OnSelect func(row int)
	// OnActivate is called with a row index on a double click.
	OnActivate func(row int)
}

// Table draws a virtualized table: a sticky SurfaceAlt header in Overline
// type above a widget.List backed, vertically scrolling body of 34dp
// rows. Only rows within (or immediately adjacent to) the current
// viewport are ever laid out or have CellText called for them, so this
// handles thousands of rows (the editor spec calls out 2,220 specifically,
// the raw tier's field count) without a per frame cost proportional to
// RowCount.
func Table(gtx layout.Context, th *theme.Theme, state *TableState, spec TableSpec) layout.Dimensions {
	state.LastRowCount = spec.RowCount
	state.ensureClicks(spec.RowCount)
	state.ensureDividers(len(spec.Columns))
	state.List.List.Axis = layout.Vertical

	// Drain resize drags before this frame's widths are resolved -- see
	// handleColumnResize's own doc comment for why the order matters.
	handleColumnResize(gtx, state, spec.Columns)

	cols := applyWidthOverrides(spec.Columns, state.colWidths)
	colsPx, totalWidthPx := columnWidths(gtx, cols, gtx.Constraints.Max.X)
	state.ColumnWidths = colsPx
	rowHeightPx := gtx.Dp(th.Tokens.TableRowHeight)

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return tableHeader(gtx, th, state, cols, colsPx, totalWidthPx, rowHeightPx)
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return material.List(th.Material, &state.List).Layout(gtx, spec.RowCount, func(gtx layout.Context, row int) layout.Dimensions {
				return tableRow(gtx, th, state, spec, row, colsPx, totalWidthPx, rowHeightPx)
			})
		}),
	)
}

// minFlexColumnWidth is the narrowest a flexed column (Column.Flex > 0) is
// ever shrunk to while it alone is absorbing a too narrow viewport. Below
// this a column stops carrying enough of its value to be worth calling
// "visible", so any pressure past this point falls back to shrinking
// every column proportionally instead of piling it all onto the flexed
// one.
const minFlexColumnWidth unit.Dp = 32

// columnWidths resolves each column's actual pixel width for available
// (the viewport width Table was actually given, gtx.Constraints.Max.X),
// and the row's total rendered width.
//
// This is the fix for the design spec's "the window opens too narrow" bug:
// components.Table used to lay every column out at its fixed configured
// Width regardless of the viewport, so on a window narrower than the sum
// of every column's Width (as happens on a scaled down Windows display,
// see ui/shell/shell.go's NewWindow doc comment) the right hand columns
// were laid out past the visible edge and simply never appeared. Instead:
//
//   - available >= every column's Width: non flexed columns get exactly
//     their configured Width; any slack left over is handed to the
//     flexed column(s) (Column.Flex), in proportion to weight, so
//     Label/Value grows to fill the row instead of leaving a dead gap at
//     its right edge.
//   - available is short of the total, but the flexed column(s) can give
//     up the difference and still stay at or above minFlexColumnWidth:
//     every non flexed column keeps its full configured Width (so
//     Taken/State/Stage/Floor/Lv/HP/Time, the short fixed format columns,
//     stay fully legible) and the flexed column(s) shrink to absorb the
//     shortfall. This is the shipped tables' state at the scaled down
//     window size the bug report described: Label/Value gets narrow and
//     its text ellipsizes, but every column is still on screen.
//   - even that is not enough (the non flexed columns' Widths alone
//     already exceed available, or there is no flexed column at all):
//     every column is shrunk proportionally to its share of the total
//     minimum width, floored at 1px so none collapses to nothing. This
//     last regime is the only one where the row's rendered width can
//     still exceed available; there is nothing left to give up without
//     hiding a column outright, which is worse than a very tightly
//     clipped one. Whichever regime applies, every cell is independently
//     clipped and ellipsized to its own resolved width (see clipCell and
//     the MaxLines/Truncator set on every label below), so text never
//     bleeds from one column into the next.
func columnWidths(gtx layout.Context, cols []Column, available int) (widths []int, total int) {
	n := len(cols)
	widths = make([]int, n)
	minTotal := 0
	flexTotal := 0
	for i, c := range cols {
		widths[i] = gtx.Dp(c.Width)
		minTotal += widths[i]
		if c.Flex > 0 {
			flexTotal += c.Flex
		}
	}
	if n == 0 {
		return widths, 0
	}
	if available <= 0 {
		// No usable viewport width (shouldn't happen given this
		// package's own callers, which always lay Table out inside a
		// bounded region, but stay defensive rather than divide by it
		// below): fall back to every column's configured minimum.
		return widths, minTotal
	}

	if available >= minTotal {
		if flexTotal <= 0 {
			return widths, minTotal
		}
		distributeExtra(widths, cols, flexTotal, available-minTotal)
		return widths, available
	}

	// available < minTotal: not enough room for every column's Width.
	if flexTotal > 0 {
		nonFlexMin := 0
		for i, c := range cols {
			if c.Flex <= 0 {
				nonFlexMin += widths[i]
			}
		}
		floor := gtx.Dp(minFlexColumnWidth)
		flexFloorTotal := floor * countFlex(cols)
		remainingForFlex := available - nonFlexMin
		if remainingForFlex >= flexFloorTotal {
			given := 0
			for i, c := range cols {
				if c.Flex <= 0 {
					continue
				}
				share := remainingForFlex * c.Flex / flexTotal
				if share < floor {
					share = floor
				}
				widths[i] = share
				given += share
			}
			if rem := remainingForFlex - given; rem > 0 {
				for i, c := range cols {
					if c.Flex > 0 {
						widths[i] += rem
						break
					}
				}
			}
			// Normally this sums to exactly available; with more than one
			// flexed column at very unequal weights, per column floor
			// clamping can push the sum a few pixels over (a single
			// flexed column, this codebase's only real usage, can never
			// hit this: its share is always the whole of
			// remainingForFlex). Report whichever is larger rather than
			// pretend it fits.
			sum := nonFlexMin
			for i, c := range cols {
				if c.Flex > 0 {
					sum += widths[i]
				}
			}
			total = sum
			if total < available {
				total = available
			}
			return widths, total
		}
		// Even every flexed column at its floor doesn't fit: fall through
		// to the uniform proportional shrink below.
	}

	sum := 0
	for i := range cols {
		w := widths[i] * available / minTotal
		if w < 1 {
			w = 1
		}
		widths[i] = w
		sum += w
	}
	total = sum
	if total < available {
		total = available
	}
	return widths, total
}

// distributeExtra hands slack pixels of spare width to every flexed
// column in widths, in proportion to its Column.Flex weight, adding any
// leftover from integer rounding to the first flexed column so the total
// distributed always equals slack exactly.
func distributeExtra(widths []int, cols []Column, flexTotal, slack int) {
	given := 0
	for i, c := range cols {
		if c.Flex <= 0 {
			continue
		}
		share := slack * c.Flex / flexTotal
		widths[i] += share
		given += share
	}
	if rem := slack - given; rem > 0 {
		for i, c := range cols {
			if c.Flex > 0 {
				widths[i] += rem
				break
			}
		}
	}
}

// countFlex returns how many columns carry a positive Flex weight.
func countFlex(cols []Column) int {
	n := 0
	for _, c := range cols {
		if c.Flex > 0 {
			n++
		}
	}
	return n
}

// clipCell hard clips w's painted output to exactly w x h pixels before
// running it. gioui.org/widget.Label already stops painting glyphs past
// its given Constraints.Max (see its textIterator.processGlyph), so this
// is a belt and suspenders guarantee, not the only thing standing between
// a long value and its neighbour: it also bounds the row/selection
// background highlight computed in tableRow. Columns sit edge to edge
// with no gap of their own, so without this a value's text or highlight
// could bleed into the next column instead of stopping at its own.
func clipCell(gtx layout.Context, width, height int, widget layout.Widget) layout.Dimensions {
	defer clip.Rect{Max: image.Pt(width, height)}.Push(gtx.Ops).Pop()
	return widget(gtx)
}

func tableHeader(gtx layout.Context, th *theme.Theme, state *TableState, cols []Column, colsPx []int, totalWidthPx, rowHeightPx int) layout.Dimensions {
	rowGtx := gtx
	rowGtx.Constraints = layout.Exact(image.Pt(totalWidthPx, rowHeightPx))
	paintFlatRect(rowGtx, image.Pt(totalWidthPx, rowHeightPx), th.Tokens.SurfaceAlt)

	children := make([]layout.FlexChild, len(cols))
	for i, col := range cols {
		i, col := i, col
		children[i] = layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			cellGtx := gtx
			cellGtx.Constraints = layout.Exact(image.Pt(colsPx[i], rowHeightPx))
			return clipCell(cellGtx, colsPx[i], rowHeightPx, func(gtx layout.Context) layout.Dimensions {
				return alignedCell(gtx, col.Align, func(gtx layout.Context) layout.Dimensions {
					lbl := material.Label(th.Material, th.Tokens.Overline.Size, theme.OverlineText(col.Title))
					lbl.Font.Weight = th.Tokens.Overline.Weight
					lbl.Color = th.Tokens.InkSoft
					lbl.MaxLines = 1
					if col.Align == AlignEnd {
						lbl.Alignment = text.End
					}
					return lbl.Layout(gtx)
				})
			})
		})
	}
	dims := layout.Flex{Axis: layout.Horizontal}.Layout(rowGtx, children...)
	layoutColumnDividers(gtx, th, state, colsPx, rowHeightPx)
	return dims
}

func tableRow(gtx layout.Context, th *theme.Theme, state *TableState, spec TableSpec, row int, colsPx []int, totalWidthPx, rowHeightPx int) layout.Dimensions {
	rowGtx := gtx
	rowGtx.Constraints = layout.Exact(image.Pt(totalWidthPx, rowHeightPx))

	clk := &state.clicks[row]
	for {
		click, ok := clk.Update(rowGtx)
		if !ok {
			break
		}
		state.Selected = row
		if click.NumClicks >= 2 {
			if spec.OnActivate != nil {
				spec.OnActivate(row)
			}
		} else if spec.OnSelect != nil {
			spec.OnSelect(row)
		}
	}

	bg := th.Tokens.Card
	switch {
	case state.Selected == row:
		bg = th.Tokens.AccentWash
	case clk.Hovered():
		bg = th.Tokens.SurfaceAlt
	}
	paintFlatRect(rowGtx, image.Pt(totalWidthPx, rowHeightPx), bg)

	return clk.Layout(rowGtx, func(gtx layout.Context) layout.Dimensions {
		children := make([]layout.FlexChild, len(spec.Columns))
		for i, col := range spec.Columns {
			i, col := i, col
			children[i] = layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				cellGtx := gtx
				cellGtx.Constraints = layout.Exact(image.Pt(colsPx[i], rowHeightPx))
				return clipCell(cellGtx, colsPx[i], rowHeightPx, func(gtx layout.Context) layout.Dimensions {
					return alignedCell(gtx, col.Align, func(gtx layout.Context) layout.Dimensions {
						lbl := material.Label(th.Material, th.Tokens.Body.Size, spec.CellText(row, i))
						lbl.Font.Weight = th.Tokens.Body.Weight
						lbl.Color = th.Tokens.Ink
						lbl.MaxLines = 1
						if col.Align == AlignEnd {
							lbl.Alignment = text.End
						}
						return lbl.Layout(gtx)
					})
				})
			})
		}
		return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, children...)
	})
}

// alignedCell lays out w within gtx's exact constraints, left aligned and
// vertically centred for AlignStart, right aligned and vertically centred
// for AlignEnd, with a small horizontal inset so text never touches the
// column boundary.
func alignedCell(gtx layout.Context, align ColumnAlign, w layout.Widget) layout.Dimensions {
	dir := layout.W
	if align == AlignEnd {
		dir = layout.E
	}
	return layout.Inset{Left: theme.Space8, Right: theme.Space8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return dir.Layout(gtx, w)
	})
}
