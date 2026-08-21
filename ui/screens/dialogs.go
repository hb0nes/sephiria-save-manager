// This file (dialogs.go) is the Snapshots screen's modal state machine.
// Gio has no modal dialog primitive, so ui/components/modal.go builds the
// drawing half (a dimming scrim plus a Card with a title, content, and
// buttons that blocks input to whatever is behind it); this file is the
// screen-specific half: what modal is currently open, what each of its
// buttons does, and how to render the right content for its kind.
//
// Exactly one modal can be open at a time (s.modal == nil means none).
package screens

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/b0nes/sephiria-save-manager/ui/components"
	"github.com/b0nes/sephiria-save-manager/ui/theme"
)

// modalKind selects which of the Snapshots screen's five modal shapes is
// open.
type modalKind int

const (
	// modalConfirm is a two-button ("<actionLabel>" / "Cancel") consequence
	// confirmation: the restore confirm and the delete confirm both use
	// this, differing only in actionLabel/actionKind/body/onAccept.
	modalConfirm modalKind = iota
	// modalInfo is a single "OK" button, informational styling.
	modalInfo
	// modalError is a single "OK" button, error styling.
	modalError
	// modalGameRunning is the three-option game-running interlock: "Close
	// game and restore" / "Restore anyway" / "Cancel".
	modalGameRunning
	// modalRename is a single text field plus "Save"/"Cancel".
	modalRename
)

// modal is the Snapshots screen's single active modal, if any.
type modal struct {
	kind  modalKind
	title string
	body  string

	// modalConfirm only.
	actionLabel string
	actionKind  components.ButtonKind
	onAccept    func()

	// modalGameRunning only. choice is 0 ("Close game and restore"), 1
	// ("Restore anyway"), or 2 ("Cancel").
	onChoice func(choice int)

	// modalRename only.
	editor   widget.Editor
	onRename func(newLabel string)

	blocker widget.Clickable
	btns    [3]widget.Clickable
}

// handleModalInput checks the active modal's buttons for a click and
// dispatches it, following the same "check Clicked, then draw" order every
// other Clickable in this package uses (see ui/shell/sidebar.go's navItem
// for the idiom this mirrors). The modal is always closed (s.modal = nil)
// before its associated callback runs, so a callback that itself opens a
// new modal -- e.g. the game-running interlock's "Close game and restore"
// choice, which can end in an error modal -- is never immediately
// clobbered by this function returning to its caller.
func (s *Snapshots) handleModalInput(gtx layout.Context) {
	m := s.modal
	if m == nil {
		return
	}
	switch m.kind {
	case modalConfirm:
		if m.btns[0].Clicked(gtx) {
			accept := m.onAccept
			s.modal = nil
			if accept != nil {
				accept()
			}
			return
		}
		if m.btns[1].Clicked(gtx) {
			s.modal = nil
		}
	case modalInfo, modalError:
		if m.btns[0].Clicked(gtx) {
			s.modal = nil
		}
	case modalGameRunning:
		for i := 0; i < 3; i++ {
			if m.btns[i].Clicked(gtx) {
				choice := m.onChoice
				s.modal = nil
				if choice != nil {
					choice(i)
				}
				return
			}
		}
	case modalRename:
		if m.btns[0].Clicked(gtx) {
			text := m.editor.Text()
			onRename := m.onRename
			s.modal = nil
			if onRename != nil {
				onRename(text)
			}
			return
		}
		if m.btns[1].Clicked(gtx) {
			s.modal = nil
		}
	}
}

// layoutModal draws the active modal via components.Modal. Callers must
// only call this when s.modal != nil (Layout guards this).
func (s *Snapshots) layoutModal(gtx layout.Context, th *theme.Theme) layout.Dimensions {
	m := s.modal
	switch m.kind {
	case modalConfirm:
		return components.Modal(gtx, th, &m.blocker, m.title, modalBodyLabel(th, m.body), []components.ModalButton{
			{Label: m.actionLabel, Button: &m.btns[0], Kind: m.actionKind, Enabled: true},
			{Label: "Cancel", Button: &m.btns[1], Kind: components.Ghost, Enabled: true},
		})
	case modalInfo:
		return components.Modal(gtx, th, &m.blocker, m.title, modalBodyLabel(th, m.body), []components.ModalButton{
			{Label: "OK", Button: &m.btns[0], Kind: components.Primary, Enabled: true},
		})
	case modalError:
		return components.Modal(gtx, th, &m.blocker, m.title, modalBodyLabel(th, m.body), []components.ModalButton{
			{Label: "OK", Button: &m.btns[0], Kind: components.DangerFill, Enabled: true},
		})
	case modalGameRunning:
		return components.Modal(gtx, th, &m.blocker, m.title, modalBodyLabel(th, m.body), []components.ModalButton{
			{Label: "Close game and restore", Button: &m.btns[0], Kind: components.Primary, Enabled: true},
			{Label: "Restore anyway", Button: &m.btns[1], Kind: components.DangerFill, Enabled: true},
			{Label: "Cancel", Button: &m.btns[2], Kind: components.Secondary, Enabled: true},
		})
	case modalRename:
		return components.Modal(gtx, th, &m.blocker, m.title, func(gtx layout.Context) layout.Dimensions {
			return renameEditorField(gtx, th, &m.editor)
		}, []components.ModalButton{
			{Label: "Save", Button: &m.btns[0], Kind: components.Primary, Enabled: true},
			{Label: "Cancel", Button: &m.btns[1], Kind: components.Ghost, Enabled: true},
		})
	default:
		return layout.Dimensions{}
	}
}

// modalBodyLabel renders a modal's plain-text body as a components.Modal
// content widget.
func modalBodyLabel(th *theme.Theme, body string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		lbl := material.Label(th.Material, th.Tokens.Body.Size, body)
		lbl.Font.Weight = th.Tokens.Body.Weight
		lbl.Color = th.Tokens.InkSoft
		return lbl.Layout(gtx)
	}
}

// renameEditorField draws a labeled, bordered single line text field
// around ed: the rename dialog's only content. The border uses
// BorderStrong -- the design spec names that token for exactly this
// ("input outlines, dividers that must read") -- painted with the same
// paint-then-inset hairline technique components.Card and
// components.Button already use for their own borders. Kept local to this
// one screen rather than added to ui/components, since nothing else needs a
// bare text input yet; if a second caller needs the same box, factor it out
// then.
func renameEditorField(gtx layout.Context, th *theme.Theme, ed *widget.Editor) layout.Dimensions {
	ed.SingleLine = true
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return components.Field(gtx, th, "Label", "", func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		return layout.Stack{}.Layout(gtx,
			layout.Expanded(func(gtx layout.Context) layout.Dimensions {
				size := gtx.Constraints.Min
				paint.FillShape(gtx.Ops, th.Tokens.LineStrong, clip.Rect{Max: size}.Op())
				hair := 1
				innerMax := size.Sub(image.Pt(hair, hair))
				if innerMax.X < 0 {
					innerMax.X = 0
				}
				if innerMax.Y < 0 {
					innerMax.Y = 0
				}
				inner := image.Rectangle{Min: image.Pt(hair, hair), Max: innerMax}
				paint.FillShape(gtx.Ops, th.Tokens.Card, clip.Rect(inner).Op())
				return layout.Dimensions{Size: size}
			}),
			layout.Stacked(func(gtx layout.Context) layout.Dimensions {
				return layout.UniformInset(theme.Space8).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = gtx.Constraints.Max.X
					return material.Editor(th.Material, ed, "").Layout(gtx)
				})
			}),
		)
	})
}
