package components

import (
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget/material"

	"github.com/b0nes/sephiria-save-manager/ui/theme"
)

// ChipKind selects one of the four chip treatments the design spec defines.
type ChipKind int

const (
	// ChipRun is the IN RUN state: Run text on RunSoft, with a leading dot.
	ChipRun ChipKind = iota
	// ChipTown is the "in town" state. the design spec names no distinct
	// Town colour token (only Run/RunSoft are given for the run state), so
	// this uses the same muted TextSecondary/SurfaceAlt pairing every
	// other neutral, non run, non danger label in the system uses; it
	// keeps a leading dot (per the design spec's component list: "a
	// leading dot glyph for Run and Town") so the two run/town chips read
	// as a matched pair distinguished only by colour and label.
	ChipTown
	// ChipDanger is a blocked or destructive state: Danger text on
	// DangerSoft, no dot.
	ChipDanger
	// ChipNeutral is a plain label chip with no state colour and no dot,
	// e.g. an automatic snapshot's trigger label.
	ChipNeutral
)

// chipDotDiameter is the leading state dot's diameter. Not a named
// the design spec token (the doc specifies a dot glyph but not its size);
// chosen small enough to read as a status dot rather than a bullet point.
const chipDotDiameter = 6

// Chip draws a pill shaped label: soft background, matching text colour,
// with a leading dot for ChipRun and ChipTown.
func Chip(gtx layout.Context, th *theme.Theme, kind ChipKind, label string) layout.Dimensions {
	bg, fg, showDot := chipColors(th, kind)
	return layout.Stack{}.Layout(gtx,
		layout.Expanded(func(gtx layout.Context) layout.Dimensions {
			size := gtx.Constraints.Min
			radius := size.Y / 2
			shape := clip.RRect{Rect: image.Rectangle{Max: size}, NE: radius, NW: radius, SE: radius, SW: radius}
			paint.FillShape(gtx.Ops, bg, shape.Op(gtx.Ops))
			return layout.Dimensions{Size: size}
		}),
		layout.Stacked(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{
				Top: theme.Space4, Bottom: theme.Space4,
				Left: theme.Space8, Right: theme.Space8,
			}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				children := chipRowChildren(gtx, th, showDot, fg, label)
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
			})
		}),
	)
}

func chipRowChildren(gtx layout.Context, th *theme.Theme, showDot bool, fg color.NRGBA, label string) []layout.FlexChild {
	var children []layout.FlexChild
	if showDot {
		children = append(children,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				d := gtx.Dp(chipDotDiameter)
				shape := clip.Ellipse{Max: image.Pt(d, d)}
				paint.FillShape(gtx.Ops, fg, shape.Op(gtx.Ops))
				return layout.Dimensions{Size: image.Pt(d, d)}
			}),
			layout.Rigid(layout.Spacer{Width: theme.Space4}.Layout),
		)
	}
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		lbl := material.Label(th.Material, th.Tokens.Label.Size, label)
		lbl.Font.Weight = th.Tokens.Label.Weight
		lbl.Color = fg
		lbl.MaxLines = 1
		return lbl.Layout(gtx)
	}))
	return children
}

func chipColors(th *theme.Theme, kind ChipKind) (bg, fg color.NRGBA, showDot bool) {
	switch kind {
	case ChipRun:
		return th.Tokens.GoodWash, th.Tokens.Good, true
	case ChipTown:
		return th.Tokens.SurfaceAlt, th.Tokens.InkSoft, true
	case ChipDanger:
		return th.Tokens.DangerWash, th.Tokens.Danger, false
	case ChipNeutral:
		return th.Tokens.SurfaceAlt, th.Tokens.InkSoft, false
	default:
		return th.Tokens.SurfaceAlt, th.Tokens.InkSoft, false
	}
}
