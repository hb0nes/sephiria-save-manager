package components

import "testing"

func TestChipAllKindsNonZeroDimensions(t *testing.T) {
	th := newTestTheme()
	cases := []struct {
		kind  ChipKind
		label string
	}{
		{ChipRun, "IN RUN"},
		{ChipTown, "In town"},
		{ChipDanger, "Blocked"},
		{ChipNeutral, "auto - pre-restore"},
	}
	for _, c := range cases {
		gtx := newLooseTestGtx(200, 60)
		dims := Chip(gtx, th, c.kind, c.label)
		if dims.Size.X <= 0 || dims.Size.Y <= 0 {
			t.Fatalf("chip kind %d: dims not sane: %+v", c.kind, dims)
		}
	}
}

func TestChipWithDotWiderThanWithout(t *testing.T) {
	th := newTestTheme()
	gtx1 := newLooseTestGtx(200, 60)
	withDot := Chip(gtx1, th, ChipRun, "state")

	gtx2 := newLooseTestGtx(200, 60)
	withoutDot := Chip(gtx2, th, ChipNeutral, "state")

	if withDot.Size.X <= withoutDot.Size.X {
		t.Errorf("chip with leading dot (%d) should be wider than one without (%d) for the same label", withDot.Size.X, withoutDot.Size.X)
	}
}
