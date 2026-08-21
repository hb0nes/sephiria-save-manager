// Package shell is the Gio application window and its chrome: a 200dp left
// sidebar (product name, nav destinations, a persistent game running
// indicator), a content area with a screen title, and a bottom status
// strip. Screens plug in through the Screen interface; main.go registers
// the real Snapshots, Editor and Settings screens (placeholder.go has three
// stand-ins a test can use instead).
package shell

import (
	"fmt"

	"gioui.org/app"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/b0nes/sephiria-save-manager/internal/applog"
	"github.com/b0nes/sephiria-save-manager/ui/components"
	"github.com/b0nes/sephiria-save-manager/ui/theme"
)

// Screen is one destination in the sidebar. Title is shown both as the
// nav item's label and as the content area's heading; Layout draws the
// screen's own content within the content area (already inset by
// theme.ScreenPadding and positioned below the title).
type Screen interface {
	Title() string
	Layout(gtx layout.Context, th *theme.Theme) layout.Dimensions
}

// Shell owns the window chrome and the registered screens. The zero value
// is not usable; construct with New.
type Shell struct {
	Theme   *theme.Theme
	screens []Screen
	active  int

	navClicks []widget.Clickable

	// lastNavActiveAtPaint records, in screen order, whether the most
	// recently drawn frame painted each nav item active -- i.e. exactly
	// the value navItem's own "active" bool held at the moment it drew,
	// not a value re-derived after the fact. Exposed so a test can confirm
	// every item agrees with Active() by the time it paints, within the
	// very frame a click was processed: the same "expose it so callers and
	// tests can confirm" precedent components.TableState.LastRowCount
	// already sets.
	lastNavActiveAtPaint []bool

	// GameRunning drives the sidebar's persistent game running indicator.
	GameRunning bool
	// StatusLeft and StatusRight are the bottom status strip's two groups;
	// see ui/screens/format.go's formatRunningStatus and formatCountSize
	// for the exact copy fed in here.
	StatusLeft, StatusRight string

	// Logger receives Run's first-frame window size line. Nil is fine
	// (applog.Logger's methods are nil-safe); main.go sets this before
	// the window opens.
	Logger *applog.Logger
}

// New builds a Shell over th showing screens, with the first screen
// active. Panics if screens is empty: a shell with no destinations is a
// caller bug, not a runtime condition to degrade gracefully from.
func New(th *theme.Theme, screens ...Screen) *Shell {
	if len(screens) == 0 {
		panic("shell.New: at least one screen is required")
	}
	return &Shell{
		Theme:     th,
		screens:   screens,
		active:    0,
		navClicks: make([]widget.Clickable, len(screens)),
	}
}

// Active returns the currently selected screen's index.
func (s *Shell) Active() int {
	return s.active
}

// Navigate switches the active screen to index i. Out of range indexes are
// ignored, matching the rest of this package's "never panic on bad input
// from a caller reacting to user interaction" stance. The Snapshots
// screen's "Open in editor" row action calls this directly to switch to the
// Editor screen after loading its selection.
func (s *Shell) Navigate(i int) {
	if i < 0 || i >= len(s.screens) {
		return
	}
	s.active = i
}

// Screens returns the registered screens in nav order. Callers use this to
// reach a specific screen's own state (e.g. loading a selection into the
// Editor screen before calling Navigate).
func (s *Shell) Screens() []Screen {
	return s.screens
}

func (s *Shell) currentScreen() Screen {
	if s.active < 0 || s.active >= len(s.screens) {
		return s.screens[0]
	}
	return s.screens[s.active]
}

// Layout draws the whole window: page background, sidebar, content area
// and status strip.
func (s *Shell) Layout(gtx layout.Context) layout.Dimensions {
	th := s.Theme
	return layout.Stack{}.Layout(gtx,
		layout.Expanded(func(gtx layout.Context) layout.Dimensions {
			size := gtx.Constraints.Min
			paint.FillShape(gtx.Ops, th.Tokens.Page, clip.Rect{Max: size}.Op())
			return layout.Dimensions{Size: size}
		}),
		layout.Stacked(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
						layout.Rigid(s.layoutSidebar),
						layout.Flexed(1, s.layoutContent),
					)
				}),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return components.StatusStrip(gtx, th, s.StatusLeft, s.StatusRight)
				}),
			)
		}),
	)
}

