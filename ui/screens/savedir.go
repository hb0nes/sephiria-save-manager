// This file (savedir.go) lets the Settings screen's save-directory browser
// propagate a newly chosen, already-validated save directory to the
// Snapshots and Editor screens live, without a restart. Snapshots, Editor
// and Settings are decoupled from each other, so main.go wires
// SettingsDeps.OnSaveDirChanged to call both of these.
package screens

import (
	"gioui.org/widget"

	"github.com/b0nes/sephiria-save-manager/internal/profile"
)

// SetSaveDir re-points Snapshots at a new save directory and slot list
// (already resolved and validated by the caller -- see main.go's
// resolveSlots, the same logic startup itself uses), switches the
// selected slot to slot, and refreshes everything against it immediately.
func (s *Snapshots) SetSaveDir(dir string, slots []profile.Slot, slot string) {
	s.saveDir = dir
	s.slots = slots
	s.slotClicks = make([]widget.Clickable, len(slots))
	s.setSlot(slot)
	s.warnedSaveVersion = false
	s.table.Selected = -1
	s.refreshAll()
}

// SetSaveDir re-points Editor at a new save directory and slot list. If
// Editor currently shows the Live source, it reloads from the new
// directory immediately (with the usual unsaved-changes confirmation if
// there's anything pending); if it's showing a snapshot, the new
// directory only takes effect the next time the user picks Live, since a
// loaded snapshot's own files live under the snapshot store, not the save
// directory, and are unaffected by this change.
func (e *Editor) SetSaveDir(dir string, slots []profile.Slot, slot string) {
	e.saveDir = dir
	e.slots = slots
	e.slotClicks = make([]widget.Clickable, len(slots))
	e.slot = slot
	if e.loaded && e.sourceKind == editorSourceLive {
		e.loadSource(editorSourceLive, nil)
	}
}
