package components

import (
	"image"
	"testing"

	"gioui.org/layout"
)

func TestCardNonZeroDimensions(t *testing.T) {
	th := newTestTheme()
	gtx := newLooseTestGtx(300, 200)

	contentSize := image.Pt(100, 40)
	dims := Card(gtx, th, 0, func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: contentSize}
	})

	if dims.Size.X <= contentSize.X {
		t.Errorf("card width %d should exceed content width %d (padding missing?)", dims.Size.X, contentSize.X)
	}
	if dims.Size.Y <= contentSize.Y {
		t.Errorf("card height %d should exceed content height %d (padding missing?)", dims.Size.Y, contentSize.Y)
	}
	if dims.Size.X <= 0 || dims.Size.Y <= 0 {
		t.Fatalf("card dims not sane: %+v", dims)
	}
}

func TestCardCustomPadding(t *testing.T) {
	th := newTestTheme()
	gtx := newLooseTestGtx(300, 200)

	contentSize := image.Pt(50, 20)
	dims := Card(gtx, th, 20, func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: contentSize}
	})

	wantX := contentSize.X + 2*int(gtx.Metric.Dp(20))
	wantY := contentSize.Y + 2*int(gtx.Metric.Dp(20))
	if dims.Size.X != wantX {
		t.Errorf("card width %d, want exactly %d given 20dp padding", dims.Size.X, wantX)
	}
	if dims.Size.Y != wantY {
		t.Errorf("card height %d, want exactly %d given 20dp padding", dims.Size.Y, wantY)
	}
}