func (s *Shell) layoutContent(gtx layout.Context) layout.Dimensions {
	th := s.Theme
	screen := s.currentScreen()
	// Containers clamp the dimensions they report to their constraints,
	// but paint ops can still land outside them. Clip to the allotted area
	// so that overflow, present or future, truncates visibly instead of
	// painting past the window.
	defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
	return layout.UniformInset(theme.ScreenPadding).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				lbl := material.Label(th.Material, th.Tokens.Title.Size, screen.Title())
				lbl.Font.Typeface = th.Tokens.Title.Typeface
				lbl.Font.Weight = th.Tokens.Title.Weight
				lbl.Color = th.Tokens.Ink
				return lbl.Layout(gtx)
			}),
			layout.Rigid(layout.Spacer{Height: theme.Space16}.Layout),
			layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
				return screen.Layout(gtx, th)
			}),
		)
	})
}

// NewWindow returns a *app.Window configured with title and a sensible
// default size for this app's sidebar plus table layout: 1280x820, wide
// and tall enough that the snapshot table's Floor/Lv/HP/Time columns, the
// row action buttons and the status strip are all visible without
// resizing (the design spec: "the window opens too narrow"). MinSize is
// also set: theme.MinWindowWidth/Height is the floor a user can never
// resize narrower than. The window is not shown or driven until Run is
// called with it; constructing it here does not open a display.
//
// On Windows, Gio can resolve this request against a different DPI than
// it lays out the first frame with, opening the window smaller than
// requested. Run's first-frame check compensates; see the code review
// section 2 for the full mechanism.
func NewWindow(title string) *app.Window {
	w := new(app.Window)
	w.Option(
		app.Title(title),
		app.Size(theme.WindowWidth, theme.WindowHeight),
		app.MinSize(theme.MinWindowWidth, theme.MinWindowHeight),
	)
	return w
}

// Run drives w's event loop, laying s out on every frame, until the window
// is destroyed. It must be called from a goroutine other than the one
// running app.Main (see gioui.org/app's doc comment: app.Main owns the
// platform event loop and must run on the main goroutine, while each
// window's own Event loop runs elsewhere). main.go calls this; there is no
// way to drive a real app.Window without a display, so it is exercised by
// compilation and its own unit tests around checkWindowSize, not a full
// headless run.
//
// The first FrameEvent's size is checked once and, if needed, corrected;
// see checkWindowSize and an earlier review.
func Run(w *app.Window, s *Shell) error {
	var ops op.Ops
	sizeChecked := false
	for {
		switch e := w.Event().(type) {
		case app.DestroyEvent:
			return e.Err
		case app.FrameEvent:
			if !sizeChecked {
				sizeChecked = true
				s.checkWindowSize(w, e)
			}
			gtx := app.NewContext(&ops, e)
			s.Layout(gtx)
			e.Frame(gtx.Ops)
		}
	}
}

// checkWindowSize runs once, on the first frame. It logs what was
// requested against what the window actually came up at, then, if this
// frame's own Metric disagrees with the scale NewWindow's request was
// resolved at, re-requests a compensated size and MinSize. See
// an earlier review for why the two scales can differ on Windows
// and the derivation this compensates by.
func (s *Shell) checkWindowSize(w *app.Window, e app.FrameEvent) {
	sysScaleX := float32(e.Size.X) / float32(theme.WindowWidth)
	sysScaleY := float32(e.Size.Y) / float32(theme.WindowHeight)
	frameScale := e.Metric.PxPerDp

	s.Logger.Log("window-dpi", "", "", fmt.Sprintf(
		"want=%dx%ddp got=%dx%dpx metric=%.4f",
		int(theme.WindowWidth), int(theme.WindowHeight), e.Size.X, e.Size.Y, frameScale,
	), nil)

	if sysScaleX == frameScale && sysScaleY == frameScale {
		return
	}
	w.Option(
		app.Size(
			correctedRequestDp(theme.WindowWidth, sysScaleX, frameScale),
			correctedRequestDp(theme.WindowHeight, sysScaleY, frameScale),
		),
		app.MinSize(
			correctedRequestDp(theme.MinWindowWidth, sysScaleX, frameScale),
			correctedRequestDp(theme.MinWindowHeight, sysScaleY, frameScale),
		),
	)
}

// correctedRequestDp returns the dp value to request so that resolving it
// at sysScale lands on wantDp's physical size at frameScale (wantDp *
// frameScale / sysScale). Equal scales return wantDp unchanged.
func correctedRequestDp(wantDp unit.Dp, sysScale, frameScale float32) unit.Dp {
	if sysScale == 0 {
		return wantDp
	}
	return unit.Dp(float32(wantDp) * frameScale / sysScale)
}
