package components

import (
	"testing"

	"gioui.org/widget"
)

func TestBannerNonZeroDimensions(t *testing.T) {
	th := newTestTheme()
	kinds := []BannerKind{BannerWarning, BannerDanger, BannerInfo}
	for _, kind := range kinds {
		gtx := newTestGtx(600, 200)
		dims := Banner(gtx, th, kind, "Sephiria is running. Close the game first.", nil)
		if dims.Size.X <= 0 || dims.Size.Y <= 0 {
			t.Fatalf("banner kind %d: dims not sane: %+v", kind, dims)
		}
	}
}

func TestBannerFullWidth(t *testing.T) {
	th := newTestTheme()
	gtx := newTestGtx(600, 200)
	dims := Banner(gtx, th, BannerWarning, "short", nil)
	if dims.Size.X < 500 {
		t.Errorf("banner should stretch to fill available width, got %d for a 600px wide container", dims.Size.X)
	}
}

func TestBannerWithActions(t *testing.T) {
	th := newTestTheme()
	var closeBtn, restoreBtn, cancelBtn widget.Clickable
	actions := []BannerAction{
		{Label: "Close game and restore", Button: &closeBtn, Kind: Primary, Enabled: true},
		{Label: "Restore anyway", Button: &restoreBtn, Kind: Danger, Enabled: true},
		{Label: "Cancel", Button: &cancelBtn, Kind: Ghost, Enabled: true},
	}
	gtx := newTestGtx(700, 200)
	dims := Banner(gtx, th, BannerWarning, "Sephiria is running.", actions)
	if dims.Size.X <= 0 || dims.Size.Y <= 0 {
		t.Fatalf("banner with actions dims not sane: %+v", dims)
	}
}
