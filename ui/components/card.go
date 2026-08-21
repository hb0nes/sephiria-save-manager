// Package components holds the reusable Gio widgets the shell and screens
// are built from: Card, Button, Chip, Table, Field, Banner and StatusStrip.
// Every one of them is a plain function taking a layout.Context and a
// *theme.Theme and returning layout.Dimensions.
package components

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/b0nes/sephiria-save-manager/ui/theme"
)

// Card lays out content inside a Card fill panel with a hairline Line
// border, with the given padding around content. Pass padding as 0 to use
// theme.CardPadding.
//
// the design spec is explicit that on a dark ground a drop shadow reads as
// mud: surfaces are separated by the border and the Page-to-Card value
// step alone, never by a painted shadow. Earlier revisions of this
// component painted two offset shadow layers behind the card; that has
// been removed entirely, not just recoloured.
func Card(gtx layout.Context, th *theme.Theme, padding unit.Dp, content layout.Widget) layout.Dimensions {
	if padding == 0 {
		padding = th.Tokens.CardPadding
	}
	return layout.Stack{}.Layout(gtx,
		layout.Expanded(func(gtx layout.Context) layout.Dimensions {
			size := gtx.Constraints.Min
			drawCardBackground(gtx, th, size)
			return layout.Dimensions{Size: size}
		}),
		layout.Stacked(func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(padding).Layout(gtx, content)
		}),
	)
}

// drawCardBackground paints the hairline border and Card fill for a card
// of the given size, with its top left corner at the current drawing
// origin.
func drawCardBackground(gtx layout.Context, th *theme.Theme, size image.Point) {
	if size.X <= 0 || size.Y <= 0 {
		return
	}
	radius := gtx.Dp(th.Tokens.RadiusCard)

	// Hairline border: paint Line colour at the full card rect, then Card
	// inset by one device pixel on top, leaving a 1px ring of Line showing
	// around the card.
	full := clip.RRect{Rect: image.Rectangle{Max: size}, NE: radius, NW: radius, SE: radius, SW: radius}
	paint.FillShape(gtx.Ops, th.Tokens.Line, full.Op(gtx.Ops))

	hair := 1
	innerMax := size.Sub(image.Pt(hair, hair))
	if innerMax.X < 0 {
		innerMax.X = 0
	}
	if innerMax.Y < 0 {
		innerMax.Y = 0
	}
	innerRadius := radius - hair
	if innerRadius < 0 {
		innerRadius = 0
	}
	inner := clip.RRect{
		Rect: image.Rectangle{Min: image.Pt(hair, hair), Max: innerMax},
		NE:   innerRadius, NW: innerRadius, SE: innerRadius, SW: innerRadius,
	}
	paint.FillShape(gtx.Ops, th.Tokens.Card, inner.Op(gtx.Ops))
}
