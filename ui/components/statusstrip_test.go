package components

import "testing"

func TestStatusStripNonZeroDimensions(t *testing.T) {
	th := newTestTheme()
	gtx := newTestGtx(800, 60)
	dims := StatusStrip(gtx, th, "SLOT1 - Sephiria is not running", "6 snapshots - 2.1 MB")
	if dims.Size.X <= 0 || dims.Size.Y <= 0 {
		t.Fatalf("status strip dims not sane: %+v", dims)
	}
	wantHeight := int(gtx.Metric.Dp(th.Tokens.StatusStripHeight))
	if dims.Size.Y < wantHeight {
		t.Errorf("status strip height %d, want at least %d (StatusStripHeight)", dims.Size.Y, wantHeight)
	}
}

// TestStatusStripTextNotClipped confirms a long right hand string does not
// shrink the strip's own reported width below what a full width container
// provides (both the left and right text get their own Rigid slot -- see
// StatusStrip's doc comment); it also must not panic or produce a zero
// sized result when the left and right text are both non trivial.
func TestStatusStripTextNotClipped(t *testing.T) {
	th := newTestTheme()
	gtx := newTestGtx(900, 60)
	left := "SLOT1 - Sephiria is running - restores are blocked"
	right := "128 snapshots - 512.3 MB"
	dims := StatusStrip(gtx, th, left, right)
	if dims.Size.X < 800 {
		t.Errorf("status strip should stretch to fill available width, got %d for a 900px wide container", dims.Size.X)
	}
}

func TestStatusStripEmptyStrings(t *testing.T) {
	th := newTestTheme()
	gtx := newTestGtx(400, 60)
	dims := StatusStrip(gtx, th, "", "")
	if dims.Size.X <= 0 || dims.Size.Y <= 0 {
		t.Fatalf("status strip with empty strings dims not sane: %+v", dims)
	}
}
