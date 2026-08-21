// Package applog is SephiriaSaveManager's own rotating action log (NFR-6):
// one line per snapshot, restore, undo, edit-save, or error, with a
// timestamp, the action, the slot, the snapshot id (when there is one),
// and the outcome -- enough that a bad restore can be reconstructed after
// the fact without the app itself still being installed or working.
//
// Files live at %LOCALAPPDATA%\SephiriaSaveManager\log\manager-YYYY-MM-DD.log
// (DefaultDir/Open), one per calendar day (Local time); Open prunes any
// file older than the retention window (~7 days) at startup, and a Logger
// that outlives midnight rotates to a new day's file on its own.
//
// Nothing here ever panics or blocks the caller on a write failure --
// disk full, permissions, an antivirus lock, a missing directory it
// couldn't create -- Open never returns an error at all; a Logger that
// can't open its file just becomes a no-op until a later call succeeds
// (see ensureOpenLocked). Every method is also safe to call on a nil
// *Logger, so a caller that somehow never got one doesn't need to
// nil-check at every call site.
package applog

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/b0nes/sephiria-save-manager/internal/config"
)

// dirName is the subdirectory of the application data directory (see
// internal/config.Dir) that holds log files -- kept separate from
// config.json and snapshots/ for the same reason internal/snapshot's
// DirName is: nothing here should ever have to skip unrelated files.
const dirName = "log"

const (
	filePrefix = "manager-"
	fileSuffix = ".log"
	dateLayout = "2006-01-02"
)

// retentionDays is how many calendar days of log files Open keeps: today
// plus the previous retentionDays-1 days. Anything older is deleted at
// startup (NFR-6: "keep the last ~7 days").
const retentionDays = 7

// DefaultDir returns the directory Open resolves against in production:
// %LOCALAPPDATA%\SephiriaSaveManager\log. It does not create the
// directory -- Open (or rather its first successful write) does.
func DefaultDir() (string, error) {
	dir, err := config.Dir()
	if err != nil {
		return "", fmt.Errorf("applog: DefaultDir: %w", err)
	}
	return filepath.Join(dir, dirName), nil
}

// Logger appends timestamped lines to a rotating daily log file. The zero
// value is not meaningful; construct with Open or OpenAt. A nil *Logger is
// also safe to call any method on -- see the package doc comment.
type Logger struct {
	mu   sync.Mutex
	dir  string
	now  func() time.Time
	file *os.File
	date string // YYYY-MM-DD (Local) the currently open file was opened for
}

// Open returns a Logger rooted at DefaultDir(), pruning files older than
// the retention window first. It never returns an error: if DefaultDir or
// the directory/file itself can't be resolved or created, the returned
// Logger simply logs nothing until a later call succeeds (e.g. the
// directory reappearing, or tomorrow's rotation) -- see the package doc
// comment on "degrade silently."
func Open() *Logger {
	dir, err := DefaultDir()
	if err != nil {
		dir = "" // ensureOpenLocked's MkdirAll("") fails harmlessly; every Log call becomes a no-op
	}
	return OpenAt(dir, time.Now)
}

// OpenAt is Open with an injectable root directory and clock, so tests can
// point it at a t.TempDir() and control which day's file gets written
// without waiting for a real midnight. now defaults to time.Now if nil.
func OpenAt(dir string, now func() time.Time) *Logger {
	if now == nil {
		now = time.Now
	}
	l := &Logger{dir: dir, now: now}

	l.mu.Lock()
	defer l.mu.Unlock()
	l.pruneOldLocked()
	l.ensureOpenLocked()
	return l
}

// Close closes the currently open file, if any. Not required before
// process exit (nothing here buffers past the OS's own file cache, and
// the OS reclaims the handle regardless), but harmless and tidy for a
// caller that wants a clean shutdown. Safe on a nil *Logger.
func (l *Logger) Close() {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.file != nil {
		_ = l.file.Close()
		l.file = nil
	}
}

