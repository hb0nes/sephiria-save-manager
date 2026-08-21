package screens

import (
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

// TestSlotPickerAlignsWithCardLeftEdge is the regression guard for
// the design spec's "slot picker misaligned" bug: layoutSlotPicker used to
// wrap its content in layout.Inset{Left: theme.Space12, Right:
// theme.Space12}, an inset nothing else in the profile card carried, so
// the picker's own content (and therefore "SLOT1") sat 12dp further right
// than the summary line and the In run chip beneath it, which are plain
// Rigid children of the same card with no inset of their own.
//
// A Dimensions only assertion cannot catch this: layoutSlotPicker's
// overall reported size does not change when the inset is present (its
// Stack's Expanded background layer is never inset, only the Stacked
// content is, and that content's own trailing Flexed spacer absorbs the
// difference) -- exactly the kind of bug the design spec warns "dimensions
// are sane" checks miss. Catching the real symptom needs the actual
// pixel position of the rendered content, which this gets by driving a
// real input.Router the same way gioui.org's own tests do (see
// gioui.org/gesture/gesture_test.go's TestHover): register the frame's
// hit test geometry via router.Frame, then probe a synthetic pointer
// position against slot option 0's Clickable.
//
// layoutSlotPicker is called here in isolation (not through the whole
// Snapshots screen) with an exact, known width, so the probe coordinates
// are unambiguous: with the bug fixed, slot option 0's Clickable starts
// flush at local x=0, the same origin every other row in the card (the
// summary label, the run state chip) already renders from with no inset
// of its own -- proving the picker lines up with x=0 is therefore
// equivalent to proving it lines up with them.
func TestSlotPickerAlignsWithCardLeftEdge(t *testing.T) {
	s := newTestSnapshots(t)
	th := newTestTheme()

	var r input.Router
	ops := new(op.Ops)
	gtx := layout.Context{
		Ops:         ops,
		Source:      r.Source(),
		Now:         time.Now(),
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(300, 50)),
	}

	s.layoutSlotPicker(gtx, th)
	r.Frame(ops)

	probeHits := func(x, y float32) bool {
		r.Queue(pointer.Event{Kind: pointer.Move, Position: f32.Pt(x, y)})
		s.slotClicks[0].Update(gtx)
		return s.slotClicks[0].Hovered()
	}

	// Slot option 0 ("SLOT1") is the very first thing laid out in the
	// picker row, so its Clickable's hit rectangle starts exactly at
	// whatever left inset (if any) precedes it. Scan a range of y since
	// the row's exact vertical centering is not this test's concern --
	// only its left edge is. x=0 is the tightest possible probe: any
	// positive left inset at all, not just the 12dp the real bug used,
	// would push the hit rectangle's Min.X past 0 and make every one of
	// these probes miss.
	hit := false
	for y := float32(1); y < 40; y += 2 {
		if probeHits(0, y) {
			hit = true
			break
		}
	}
	if !hit {
		t.Error("no probe at x=0 hit slot option 0's Clickable: the picker's content is not flush with its own left edge (the same edge the summary line and run state chip beneath it render from)")
	}

	// Negative control: a point clearly to the left of the picker's own
	// origin must never hit anything, in either the buggy or fixed
	// version -- this guards against a vacuous "always hovered" probe.
	for y := float32(1); y < 40; y += 2 {
		if probeHits(-3, y) {
			t.Errorf("probe at x=-3 (left of the picker's own origin) unexpectedly hit slot option 0 at y=%v", y)
		}
	}
}
