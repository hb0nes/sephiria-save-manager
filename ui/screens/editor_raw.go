// This file (editor_raw.go) is the Editor screen's Raw tier: a virtualized
// ui/components.Table over ALL of one loaded file's fields, in document
// order (never re-sorted -- "the document is a sequence," the save format notes),
// with a live substring filter across key and value, a change-marker
// column, and an edit panel beside the table that swaps in a
// type-appropriate control: a checkbox for bool, a validated text box for
// int/float/string, and a multi-line monospace box with a Format action
// for Floor* JSON.
//
// rawRows (the table's row source) is pure and unit-tested without a
// display in editor_test.go, and is NEVER sorted: visible is rebuilt on
// setDoc/setFilter/refresh by walking ld.doc.Fields in order and keeping
// only the indexes that pass the current filter, so document
// order is preserved exactly.
package screens

import (
	"fmt"
	"strings"

	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/b0nes/sephiria-save-manager/internal/savefile"
	"github.com/b0nes/sephiria-save-manager/ui/components"
	"github.com/b0nes/sephiria-save-manager/ui/theme"
)

// Raw table column indexes, in display order: a narrow change-marker
// column, then Key, Type, Value.
const (
	rawColMarker = iota
	rawColKey
	rawColType
	rawColValue
	rawColCount
)

// Value carries Flex so it (not the window edge) gives ground first on a
// viewport narrower than the sum of every column's Width -- see
// components.Column's and components.Table's own doc comments. The Raw
// tier has more columns than the snapshot table and the same fixed width
// problem the design spec's "the window opens too narrow" bug describes.
var rawTableColumns = []components.Column{
	{Title: "", Width: 24, Align: components.AlignStart},
	{Title: "Key", Width: 260, Align: components.AlignStart},
	{Title: "Type", Width: 60, Align: components.AlignStart},
	{Title: "Value", Width: 420, Align: components.AlignStart, Flex: 1},
}

// rawRows is the Raw tier's table row source: it holds no per-row widgets
// (components.Table calls CellText(row, col) on demand), and unlike
// ui/screens/model.go's snapshotRows it is NEVER sorted -- see the file
// doc comment.
type rawRows struct {
	ld      *loadedDoc
	filter  string // lowercased, trimmed
	visible []int  // indexes into ld.doc.Fields, in document order
}

func newRawRows() *rawRows { return &rawRows{} }

// setDoc rebinds the rows to ld (a fresh load, or after ld.doc was
// replaced by resync() following an add/delete) and reapplies the current
// filter text against its fields.
func (r *rawRows) setDoc(ld *loadedDoc) {
	r.ld = ld
	r.applyFilter()
}

// refresh reapplies the current filter against ld's current fields. Call
// after any edit that might change which fields exist or match the filter
// (add, delete, revert, or a value edit when filtering by value).
func (r *rawRows) refresh() { r.applyFilter() }

// setFilter sets the live substring filter (matched case-insensitively
// against both key and value) and reapplies it immediately.
func (r *rawRows) setFilter(s string) {
	r.filter = strings.ToLower(strings.TrimSpace(s))
	r.applyFilter()
}

func (r *rawRows) applyFilter() {
	r.visible = r.visible[:0]
	if r.ld != nil {
		for i, f := range r.ld.doc.Fields {
			if r.matches(f) {
				r.visible = append(r.visible, i)
			}
		}
	}
}

func (r *rawRows) matches(f savefile.Field) bool {
	if r.filter == "" {
		return true
	}
	return strings.Contains(strings.ToLower(f.Key), r.filter) ||
		strings.Contains(strings.ToLower(f.Value), r.filter)
}

// rowCount is components.TableSpec.RowCount for these rows.
func (r *rawRows) rowCount() int { return len(r.visible) }

// fieldAt returns the field currently displayed at row (re-read from the
// live document each call, so an edit is reflected immediately).
func (r *rawRows) fieldAt(row int) (savefile.Field, bool) {
	if r.ld == nil || row < 0 || row >= len(r.visible) {
		return savefile.Field{}, false
	}
	idx := r.visible[row]
	if idx < 0 || idx >= len(r.ld.doc.Fields) {
		return savefile.Field{}, false
	}
	return r.ld.doc.Fields[idx], true
}

// cellText is components.TableSpec.CellText for these rows.
func (r *rawRows) cellText(row, col int) string {
	f, ok := r.fieldAt(row)
	if !ok {
		return ""
	}
	switch col {
	case rawColMarker:
		if r.ld.isChanged(f.Key) {
			return "●" // ●
		}
		return ""
	case rawColKey:
		return f.Key
	case rawColType:
		return f.Type.String()
	case rawColValue:
		return f.Value
	default:
		return ""
	}
}

