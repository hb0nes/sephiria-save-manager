// Package theme is the single source of truth for every colour, type role
// and spacing value used by the Gio UI. It mirrors the design spec exactly.
// No other package may write a literal colour, size or spacing value; they
// reference the named tokens here instead.
//
// The palette is lifted verbatim from the trainer app's
// C:\Users\b0nes\Documents\trainer\app\src\lib\theme.css dark mode block:
// sand brown on walnut. This app has a single theme; there is no light mode.
package theme

import (
	_ "embed"
	"fmt"
	"image/color"
	"strings"

	"gioui.org/font"
	"gioui.org/font/opentype"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget/material"

	tsfont "github.com/go-text/typesetting/font"
	tsopentype "github.com/go-text/typesetting/font/opentype"
)

// --- colour tokens (the design spec "Colour tokens") ---

var (
	// Page is the app ground, walnut.
	Page = rgb(0x1B1613)
	// Card is used for cards, table body and panels.
	Card = rgb(0x241E1A)
	// Line is the hairline border colour.
	Line = rgb(0x352D26)
	// LineStrong is used for input outlines and dividers that must read.
	LineStrong = rgb(0x4A3F35)
	// SurfaceAlt is the table header, row hover and inset well colour. Not
	// part of the trainer's own palette (it has no table); chosen to sit
	// inside the same warm family as everything else.
	SurfaceAlt = rgb(0x2B241F)

	// Ink is the primary text colour, sand.
	Ink = rgb(0xF2EADA)
	// InkSoft is the secondary text colour: labels, help text.
	InkSoft = rgb(0xB4A995)
	// InkFaint is used for placeholders, the "-" in empty cells, and
	// disabled text.
	InkFaint = rgb(0x8D8372)

	// Accent is used for accent text, links, the active nav item and the
	// focus ring.
	Accent = rgb(0xE29063)
	// AccentDeep is the hover colour for accent text and filled accent
	// surfaces (the trainer's own .btn-primary:hover reuses this exact
	// token for its filled button's hover fill).
	AccentDeep = rgb(0xF0A87F)
	// AccentFill is the primary button fill. Deliberately the deep
	// terracotta: the brighter #C9663A fails contrast against AccentOn at
	// 3.7:1. Do not lighten it -- the trainer's own theme file carries
	// this same note.
	AccentFill = rgb(0xA8552E)
	// AccentOn is the text colour painted on top of a filled AccentFill or
	// DangerFill surface.
	AccentOn = rgb(0xFFF4EC)
	// AccentWash is the active nav background, soft accent surfaces, and
	// table row selection.
	AccentWash = rgb(0x2E231C)

	// Good is the IN RUN state dot and chip colour.
	Good = rgb(0x7FC098)
	// GoodWash is the IN RUN chip background.
	GoodWash = rgb(0x1E2A22)

	// Warn marks the game running banner and caution copy. It has no
	// dedicated wash tier of its own: Warn sits close enough in hue to
	// Accent that its soft surfaces reuse AccentWash, the same way the
	// trainer's own palette gives Warn no separate soft variant.
	Warn = rgb(0xD9A46A)

	// Danger marks destructive text and borders: restore, delete. New for
	// this app -- the trainer has no destructive action -- chosen to sit
	// inside the same warm family rather than importing a foreign red.
	Danger = rgb(0xE2705C)
	// DangerFill is the destructive button fill, reserved for the confirm
	// button inside a destructive modal; AccentOn is its text.
	DangerFill = rgb(0x9C3325)
	// DangerWash is the destructive banner and chip background.
	DangerWash = rgb(0x2F1A16)
)

// rgb builds a fully opaque color.NRGBA from a 0xRRGGBB literal, the same
// helper shape gioui.org/widget/material uses internally.
func rgb(c uint32) color.NRGBA {
	return color.NRGBA{
		R: uint8(c >> 16),
		G: uint8(c >> 8),
		B: uint8(c),
		A: 0xFF,
	}
}

// --- type faces (the design spec "Typography") ---

