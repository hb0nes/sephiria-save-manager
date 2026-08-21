package components

import (
	"testing"

	"gioui.org/layout"
	"gioui.org/widget"
)

func TestModalNonZeroDimensions(t *testing.T) {
	th := newTestTheme()
	var blocker widget.Clickable
	var ok, cancel widget.Clickable

	gtx := newTestGtx(900, 600)
	dims := Modal(gtx, th, &blocker, "Restore snapshot", func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: gtx.Constraints.Min}
	}, []ModalButton{
		{Label: "Restore", Button: &ok, Kind: Danger, Enabled: true},
		{Label: "Cancel", Button: &cancel, Kind: Ghost, Enabled: true},
	})

	if dims.Size.X <= 0 || dims.Size.Y <= 0 {
		t.Fatalf("modal dims not sane: %+v", dims)
	}
}

func TestModalFillsFullWindow(t *testing.T) {
	th := newTestTheme()
	var blocker, ok widget.Clickable

	gtx := newTestGtx(900, 600)
	dims := Modal(gtx, th, &blocker, "Title", func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: gtx.Constraints.Min}
	}, []ModalButton{{Label: "OK", Button: &ok, Kind: Primary, Enabled: true}})

	// The scrim is an Expanded child, so the whole Modal should report the
	// full window size regardless of how small the card's own content is.
	if dims.Size.X != 900 || dims.Size.Y != 600 {
		t.Errorf("Modal dims = %+v, want the full 900x600 window (scrim should expand to fill)", dims.Size)
	}
}

func TestModalCardNarrowerThanWindow(t *testing.T) {
	// A regression guard for modalMaxWidth: without it, the card would
	// stretch edge to edge on a wide window, which the design spec's card
	// treatment never does for a short confirmation dialog.
	th := newTestTheme()
	var blocker, ok widget.Clickable

	gtx := newTestGtx(1600, 900)
	var cardWidth int
	Modal(gtx, th, &blocker, "Delete snapshot", func(gtx layout.Context) layout.Dimensions {
		cardWidth = gtx.Constraints.Max.X
		return layout.Dimensions{Size: gtx.Constraints.Min}
	}, []ModalButton{{Label: "OK", Button: &ok, Kind: Primary, Enabled: true}})

	if cardWidth <= 0 {
		t.Fatalf("content was never laid out")
	}
	if cardWidth >= 1600 {
		t.Errorf("modal content max width %d should be capped well under the 1600px window", cardWidth)
	}
}

func TestModalWithoutButtons(t *testing.T) {
	th := newTestTheme()
	var blocker widget.Clickable
	gtx := newTestGtx(600, 400)
	dims := Modal(gtx, th, &blocker, "Info", func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: gtx.Constraints.Min}
	}, nil)
	if dims.Size.X <= 0 || dims.Size.Y <= 0 {
		t.Fatalf("modal without buttons dims not sane: %+v", dims)
	}
}