// Log appends one line recording action (e.g. "snapshot", "restore",
// "undo", "edit-save", "hotkey"), which slot and snapshot id it concerns
// (either may be "" when not applicable -- e.g. a hotkey registration
// failure has neither), a short outcome word ("ok", "no-change",
// "failed", ...), and -- when non-nil -- the error that explains a
// failure.
//
// Safe to call on a nil *Logger (a no-op) and never blocks the caller on
// a write failure: see the package doc comment.
func (l *Logger) Log(action, slot, id, outcome string, err error) {
	if l == nil {
		return
	}
	line := formatLine(l.now(), action, slot, id, outcome, err)

	l.mu.Lock()
	defer l.mu.Unlock()
	l.ensureOpenLocked()
	if l.file == nil {
		return
	}
	if _, werr := l.file.WriteString(line); werr != nil {
		// Something went wrong mid-session (file deleted out from under
		// us, disk full, ...). Drop the handle so the NEXT Log call
		// retries opening it, rather than leaving a permanently-broken
		// file that keeps silently failing every write forever.
		_ = l.file.Close()
		l.file = nil
	}
}

// formatLine renders one tab-separated log line (trailing newline
// included) for t/action/slot/id/outcome/err. A pure function so it can be
// unit-tested without touching disk.
func formatLine(t time.Time, action, slot, id, outcome string, err error) string {
	if slot == "" {
		slot = "-"
	}
	if id == "" {
		id = "-"
	}
	line := fmt.Sprintf("%s\taction=%s\tslot=%s\tid=%s\toutcome=%s",
		t.Local().Format(time.RFC3339), action, slot, id, outcome)
	if err != nil {
		line += "\terror=" + sanitizeForLine(err.Error())
	}
	return line + "\n"
}

// sanitizeForLine strips characters that would break the one-line-per-
// entry format (a stray newline or tab embedded in an error message must
// never split or misalign a log line).
func sanitizeForLine(s string) string {
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\t", " ")
	return s
}

// ensureOpenLocked makes sure l.file is open and pointing at today's
// (Local) file, reopening if the date has rolled over since the last call
// or if l.file is nil (either nothing has been opened yet, or a previous
// attempt today already failed). l.mu must already be held.
//
// A failure here (directory can't be created, file can't be opened) is
// swallowed: l.file simply stays nil. Because the fast-path guard below
// only short-circuits when l.file is non-nil, a failed open does not wedge
// the Logger silent for the rest of the day -- the very next Log call
// retries the same MkdirAll/OpenFile, so a transient failure (e.g. the
// directory momentarily locked by another process) self-heals on its own.
func (l *Logger) ensureOpenLocked() {
	today := l.now().Local().Format(dateLayout)
	if l.file != nil && l.date == today {
		return
	}
	if l.file != nil {
		_ = l.file.Close()
		l.file = nil
	}
	l.date = today

	if l.dir == "" {
		return
	}
	if err := os.MkdirAll(l.dir, 0o755); err != nil {
		return
	}
	path := filepath.Join(l.dir, filePrefix+today+fileSuffix)
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	l.file = f
}

// pruneOldLocked deletes any manager-YYYY-MM-DD.log file in l.dir whose
// date is more than retentionDays-1 days before today (Local), i.e. keeps
// today plus the previous retentionDays-1 days. Best-effort: a directory
// that doesn't exist yet, or a file that fails to parse or delete, is
// silently skipped rather than treated as an error. l.mu must already be
// held.
func (l *Logger) pruneOldLocked() {
	entries, err := os.ReadDir(l.dir)
	if err != nil {
		return
	}

	today := l.now().Local()
	todayMidnight := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, today.Location())
	cutoff := todayMidnight.AddDate(0, 0, -(retentionDays - 1))

	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if !strings.HasPrefix(name, filePrefix) || !strings.HasSuffix(name, fileSuffix) {
			continue
		}
		dateStr := strings.TrimSuffix(strings.TrimPrefix(name, filePrefix), fileSuffix)
		d, perr := time.ParseInLocation(dateLayout, dateStr, today.Location())
		if perr != nil {
			continue // not a filename this package produced; leave it alone
		}
		if d.Before(cutoff) {
			_ = os.Remove(filepath.Join(l.dir, name))
		}
	}
}
