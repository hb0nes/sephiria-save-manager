package shell

import (
	"math"
	"testing"

	"gioui.org/unit"

	"github.com/b0nes/sephiria-save-manager/ui/theme"
)

// TestCorrectedRequestDp is the arithmetic-only regression guard for
// an earlier review's fix. Gio can resolve app.Size against one
// DPI (sysScale, what checkWindowSize infers Configure used from the
// window's actual size) and lay out the first frame against another
// (frameScale, e.Metric.PxPerDp). Neither of those two Win32 DPI queries
// is reachable from a headless test, so this pins the pure compensation
// they feed into instead: given a requested dp size and both scales,
// what should be re-requested.
func TestCorrectedRequestDp(t *testing.T) {
	tests := []struct {
		name                 string
		wantDp               unit.Dp
		sysScale, frameScale float32
		want                 unit.Dp
	}{
		{"matched scales issue no correction", 1280, 1.5, 1.5, 1280},
		{"96 vs 144, width: this machine's reported mismatch", theme.WindowWidth, 1.0, 1.5, 1920},
		{"96 vs 144, height", theme.WindowHeight, 1.0, 1.5, 1230},
		{"96 vs 144, MinSize width", theme.MinWindowWidth, 1.0, 1.5, 1350},
		{"96 vs 144, MinSize height", theme.MinWindowHeight, 1.0, 1.5, 900},
		{"inverse: 144 at creation, 96 at first frame", theme.WindowWidth, 1.5, 1.0, 853.333},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := correctedRequestDp(tc.wantDp, tc.sysScale, tc.frameScale)
			if diff := math.Abs(float64(got - tc.want)); diff > 0.01 {
				t.Errorf("correctedRequestDp(%v, sysScale=%v, frameScale=%v) = %v, want %v",
					tc.wantDp, tc.sysScale, tc.frameScale, got, tc.want)
			}
		})
	}
}

// TestCorrectedRequestDpZeroSysScaleIsSafe guards the division by
// sysScale: an unexpected zero (should never happen against a real
// window, but a defensive input a unit test can still cheaply cover)
// must fall back to wantDp rather than dividing by zero.
func TestCorrectedRequestDpZeroSysScaleIsSafe(t *testing.T) {
	got := correctedRequestDp(1280, 0, 1.5)
	if got != 1280 {
		t.Errorf("correctedRequestDp with sysScale=0 = %v, want 1280 unchanged", got)
	}
}