// Fraunces is display only: screen titles and card headings. Inter is
// everything else: body, labels, table cells, buttons.
const (
	typefaceFraunces font.Typeface = "Fraunces"
	typefaceInter    font.Typeface = "Inter"
)

//go:embed fonts/Fraunces.ttf
var frauncesTTF []byte

//go:embed fonts/Inter.ttf
var interTTF []byte

// wghtTag is the OpenType "wght" variation axis tag, used to pin a variable
// font instance to a specific weight (see instantiate).
var wghtTag = tsopentype.MustNewTag("wght")

// variantFace implements gioui.org/font.Face by returning an already
// configured go-text face pinned to one variable font instance. Gio's own
// opentype.Face wraps a parsed font program and hands out a fresh, default
// instance (whatever the font file's own default axis coordinates are)
// every time its Face method is called; it has no way to ask for a
// different weight. variantFace exists so that instance can be computed
// once, at startup, and then reused unchanged for every frame.
type variantFace struct {
	face *tsfont.Face
}

func (v variantFace) Face() *tsfont.Face { return v.face }

// parseFace parses ttf, one of the embedded variable TTFs (exercised by
// fontverify_test.go's tests, which call this directly). A failure here
// would mean the embedded asset itself is corrupt, a build-time problem,
// not a runtime condition to recover from.
func parseFace(name string, ttf []byte) opentype.Face {
	f, err := opentype.Parse(ttf)
	if err != nil {
		panic(fmt.Errorf("theme: failed to parse embedded font %s: %w", name, err))
	}
	return f
}

// instantiate pins src to the given wght axis value (design units on the
// usual CSS-style 1-1000 scale: 400 regular, 500 medium, 600 semibold).
// Gio's opentype.Face.Face() constructs an independent, freshly mutable
// go-text Face on every call, so the same parsed font file can be
// instantiated at more than one weight without the instances interfering
// with each other.
//
// This matters because Fraunces' default instance -- what you get from
// gioui.org/font/opentype.ParseCollection without this step -- resolves to
// Weight: Black (see fontverify_test.go's TestInstantiateFraunces).
// Rendering headings with that naive registration is far too heavy;
// explicitly pinning the wght axis here is what makes Title/Heading come
// out at the SemiBold the design spec actually calls for.
func instantiate(src opentype.Face, weight font.Weight) font.Face {
	f := src.Face()
	f.SetVariations([]tsfont.Variation{{Tag: wghtTag, Value: float32(weight) + 400}})
	return variantFace{face: f}
}

// buildShaper parses the two embedded variable fonts and returns a shaper
// carrying exactly the instances this app's type roles need: Fraunces at
// SemiBold (Title, Heading) and Inter at Normal and Medium (everything
// else, including Overline and button labels). No other typeface is
// registered and system font loading is disabled (text.NoSystemFonts),
// so rendering is fully determined by the two embedded files, matching
// the design spec's "embed them, do not read from disk at runtime, drop
// gofont."
func buildShaper() *text.Shaper {
	fraunces := parseFace("Fraunces.ttf", frauncesTTF)
	inter := parseFace("Inter.ttf", interTTF)

	collection := []font.FontFace{
		{
			Font: font.Font{Typeface: typefaceFraunces, Weight: font.SemiBold},
			Face: instantiate(fraunces, font.SemiBold),
		},
		{
			Font: font.Font{Typeface: typefaceInter, Weight: font.Normal},
			Face: instantiate(inter, font.Normal),
		},
		{
			Font: font.Font{Typeface: typefaceInter, Weight: font.Medium},
			Face: instantiate(inter, font.Medium),
		},
	}
	return text.NewShaper(text.WithCollection(collection), text.NoSystemFonts())
}

// TypeRole names a face, size and weight triple. Numeric columns are
// aligned by the caller (every numeric column is right aligned regardless
// of role); tabular figure support is left to the shaper.
type TypeRole struct {
	Typeface font.Typeface
	Size     unit.Sp
	Weight   font.Weight
}

