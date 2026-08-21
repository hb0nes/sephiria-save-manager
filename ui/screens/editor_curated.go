// This file (editor_curated.go) is the Editor screen's Curated tier: every
// catalog field (internal/schema.Catalog()), grouped by schema.FieldSpec.
// Group in schema.Groups()'s order, laid out with ui/components.Field and a
// control chosen per schema.FieldSpec.Control. Only fields present in BOTH
// the catalog and the currently loaded document are shown -- a run file has
// no Sapphire, a profile has no Player0HP.
//
// Two choices worth calling out:
//
//   - ControlSlider commits on every value change (every drag tick), not
//     just on release.
//   - ControlEnum is a plain text field with its suggested values listed in
//     the caption rather than an editable combo box: the design spec defines
//     no dropdown/chip component, and a wrapping row of suggestion chips
//     risks overflowing a narrow field column with no clipping to catch it.
//     Free text is still fully accepted either way.
package screens

import (
	"strconv"

	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/b0nes/sephiria-save-manager/internal/schema"
	"github.com/b0nes/sephiria-save-manager/ui/components"
	"github.com/b0nes/sephiria-save-manager/ui/theme"
)

// editorFile identifies which of the loaded pair's two files a catalog
// field belongs to. schema itself knows nothing about files -- this
// mapping is entirely a screens-package concern.
type editorFile int

const (
	fileProfile editorFile = iota
	fileRun
)

// fileForGroup maps a FieldSpec's Group to the file it lives in: run-file
// groups ("Current run", the run-level fields; "Player", the run's
// Player0 state) versus profile-file groups ("Profile", "Difficulty").
func fileForGroup(group string) editorFile {
	switch group {
	case "Current run", "Player":
		return fileRun
	default:
		return fileProfile
	}
}

// curatedGroupSpec is one section of the Curated tier: a group name and
// its catalog fields, in schema.Catalog()'s stable order.
type curatedGroupSpec struct {
	name  string
	specs []schema.FieldSpec
}

// buildCuratedGroups groups schema.Catalog() by Group, in schema.Groups()'s
// display order, dropping any group with no fields.
func buildCuratedGroups() []curatedGroupSpec {
	byGroup := make(map[string][]schema.FieldSpec)
	for _, f := range schema.Catalog() {
		byGroup[f.Group] = append(byGroup[f.Group], f)
	}
	var out []curatedGroupSpec
	for _, g := range schema.Groups() {
		fields := byGroup[g]
		if len(fields) == 0 {
			continue
		}
		out = append(out, curatedGroupSpec{name: g, specs: fields})
	}
	return out
}

// curatedRow is one catalog field's built widget state. Exactly one of
// {boolState, floatState, textEditor} is meaningful, chosen by spec.Control.
type curatedRow struct {
	spec schema.FieldSpec
	file editorFile

	visible bool // true once populateCuratedRows finds this key in the loaded document

	boolState widget.Bool // ControlToggle

	floatState widget.Float // ControlSlider, normalized 0..1 across [Min,Max]

	textEditor     widget.Editor // ControlNumber, ControlText, ControlEnum
	textWasFocused bool
}

// populateCuratedRows fills every built row from the currently loaded
// e.profile/e.run, and marks each row visible only if the currently loaded
// document actually has that key.
func (e *Editor) populateCuratedRows() {
	for key, cr := range e.curatedRows {
		ld := e.docFor(cr.file)
		var value string
		var ok bool
		if ld != nil {
			f, has := ld.doc.Get(key)
			value, ok = f.Value, has
		}
		cr.visible = ok
		if !ok {
			continue
		}
		e.setCuratedDisplay(cr, value)
		_ = key
	}
}

// setCuratedDisplay pushes value into cr's widget, without going through
// commitFieldEdit (this is populating FROM the document, not committing TO
// it).
func (e *Editor) setCuratedDisplay(cr *curatedRow, value string) {
	switch cr.spec.Control {
	case schema.ControlToggle:
		cr.boolState.Value = value == "true"
	case schema.ControlSlider:
		cr.floatState.Value = sliderNorm(cr.spec, value)
	default:
		cr.textEditor.SetText(value)
	}
}

