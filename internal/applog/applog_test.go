package applog

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// localNoon returns local noon on the given calendar date. ensureOpenLocked
// and pruneOldLocked both rotate/prune on the LOCAL calendar date, so every
// fixed "now" below is built directly in time.Local (never parsed from a
// fixed-offset "...Z" string) -- that sidesteps any UTC-offset-dependent
// day-boundary surprises on machines outside UTC, and noon keeps a wide
// margin from midnight for the tests that deliberately DO want to land on a
// specific day.
func localNoon(y int, m time.Month, d int) time.Time {
	return time.Date(y, m, d, 12, 0, 0, 0, time.Local)
}

// fixedClock returns a now func() time.Time that always returns t, for
// tests that need a stable "today" without waiting on the real clock.
func fixedClock(t time.Time) func() time.Time {
	return func() time.Time { return t }
}

func TestNilLoggerMethodsDoNotPanic(t *testing.T) {
	var l *Logger
	l.Log("snapshot", "SLOT1", "20260820-000000-aaaa", "ok", nil) // must not panic
	l.Close()                                                     // must not panic
}

func TestLogWritesExpectedLine(t *testing.T) {
	dir := t.TempDir()
	l := OpenAt(dir, fixedClock(localNoon(2026, time.August, 20)))
	defer l.Close()

	l.Log("snapshot", "SLOT1", "20260820-214704-a3f1", "ok", nil)

	path := filepath.Join(dir, "manager-2026-08-20.log")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	got := string(data)

	for _, want := range []string{"action=snapshot", "slot=SLOT1", "id=20260820-214704-a3f1", "outcome=ok"} {
		if !strings.Contains(got, want) {
			t.Errorf("log line = %q, want it to contain %q", got, want)
		}
	}
	if !strings.HasSuffix(got, "\n") {
		t.Errorf("log line = %q, want a trailing newline", got)
	}

	// The leading field must be a valid RFC3339 timestamp.
	firstField := strings.SplitN(got, "\t", 2)[0]
	if _, err := time.Parse(time.RFC3339, firstField); err != nil {
		t.Errorf("log line's timestamp field = %q, not valid RFC3339: %v", firstField, err)
	}
}

func TestLogIncludesErrorMessage(t *testing.T) {
	dir := t.TempDir()
	l := OpenAt(dir, fixedClock(localNoon(2026, time.August, 20)))
	defer l.Close()

	l.Log("restore", "SLOT2", "some-id", "failed", errors.New("hash mismatch"))

	data, err := os.ReadFile(filepath.Join(dir, "manager-2026-08-20.log"))
	if err != nil {
		t.Fatalf("reading log file: %v", err)
	}
	if !strings.Contains(string(data), "error=hash mismatch") {
		t.Errorf("log line = %q, want it to contain %q", data, "error=hash mismatch")
	}
}

func TestLogSanitizesEmbeddedNewlinesInError(t *testing.T) {
	dir := t.TempDir()
	l := OpenAt(dir, fixedClock(localNoon(2026, time.August, 20)))
	defer l.Close()

	l.Log("edit-save", "SLOT1", "", "failed", errors.New("line one\nline two\ttabbed"))

	data, err := os.ReadFile(filepath.Join(dir, "manager-2026-08-20.log"))
	if err != nil {
		t.Fatalf("reading log file: %v", err)
	}
	lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	if len(lines) != 1 {
		t.Fatalf("Log with a newline-containing error produced %d lines, want exactly 1: %q", len(lines), data)
	}
}

func TestLogBlankSlotAndIDRenderAsDash(t *testing.T) {
	dir := t.TempDir()
	l := OpenAt(dir, fixedClock(localNoon(2026, time.August, 20)))
	defer l.Close()

	l.Log("hotkey", "", "", "failed", errors.New("combination already in use"))

	data, err := os.ReadFile(filepath.Join(dir, "manager-2026-08-20.log"))
	if err != nil {
		t.Fatalf("reading log file: %v", err)
	}
	got := string(data)
	if !strings.Contains(got, "slot=-") || !strings.Contains(got, "id=-") {
		t.Errorf("log line = %q, want slot=- and id=- for blank fields", got)
	}
}

func TestMultipleLogCallsAppendToSameFile(t *testing.T) {
	dir := t.TempDir()
	l := OpenAt(dir, fixedClock(localNoon(2026, time.August, 20)))
	defer l.Close()

	l.Log("snapshot", "SLOT1", "id1", "ok", nil)
	l.Log("snapshot", "SLOT1", "id2", "ok", nil)
	l.Log("undo", "SLOT1", "id3", "ok", nil)

	data, err := os.ReadFile(filepath.Join(dir, "manager-2026-08-20.log"))
	if err != nil {
		t.Fatalf("reading log file: %v", err)
	}
	lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	if len(lines) != 3 {
		t.Fatalf("got %d lines, want 3:\n%s", len(lines), data)
	}
}

