// Copy strings shared with the Gio build. Wording mirrors
// ui/screens/format.go, which is tested there; duplicated here because
// importing ui/screens would pull Gio into this binary.
package main

import (
	"fmt"
	"time"
)

const builtForSaveVersion = 2

const copyNothingChanged = "Already captured - nothing has changed since the last snapshot."

const copyGameRunning = "Sephiria is running. A restore now will be overwritten the next time the game saves. Close the game first."

func copyRestoreDone(takenAt time.Time, stage string, floor, level int) string {
	return fmt.Sprintf("Restored %s - %s, floor %d, level %d. Undo available.", formatClock(takenAt), stage, floor, level)
}

func copySnapshotSuccess(ordinal int, stage string, floor int, takenAt time.Time) string {
	return fmt.Sprintf("Snapshot %d - %s, floor %d, %s", ordinal, stage, floor, formatClock(takenAt))
}

func copyWrongSaveVersion(reported int) string {
	return fmt.Sprintf(
		"This save reports version %d; this app was built for version %d. Editing may corrupt it. Snapshots and restores are still safe.",
		reported, builtForSaveVersion,
	)
}

func formatClock(t time.Time) string {
	return t.Local().Format("15:04:05")
}
