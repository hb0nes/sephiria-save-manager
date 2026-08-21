// This file (restorecheck.go) is F5's startup half: internal/snapshot
// journals a pair write before its two moves and clears it after (see
// internal/snapshot/journal.go), so a crash or power loss between them
// leaves the journal behind. This checks every live slot for one before
// the window opens, and offers to restore the snapshot recorded just
// before that write.
package main

import (
	"fmt"

	"golang.org/x/sys/windows"

	"github.com/b0nes/sephiria-save-manager/internal/applog"
	"github.com/b0nes/sephiria-save-manager/internal/profile"
	"github.com/b0nes/sephiria-save-manager/internal/snapshot"
)

// idYes is Win32's MessageBox return value for the Yes button.
// golang.org/x/sys/windows exports the MB_* flag constants but not the
// ID* return values, so it's spelled out here.
const idYes = 6

// confirmYesNo is a package-level var so a test can substitute a
// non-blocking stub instead of a real MessageBoxW popup.
var confirmYesNo = win32ConfirmYesNo

func win32ConfirmYesNo(title, body string) bool {
	titlePtr, err := windows.UTF16PtrFromString(title)
	if err != nil {
		return false
	}
	bodyPtr, err := windows.UTF16PtrFromString(body)
	if err != nil {
		return false
	}
	ret, _ := windows.MessageBox(0, bodyPtr, titlePtr, windows.MB_YESNO|windows.MB_ICONWARNING)
	return ret == idYes
}

// notifyDialog is fatalDialog by default, as a package-level var so a test
// can substitute a non-blocking stub. fatalDialog itself does not exit --
// see its own doc comment -- so reusing it here for a non-fatal notice is
// safe, and it's the same "before the window exists" MessageBoxW it's
// documented for.
var notifyDialog = fatalDialog

// restoreRecoverer is the subset of *snapshot.Store checkIncompleteRestores
// needs -- narrow so a test can fake "an incomplete restore was found"
// without a real journal file on disk.
type restoreRecoverer interface {
	IncompleteRestore(slot string) (snapshotID string, ok bool, err error)
	Restore(saveDir, slot, id string, opts snapshot.RestoreOptions) error
}

// checkIncompleteRestores looks at every live slot for a pair write that
// started but never finished. Declining leaves the slot exactly as it is
// -- the journal stays, so this asks again next launch -- restoring goes
// through the same interlocked, hash-verified Restore call the UI uses,
// which journals and clears the mark itself as part of finishing cleanly.
func checkIncompleteRestores(store restoreRecoverer, saveDir string, slots []profile.Slot, logger *applog.Logger) {
	for _, sl := range slots {
		id, ok, err := store.IncompleteRestore(sl.Name)
		if err != nil || !ok {
			continue
		}
		body := fmt.Sprintf(
			"%s was interrupted while writing to disk and may hold a mismatched pair of save files right now. Restore the snapshot saved just before that write?",
			sl.Name)
		if !confirmYesNo("Interrupted restore", body) {
			logger.Log("restore-recover", sl.Name, id, "declined", nil)
			continue
		}
		if err := store.Restore(saveDir, sl.Name, id, snapshot.RestoreOptions{}); err != nil {
			logger.Log("restore-recover", sl.Name, id, "failed", err)
			notifyDialog("Couldn't recover automatically",
				fmt.Sprintf("%v\n\nOpen Snapshots and restore a snapshot for %s manually.", err, sl.Name))
			continue
		}
		logger.Log("restore-recover", sl.Name, id, "ok", nil)
	}
}
