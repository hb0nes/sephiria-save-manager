package components

import (
	"image"
	"image/color"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/b0nes/sephiria-save-manager/ui/theme"
)

// ButtonKind selects one of the five button treatments the design spec
// defines.
type ButtonKind int

const (
	// Primary is an AccentFill filled button with AccentOn text: the
	// default affirmative action on a screen (e.g. Snapshot now).
	Primary ButtonKind = iota
	// Secondary is a Card filled, LineStrong outlined button with Ink
	// text: a lower emphasis action alongside a Primary one.
	Secondary
	// Danger is a Card filled, Danger outlined button with Danger text: a
	// destructive trigger that itself opens a confirmation (e.g. Restore
	// latest, the row action Delete button). the design spec is explicit
	// that the loud filled treatment is reserved for the confirm button
	// inside the destructive modal that trigger opens; see DangerFill.
	Danger
	// DangerFill is a DangerFill filled button with AccentOn text: the
	// confirm/accept button inside a destructive modal, and a modal's own
	// single-choice destructive action (e.g. "Restore anyway" in the
	// game-running interlock). Never used outside a modal.
	DangerFill
	// Ghost is a transparent button with Accent text: the lowest emphasis
	// action, often used inline.
	Ghost
)

// buttonPadding is the minimum horizontal padding either side of a
// button's label, keeping short labels ("Undo") from looking like a tap
// target smaller than ButtonHeight suggests. Derived from the documented
// spacing scale, not a new invented value.
const buttonPadding = theme.Space16

// Button draws a single button of the given kind and label, 32dp tall and
// 10dp radius per the design spec, using btn to track hover, press and
// click state across frames (the caller owns btn and must check
// btn.Clicked(gtx) itself to react to a click). enabled false renders a
// muted, non interactive button: clicks are not delivered.
func Button(gtx layout.Context, th *theme.Theme, btn *widget.Clickable, kind ButtonKind, label string, enabled bool) layout.Dimensions {
	fill, border, textColor := buttonColors(th, kind, enabled)
	if enabled {
		switch {
		case btn.Pressed():
			fill = pressedColor(th, kind, fill)
		case btn.Hovered():
			fill = hoverColor(th, kind, fill)
		}
	}

	height := gtx.Dp(th.Tokens.ButtonHeight)
	radius := gtx.Dp(th.Tokens.RadiusButton)
	minWidth := gtx.Dp(buttonPadding) * 2

	cgtx := gtx
	if !enabled {
		cgtx = gtx.Disabled()
	}

	return btn.Layout(cgtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Stack{Alignment: layout.Center}.Layout(gtx,
			layout.Expanded(func(gtx layout.Context) layout.Dimensions {
				size := gtx.Constraints.Min
				if size.Y < height {
					size.Y = height
				}
				if size.X < minWidth {
					size.X = minWidth
				}
				shape := clip.RRect{Rect: image.Rectangle{Max: size}, NE: radius, NW: radius, SE: radius, SW: radius}
				if border.A > 0 {
					// Hairline border: paint the border colour at the full
					// rect, then the fill colour inset by one device
					// pixel on top, leaving a 1px ring showing (the same
					// technique Card uses for its own hairline border).
					paint.FillShape(gtx.Ops, border, shape.Op(gtx.Ops))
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
					paint.FillShape(gtx.Ops, fill, inner.Op(gtx.Ops))
				} else if fill.A > 0 {
					paint.FillShape(gtx.Ops, fill, shape.Op(gtx.Ops))
				}
				return layout.Dimensions{Size: size}
			}),
			layout.Stacked(func(gtx layout.Context) layout.Dimensions {
				return layout.UniformInset(theme.Space8).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					lbl := material.Label(th.Material, th.Tokens.Body.Size, label)
					// Buttons use Body's size at Medium weight: emphasised
					// enough to read as an action, without inventing a
					// type role the design spec doesn't define. Typeface
					// falls back to th.Material.Face (Inter), which is
					// correct: buttons are never display type.
					lbl.Font.Weight = font.Medium
					lbl.Color = textColor
					lbl.Alignment = text.Middle
					lbl.MaxLines = 1
					return lbl.Layout(gtx)
				})
			}),
		)
	})
}

