package components

import (
	"image/color"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/b0nes/sephiria-save-manager/ui/theme"
)

// modalMaxWidth caps how wide a Modal's card grows, so a short confirmation
// ("Delete this snapshot?") doesn't stretch edge to edge on a wide window.
// Not one of the design spec's named spacing values (those are gaps and
// padding, not a content width), chosen to comfortably hold the longest
// exact-copy string this app shows in a dialog (CopyRestoreConfirm) at
// Body size without wrapping awkwardly.
const modalMaxWidth unit.Dp = 420

// modalScrimAlpha is the dimming layer painted behind a Modal's card, drawn
// as plain black at low alpha rather than a named the design spec token
// (the doc defines no scrim colour): a dimming overlay works the same way
// regardless of theme, so this is not one of the light-ground assumptions
// the design spec's re-theme called out.
const modalScrimAlpha uint8 = 140

// ModalButton is one button in a Modal's footer. It is exactly
// BannerAction's shape (label, the caller-owned Clickable to track its
// state, kind, enabled) reused as a type alias rather than a duplicate
// type, since a Modal's action row and a Banner's action row are the same
// thing visually and behaviorally.
type ModalButton = BannerAction

// Modal draws a full window scrim that dims whatever is behind it, and a
// centered Card holding a title, an arbitrary content widget (a body
// message, or a small form such as the rename dialog's text field), and a
// row of buttons.
//
// Gio has no modal dialog primitive, so this is hand rolled (see
// ui/screens/dialogs.go for the confirm/info/error/rename state machine
// built on top of it). blocker is a widget.Clickable the caller owns and
// keeps across frames, whose sole purpose is to swallow pointer input aimed
// anywhere outside the card: clicking the scrim does nothing, rather than
// leaking through to whatever screen is behind it.
//
// This works without any special "modal" input concept because of how Gio
// resolves overlapping input areas: when two input areas cover the same
// point, the one added LATER in the frame's ops wins (see
// gioui.org/io/input's pointer routing tests, e.g. "uses topmost action
// op" in pointer_test.go). Modal always paints the full screen blocker
// first and the card's own buttons/fields second -- Gio's layout.Stack
// always draws children in the order they're passed to Stack.Layout,
// regardless of measurement order -- so the card's own interactive
// elements are topmost over themselves, and the blocker is topmost over
// everywhere else on screen. A caller that lays out its normal screen
// content and then calls Modal afterward, in the same frame, gets a truly
// blocking modal with no extra bookkeeping: whatever was laid out earlier
// in the frame is now underneath both layers and receives no events at
// all while blocker's area covers the point.
func Modal(gtx layout.Context, th *theme.Theme, blocker *widget.Clickable, title string, content layout.Widget, buttons []ModalButton) layout.Dimensions {
	return layout.Stack{Alignment: layout.Center}.Layout(gtx,
		layout.Expanded(func(gtx layout.Context) layout.Dimensions {
			size := gtx.Constraints.Max
			return blocker.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				paint.FillShape(gtx.Ops, color.NRGBA{A: modalScrimAlpha}, clip.Rect{Max: size}.Op())
				return layout.Dimensions{Size: size}
			})
		}),
		layout.Stacked(func(gtx layout.Context) layout.Dimensions {
			maxWidth := gtx.Dp(modalMaxWidth)
			if gtx.Constraints.Max.X < maxWidth {
				maxWidth = gtx.Constraints.Max.X
			}
			gtx.Constraints.Max.X = maxWidth
			gtx.Constraints.Min.X = 0
			gtx.Constraints.Min.Y = 0
			return Card(gtx, th, th.Tokens.CardPaddingMain, func(gtx layout.Context) layout.Dimensions {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						lbl := material.Label(th.Material, th.Tokens.Heading.Size, title)
						lbl.Font.Typeface = th.Tokens.Heading.Typeface
						lbl.Font.Weight = th.Tokens.Heading.Weight
						lbl.Color = th.Tokens.Ink
						return lbl.Layout(gtx)
					}),
					layout.Rigid(layout.Spacer{Height: theme.Space12}.Layout),
					layout.Rigid(content),
					layout.Rigid(layout.Spacer{Height: theme.Space16}.Layout),
					layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return bannerActionsRow(gtx, th, buttons)
					}),
				)
			})
		}),
	)
}
