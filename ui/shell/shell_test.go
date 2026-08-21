package shell

import (
	"image"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/b0nes/sephiria-save-manager/ui/theme"
)

// newTestGtx builds a headless layout.Context, matching the pattern used
// throughout ui/components's own tests (see
// ui/components/testutil_test.go and gioui.org/widget/button_test.go).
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

func newTestShell() *Shell {
	th := theme.New()
	return New(th,
		NewSnapshotsPlaceholder(),
		NewEditorPlaceholder(),
		NewSettingsPlaceholder(),
	)
}

func TestNewShellStartsOnFirstScreen(t *testing.T) {
	s := newTestShell()
	if s.Active() != 0 {
		t.Errorf("Active() = %d, want 0 on a freshly constructed Shell", s.Active())
	}
}

func TestNavigateChangesActiveIndex(t *testing.T) {
	s := newTestShell()

	s.Navigate(2)
	if s.Active() != 2 {
		t.Errorf("after Navigate(2): Active() = %d, want 2", s.Active())
	}

	s.Navigate(1)
	if s.Active() != 1 {
		t.Errorf("after Navigate(1): Active() = %d, want 1", s.Active())
	}

	s.Navigate(0)
	if s.Active() != 0 {
		t.Errorf("after Navigate(0): Active() = %d, want 0", s.Active())
	}
}

func TestNavigateIgnoresOutOfRangeIndex(t *testing.T) {
	s := newTestShell()
	s.Navigate(1)

	s.Navigate(-1)
	if s.Active() != 1 {
		t.Errorf("Navigate(-1) should be a no-op, Active() = %d, want 1", s.Active())
	}

	s.Navigate(len(s.Screens()))
	if s.Active() != 1 {
		t.Errorf("Navigate(len(Screens())) should be a no-op, Active() = %d, want 1", s.Active())
	}
}

func TestScreensMatchesConstructionOrder(t *testing.T) {
	s := newTestShell()
	screens := s.Screens()
	if len(screens) != 3 {
		t.Fatalf("len(Screens()) = %d, want 3", len(screens))
	}
	want := []string{"Snapshots", "Editor", "Settings"}
	for i, title := range want {
		if got := screens[i].Title(); got != title {
			t.Errorf("Screens()[%d].Title() = %q, want %q", i, got, title)
		}
	}
}

func TestShellLayoutNonZeroDimensions(t *testing.T) {
	s := newTestShell()
	s.StatusLeft = "SLOT1 - Sephiria is not running"
	s.StatusRight = "6 snapshots - 2.1 MB"

	gtx := newTestGtx(1100, 720)
	dims := s.Layout(gtx)

	if dims.Size.X <= 0 || dims.Size.Y <= 0 {
		t.Fatalf("shell layout dims not sane: %+v", dims)
	}
	if dims.Size.X != 1100 || dims.Size.Y != 720 {
		t.Errorf("shell should fill the full window, got %+v for a 1100x720 window", dims.Size)
	}
}

func TestShellLayoutSwitchesVisibleScreen(t *testing.T) {
	s := newTestShell()

	gtx := newTestGtx(1100, 720)
	dims0 := s.Layout(gtx)
	if dims0.Size.X <= 0 {
		t.Fatalf("layout at Active()==0 produced empty dims")
	}

	s.Navigate(2)
	gtx = newTestGtx(1100, 720)
	dims2 := s.Layout(gtx)
	if dims2.Size.X <= 0 {
		t.Fatalf("layout at Active()==2 produced empty dims")
	}
}

// TestSidebarNavClickHighlightsImmediatelyNoLag is the regression guard
// for the design spec's "nav item highlight lags one frame" bug: clicking a
// nav item painted the old active item's highlight for one more frame
// (until the mouse moved and forced a redraw) because navItem read
// s.active before handleNavInput's click handling had a chance to run for
// items earlier in the draw order. It reproduces that ordering hazard
// directly: item 0 starts active, item 2 (drawn after item 0 in screen
// order) is clicked, and the SAME Shell.Layout call that processes the
// click must paint item 0 as no longer active and item 2 as active -- not
// "eventually," within that one call. Asserting Active() alone would not
// catch this: Active() always flipped synchronously even in the buggy
// code, since Navigate ran during that frame either way. The bug was
// purely about what got painted for an item laid out before the clicked
// one, which is what lastNavActiveAtPaint exists to expose.
func TestSidebarNavClickHighlightsImmediatelyNoLag(t *testing.T) {
	s := newTestShell()

	dims := s.Layout(newTestGtx(1100, 720))
	if dims.Size.X <= 0 {
		t.Fatalf("initial layout produced empty dims")
	}
	for i, active := range s.lastNavActiveAtPaint {
		if want := i == 0; active != want {
			t.Fatalf("initial frame: item %d painted active=%v, want %v", i, active, want)
		}
	}

	// Simulate a click on item 2 the same way ui/screens' own modal tests
	// do (see snapshots_test.go's TestModalConfirmAcceptClosesAndInvokesCallback):
	// widget.Clickable's programmatic Click() escape hatch, so this test
	// does not depend on router/pointer plumbing to exercise the ordering
	// bug itself.
	s.navClicks[2].Click()
	s.Layout(newTestGtx(1100, 720)) // the one frame that processes the click

	if s.Active() != 2 {
		t.Fatalf("Active() = %d after clicking item 2, want 2", s.Active())
	}
	for i, active := range s.lastNavActiveAtPaint {
		if want := i == 2; active != want {
			t.Errorf("frame that processed the click on item 2: item %d painted active=%v, want %v (an earlier-drawn item still showing the pre click state is exactly the one frame lag bug)", i, active, want)
		}
	}
}

func TestNewPanicsWithNoScreens(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Errorf("New() with no screens should panic")
		}
	}()
	th := theme.New()
	New(th)
}
