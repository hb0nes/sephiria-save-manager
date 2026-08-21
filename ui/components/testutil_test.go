package components

import (
	"image"
	"time"

	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/b0nes/sephiria-save-manager/ui/theme"
)

// newTestGtx builds a headless layout.Context of exactly w x h device
// independent pixels (1:1 scale), with a fresh op.Ops and an input.Router
// standing in for a real window's event source. No display is opened;
// this is exactly the pattern gioui.org's own widget tests use (see
// gioui.org/widget/button_test.go).
func newTestGtx(w, h int) layout.Context {
	var r input.Router
	return layout.Context{
		Ops:         new(op.Ops),
		Source:      r.Source(),
		Now:         time.Now(),
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(w, h)),
	}
}

// newLooseTestGtx builds a headless layout.Context with a zero minimum and
// a w x h maximum, so a widget that sizes itself to its own content (Card,
// Button, Chip) can be observed shrinking to fit rather than being forced
// to fill the full w x h, which is what newTestGtx's Exact constraints
// would do.
func newLooseTestGtx(w, h int) layout.Context {
	gtx := newTestGtx(w, h)
	gtx.Constraints.Min = image.Point{}
	return gtx
}

// newTestTheme returns a fresh *theme.Theme suitable for layout tests.
func newTestTheme() *theme.Theme {
	return theme.New()
}
