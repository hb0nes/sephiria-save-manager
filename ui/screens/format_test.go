package screens

import (
	"testing"
	"time"

	"github.com/b0nes/sephiria-save-manager/internal/snapshot"
	"github.com/b0nes/sephiria-save-manager/internal/summary"
)

func mustTime(t *testing.T, s string) time.Time {
	t.Helper()
	tm, err := time.ParseInLocation("2006-01-02T15:04:05", s, time.Local)
	if err != nil {
		t.Fatalf("parsing test time %q: %v", s, err)
	}
	return tm
}

func TestFormatClock(t *testing.T) {
	got := formatClock(mustTime(t, "2026-08-20T21:47:04"))
	if want := "21:47:04"; got != want {
		t.Errorf("formatClock: got %q, want %q", got, want)
	}
}

func TestFormatLabel(t *testing.T) {
	cases := []struct {
		name string
		m    snapshot.Meta
		want string
	}{
		{"pre-restore always shows trigger", snapshot.Meta{Trigger: snapshot.TriggerPreRestore, Label: "ignored"}, "auto · pre-restore"},
		{"pre-edit always shows trigger", snapshot.Meta{Trigger: snapshot.TriggerPreEdit, Label: "ignored"}, "auto · pre-edit"},
		{"manual with label", snapshot.Meta{Trigger: snapshot.TriggerManual, Label: "before Q fight"}, "before Q fight"},
		{"manual without label", snapshot.Meta{Trigger: snapshot.TriggerManual, Label: ""}, placeholder},
		{"hotkey without label", snapshot.Meta{Trigger: snapshot.TriggerHotkey, Label: ""}, placeholder},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := formatLabel(c.m); got != c.want {
				t.Errorf("formatLabel(%+v) = %q, want %q", c.m, got, c.want)
			}
		})
	}
}

func TestFormatState(t *testing.T) {
	if got := formatState(true); got != "● run" {
		t.Errorf("formatState(true) = %q, want %q", got, "● run")
	}
	if got := formatState(false); got != "○ town" {
		t.Errorf("formatState(false) = %q, want %q", got, "○ town")
	}
}

func TestFormatStage(t *testing.T) {
	if got := formatStage(nil); got != placeholder {
		t.Errorf("formatStage(nil) = %q, want placeholder", got)
	}
	if got := formatStage([]string{"Grassland", "Moleland"}); got != "Moleland" {
		t.Errorf("formatStage returned %q, want last element %q", got, "Moleland")
	}
}

func TestRunSpecificColumnsPlaceholderWhenNotInRun(t *testing.T) {
	if got := formatFloor(false, 46); got != placeholder {
		t.Errorf("formatFloor(false, 46) = %q, want placeholder", got)
	}
	if got := formatLevel(false, 11); got != placeholder {
		t.Errorf("formatLevel(false, 11) = %q, want placeholder", got)
	}
	if got := formatHP(false, 21.75); got != placeholder {
		t.Errorf("formatHP(false, 21.75) = %q, want placeholder", got)
	}
	if got := formatRunTime(false, 1500); got != placeholder {
		t.Errorf("formatRunTime(false, 1500) = %q, want placeholder", got)
	}
}

func TestRunSpecificColumnsWhenInRun(t *testing.T) {
	if got := formatFloor(true, 46); got != "46" {
		t.Errorf("formatFloor(true, 46) = %q, want %q", got, "46")
	}
	if got := formatLevel(true, 11); got != "11" {
		t.Errorf("formatLevel(true, 11) = %q, want %q", got, "11")
	}
	if got := formatHP(true, 21.7510757); got != "21.8" {
		t.Errorf("formatHP(true, 21.7510757) = %q, want %q", got, "21.8")
	}
	if got := formatRunTime(true, 25*60); got != "25m" {
		t.Errorf("formatRunTime(true, 1500) = %q, want %q", got, "25m")
	}
}

func TestFormatBytes(t *testing.T) {
	cases := []struct {
		bytes int64
		want  string
	}{
		{0, "0 B"},
		{512, "512 B"},
		{1536, "1.5 KB"},
		{2202009, "2.1 MB"},
		{5 * 1 << 30, "5.0 GB"},
	}
	for _, c := range cases {
		if got := formatBytes(c.bytes); got != c.want {
			t.Errorf("formatBytes(%d) = %q, want %q", c.bytes, got, c.want)
		}
	}
}

func TestFormatCountSize(t *testing.T) {
	if got := formatCountSize(1, 1<<20); got != "1 snapshot · 1.0 MB" {
		t.Errorf("formatCountSize(1, 1MB) = %q", got)
	}
	if got := formatCountSize(6, 2202009); got != "6 snapshots · 2.1 MB" {
		t.Errorf("formatCountSize(6, ~2.1MB) = %q, want %q", got, "6 snapshots · 2.1 MB")
	}
}

