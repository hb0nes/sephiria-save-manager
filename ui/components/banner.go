package components

import (
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/b0nes/sephiria-save-manager/ui/theme"
)

// BannerKind selects a banner's severity colour. the design spec names two
// concrete uses (the game running warning and the SaveVersion warning,
// both Warning) plus Danger for a blocked/destructive notice; Info reuses
// the Accent pair for a neutral notice, since no dedicated "info" token
// exists and Accent is the documented colour for informational emphasis
// (links, focus rings).
type BannerKind int

const (
	BannerWarning BannerKind = iota
	BannerDanger
	BannerInfo
)

// BannerAction is one button shown at the trailing edge of a Banner, e.g.
// "Close game and restore" / "Restore anyway" / "Cancel" on the game
// running interlock.
type BannerAction struct {
	Label   string
	Button  *widget.Clickable
	Kind    ButtonKind
	Enabled bool
}

// Banner draws a full width notice: a soft background matching kind, the
// message text, and any trailing actions.
func Banner(gtx layout.Context, th *theme.Theme, kind BannerKind, text string, actions []BannerAction) layout.Dimensions {
	bg, fg := bannerColors(th, kind)

	return Card(gtx, th, theme.Space12, func(gtx layout.Context) layout.Dimensions {
		return drawBannerBackgroundThenContent(gtx, th, bg, fg, text, actions)
	})
}

// drawBannerBackgroundThenContent is split out from Banner only to keep
// Banner itself short; it paints nothing extra beyond what Card already
// draws; Card supplies the panel chrome (radius, hairline border, shadow)
// while this only lays out the coloured content row on top of it. Since
// Card always fills with Surface, a banner needs its own coloured strip:
// this draws a soft coloured background here first, sized to the
// available content width, then lays the text/actions row on top.
func drawBannerBackgroundThenContent(gtx layout.Context, th *theme.Theme, bg, fg color.NRGBA, text string, actions []BannerAction) layout.Dimensions {
	return layout.Stack{}.Layout(gtx,
		layout.Expanded(func(gtx layout.Context) layout.Dimensions {
			size := gtx.Constraints.Min
			paintFlatRect(gtx, size, bg)
			return layout.Dimensions{Size: size}
		}),
		layout.Stacked(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle, Spacing: layout.SpaceBetween}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					lbl := material.Label(th.Material, th.Tokens.Body.Size, text)
					lbl.Font.Weight = th.Tokens.Body.Weight
					lbl.Color = fg
					return lbl.Layout(gtx)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return bannerActionsRow(gtx, th, actions)
				}),
			)
		}),
	)
}

func bannerActionsRow(gtx layout.Context, th *theme.Theme, actions []BannerAction) layout.Dimensions {
	if len(actions) == 0 {
		return layout.Dimensions{}
	}
	children := make([]layout.FlexChild, 0, len(actions)*2)
	for i, a := range actions {
		if i > 0 {
			children = append(children, layout.Rigid(layout.Spacer{Width: theme.Space8}.Layout))
		}
		a := a
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return Button(gtx, th, a.Button, a.Kind, a.Label, a.Enabled)
		}))
	}
	return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
}

// paintFlatRect fills a sharp cornered rectangle of size, anchored at the
// current drawing origin, with c.
func paintFlatRect(gtx layout.Context, size image.Point, c color.NRGBA) {
	paint.FillShape(gtx.Ops, c, clip.Rect{Max: size}.Op())
}

func bannerColors(th *theme.Theme, kind BannerKind) (bg, fg color.NRGBA) {
	switch kind {
	case BannerWarning:
		// the design spec gives Warn no wash tier of its own (unlike
		// Good/Danger): it sits close enough in hue to Accent that its
		// soft background reuses AccentWash.
		return th.Tokens.AccentWash, th.Tokens.Warn
	case BannerDanger:
		return th.Tokens.DangerWash, th.Tokens.Danger
	case BannerInfo:
		return th.Tokens.AccentWash, th.Tokens.Accent
	default:
		return th.Tokens.AccentWash, th.Tokens.Warn
	}
}
