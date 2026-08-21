package main

import (
	"errors"
	"testing"

	"github.com/b0nes/sephiria-save-manager/internal/applog"
	"github.com/b0nes/sephiria-save-manager/internal/profile"
	"github.com/b0nes/sephiria-save-manager/internal/snapshot"
)

// fakeRecoverer is a restoreRecoverer test double: no disk, no real
// snapshot.Store, just scripted answers per slot.
type fakeRecoverer struct {
	incomplete map[string]string // slot -> snapshot ID; absent means healthy
	restoreErr map[string]error  // slot -> error Restore should return

	restoredSlots []string // records every slot Restore was actually called for
}

func (f *fakeRecoverer) IncompleteRestore(slot string) (string, bool, error) {
	id, ok := f.incomplete[slot]
	return id, ok, nil
}

func (f *fakeRecoverer) Restore(saveDir, slot, id string, opts snapshot.RestoreOptions) error {
	f.restoredSlots = append(f.restoredSlots, slot)
	return f.restoreErr[slot]
}

func testSlots(names ...string) []profile.Slot {
	slots := make([]profile.Slot, len(names))
	for i, n := range names {
		slots[i] = profile.Slot{Name: n}
	}
	return slots
}

func testLogger(t *testing.T) *applog.Logger {
	t.Helper()
	logger := applog.OpenAt(t.TempDir(), nil)
	t.Cleanup(logger.Close)
	return logger
}

// stubDialogs swaps confirmYesNo and notifyDialog for the duration of the
// test, so checkIncompleteRestores never pops a real MessageBoxW.
func stubDialogs(t *testing.T, confirm bool) (notifyCalls *int) {
	t.Helper()
	origConfirm, origNotify := confirmYesNo, notifyDialog
	confirmYesNo = func(title, body string) bool { return confirm }
	n := 0
	notifyDialog = func(title, body string) { n++ }
	t.Cleanup(func() { confirmYesNo, notifyDialog = origConfirm, origNotify })
	return &n
}

func TestCheckIncompleteRestoresSkipsHealthySlots(t *testing.T) {
	notifyCalls := stubDialogs(t, true)
	f := &fakeRecoverer{incomplete: map[string]string{}}

	checkIncompleteRestores(f, "C:\\fake\\savedir", testSlots("SLOT1", "SLOT2"), testLogger(t))

	if len(f.restoredSlots) != 0 {
		t.Errorf("Restore called for %v, want none (no slot was incomplete)", f.restoredSlots)
	}
	if *notifyCalls != 0 {
		t.Errorf("notifyDialog called %d times, want 0", *notifyCalls)
	}
}

func TestCheckIncompleteRestoresRestoresOnYes(t *testing.T) {
	notifyCalls := stubDialogs(t, true)
	f := &fakeRecoverer{incomplete: map[string]string{"SLOT1": "snap-123"}}

	checkIncompleteRestores(f, "C:\\fake\\savedir", testSlots("SLOT1"), testLogger(t))

	if len(f.restoredSlots) != 1 || f.restoredSlots[0] != "SLOT1" {
		t.Errorf("restoredSlots = %v, want [SLOT1]", f.restoredSlots)
	}
	if *notifyCalls != 0 {
		t.Errorf("notifyDialog called %d times, want 0 (Restore succeeded)", *notifyCalls)
	}
}

func TestCheckIncompleteRestoresLeavesSlotAloneOnNo(t *testing.T) {
	notifyCalls := stubDialogs(t, false)
	f := &fakeRecoverer{incomplete: map[string]string{"SLOT1": "snap-123"}}

	checkIncompleteRestores(f, "C:\\fake\\savedir", testSlots("SLOT1"), testLogger(t))

	if len(f.restoredSlots) != 0 {
		t.Errorf("Restore called for %v, want none (user declined)", f.restoredSlots)
	}
	if *notifyCalls != 0 {
		t.Errorf("notifyDialog called %d times, want 0", *notifyCalls)
	}
}

func TestCheckIncompleteRestoresNotifiesOnRestoreFailure(t *testing.T) {
	notifyCalls := stubDialogs(t, true)
	f := &fakeRecoverer{
		incomplete: map[string]string{"SLOT1": "snap-123"},
		restoreErr: map[string]error{"SLOT1": errors.New("simulated failure")},
	}

	checkIncompleteRestores(f, "C:\\fake\\savedir", testSlots("SLOT1"), testLogger(t))

	if len(f.restoredSlots) != 1 {
		t.Errorf("restoredSlots = %v, want exactly one attempt", f.restoredSlots)
	}
	if *notifyCalls != 1 {
		t.Errorf("notifyDialog called %d times, want 1 (Restore failed, user must be told)", *notifyCalls)
	}
}

func TestCheckIncompleteRestoresHandlesEachSlotIndependently(t *testing.T) {
	notifyCalls := stubDialogs(t, true)
	f := &fakeRecoverer{incomplete: map[string]string{"SLOT2": "snap-456"}}

	checkIncompleteRestores(f, "C:\\fake\\savedir", testSlots("SLOT1", "SLOT2", "SLOT3"), testLogger(t))

	if len(f.restoredSlots) != 1 || f.restoredSlots[0] != "SLOT2" {
		t.Errorf("restoredSlots = %v, want [SLOT2] only", f.restoredSlots)
	}
	if *notifyCalls != 0 {
		t.Errorf("notifyDialog called %d times, want 0", *notifyCalls)
	}
}