func TestFormatRunningStatus(t *testing.T) {
	if got := formatRunningStatus("SLOT1", true); got != "SLOT1 · Sephiria is running - restores are blocked" {
		t.Errorf("formatRunningStatus(running) = %q", got)
	}
	if got := formatRunningStatus("SLOT1", false); got != "SLOT1 · Sephiria is not running" {
		t.Errorf("formatRunningStatus(not running) = %q", got)
	}
}

func TestFormatProfileSummaryLine(t *testing.T) {
	s := summary.Summary{Profile: summary.ProfileSummary{PlayerName: "Kuthoer", Sapphire: 235, DeathCount: 35}}
	want := "Kuthoer · 235 sapphire · 35 deaths"
	if got := formatProfileSummaryLine(s); got != want {
		t.Errorf("formatProfileSummaryLine = %q, want %q", got, want)
	}
}

func TestFormatRunStateLine(t *testing.T) {
	inRun := summary.Summary{Run: summary.RunSummary{
		InRun: true, Stages: []string{"Grassland", "Moleland"}, FloorCount: 46,
		PlayTimeSec: 25 * 60, Player: summary.PlayerSummary{Level: 11},
	}}
	want := "● IN RUN - Moleland, floor 46 · Lv 11 · 25m"
	if got := formatRunStateLine(inRun); got != want {
		t.Errorf("formatRunStateLine(in run) = %q, want %q", got, want)
	}

	town := summary.Summary{}
	if got := formatRunStateLine(town); got != "○ In town" {
		t.Errorf("formatRunStateLine(town) = %q, want %q", got, "○ In town")
	}
}

func TestRunStateDetail(t *testing.T) {
	inRun := summary.Summary{Run: summary.RunSummary{
		InRun: true, Stages: []string{"Grassland", "Moleland"}, FloorCount: 46,
		PlayTimeSec: 25 * 60, Player: summary.PlayerSummary{Level: 11},
	}}
	want := "Moleland, floor 46 · Lv 11 · 25m"
	if got := runStateDetail(inRun); got != want {
		t.Errorf("runStateDetail(in run) = %q, want %q", got, want)
	}

	town := summary.Summary{}
	if got := runStateDetail(town); got != "" {
		t.Errorf("runStateDetail(town) = %q, want empty (the Chip alone says it)", got)
	}
}

// --- exact copy ---

func TestCopyRestoreConfirm(t *testing.T) {
	got := CopyRestoreConfirm(mustTime(t, "2026-08-20T21:47:04"), "Grassland", 46)
	want := "Restore the 21:47:04 snapshot? Your current run - Grassland, floor 46 - will be saved first so you can undo this."
	if got != want {
		t.Errorf("CopyRestoreConfirm =\n%q\nwant\n%q", got, want)
	}
}

func TestCopyGameRunningExactText(t *testing.T) {
	want := "Sephiria is running. A restore now will be overwritten the next time the game saves. Close the game first."
	if CopyGameRunning != want {
		t.Errorf("CopyGameRunning = %q, want %q", CopyGameRunning, want)
	}
}

func TestCopyNothingChangedExactText(t *testing.T) {
	want := "Already captured - nothing has changed since the last snapshot."
	if CopyNothingChanged != want {
		t.Errorf("CopyNothingChanged = %q, want %q", CopyNothingChanged, want)
	}
}

func TestCopySnapshotSuccess(t *testing.T) {
	got := CopySnapshotSuccess(7, "Grassland", 46, mustTime(t, "2026-08-20T21:47:04"))
	want := "Snapshot 7 - Grassland, floor 46, 21:47:04"
	if got != want {
		t.Errorf("CopySnapshotSuccess =\n%q\nwant\n%q", got, want)
	}
}

func TestCopyReadFailed(t *testing.T) {
	got := CopyReadFailed("SLOT1TMP.sav")
	want := "Couldn't read SLOT1TMP.sav - the game is writing to it. Try again in a moment."
	if got != want {
		t.Errorf("CopyReadFailed =\n%q\nwant\n%q", got, want)
	}
}

func TestCopyRestoreDone(t *testing.T) {
	got := CopyRestoreDone(mustTime(t, "2026-08-20T21:47:04"), "Grassland", 46, 11)
	want := "Restored 21:47:04 - Grassland, floor 46, level 11. Undo available."
	if got != want {
		t.Errorf("CopyRestoreDone =\n%q\nwant\n%q", got, want)
	}
}

func TestCopyWrongSaveVersion(t *testing.T) {
	got := CopyWrongSaveVersion(3)
	want := "This save reports version 3; this app was built for version 2. Editing may corrupt it. Snapshots and restores are still safe."
	if got != want {
		t.Errorf("CopyWrongSaveVersion =\n%q\nwant\n%q", got, want)
	}
}