// TestRotatesToNewDateFile checks that a Logger which sees the clock cross
// a day boundary between two Log calls writes into two separate files,
// each holding only the entry logged that day.
func TestRotatesToNewDateFile(t *testing.T) {
	dir := t.TempDir()
	day1 := time.Date(2026, time.August, 20, 23, 59, 0, 0, time.Local)
	day2 := time.Date(2026, time.August, 21, 0, 5, 0, 0, time.Local)

	current := day1
	l := OpenAt(dir, func() time.Time { return current })
	defer l.Close()

	l.Log("snapshot", "SLOT1", "day1-id", "ok", nil)
	current = day2
	l.Log("snapshot", "SLOT1", "day2-id", "ok", nil)

	f1, err := os.ReadFile(filepath.Join(dir, "manager-2026-08-20.log"))
	if err != nil {
		t.Fatalf("reading day 1's file: %v", err)
	}
	if !strings.Contains(string(f1), "day1-id") || strings.Contains(string(f1), "day2-id") {
		t.Errorf("day 1's file = %q, want only day1-id", f1)
	}

	f2, err := os.ReadFile(filepath.Join(dir, "manager-2026-08-21.log"))
	if err != nil {
		t.Fatalf("reading day 2's file: %v", err)
	}
	if !strings.Contains(string(f2), "day2-id") || strings.Contains(string(f2), "day1-id") {
		t.Errorf("day 2's file = %q, want only day2-id", f2)
	}
}

// TestOpenPrunesFilesOlderThanRetentionWindow pre-creates a spread of daily
// log files, then checks that Open (via OpenAt) deletes everything older
// than the retention window while keeping today's and the recent ones.
func TestOpenPrunesFilesOlderThanRetentionWindow(t *testing.T) {
	dir := t.TempDir()
	today := localNoon(2026, time.August, 20)

	// retentionDays == 7: today (08-20) plus the previous 6 days
	// (08-14..08-19) must survive; anything from 08-13 or earlier must not.
	dates := []string{
		"2026-08-10", "2026-08-12", "2026-08-13", // too old -- must be deleted
		"2026-08-14", "2026-08-17", "2026-08-19", "2026-08-20", // within window -- must survive
	}
	for _, d := range dates {
		path := filepath.Join(dir, "manager-"+d+".log")
		if err := os.WriteFile(path, []byte("x\n"), 0o644); err != nil {
			t.Fatalf("seeding %s: %v", path, err)
		}
	}

	// A file this package didn't produce must be left alone regardless of
	// how old-looking its name is.
	strayPath := filepath.Join(dir, "not-a-log-file.txt")
	if err := os.WriteFile(strayPath, []byte("leave me alone"), 0o644); err != nil {
		t.Fatalf("seeding stray file: %v", err)
	}

	l := OpenAt(dir, fixedClock(today))
	defer l.Close()

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("reading dir after Open: %v", err)
	}
	remaining := make(map[string]bool, len(entries))
	for _, e := range entries {
		remaining[e.Name()] = true
	}

	wantGone := []string{"manager-2026-08-10.log", "manager-2026-08-12.log", "manager-2026-08-13.log"}
	for _, name := range wantGone {
		if remaining[name] {
			t.Errorf("%s still exists after Open, want it pruned", name)
		}
	}

	wantKept := []string{"manager-2026-08-14.log", "manager-2026-08-17.log", "manager-2026-08-19.log", "manager-2026-08-20.log", "not-a-log-file.txt"}
	for _, name := range wantKept {
		if !remaining[name] {
			t.Errorf("%s was pruned, want it kept", name)
		}
	}
}

// TestOpenDegradesSilentlyWhenDirIsUnusable checks that pointing OpenAt at
// a path that cannot possibly be a directory (a regular file already
// occupies that path) never panics and never blocks -- Log on the
// resulting Logger is simply a no-op.
func TestOpenDegradesSilentlyWhenDirIsUnusable(t *testing.T) {
	parent := t.TempDir()
	blocked := filepath.Join(parent, "blocked")
	if err := os.WriteFile(blocked, []byte("i am a file, not a directory"), 0o644); err != nil {
		t.Fatalf("seeding blocking file: %v", err)
	}

	// blocked/log can never be created because "blocked" is a file.
	l := OpenAt(filepath.Join(blocked, "log"), fixedClock(localNoon(2026, time.August, 20)))
	defer l.Close()

	l.Log("snapshot", "SLOT1", "id", "ok", nil) // must not panic

	if _, err := os.Stat(filepath.Join(blocked, "log")); err == nil {
		t.Errorf("expected no log directory to have been created under a blocked path")
	}
}

func TestDefaultDirIsUnderAppDataLogSubdir(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("LocalAppData", tmp)

	dir, err := DefaultDir()
	if err != nil {
		t.Fatalf("DefaultDir: %v", err)
	}
	want := filepath.Join(tmp, "SephiriaSaveManager", "log")
	if dir != want {
		t.Errorf("DefaultDir() = %q, want %q", dir, want)
	}
}