// buttonColors returns the base fill, border (zero alpha means none) and
// text colour for kind. When !enabled every colour is faded toward
// InkFaint/SurfaceAlt so the button reads as non interactive without
// inventing a new disabled token: the design spec already names InkFaint
// for exactly this purpose ("placeholders... disabled").
func buttonColors(th *theme.Theme, kind ButtonKind, enabled bool) (fill, border, text color.NRGBA) {
	if !enabled {
		switch kind {
		case Secondary, Ghost, Danger:
			return color.NRGBA{}, th.Tokens.Line, th.Tokens.InkFaint
		default:
			return th.Tokens.SurfaceAlt, color.NRGBA{}, th.Tokens.InkFaint
		}
	}
	switch kind {
	case Primary:
		return th.Tokens.AccentFill, color.NRGBA{}, th.Tokens.AccentOn
	case Secondary:
		return th.Tokens.Card, th.Tokens.LineStrong, th.Tokens.Ink
	case Danger:
		return th.Tokens.Card, th.Tokens.Danger, th.Tokens.Danger
	case DangerFill:
		return th.Tokens.DangerFill, color.NRGBA{}, th.Tokens.AccentOn
	case Ghost:
		return color.NRGBA{}, color.NRGBA{}, th.Tokens.Accent
	default:
		return th.Tokens.AccentFill, color.NRGBA{}, th.Tokens.AccentOn
	}
}

// hoverColor returns the fill used while the pointer is over the button.
func hoverColor(th *theme.Theme, kind ButtonKind, base color.NRGBA) color.NRGBA {
	switch kind {
	case Primary:
		// The trainer's own .btn-primary:hover rule reuses accent-deep for
		// exactly this.
		return th.Tokens.AccentDeep
	case Secondary:
		return th.Tokens.SurfaceAlt
	case Danger:
		// An outlined button's hover picks up a soft danger tint, the same
		// "fill goes from transparent-ish to a soft wash" step Secondary
		// and Ghost use.
		return th.Tokens.DangerWash
	case DangerFill:
		// the design spec defines no DangerFill hover token; darken it the
		// same proportion AccentDeep implies for AccentFill so the two
		// filled kinds feel consistent.
		return darken(th.Tokens.DangerFill, 0.12)
	case Ghost:
		return th.Tokens.AccentWash
	default:
		return base
	}
}

// pressedColor returns the fill used while the button is actively being
// pressed: one step further than the hover colour in the same direction.
func pressedColor(th *theme.Theme, kind ButtonKind, base color.NRGBA) color.NRGBA {
	switch kind {
	case Primary:
		return darken(th.Tokens.AccentDeep, 0.12)
	case Secondary:
		return th.Tokens.AccentWash
	case Danger:
		return lighten(th.Tokens.DangerWash, 0.12)
	case DangerFill:
		return darken(th.Tokens.DangerFill, 0.22)
	case Ghost:
		return lighten(th.Tokens.AccentWash, 0.12)
	default:
		return base
	}
}

// darken blends c toward black by amount (0..1). Used for the filled
// button kinds (Primary, DangerFill): both sit on saturated mid tones, so
// a press still reads as "pushed in" the same way it would on a light
// theme.
func darken(c color.NRGBA, amount float32) color.NRGBA {
	if amount < 0 {
		amount = 0
	}
	if amount > 1 {
		amount = 1
	}
	scale := 1 - amount
	return color.NRGBA{
		R: uint8(float32(c.R) * scale),
		G: uint8(float32(c.G) * scale),
		B: uint8(float32(c.B) * scale),
		A: c.A,
	}
}

// lighten blends c toward white by amount (0..1). Used for the wash tier
// colours (SurfaceAlt/AccentWash/DangerWash): those are already close to
// the walnut page ground, so darkening them further for a pressed state
// would just fade toward invisible. Lightening instead is the correct
// "pushed in" affordance on a dark ground.
func lighten(c color.NRGBA, amount float32) color.NRGBA {
	if amount < 0 {
		amount = 0
	}
	if amount > 1 {
		amount = 1
	}
	return color.NRGBA{
		R: c.R + uint8((255-int(c.R))*int(amount*255)/255),
		G: c.G + uint8((255-int(c.G))*int(amount*255)/255),
		B: c.B + uint8((255-int(c.B))*int(amount*255)/255),
		A: c.A,
	}
}
