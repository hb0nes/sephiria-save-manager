// This file (format.go) holds pure, side-effect-free formatting helpers for
// the Snapshots screen: turning a snapshot.Meta or a summary.Summary into
// the exact strings the table, profile card, and status strip display,
// plus the verbatim notification/dialog copy from the build spec's Phase G
// section (the "Exact copy" table) -- every constant, every function name,
// and every string here must reuse that copy exactly, never reworded. The
// run-state line is the one exception: it renders as a Chip plus a detail
// line (see runStateDetail below) rather than one combined glyph string.
//
// None of this touches Gio, disk, or the network, so it is unit-testable
// without a display -- see format_test.go.
package screens

import (
	"fmt"
	"strconv"
	"time"

	"github.com/b0nes/sephiria-save-manager/internal/snapshot"
	"github.com/b0nes/sephiria-save-manager/internal/summary"
)

// builtForSaveVersion is the savefile.Document SaveVersion this app was
// built against (see the save format notes and internal/savefile). It is used only
// for the "wrong SaveVersion" warning copy, never to gate functionality --
// snapshots and restores work regardless (they copy bytes verbatim; they
// never parse-and-re-render), only the editor is at risk of corrupting an
// unrecognized version on save.
const builtForSaveVersion = 2

// placeholder is rendered for any table cell or summary field that doesn't
// apply -- most commonly a run-specific column (Floor, Lv, HP, Time) on a
// snapshot taken while in town, where those values are meaningless rather
// than merely zero.
const placeholder = "-"

// --- exact copy (the build spec Phase G, "Exact copy - use these strings
// verbatim") ---

// CopyNothingChanged is shown (as a non-error notification, never an error
// dialog: see snapshot.ErrNoChange's doc comment) when Take finds the
// profile and run files byte-identical to the slot's newest snapshot.
const CopyNothingChanged = "Already captured - nothing has changed since the last snapshot."

// CopyGameRunning is the body text of the game-running interlock: shown
// both in the three-option dialog (§5.3) when the user is at the window,
// and as a plain notification when a hotkey-triggered restore is blocked
// while the game has focus and the window can't be interacted with.
const CopyGameRunning = "Sephiria is running. A restore now will be overwritten the next time the game saves. Close the game first."

// CopyRestoreConfirm is the restore confirmation dialog's content. stage and
// floor describe the CURRENT run -- the one that will be overwritten and is
// about to be saved off as a pre-restore snapshot -- not the snapshot being
// restored (that one only contributes its clock time).
func CopyRestoreConfirm(snapshotTakenAt time.Time, currentStage string, currentFloor int) string {
	return fmt.Sprintf(
		"Restore the %s snapshot? Your current run - %s, floor %d - will be saved first so you can undo this.",
		formatClock(snapshotTakenAt), currentStage, currentFloor,
	)
}

// CopySnapshotSuccess is shown after a snapshot is taken successfully.
//
// The spec's copy table gives this row as literally
// "Snapshot {n} - {stage}, floor {n}, {time}" -- the same placeholder name
// used twice for two different numbers, the same way "Restored ... floor
// {n}, level {n}" (see CopyRestoreDone below) uses it for floor and level.
// Read that way, the leading {n} isn't the floor number again; it's some
// other count. The only per-snapshot count this app tracks is how many
// snapshots the slot now holds, so ordinal is that count (the store's List
// length after this Take) -- "Snapshot 7" reads as "your 7th snapshot for
// this slot," which is useful, non-redundant information distinct from the
// stage/floor/time that follow.
func CopySnapshotSuccess(ordinal int, stage string, floor int, takenAt time.Time) string {
	return fmt.Sprintf("Snapshot %d - %s, floor %d, %s", ordinal, stage, floor, formatClock(takenAt))
}

// CopyReadFailed is shown when a snapshot could not be taken because the
// game had a save file open (snapshot.ErrFileLocked). fileName is the bare
// filename, e.g. "SLOT1TMP.sav" -- ErrFileLocked.FileName is already in
// that form.
func CopyReadFailed(fileName string) string {
	return fmt.Sprintf("Couldn't read %s - the game is writing to it. Try again in a moment.", fileName)
}

// CopyRestoreDone is shown after a successful restore (or undo, which is
// the same operation against a pre-restore snapshot). takenAt/stage/floor/
// level describe the snapshot that was just restored INTO the live save
// directory.
func CopyRestoreDone(takenAt time.Time, stage string, floor, level int) string {
	return fmt.Sprintf("Restored %s - %s, floor %d, level %d. Undo available.", formatClock(takenAt), stage, floor, level)
}

// CopyWrongSaveVersion warns that the live profile's SaveVersion doesn't
// match what this app was built for (builtForSaveVersion). reported is the
// live save's actual SaveVersion.
func CopyWrongSaveVersion(reported int) string {
	return fmt.Sprintf(
		"This save reports version %d; this app was built for version %d. Editing may corrupt it. Snapshots and restores are still safe.",
		reported, builtForSaveVersion,
	)
}

// --- table cell formatting ---

// formatClock formats t as a local-time clock string, e.g. "21:47:04" --
// the TAKEN column's format, and the {time} placeholder in restore-related
// copy.
func formatClock(t time.Time) string {
	return t.Local().Format("15:04:05")
}

