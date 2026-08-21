package components

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget/material"

	"github.com/b0nes/sephiria-save-manager/ui/theme"
)

// StatusStrip draws the bottom bar: left holds the profile/game running
// text, right holds the snapshot count/size text (see
// ui/screens/format.go's formatRunningStatus and formatCountSize). Both
// groups get their own explicit Rigid slot with a Flexed spacer between
// them, so neither is ever laid out with zero width: a Rigid child is
// always sized to its own content, never to whatever space happens to be
// left over.
func StatusStrip(gtx layout.Context, th *theme.Theme, left, right string) layout.Dimensions {
	return layout.Stack{}.Layout(gtx,
		layout.Expanded(func(gtx layout.Context) layout.Dimensions {
			size := gtx.Constraints.Min
			paintFlatRect(gtx, size, th.Tokens.SurfaceAlt)
			// Top hairline separating the strip from the content above it.
			borderPx := 1
			top := image.Rectangle{Max: image.Pt(size.X, borderPx)}
			paint.FillShape(gtx.Ops, th.Tokens.Line, clip.Rect(top).Op())
			return layout.Dimensions{Size: size}
		}),
		layout.Stacked(func(gtx layout.Context) layout.Dimensions {
			height := gtx.Dp(th.Tokens.StatusStripHeight)
			gtx.Constraints.Min.Y = height
			if gtx.Constraints.Max.Y < height {
				gtx.Constraints.Max.Y = height
			}
			return layout.Inset{Left: theme.Space16, Right: theme.Space16}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return statusLabel(th, left).Layout(gtx)
					}),
					layout.Flexed(1, layout.Spacer{}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return statusLabel(th, right).Layout(gtx)
					}),
				)
			})
		}),
	)
}

func statusLabel(th *theme.Theme, text string) material.LabelStyle {
	lbl := material.Label(th.Material, th.Tokens.Caption.Size, text)
	lbl.Font.Weight = th.Tokens.Caption.Weight
	lbl.Color = th.Tokens.InkSoft
	lbl.MaxLines = 1
	return lbl
}
