package theme

import (
	"image/color"
	"testing"

	"gioui.org/font"
)

// TestTokensNoZeroColours walks every colour field of DefaultTokens (via
// New's built theme) and fails if any is the zero value color.NRGBA{}
// (transparent black), which would mean a token was declared but never
// assigned a real colour.
func TestTokensNoZeroColours(t *testing.T) {
	th := New()
	zero := color.NRGBA{}

	named := map[string]color.NRGBA{
		"Page":       th.Tokens.Page,
		"Card":       th.Tokens.Card,
		"Line":       th.Tokens.Line,
		"LineStrong": th.Tokens.LineStrong,
		"SurfaceAlt": th.Tokens.SurfaceAlt,
		"Ink":        th.Tokens.Ink,
		"InkSoft":    th.Tokens.InkSoft,
		"InkFaint":   th.Tokens.InkFaint,
		"Accent":     th.Tokens.Accent,
		"AccentDeep": th.Tokens.AccentDeep,
		"AccentFill": th.Tokens.AccentFill,
		"AccentOn":   th.Tokens.AccentOn,
		"AccentWash": th.Tokens.AccentWash,
		"Good":       th.Tokens.Good,
		"GoodWash":   th.Tokens.GoodWash,
		"Warn":       th.Tokens.Warn,
		"Danger":     th.Tokens.Danger,
		"DangerFill": th.Tokens.DangerFill,
		"DangerWash": th.Tokens.DangerWash,
	}
	for name, c := range named {
		if c == zero {
			t.Errorf("token %s is the zero value colour", name)
		}
		if c.A == 0 {
			t.Errorf("token %s is fully transparent (A=0)", name)
		}
	}
}

// TestTokensDistinctColours spot checks that a handful of tokens that must
// never collide (e.g. a chip's soft background and its own accent colour)
// are in fact different values, catching a copy paste mistake in the
// table above.
func TestTokensDistinctColours(t *testing.T) {
	pairs := [][2]color.NRGBA{
		{Page, Card},
		{Card, SurfaceAlt},
		{SurfaceAlt, AccentWash},
		{Accent, AccentDeep},
		{Accent, AccentWash},
		{Good, GoodWash},
		{Danger, DangerWash},
		{Danger, DangerFill},
		{Ink, InkSoft},
		{InkSoft, InkFaint},
	}
	for _, p := range pairs {
		if p[0] == p[1] {
			t.Errorf("expected distinct colours, got two equal tokens: %+v", p[0])
		}
	}
}

// TestTypeRolesNonZero checks every named TypeRole has a positive size, a
// non empty typeface, and that Title is the largest role and Overline the
// smallest, matching the design spec's scale.
func TestTypeRolesNonZero(t *testing.T) {
	roles := map[string]TypeRole{
		"Title":    Title,
		"Heading":  Heading,
		"Body":     Body,
		"Label":    Label,
		"Caption":  Caption,
		"Overline": Overline,
	}
	for name, r := range roles {
		if r.Size <= 0 {
			t.Errorf("type role %s has non positive size %v", name, r.Size)
		}
		if r.Typeface == "" {
			t.Errorf("type role %s has no typeface set", name)
		}
	}
	if !(Title.Size > Heading.Size && Heading.Size > Body.Size && Body.Size > Label.Size && Label.Size > Caption.Size && Caption.Size > Overline.Size) {
		t.Errorf("type scale is not strictly descending: Title=%v Heading=%v Body=%v Label=%v Caption=%v Overline=%v",
			Title.Size, Heading.Size, Body.Size, Label.Size, Caption.Size, Overline.Size)
	}
}

// TestTypeRolesFaces checks that Title/Heading resolve to Fraunces (display
// only) and every other role resolves to Inter.
func TestTypeRolesFaces(t *testing.T) {
	display := map[string]TypeRole{"Title": Title, "Heading": Heading}
	for name, r := range display {
		if r.Typeface != typefaceFraunces {
			t.Errorf("type role %s should use Fraunces, got %q", name, r.Typeface)
		}
		if r.Weight != font.SemiBold {
			t.Errorf("type role %s should be SemiBold (Fraunces' default instance is Black, far too heavy), got %v", name, r.Weight)
		}
	}
	body := map[string]TypeRole{"Body": Body, "Label": Label, "Caption": Caption, "Overline": Overline}
	for name, r := range body {
		if r.Typeface != typefaceInter {
			t.Errorf("type role %s should use Inter, got %q", name, r.Typeface)
		}
	}
}

// TestOverlineText checks the uppercase and tracking approximation used
// for table column headers.
func TestOverlineText(t *testing.T) {
	got := OverlineText("taken")
	want := "T A K E N"
	if got != want {
		t.Errorf("OverlineText(%q) = %q, want %q", "taken", got, want)
	}
	if OverlineText("") != "" {
		t.Errorf("OverlineText(\"\") should stay empty")
	}
}

// TestSpacingScale checks the seven documented spacing values exist and
// are in the strictly ascending order the design spec lists them in.
func TestSpacingScale(t *testing.T) {
	values := []float32{float32(Space4), float32(Space8), float32(Space12), float32(Space16), float32(Space24), float32(Space32), float32(Space48)}
	want := []float32{4, 8, 12, 16, 24, 32, 48}
	for i := range want {
		if values[i] != want[i] {
			t.Errorf("spacing scale index %d = %v, want %v", i, values[i], want[i])
		}
	}
}

// TestNewBuildsUsableTheme checks New wires the material.Theme's shaper to
// the same shaper carried on Theme, since components must never construct
// their own shaper.
func TestNewBuildsUsableTheme(t *testing.T) {
	th := New()
	if th.Material == nil {
		t.Fatal("New().Material is nil")
	}
	if th.Shaper == nil {
		t.Fatal("New().Shaper is nil")
	}
	if th.Material.Shaper != th.Shaper {
		t.Errorf("Material.Shaper and Theme.Shaper must be the same instance")
	}
}
