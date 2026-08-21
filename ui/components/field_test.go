package components

import (
	"image"
	"testing"

	"gioui.org/layout"
)

func TestFieldNonZeroDimensions(t *testing.T) {
	th := newTestTheme()
	gtx := newLooseTestGtx(300, 200)

	controlSize := image.Pt(120, 30)
	control := func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: controlSize}
	}

	dims := Field(gtx, th, "Save directory", "Where Sephiria writes its saves", control)
	if dims.Size.X <= 0 || dims.Size.Y <= 0 {
		t.Fatalf("field dims not sane: %+v", dims)
	}
	if dims.Size.Y <= controlSize.Y {
		t.Errorf("field height %d should exceed control height %d (label/help missing?)", dims.Size.Y, controlSize.Y)
	}
}

func TestFieldWithoutHelpStillSized(t *testing.T) {
	th := newTestTheme()
	gtx := newLooseTestGtx(300, 200)
	control := func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: image.Pt(100, 24)}
	}
	dims := Field(gtx, th, "Label only", "", control)
	if dims.Size.X <= 0 || dims.Size.Y <= 0 {
		t.Fatalf("field dims not sane: %+v", dims)
	}
}
