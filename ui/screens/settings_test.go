package screens

import (
	"testing"

	"github.com/b0nes/sephiria-save-manager/internal/config"
	"github.com/b0nes/sephiria-save-manager/internal/hotkeys"
	"github.com/b0nes/sephiria-save-manager/internal/notify"
)

func newTestSettings(t *testing.T) *Settings {
	t.Helper()
	cfg := config.Default()
	return NewSettings(SettingsDeps{
		Config:    cfg,
		HotkeyMgr: hotkeys.NewManager(),
		Notifier:  notify.New(nil, false),
		SaveDir:   t.TempDir(),
		HotkeyEntries: []HotkeyEntry{
			{CfgKey: "snapshot", Action: hotkeys.ActionSnapshot, Label: "Snapshot", Fn: func() {}},
			{CfgKey: "restore_latest", Action: hotkeys.ActionRestoreLatest, Label: "Restore latest", Fn: func() {}},
			{CfgKey: "undo", Action: hotkeys.ActionUndo, Label: "Undo", Fn: func() {}},
			{CfgKey: "show", Action: hotkeys.ActionShow, Label: "Show window", Fn: func() {}},
		},
	})
}

func TestSettingsTitle(t *testing.T) {
	s := newTestSettings(t)
	if got := s.Title(); got != "Settings" {
		t.Errorf("Title() = %q, want %q", got, "Settings")
	}
}

func TestSettingsLayoutSaneDimensions(t *testing.T) {
	s := newTestSettings(t)
	th := newTestTheme()
	gtx := newTestGtx(1100, 900)
	dims := s.Layout(gtx, th)
	if dims.Size.X <= 0 || dims.Size.Y <= 0 {
		t.Fatalf("settings layout dims not sane: %+v", dims)
	}
}

func TestSettingsInitialHotkeyDisplayFallsBackToDefault(t *testing.T) {
	s := newTestSettings(t)
	row := s.hotkeyRows[hotkeys.ActionSnapshot]
	if row.display != "Ctrl+F5" {
		t.Errorf("initial display = %q, want default %q", row.display, "Ctrl+F5")
	}
}

func TestSettingsCommitMaxSnapshotsValid(t *testing.T) {
	s := newTestSettings(t)
	s.commitMaxSnapshots("75")
	if s.cfg.MaxSnapshots != 75 {
		t.Errorf("cfg.MaxSnapshots = %d, want 75", s.cfg.MaxSnapshots)
	}
}

func TestSettingsCommitMaxSnapshotsInvalidIsIgnored(t *testing.T) {
	s := newTestSettings(t)
	before := s.cfg.MaxSnapshots
	s.commitMaxSnapshots("not a number")
	if s.cfg.MaxSnapshots != before {
		t.Errorf("cfg.MaxSnapshots = %d after invalid input, want unchanged %d", s.cfg.MaxSnapshots, before)
	}
	s.commitMaxSnapshots("0")
	if s.cfg.MaxSnapshots != before {
		t.Errorf("cfg.MaxSnapshots = %d after zero input, want unchanged %d", s.cfg.MaxSnapshots, before)
	}
}

func TestSettingsSafetyTogglesPersist(t *testing.T) {
	s := newTestSettings(t)

	s.confirmRestore.Value = false
	s.onConfirmRestoreChanged()
	if s.cfg.ConfirmOnRestore {
		t.Error("cfg.ConfirmOnRestore = true after toggling off, want false")
	}

	s.allowRestoreRunning.Value = true
	s.onAllowRestoreWhileRunningChanged()
	if !s.cfg.AllowRestoreWhileGameRunning {
		t.Error("cfg.AllowRestoreWhileGameRunning = false after toggling on, want true")
	}

	s.soundEnabled.Value = false
	s.onSoundEnabledChanged()
	if s.cfg.SoundEnabled {
		t.Error("cfg.SoundEnabled = true after toggling off, want false")
	}
}

func TestSettingsRefreshHotkeyDisplayShowsNotSetForUnregistered(t *testing.T) {
	s := newTestSettings(t)
	s.RefreshHotkeyDisplay()
	for _, row := range s.hotkeyRows {
		if row.display != "Not set" {
			t.Errorf("action %s display = %q after RefreshHotkeyDisplay with nothing registered, want \"Not set\"", row.entry.Action, row.display)
		}
	}
}
