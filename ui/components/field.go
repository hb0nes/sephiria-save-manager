package components

import (
	"gioui.org/layout"
	"gioui.org/widget/material"

	"github.com/b0nes/sephiria-save-manager/ui/theme"
)

// Field lays out a vertical group: a Label above, the control in the
// middle, and Caption help text below. help may be empty, in which case no
// caption is laid out. Used by the editor and settings screens.
func Field(gtx layout.Context, th *theme.Theme, label, help string, control layout.Widget) layout.Dimensions {
	var rows []layout.FlexChild

	if label != "" {
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			lbl := material.Label(th.Material, th.Tokens.Label.Size, label)
			lbl.Font.Weight = th.Tokens.Label.Weight
			lbl.Color = th.Tokens.InkSoft
			return lbl.Layout(gtx)
		}))
		rows = append(rows, layout.Rigid(layout.Spacer{Height: theme.Space4}.Layout))
	}

	rows = append(rows, layout.Rigid(control))

	if help != "" {
		rows = append(rows, layout.Rigid(layout.Spacer{Height: theme.Space4}.Layout))
		rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			lbl := material.Label(th.Material, th.Tokens.Caption.Size, help)
			lbl.Font.Weight = th.Tokens.Caption.Weight
			lbl.Color = th.Tokens.InkFaint
			return lbl.Layout(gtx)
		}))
	}

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}