// sliderNorm converts value (an integer literal) to a [0,1] widget.Float
// position across spec's [Min,Max] bounds.
func sliderNorm(spec schema.FieldSpec, value string) float32 {
	min, max := 0.0, 0.0
	if spec.Min != nil {
		min = *spec.Min
	}
	if spec.Max != nil {
		max = *spec.Max
	}
	if max <= min {
		return 0
	}
	n, err := strconv.Atoi(value)
	if err != nil {
		return 0
	}
	pos := (float64(n) - min) / (max - min)
	if pos < 0 {
		pos = 0
	}
	if pos > 1 {
		pos = 1
	}
	return float32(pos)
}

// sliderValue converts a widget.Float's normalized position back to an
// integer literal across spec's [Min,Max] bounds.
func sliderValue(spec schema.FieldSpec, pos float32) int {
	min, max := 0.0, 0.0
	if spec.Min != nil {
		min = *spec.Min
	}
	if spec.Max != nil {
		max = *spec.Max
	}
	return int(min + float64(pos)*(max-min) + 0.5)
}

// revertCuratedWidget resets a row's displayed value back to whatever is
// actually committed in the document -- used after a rejected or declined
// edit, so the widget never shows a value that isn't really there.
func (e *Editor) revertCuratedWidget(cr *curatedRow) {
	ld := e.docFor(cr.file)
	if ld == nil {
		return
	}
	f, ok := ld.doc.Get(cr.spec.Key)
	if !ok {
		return
	}
	e.setCuratedDisplay(cr, f.Value)
}

// handleCuratedInput polls every visible curated row's control for a
// completed edit and commits it. Called from Editor.handleInput, before
// layoutCuratedTab draws anything this frame -- see widgets.go's
// commitOnBlurOrSubmit doc comment for why polling must precede layout.
func (e *Editor) handleCuratedInput(gtx layout.Context) {
	if !e.loaded {
		return
	}
	for _, g := range e.curatedGroups {
		for _, spec := range g.specs {
			cr := e.curatedRows[spec.Key]
			if cr == nil || !cr.visible {
				continue
			}
			e.handleCuratedRowInput(gtx, cr)
		}
	}
}

func (e *Editor) handleCuratedRowInput(gtx layout.Context, cr *curatedRow) {
	ld := e.docFor(cr.file)
	if ld == nil {
		return
	}
	switch cr.spec.Control {
	case schema.ControlToggle:
		if cr.boolState.Update(gtx) {
			newValue := "false"
			if cr.boolState.Value {
				newValue = "true"
			}
			e.commitFieldEdit(ld, cr.spec.Key, newValue, func() { e.revertCuratedWidget(cr) })
		}
	case schema.ControlSlider:
		if cr.floatState.Update(gtx) {
			n := sliderValue(cr.spec, cr.floatState.Value)
			newValue := strconv.Itoa(n)
			cur, _ := ld.doc.Get(cr.spec.Key)
			if newValue != cur.Value {
				e.commitFieldEdit(ld, cr.spec.Key, newValue, func() { e.revertCuratedWidget(cr) })
			}
		}
	default:
		commitOnBlurOrSubmit(gtx, &cr.textEditor, &cr.textWasFocused, func(text string) {
			cur, _ := ld.doc.Get(cr.spec.Key)
			if text == cur.Value {
				return
			}
			e.commitFieldEdit(ld, cr.spec.Key, text, func() { e.revertCuratedWidget(cr) })
		})
	}
}

// layoutCuratedTab draws every visible group as a card, scrolled as one
// list (the full catalog is far taller than one screen).
func (e *Editor) layoutCuratedTab(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	e.curatedList.Axis = layout.Vertical
	return e.layoutCuratedScrollList(gtx, th)
}

