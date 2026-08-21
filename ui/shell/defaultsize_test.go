package shell

import (
	"testing"

	"github.com/b0nes/sephiria-save-manager/internal/applog"
	"github.com/b0nes/sephiria-save-manager/internal/config"
	"github.com/b0nes/sephiria-save-manager/internal/notify"
	"github.com/b0nes/sephiria-save-manager/internal/profile"
	"github.com/b0nes/sephiria-save-manager/internal/snapshot"
	"github.com/b0nes/sephiria-save-manager/ui/screens"
	"github.com/b0nes/sephiria-save-manager/ui/theme"
)

// TestDefaultWindowLaysOutFullShell is K4's end to end regression guard
// for the design spec's "the window opens too narrow" bug: the real
// Snapshots screen (not a placeholder) wired into a real Shell exactly
// the way main.go wires it, laid out at the shipped default window size
// (theme.WindowWidth x theme.WindowHeight, both device independent
// pixels at the test's 1:1 metric). This exercises the title, the
// profile card (including the re-themed slot picker), the action row,
// the table and the status strip together in one frame, headlessly --
// the closest this suite can get to "does the real screenshot look
// right" without opening a display (forbidden while the user is mid
// game). ui/screens.TestDefaultWindowFitsFullTable is the companion
// check that the table's own columns fit the available width; this test
// is the one that proves the whole shell -- sidebar, title, cards and
// status strip together -- still fits inside the window without
// panicking or being asked to render at a non-sane size.
func TestDefaultWindowLaysOutFullShell(t *testing.T) {
	store := snapshot.NewStore(t.TempDir(), []byte("0123456789abcdef"))
	logger := applog.OpenAt(t.TempDir(), nil)
	t.Cleanup(logger.Close)

	snap := screens.NewSnapshots(screens.Deps{
		Store:    store,
		Config:   config.Default(),
		Notifier: notify.New(nil, false),
		Logger:   logger,
		SaveDir:  t.TempDir(),
		Slots:    []profile.Slot{{Name: "SLOT1"}, {Name: "SLOT2"}, {Name: "SLOT3"}},
		Slot:     "SLOT1",
	})

	th := theme.New()
	sh := New(th, snap, NewEditorPlaceholder(), NewSettingsPlaceholder())
	sh.StatusLeft = "SLOT1 - Sephiria is not running"
	sh.StatusRight = "8 snapshots - 4.2 MB"

	wantW, wantH := int(theme.WindowWidth), int(theme.WindowHeight)
	gtx := newTestGtx(wantW, wantH)
	dims := sh.Layout(gtx)

	if dims.Size.X != wantW || dims.Size.Y != wantH {
		t.Errorf("shell layout at the default window size = %+v, want exactly %dx%d", dims.Size, wantW, wantH)
	}
}