// RowForKey returns the currently visible row index for key, if key passes
// the active filter.
func (r *rawRows) RowForKey(key string) (row int, ok bool) {
	if r.ld == nil {
		return 0, false
	}
	for row, idx := range r.visible {
		if idx >= 0 && idx < len(r.ld.doc.Fields) && r.ld.doc.Fields[idx].Key == key {
			return row, true
		}
	}
	return 0, false
}

// --- Editor integration ---

func (e *Editor) currentRawDoc() *loadedDoc {
	if !e.loaded {
		return nil
	}
	return e.docFor(e.rawFile)
}

func (e *Editor) clearRawSelection() {
	e.rawSelectedKey = ""
	e.rawTable.Selected = -1
	e.editBool.Value = false
	e.editText.SetText("")
	e.editMultiline.SetText("")
}

func (e *Editor) selectRawRow(row int) {
	f, ok := e.rawRows.fieldAt(row)
	if !ok {
		e.clearRawSelection()
		return
	}
	e.rawTable.Selected = row
	e.rawSelectedKey = f.Key
	e.populateRawEditPanel(f)
}

func (e *Editor) populateRawEditPanel(f savefile.Field) {
	switch {
	case f.Type == savefile.TypeBool:
		e.editBool.Value = f.Value == "true"
	case f.Type == savefile.TypeString && isFloorFieldKey(f.Key):
		e.editMultiline.SetText(f.Value)
	default:
		e.editText.SetText(f.Value)
	}
}

// revertRawEditPanel resets the edit panel's display back to the currently
// committed value for the selected key -- used when a commitFieldEdit call
// fails validation or a Danger confirmation is declined.
func (e *Editor) revertRawEditPanel() {
	ld := e.currentRawDoc()
	if ld == nil || e.rawSelectedKey == "" {
		return
	}
	f, ok := ld.doc.Get(e.rawSelectedKey)
	if !ok {
		return
	}
	e.populateRawEditPanel(f)
}

func (e *Editor) onRawFileSelected(f editorFile) {
	if e.rawFile == f {
		return
	}
	e.rawFile = f
	e.rawRows.setDoc(e.docFor(f))
	e.clearRawSelection()
}

func (e *Editor) onRawAddFieldClicked() {
	ld := e.currentRawDoc()
	if ld == nil {
		return
	}
	fileName := ld.fileName
	m := &editorModal{kind: editorModalAddField, title: "Add field to " + fileName}
	m.keyEditor.SingleLine = true
	m.valueEditor.SingleLine = true
	m.onAdd = func(key string, typ savefile.ValueType, value string) {
		e.doAddField(key, typ, value)
	}
	e.modal = m
}

func (e *Editor) doAddField(key string, typ savefile.ValueType, value string) {
	ld := e.currentRawDoc()
	if ld == nil {
		return
	}
	key = strings.TrimSpace(key)
	if key == "" {
		e.showError("Add field", "The key cannot be blank.")
		return
	}
	if ld.doc.Has(key) {
		e.showError("Add field", fmt.Sprintf("%q already exists in %s.", key, ld.fileName))
		return
	}
	e.modal = &editorModal{
		kind:        editorModalConfirm,
		title:       "Add field",
		body:        fmt.Sprintf("Add %q to %s? A field the game doesn't already reference does nothing by itself. If this key has a companion count field (like FloorCount alongside Floor0..N), adding one without the other can break the save.", key, ld.fileName),
		actionLabel: "Add",
		actionKind:  components.Primary,
		onAccept: func() {
			if err := ld.addField(key, typ, value); err != nil {
				e.showError("Add field", err.Error())
				return
			}
			e.rawRows.refresh()
			if row, ok := e.rawRows.RowForKey(key); ok {
				e.selectRawRow(row)
			}
		},
	}
}

func (e *Editor) onRawDeleteFieldClicked() {
	ld := e.currentRawDoc()
	if ld == nil || e.rawSelectedKey == "" {
		return
	}
	key := e.rawSelectedKey
	fileName := ld.fileName
	e.modal = &editorModal{
		kind:        editorModalConfirm,
		title:       "Delete field",
		body:        fmt.Sprintf("Delete %q from %s? This cannot be undone except by reloading the source (discarding every other unsaved edit too). If this key has a companion count field (like FloorCount alongside Floor0..N) or is referenced elsewhere, deleting it can break the save.", key, fileName),
		actionLabel: "Delete",
		actionKind:  components.DangerFill,
		onAccept: func() {
			if err := ld.deleteField(key); err != nil {
				e.showError("Delete field", err.Error())
				return
			}
			e.rawRows.refresh()
			e.clearRawSelection()
		},
	}
}