// formatLabel renders the Snapshots table's LABEL column. Automatic
// snapshots always show their trigger, regardless of any Label they happen
// to carry, so they're never mistaken for a deliberate checkpoint (Phase G
// spec: "Automatic snapshots show their trigger... so they are never
// mistaken for deliberate checkpoints").
func formatLabel(m snapshot.Meta) string {
	switch m.Trigger {
	case snapshot.TriggerPreRestore:
		return "auto · pre-restore"
	case snapshot.TriggerPreEdit:
		return "auto · pre-edit"
	}
	if m.Label != "" {
		return m.Label
	}
	return placeholder
}

// formatState renders the STATE column: "● run" for a snapshot taken while
// a run was in progress, "○ town" otherwise -- glyphs chosen so the column
// reads at a glance without parsing text.
func formatState(inRun bool) string {
	if inRun {
		return "● run"
	}
	return "○ town"
}

// formatStage returns the current (most recently entered) stage name from a
// run's stage chain, or the placeholder if the chain is empty.
func formatStage(stages []string) string {
	if len(stages) == 0 {
		return placeholder
	}
	return stages[len(stages)-1]
}

// formatFloor, formatLevel, formatHP, and formatRunTime all render a
// run-specific numeric column: the placeholder when the snapshot was taken
// in town (where the value is meaningless, not merely zero), the formatted
// value otherwise.

func formatFloor(inRun bool, floor int) string {
	if !inRun {
		return placeholder
	}
	return strconv.Itoa(floor)
}

func formatLevel(inRun bool, level int) string {
	if !inRun {
		return placeholder
	}
	return strconv.Itoa(level)
}

func formatHP(inRun bool, hp float64) string {
	if !inRun {
		return placeholder
	}
	return strconv.FormatFloat(hp, 'f', 1, 64)
}

func formatRunTime(inRun bool, seconds float64) string {
	if !inRun {
		return placeholder
	}
	return summary.FormatPlayTime(seconds)
}

// --- header / status strip formatting ---

// formatProfileSummaryLine renders the profile card's player summary line,
// e.g. "Kuthoer · 235 sapphire · 35 deaths".
func formatProfileSummaryLine(s summary.Summary) string {
	name := s.Profile.PlayerName
	if name == "" {
		name = placeholder
	}
	return fmt.Sprintf("%s · %d sapphire · %d deaths", name, s.Profile.Sapphire, s.Profile.DeathCount)
}

// formatRunStateLine renders the profile card's run/town state line as one
// combined string, e.g. "● IN RUN - Moleland, floor 46 · Lv 11 · 25m" or
// "○ In town". The Snapshots screen itself renders the same information
// split across a Chip (see runStateChipKind/runStateChipLabel) plus
// runStateDetail's trailing half of this same string instead of calling
// this function; it is kept for its exact-copy test.
func formatRunStateLine(s summary.Summary) string {
	if !s.Run.InRun {
		return "○ In town"
	}
	stage := formatStage(s.Run.Stages)
	return fmt.Sprintf("● IN RUN - %s, floor %d · Lv %d · %s",
		stage, s.Run.FloorCount, s.Run.Player.Level, summary.FormatPlayTime(s.Run.PlayTimeSec))
}

// runStateDetail renders the stage/floor/level/play-time detail that used
// to be folded into formatRunStateLine's single glyph-prefixed string, now
// shown as plain text beside a Chip (see runStateChipKind/
// runStateChipLabel) so the same information survives the port to the new
// presentation. Empty when not in a run: the Chip alone ("In town") already
// says everything there is to say in that case.
func runStateDetail(s summary.Summary) string {
	if !s.Run.InRun {
		return ""
	}
	stage := formatStage(s.Run.Stages)
	return fmt.Sprintf("%s, floor %d · Lv %d · %s", stage, s.Run.FloorCount, s.Run.Player.Level, summary.FormatPlayTime(s.Run.PlayTimeSec))
}

// formatRunningStatus renders the status strip's left segment: which
// profile is selected and whether the game is running (the two questions
// that matter before a destructive action).
func formatRunningStatus(slot string, running bool) string {
	if running {
		return slot + " · Sephiria is running - restores are blocked"
	}
	return slot + " · Sephiria is not running"
}

// formatCountSize renders the status strip's right segment, e.g.
// "6 snapshots · 2.1 MB".
func formatCountSize(count int, totalBytes int64) string {
	noun := "snapshots"
	if count == 1 {
		noun = "snapshot"
	}
	return fmt.Sprintf("%d %s · %s", count, noun, formatBytes(totalBytes))
}

// formatBytes renders a byte count as a human-scaled string with one
// decimal place (B has none, since a fractional byte is meaningless).
func formatBytes(b int64) string {
	const (
		kb = 1 << 10
		mb = 1 << 20
		gb = 1 << 30
	)
	switch {
	case b >= gb:
		return fmt.Sprintf("%.1f GB", float64(b)/float64(gb))
	case b >= mb:
		return fmt.Sprintf("%.1f MB", float64(b)/float64(mb))
	case b >= kb:
		return fmt.Sprintf("%.1f KB", float64(b)/float64(kb))
	default:
		return fmt.Sprintf("%d B", b)
	}
}