// layoutCuratedScrollList lays the curated groups out exactly as before
// (one Card per group, in a vertically scrolling gioui.org/widget.List)
// but drives the scrollbar thumb from real measured group heights instead
// of widget.List's own estimate.
//
// Mechanism: gioui.org/layout/list.go's List.Layout sets Position.Length
// to the average height of only the items currently laid out, extrapolated
// across the full item count. That is a fine estimate for a uniform height
// list, but the curated groups range from 3 fields (Profile) to 17
// (Difficulty), so the average swings wildly as different groups scroll
// through the viewport and the thumb size/position jumps with it.
//
// Decision: cache each group's real height the first time it is measured
// (e.curatedGroupHeights), substitute a sum of those cached heights for
// Position.Length before the scrollbar reads it, and draw the scrollbar
// with gioui.org/widget/material's own Scrollbar style -- everything
// material.List does internally, just with that one field corrected in
// between, since ListStyle.Layout gives no seam to intervene at otherwise.
// The alternative (flattening to per field list items instead of whole
// groups) was rejected: it would have meant abandoning the single bordered
// Card per group the rest of this tier, and the design spec, are built
// around.
func (e *Editor) layoutCuratedScrollList(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	n := len(e.curatedGroups)
	if len(e.curatedGroupHeights) != n {
		grown := make([]int, n)
		copy(grown, e.curatedGroupHeights)
		e.curatedGroupHeights = grown
	}

	sb := material.Scrollbar(th.Material, &e.curatedList.Scrollbar)
	barWidth := gtx.Dp(sb.Width())
	full := gtx.Constraints
	gtx.Constraints.Max.X -= barWidth
	if gtx.Constraints.Max.X < 0 {
		gtx.Constraints.Max.X = 0
	}
	gtx.Constraints.Min.X -= barWidth
	if gtx.Constraints.Min.X < 0 {
		gtx.Constraints.Min.X = 0
	}

	listDims := e.curatedList.Layout(gtx, n, func(gtx layout.Context, i int) layout.Dimensions {
		g := e.curatedGroups[i]
		d := layout.Inset{Bottom: theme.CardGap}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return e.layoutCuratedGroup(gtx, th, g)
		})
		e.curatedGroupHeights[i] = d.Size.Y
		return d
	})

	e.curatedList.Position.Length = measuredListLength(e.curatedGroupHeights)
	start, end := curatedListViewport(e.curatedList.Position, n, listDims.Size.Y)

	sbGtx := gtx
	sbGtx.Constraints = full
	sbGtx.Constraints.Min = listDims.Size
	sbGtx.Constraints.Min.X += barWidth
	layout.E.Layout(sbGtx, func(gtx layout.Context) layout.Dimensions {
		return sb.Layout(gtx, layout.Vertical, start, end)
	})

	if delta := e.curatedList.ScrollDistance(); delta != 0 {
		e.curatedList.ScrollBy(delta * float32(n))
	}

	listDims.Size.X += barWidth
	return listDims
}

// measuredListLength sums curatedGroupHeights, substituting the average of
// every already measured group for one not yet laid out (0), so the
// running total already approximates the true content height instead of
// gioui.org/layout.List's own per frame average of only the currently
// visible items. It converges to the exact total once every group has
// scrolled into view at least once in this Editor's lifetime, and -- this
// is what stops the thumb jumping -- never forgets a measurement
// afterward, unlike the stock estimate, which regresses the moment a tall
// group scrolls back out of view.
func measuredListLength(heights []int) int {
	known, sum := 0, 0
	for _, h := range heights {
		if h > 0 {
			known++
			sum += h
		}
	}
	if known == 0 {
		return 0
	}
	avg := sum / known
	total := 0
	for _, h := range heights {
		if h > 0 {
			total += h
		} else {
			total += avg
		}
	}
	return total
}