func (e *Editor) onRawApplyClicked() {
	ld := e.currentRawDoc()
	if ld == nil || e.rawSelectedKey == "" {
		return
	}
	key := e.rawSelectedKey
	f, ok := ld.doc.Get(key)
	if !ok {
		return
	}

	var raw string
	switch {
	case f.Type == savefile.TypeBool:
		raw = "false"
		if e.editBool.Value {
			raw = "true"
		}
	case f.Type == savefile.TypeString && isFloorFieldKey(key):
		minified, err := minifyFloorJSON(e.editMultiline.Text())
		if err != nil {
			e.showError("Edit field", fmt.Sprintf("%s: not valid JSON: %v", key, err))
			return
		}
		raw = minified
	default:
		raw = e.editText.Text()
	}

	e.commitFieldEdit(ld, key, raw, func() { e.revertRawEditPanel() })
}

func (e *Editor) onRawRevertClicked() {
	ld := e.currentRawDoc()
	if ld == nil || e.rawSelectedKey == "" {
		return
	}
	key := e.rawSelectedKey
	if err := ld.revert(key); err != nil {
		e.showError("Revert field", err.Error())
		return
	}
	e.rawRows.refresh()
	if row, ok := e.rawRows.RowForKey(key); ok {
		e.selectRawRow(row)
	} else {
		e.clearRawSelection()
	}
}

func (e *Editor) onRawFormatClicked() {
	pretty, err := prettyPrintFloorJSON(e.editMultiline.Text())
	if err != nil {
		e.showError("Format", fmt.Sprintf("Not valid JSON: %v", err))
		return
	}
	e.editMultiline.SetText(pretty)
}

// handleRawInput polls the Raw tier's own controls (file selector, live
// filter, add/delete/apply/revert/format buttons) for input, before
// layoutRawTab draws anything this frame.
func (e *Editor) handleRawInput(gtx layout.Context) {
	if !e.loaded {
		return
	}
	if e.rawFileProfileBtn.Clicked(gtx) {
		e.onRawFileSelected(fileProfile)
	}
	if e.rawFileRunBtn.Clicked(gtx) {
		e.onRawFileSelected(fileRun)
	}
	for {
		evt, ok := e.rawFilter.Update(gtx)
		if !ok {
			break
		}
		if _, isChange := evt.(widget.ChangeEvent); isChange {
			e.rawRows.setFilter(e.rawFilter.Text())
		}
	}
	if e.rawAddBtn.Clicked(gtx) {
		e.onRawAddFieldClicked()
	}
	if e.rawDeleteBtn.Clicked(gtx) {
		e.onRawDeleteFieldClicked()
	}
	if e.editApplyBtn.Clicked(gtx) {
		e.onRawApplyClicked()
	}
	if e.editRevertBtn.Clicked(gtx) {
		e.onRawRevertClicked()
	}
	if e.editFormatBtn.Clicked(gtx) {
		e.onRawFormatClicked()
	}
}

func (e *Editor) layoutRawTab(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	if e.rawRows.ld == nil {
		e.rawRows.setDoc(e.docFor(e.rawFile))
	}
	return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions { return e.layoutRawTableCard(gtx, th) }),
		layout.Rigid(layout.Spacer{Width: theme.CardGap}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions { return e.layoutRawEditPanel(gtx, th) }),
	)
}

func (e *Editor) layoutRawTableCard(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	return components.Card(gtx, th, 0, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return e.layoutRawToolbar(gtx, th) }),
			layout.Rigid(layout.Spacer{Height: theme.Space8}.Layout),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return components.Table(gtx, th, e.rawTable, components.TableSpec{
					Columns:  rawTableColumns,
					RowCount: e.rawRows.rowCount(),
					CellText: e.rawRows.cellText,
					OnSelect: func(row int) { e.selectRawRow(row) },
				})
			}),
		)
	})
}