var (
	// Title is the screen heading, one per screen. Fraunces, display only.
	Title = TypeRole{Typeface: typefaceFraunces, Size: 22, Weight: font.SemiBold}
	// Heading is a card or group heading. Fraunces, display only.
	Heading = TypeRole{Typeface: typefaceFraunces, Size: 15, Weight: font.SemiBold}
	// Body is table values, form values and prose.
	Body = TypeRole{Typeface: typefaceInter, Size: 13.5, Weight: font.Normal}
	// Label is field labels and secondary columns.
	Label = TypeRole{Typeface: typefaceInter, Size: 12.5, Weight: font.Normal}
	// Caption is help text under a field, and the status strip.
	Caption = TypeRole{Typeface: typefaceInter, Size: 11.5, Weight: font.Normal}
	// Overline is table column headers: uppercase, with tracking. Use
	// OverlineText to apply the uppercase/tracking transform to a string
	// before laying it out with this role.
	Overline = TypeRole{Typeface: typefaceInter, Size: 10.5, Weight: font.Medium}
)

// OverlineText upper cases s and approximates the design spec's "+0.08em
// tracking" for the Overline role. Gio's text shaper has no letter spacing
// primitive, so tracking is approximated by inserting a thin space
// (U+2009) between runes; that is visually close to +0.08em at the small
// sizes Overline is used at (table column headers) and those strings are
// short, so the extra shaping cost is negligible.
func OverlineText(s string) string {
	upper := strings.ToUpper(s)
	if upper == "" {
		return upper
	}
	var b strings.Builder
	runes := []rune(upper)
	for i, r := range runes {
		if i > 0 {
			b.WriteRune(' ')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// --- spacing scale (the design spec "Spacing and shape") ---
//
// Use only these seven values anywhere spacing is needed.

const (
	Space4  unit.Dp = 4
	Space8  unit.Dp = 8
	Space12 unit.Dp = 12
	Space16 unit.Dp = 16
	Space24 unit.Dp = 24
	Space32 unit.Dp = 32
	Space48 unit.Dp = 48
)

// --- shape and layout constants (the design spec "Spacing and shape" and
// "Layout") ---

const (
	// RadiusCard is the card corner radius.
	RadiusCard unit.Dp = 10
	// RadiusLarge is the large radius the design spec reserves for the
	// biggest floating surfaces.
	RadiusLarge unit.Dp = 14
	// RadiusButton is the button corner radius.
	RadiusButton unit.Dp = 10

	// CardPadding is the default card padding.
	CardPadding unit.Dp = 16
	// CardPaddingMain is the padding for the main content card.
	CardPaddingMain unit.Dp = 20

	// TableRowHeight is the height of a single table row, including the
	// header row.
	TableRowHeight unit.Dp = 34

	// CardGap is the gap between stacked cards.
	CardGap unit.Dp = 16
	// ScreenPadding is the content area's padding around a screen.
	ScreenPadding unit.Dp = 24

	// ButtonHeight is the height of every Button kind.
	ButtonHeight unit.Dp = 32

	// SidebarWidth is the shell's left sidebar width.
	SidebarWidth unit.Dp = 200
	// SidebarAccentBarWidth is the width of the active nav item's left
	// accent bar.
	SidebarAccentBarWidth unit.Dp = 3

	// StatusStripHeight is the bottom status strip's height. Not called
	// out explicitly in the design spec; chosen to match ButtonHeight,
	// itself one of the documented spacing values.
	StatusStripHeight unit.Dp = 32
)

// --- default window size (the design spec "The window opens too narrow") ---

const (
	// WindowWidth and WindowHeight are the default window size, wide and
	// tall enough that the snapshot table's Floor/Lv/HP/Time columns, the
	// row action buttons and the status strip are all visible without
	// resizing.
	WindowWidth  unit.Dp = 1280
	WindowHeight unit.Dp = 820

	// MinWindowWidth and MinWindowHeight are the smallest size the window
	// can be resized down to (see ui/shell.NewWindow's app.MinSize call).
	// components.Table's flexed column shrinks and ellipsizes rather than
	// painting past the viewport, so this floor only has to keep the
	// surrounding chrome (sidebar, row action buttons, status strip) usable,
	// not the table's full column set.
	MinWindowWidth  unit.Dp = 900
	MinWindowHeight unit.Dp = 600
)

// Theme carries everything a component needs to draw itself: the
// material.Theme (used for its text shaper plumbing and as a base for
// material widgets we build on top of), the shaper directly, and a copy of
// every design token so callers only need a single *theme.Theme argument.
type Theme struct {
	Material *material.Theme
	Shaper   *text.Shaper
	Tokens   Tokens
}

// Tokens is a self-contained snapshot of every named colour, type role and
// spacing constant, so a *Theme can be passed around and read without
// importing the theme package's package-level vars directly. Every field
// here is initialised from the package-level token of the same name; the
// two never drift because DefaultTokens is built directly from them.
type Tokens struct {
	Page, Card, Line, LineStrong, SurfaceAlt color.NRGBA
	Ink, InkSoft, InkFaint                   color.NRGBA
	Accent, AccentDeep, AccentFill           color.NRGBA
	AccentOn, AccentWash                     color.NRGBA
	Good, GoodWash, Warn                     color.NRGBA
	Danger, DangerFill, DangerWash           color.NRGBA

	Title, Heading, Body, Label, Caption, Overline TypeRole

	Space4, Space8, Space12, Space16, Space24, Space32, Space48 unit.Dp

	RadiusCard, RadiusLarge, RadiusButton unit.Dp
	CardPadding, CardPaddingMain          unit.Dp
	TableRowHeight                        unit.Dp
	CardGap, ScreenPadding                unit.Dp
	ButtonHeight                          unit.Dp
	SidebarWidth, SidebarAccentBarWidth   unit.Dp
	StatusStripHeight                     unit.Dp
}

// DefaultTokens is the single Tokens value every *Theme is built with. It
// exists once so tests can walk it (see tokens_test.go) to assert nothing
// was left at its zero value.
var DefaultTokens = Tokens{
	Page: Page, Card: Card, Line: Line, LineStrong: LineStrong, SurfaceAlt: SurfaceAlt,
	Ink: Ink, InkSoft: InkSoft, InkFaint: InkFaint,
	Accent: Accent, AccentDeep: AccentDeep, AccentFill: AccentFill,
	AccentOn: AccentOn, AccentWash: AccentWash,
	Good: Good, GoodWash: GoodWash, Warn: Warn,
	Danger: Danger, DangerFill: DangerFill, DangerWash: DangerWash,

	Title: Title, Heading: Heading, Body: Body, Label: Label, Caption: Caption, Overline: Overline,

	Space4: Space4, Space8: Space8, Space12: Space12, Space16: Space16,
	Space24: Space24, Space32: Space32, Space48: Space48,

	RadiusCard: RadiusCard, RadiusLarge: RadiusLarge, RadiusButton: RadiusButton,
	CardPadding: CardPadding, CardPaddingMain: CardPaddingMain,
	TableRowHeight: TableRowHeight,
	CardGap:        CardGap, ScreenPadding: ScreenPadding,
	ButtonHeight: ButtonHeight,
	SidebarWidth: SidebarWidth, SidebarAccentBarWidth: SidebarAccentBarWidth,
	StatusStripHeight: StatusStripHeight,
}

// New builds a *Theme: a material.Theme wired to a shaper carrying the two
// embedded Fraunces/Inter instances this app needs (see buildShaper), and
// DefaultTokens. Material.Face is set to Inter, the default typeface for
// every type role except Title/Heading; those two set Font.Typeface to
// Fraunces explicitly at their handful of call sites.
func New() *Theme {
	shaper := buildShaper()
	m := material.NewTheme()
	m.Shaper = shaper
	m.Face = typefaceInter
	m.Palette = material.Palette{
		Bg:         Card,
		Fg:         Ink,
		ContrastBg: Accent,
		ContrastFg: AccentOn,
	}
	return &Theme{
		Material: m,
		Shaper:   shaper,
		Tokens:   DefaultTokens,
	}
}