// curatedListViewport is gioui.org/widget/material's own fromListPosition,
// ported here since it is unexported: it turns a layout.Position (plus the
// item count and the viewport's own pixel size) into the [0,1] viewport
// start/end fraction a ScrollbarStyle needs. Kept equivalent to the
// upstream implementation (gioui.org@v0.10.2/widget/material/list.go)
// rather than rederived, so this differs from the stock behaviour only in
// the Position.Length it is handed, never in how that Length becomes a
// scrollbar extent.
func curatedListViewport(lp layout.Position, elements, majorAxisSize int) (start, end float32) {
	lengthEstPx := float32(lp.Length)
	if lengthEstPx <= 0 || elements <= 0 {
		return 0, 1
	}
	elementLenEstPx := lengthEstPx / float32(elements)

	viewportStart := clampUnit((float32(lp.First)*elementLenEstPx + float32(lp.Offset)) / lengthEstPx)
	viewportEnd := clampUnit((float32(lp.First+lp.Count)*elementLenEstPx + float32(lp.OffsetLast)) / lengthEstPx)
	viewportFraction := viewportEnd - viewportStart

	visibleFraction := float32(majorAxisSize) / lengthEstPx
	err := visibleFraction - viewportFraction

	adjStart, adjEnd := viewportStart, viewportEnd
	if viewportFraction < 1 {
		startShare := viewportStart / (1 - viewportFraction)
		endShare := (1 - viewportEnd) / (1 - viewportFraction)
		adjStart -= startShare * err
		adjEnd += endShare * err
	}
	return adjStart, adjEnd
}

// clampUnit limits v to [0,1] -- the same clamp1 gioui.org/widget/material
// keeps private to itself.
func clampUnit(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func (e *Editor) layoutCuratedGroup(gtx layout.Context, th *theme.Theme, g curatedGroupSpec) layout.Dimensions {
	return components.Card(gtx, th, 0, func(gtx layout.Context) layout.Dimensions {
		var rows []layout.FlexChild
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			lbl := material.Label(th.Material, th.Tokens.Heading.Size, g.name)
			lbl.Font.Weight = th.Tokens.Heading.Weight
			lbl.Font.Typeface = th.Tokens.Heading.Typeface
			lbl.Color = th.Tokens.Ink
			return lbl.Layout(gtx)
		}))
		any := false
		for _, spec := range g.specs {
			cr := e.curatedRows[spec.Key]
			if cr == nil || !cr.visible {
				continue
			}
			any = true
			rows = append(rows,
				layout.Rigid(layout.Spacer{Height: theme.Space12}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return e.layoutCuratedRow(gtx, th, cr) }),
			)
		}
		if !any {
			return layout.Dimensions{}
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
	})
}

func (e *Editor) layoutCuratedRow(gtx layout.Context, th *theme.Theme, cr *curatedRow) layout.Dimensions {
	help := cr.spec.Help
	if cr.spec.Danger {
		help += "  This field is risky to edit."
	}
	if cr.spec.Control == schema.ControlEnum && len(cr.spec.Enum) > 0 {
		help += "  Suggestions: " + joinComma(cr.spec.Enum)
	}
	return components.Field(gtx, th, cr.spec.Label, help, func(gtx layout.Context) layout.Dimensions {
		switch cr.spec.Control {
		case schema.ControlToggle:
			return material.CheckBox(th.Material, &cr.boolState, "Enabled").Layout(gtx)
		case schema.ControlSlider:
			return e.layoutSliderControl(gtx, th, cr)
		default:
			gtx.Constraints.Max.X = min(gtx.Constraints.Max.X, 320)
			return boxedTextFieldNoLabel(gtx, th, &cr.textEditor)
		}
	})
}

func (e *Editor) layoutSliderControl(gtx layout.Context, th *theme.Theme, cr *curatedRow) layout.Dimensions {
	n := sliderValue(cr.spec, cr.floatState.Value)
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = min(gtx.Constraints.Max.X, 240)
			return material.Slider(th.Material, &cr.floatState).Layout(gtx)
		}),
		layout.Rigid(layout.Spacer{Width: theme.Space8}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			lbl := material.Label(th.Material, th.Tokens.Body.Size, strconv.Itoa(n))
			lbl.Color = th.Tokens.Ink
			return lbl.Layout(gtx)
		}),
	)
}

func joinComma(items []string) string {
	out := ""
	for i, s := range items {
		if i > 0 {
			out += ", "
		}
		out += s
	}
	return out
}