func (e *Editor) layoutRawToolbar(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	profileKind := components.Secondary
	runKind := components.Secondary
	if e.rawFile == fileProfile {
		profileKind = components.Primary
	} else {
		runKind = components.Primary
	}
	n := 0
	if ld := e.currentRawDoc(); ld != nil {
		n = ld.changedCount()
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return components.Button(gtx, th, &e.rawFileProfileBtn, profileKind, "Profile", true)
		}),
		layout.Rigid(layout.Spacer{Width: theme.Space8}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return components.Button(gtx, th, &e.rawFileRunBtn, runKind, "Run", true)
		}),
		layout.Rigid(layout.Spacer{Width: theme.Space16}.Layout),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			gtx.Constraints.Min.X = gtx.Constraints.Max.X
			return boxedTextFieldNoLabel(gtx, th, &e.rawFilter)
		}),
		layout.Rigid(layout.Spacer{Width: theme.Space16}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			lbl := material.Label(th.Material, th.Tokens.Label.Size, fmt.Sprintf("%d changed", n))
			lbl.Color = th.Tokens.InkSoft
			return lbl.Layout(gtx)
		}),
	)
}

func (e *Editor) layoutRawEditPanel(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	gtx.Constraints.Min.X = 300
	gtx.Constraints.Max.X = 300
	return components.Card(gtx, th, 0, func(gtx layout.Context) layout.Dimensions {
		var children []layout.FlexChild
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return e.layoutRawEditPanelSelection(gtx, th)
		}))
		children = append(children,
			layout.Rigid(layout.Spacer{Height: theme.Space24}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return components.Button(gtx, th, &e.rawAddBtn, components.Secondary, "Add field...", true)
			}),
			layout.Rigid(layout.Spacer{Height: theme.Space8}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return components.Button(gtx, th, &e.rawDeleteBtn, components.Danger, "Delete field", e.rawSelectedKey != "")
			}),
		)
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

// layoutRawEditPanelSelection draws the key/type/value/apply/revert half of
// the edit panel, or a placeholder if nothing is selected. Split out of
// layoutRawEditPanel so "Add field..." stays visible (and usable) with
// nothing selected -- adding a field needs no prior selection.
func (e *Editor) layoutRawEditPanelSelection(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	if e.rawSelectedKey == "" {
		lbl := material.Label(th.Material, th.Tokens.Body.Size, "Select a field to edit it.")
		lbl.Color = th.Tokens.InkFaint
		return lbl.Layout(gtx)
	}
	ld := e.currentRawDoc()
	if ld == nil {
		lbl := material.Label(th.Material, th.Tokens.Body.Size, "Select a field to edit it.")
		lbl.Color = th.Tokens.InkFaint
		return lbl.Layout(gtx)
	}
	f, ok := ld.doc.Get(e.rawSelectedKey)
	if !ok {
		lbl := material.Label(th.Material, th.Tokens.Body.Size, "Select a field to edit it.")
		lbl.Color = th.Tokens.InkFaint
		return lbl.Layout(gtx)
	}
	isFloor := f.Type == savefile.TypeString && isFloorFieldKey(f.Key)

	var children []layout.FlexChild
	children = append(children,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			lbl := material.Label(th.Material, th.Tokens.Heading.Size, f.Key)
			lbl.Font.Weight = th.Tokens.Heading.Weight
			lbl.Font.Typeface = th.Tokens.Heading.Typeface
			lbl.Color = th.Tokens.Ink
			return lbl.Layout(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			lbl := material.Label(th.Material, th.Tokens.Caption.Size, f.Type.String())
			lbl.Color = th.Tokens.InkFaint
			return lbl.Layout(gtx)
		}),
		layout.Rigid(layout.Spacer{Height: theme.Space12}.Layout),
	)

	switch {
	case f.Type == savefile.TypeBool:
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return material.CheckBox(th.Material, &e.editBool, "Value").Layout(gtx)
		}))
	case isFloor:
		children = append(children,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return boxedMultilineField(gtx, th, "Value (JSON)", "", &e.editMultiline, 220)
			}),
			layout.Rigid(layout.Spacer{Height: theme.Space8}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return components.Button(gtx, th, &e.editFormatBtn, components.Secondary, "Format", true)
			}),
		)
	default:
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return boxedTextField(gtx, th, "Value", "", &e.editText)
		}))
	}

	children = append(children,
		layout.Rigid(layout.Spacer{Height: theme.Space16}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return components.Button(gtx, th, &e.editApplyBtn, components.Primary, "Apply", true)
				}),
				layout.Rigid(layout.Spacer{Width: theme.Space8}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return components.Button(gtx, th, &e.editRevertBtn, components.Secondary, "Revert", ld.isChanged(e.rawSelectedKey))
				}),
			)
		}),
	)

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}
