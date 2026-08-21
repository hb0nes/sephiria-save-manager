package theme

import (
	"testing"

	"gioui.org/font"
)

// TestInstantiateFraunces is the concrete regression check for the gotcha
// the design spec calls out: Fraunces' default variable instance (what you
// get from gioui.org/font/opentype.ParseCollection without pinning an
// axis) resolves to Weight: Black, which renders far too heavy for
// headings. instantiate (used by buildShaper, which New() wires up) must
// produce glyphs that measurably differ from that naive default when
// pinned to SemiBold -- proving the wght axis really moved, not just that
// a label got attached to the same unchanged glyphs.
func TestInstantiateFraunces(t *testing.T) {
	src := parseFace("Fraunces.ttf", frauncesTTF)

	naive := src.Face()
	pinned := instantiate(src, font.SemiBold).Face()

	gid, ok := naive.NominalGlyph('g')
	if !ok {
		t.Fatal("no glyph for 'g' in Fraunces")
	}
	naiveExt, ok := naive.GlyphExtents(gid)
	if !ok {
		t.Fatal("GlyphExtents failed for naive instance")
	}
	pinnedExt, ok := pinned.GlyphExtents(gid)
	if !ok {
		t.Fatal("GlyphExtents failed for SemiBold instance")
	}

	if naiveExt == pinnedExt {
		t.Errorf("SemiBold instance has identical glyph extents to the naive default (Black) instance: %+v -- the wght axis was not actually pinned", naiveExt)
	}

	// The naive default really is the heavy end: its advance should be at
	// least as wide as the SemiBold instance's. If this ever stops
	// holding, the design spec's stated gotcha (Fraunces defaults to
	// Black) may no longer be true of the embedded font and the
	// SemiBold pin should be re-verified by hand.
	if naive.HorizontalAdvance(gid) < pinned.HorizontalAdvance(gid) {
		t.Errorf("naive default advance (%v) is narrower than the SemiBold pin (%v); Fraunces' default instance may no longer be the heavy end",
			naive.HorizontalAdvance(gid), pinned.HorizontalAdvance(gid))
	}
}

// TestInstantiateInterRegularMatchesDefault checks the other half of the
// same mechanism: Inter's default instance is already Normal (400), so
// pinning Normal explicitly must reproduce it exactly (not drift to a
// different instance).
func TestInstantiateInterRegularMatchesDefault(t *testing.T) {
	src := parseFace("Inter.ttf", interTTF)

	naive := src.Face()
	pinned := instantiate(src, font.Normal).Face()

	gid, ok := naive.NominalGlyph('g')
	if !ok {
		t.Fatal("no glyph for 'g' in Inter")
	}
	naiveExt, _ := naive.GlyphExtents(gid)
	pinnedExt, _ := pinned.GlyphExtents(gid)
	if naiveExt != pinnedExt {
		t.Errorf("pinning Inter to Normal (400) changed glyph extents from the default instance: naive=%+v pinned=%+v", naiveExt, pinnedExt)
	}
}
