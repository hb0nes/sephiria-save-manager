package components

import (
	"testing"

	"gioui.org/widget"
)

func TestButtonAllKindsNonZeroDimensions(t *testing.T) {
	th := newTestTheme()
	kinds := []ButtonKind{Primary, Secondary, Danger, DangerFill, Ghost}
	names := []string{"Primary", "Secondary", "Danger", "DangerFill", "Ghost"}

	for i, kind := range kinds {
		var btn widget.Clickable
		gtx := newLooseTestGtx(300, 100)
		dims := Button(gtx, th, &btn, kind, "Snapshot now", true)

		if dims.Size.X <= 0 || dims.Size.Y <= 0 {
			t.Fatalf("%s: dims not sane: %+v", names[i], dims)
		}
		wantHeight := int(gtx.Metric.Dp(th.Tokens.ButtonHeight))
		if dims.Size.Y < wantHeight {
			t.Errorf("%s: height %d, want at least %d (ButtonHeight)", names[i], dims.Size.Y, wantHeight)
		}
	}
}

func TestButtonDisabledNonZeroDimensions(t *testing.T) {
	th := newTestTheme()
	var btn widget.Clickable
	gtx := newLooseTestGtx(300, 100)
	dims := Button(gtx, th, &btn, Primary, "Restore latest", false)
	if dims.Size.X <= 0 || dims.Size.Y <= 0 {
		t.Fatalf("disabled button dims not sane: %+v", dims)
	}
}

func TestButtonEmptyLabelStillSized(t *testing.T) {
	th := newTestTheme()
	var btn widget.Clickable
	gtx := newLooseTestGtx(300, 100)
	dims := Button(gtx, th, &btn, Ghost, "", true)
	wantHeight := int(gtx.Metric.Dp(th.Tokens.ButtonHeight))
	if dims.Size.Y < wantHeight {
		t.Errorf("empty label button height %d, want at least %d", dims.Size.Y, wantHeight)
	}
}
