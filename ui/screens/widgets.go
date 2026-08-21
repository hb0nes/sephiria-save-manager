// This file (widgets.go) holds small input helpers shared by the Editor and
// Settings screens: a bordered single or multi line text box (the Raw
// tier's Add field dialog, the Curated tier's text fields, and Settings'
// max-snapshots field all need the same boxed-editor look dialogs.go's
// renameEditorField already established, generalized here to a reusable
// label), and a commit-on-blur-or-submit helper for committing a field's
// value on blur/submit, which Gio's widget.Editor has no direct event for
// (see the doc comment on commitOnBlurOrSubmit below).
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

// boxedTextFieldNoLabel draws just the bordered box around ed, with no
// components.Field label/help wrapper -- for a caller (editor_curated.go's
// layoutCuratedRow) that already supplies its own components.Field
// wrapper one level up and would otherwise double up the label.
func boxedTextFieldNoLabel(gtx layout.Context, th *theme.Theme, ed *widget.Editor) layout.Dimensions {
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
}

// boxedTextField draws a components.Field around ed with a BorderStrong
// hairline box, the same visual treatment ui/screens/dialogs.go's
// renameEditorField uses for the rename dialog, generalized to take an
// arbitrary label/help pair so the Editor and Settings screens can reuse
// it for every plain text input they need.
func boxedTextField(gtx layout.Context, th *theme.Theme, label, help string, ed *widget.Editor) layout.Dimensions {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return components.Field(gtx, th, label, help, func(gtx layout.Context) layout.Dimensions {
		return boxedTextFieldNoLabel(gtx, th, ed)
	})
}

// boxedMultilineField is boxedTextField sized to a fixed height, for the
// Raw tier's Floor* JSON box (the editor spec: "monospace multi line
// box"). heightDp is the box's fixed height; the editor scrolls its own
// content internally beyond that (widget.Editor is list-backed and needs
// no separate scroll wrapper -- see gioui.org/widget/editor.go).
func boxedMultilineField(gtx layout.Context, th *theme.Theme, label, help string, ed *widget.Editor, heightDp int) layout.Dimensions {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	return components.Field(gtx, th, label, help, func(gtx layout.Context) layout.Dimensions {
		gtx.Constraints.Min.X = gtx.Constraints.Max.X
		gtx.Constraints.Min.Y = heightDp
		gtx.Constraints.Max.Y = heightDp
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

// commitOnBlurOrSubmit drains ed's pending events and calls onCommit(text)
// whenever the user finishes editing: either a SubmitEvent (Enter, when
// ed.Submit is set) or the editor losing keyboard focus. Gio's
// widget.Editor has no single "finished editing" event -- SubmitEvent alone
// only covers Enter -- so this additionally tracks focus transitions across
// frames (wasFocused, which the caller owns and must persist) to catch the
// "clicked away" half too.
func commitOnBlurOrSubmit(gtx layout.Context, ed *widget.Editor, wasFocused *bool, onCommit func(text string)) {
	for {
		evt, ok := ed.Update(gtx)
		if !ok {
			break
		}
		if _, isSubmit := evt.(widget.SubmitEvent); isSubmit {
			onCommit(ed.Text())
		}
	}
	focused := gtx.Focused(ed)
	if *wasFocused && !focused {
		onCommit(ed.Text())
	}
	*wasFocused = focused
}
