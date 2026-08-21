package screens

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
// standing in for a real window's event source. No display is opened; this
// mirrors ui/components/testutil_test.go and ui/shell/shell_test.go's own
// newTestGtx.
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

// newTestTheme returns a fresh *theme.Theme suitable for layout tests.
func newTestTheme() *theme.Theme {
	return theme.New()
}
