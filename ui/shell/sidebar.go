package shell

import (
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget/material"

	"github.com/b0nes/sephiria-save-manager/ui/components"
	"github.com/b0nes/sephiria-save-manager/ui/theme"
)

// layoutSidebar draws the 200dp left sidebar: product name, one nav item
// per registered screen, and the persistent game running indicator at the
// foot (the design spec's "Layout: sidebar, not tabs").
func (s *Shell) layoutSidebar(gtx layout.Context) layout.Dimensions {
	th := s.Theme
	widthPx := gtx.Dp(th.Tokens.SidebarWidth)
	gtx.Constraints.Min.X = widthPx
	gtx.Constraints.Max.X = widthPx

	return layout.Stack{}.Layout(gtx,
		layout.Expanded(func(gtx layout.Context) layout.Dimensions {
			size := gtx.Constraints.Min
			paint.FillShape(gtx.Ops, th.Tokens.Card, clip.Rect{Max: size}.Op())
			// A hairline on the sidebar's trailing edge separates it from
			// the content area, the same treatment Card/Table use for
			// their own hairlines.
			edge := image.Rectangle{Min: image.Pt(size.X-1, 0), Max: size}
			paint.FillShape(gtx.Ops, th.Tokens.Line, clip.Rect(edge).Op())
			return layout.Dimensions{Size: size}
		}),
		layout.Stacked(func(gtx layout.Context) layout.Dimensions {
			s.handleNavInput(gtx)
			return layout.Inset{Top: theme.Space16, Bottom: theme.Space16}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				rows := make([]layout.FlexChild, 0, len(s.screens)+4)
				rows = append(rows,
					layout.Rigid(s.layoutBrand),
					layout.Rigid(layout.Spacer{Height: theme.Space24}.Layout),
				)
				for i := range s.screens {
					i := i
					rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return s.navItem(gtx, i, s.screens[i].Title())
					}))
				}
				rows = append(rows,
					layout.Flexed(1, layout.Spacer{}.Layout),
					layout.Rigid(s.layoutFooter),
				)
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
			})
		}),
	)
}

// layoutBrand draws the product name lockup at the top of the sidebar.
func (s *Shell) layoutBrand(gtx layout.Context) layout.Dimensions {
	th := s.Theme
	return layout.Inset{Left: theme.Space16, Right: theme.Space16}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				lbl := material.Label(th.Material, th.Tokens.Heading.Size, "Sephiria")
				lbl.Font.Typeface = th.Tokens.Heading.Typeface
				lbl.Font.Weight = th.Tokens.Heading.Weight
				lbl.Color = th.Tokens.Ink
				return lbl.Layout(gtx)
			}),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				lbl := material.Label(th.Material, th.Tokens.Label.Size, "Save Manager")
				lbl.Font.Weight = th.Tokens.Label.Weight
				lbl.Color = th.Tokens.InkSoft
				return lbl.Layout(gtx)
			}),
		)
	})
}

// handleNavInput checks every nav item's Clickable for a completed click
// and dispatches Navigate before any nav item's active/hover state is
// derived this frame. This must run as one pass over every item, not
// inline inside navItem's own per-item draw: nav items are laid out in
// order, so if the click check lived inside navItem itself (as it used
// to), an earlier item in the loop -- e.g. the previously active one --
// would already have read the stale s.active and painted itself active
// before a later item's own click handling flipped it, showing two
// highlighted items for one frame. Draining every click first avoids that
// ordering hazard entirely; it is also what fixes the design spec's "nav
// item highlight lags one frame" bug, since the clicked item's own active
// state is now derived from s.active AFTER Navigate has already run,
// rather than before.
func (s *Shell) handleNavInput(gtx layout.Context) {
	for i := range s.navClicks {
		if s.navClicks[i].Clicked(gtx) {
			s.Navigate(i)
		}
	}
}

// recordNavActiveAtPaint grows lastNavActiveAtPaint as needed and stores
// active for index -- see the field's own doc comment on Shell.
func (s *Shell) recordNavActiveAtPaint(index int, active bool) {
	if len(s.lastNavActiveAtPaint) <= index {
		grown := make([]bool, index+1)
		copy(grown, s.lastNavActiveAtPaint)
		s.lastNavActiveAtPaint = grown
	}
	s.lastNavActiveAtPaint[index] = active
}

// navItem draws one sidebar destination row. The active item gets
// AccentSoft background, Accent text and a 3dp Accent bar on its left
// edge. A Flexed spacer after the label (the same
// full width forcing technique components.Banner and
// components.StatusStrip use) makes the row's own reported width the
// full sidebar width, so the active/hover background spans the whole
// row rather than shrinking to the label's text width.
//
// Click handling itself lives in handleNavInput, called once for every
// item before layoutSidebar starts drawing any of them -- see that
// method's doc comment for why order matters here.
func (s *Shell) navItem(gtx layout.Context, index int, label string) layout.Dimensions {
	th := s.Theme
	active := index == s.active
	s.recordNavActiveAtPaint(index, active)
	clk := &s.navClicks[index]

	bg := color.NRGBA{}
	textColor := th.Tokens.Ink
	switch {
	case active:
		bg = th.Tokens.AccentWash
		textColor = th.Tokens.Accent
	case clk.Hovered():
		bg = th.Tokens.SurfaceAlt
	}

	return clk.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Stack{}.Layout(gtx,
			layout.Expanded(func(gtx layout.Context) layout.Dimensions {
				size := gtx.Constraints.Min
				if bg.A > 0 {
					paint.FillShape(gtx.Ops, bg, clip.Rect{Max: size}.Op())
				}
				if active {
					barPx := gtx.Dp(th.Tokens.SidebarAccentBarWidth)
					bar := image.Rectangle{Max: image.Pt(barPx, size.Y)}
					paint.FillShape(gtx.Ops, th.Tokens.Accent, clip.Rect(bar).Op())
				}
				return layout.Dimensions{Size: size}
			}),
			layout.Stacked(func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{
					Top: theme.Space12, Bottom: theme.Space12,
					Left: theme.Space16, Right: theme.Space16,
				}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							lbl := material.Label(th.Material, th.Tokens.Body.Size, label)
							lbl.Font.Weight = th.Tokens.Body.Weight
							lbl.Color = textColor
							lbl.MaxLines = 1
							return lbl.Layout(gtx)
						}),
						layout.Flexed(1, layout.Spacer{}.Layout),
					)
				})
			}),
		)
	})
}

// layoutFooter draws the persistent game running indicator at the
// sidebar's foot, so the two facts that matter before a destructive
// action (which profile, and whether the game is running) are always
// visible.
func (s *Shell) layoutFooter(gtx layout.Context) layout.Dimensions {
	th := s.Theme
	return layout.Inset{Left: theme.Space16, Right: theme.Space16}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		kind := components.ChipTown
		label := "Not running"
		if s.GameRunning {
			kind = components.ChipDanger
			label = "Sephiria running"
		}
		return components.Chip(gtx, th, kind, label)
	})
}
