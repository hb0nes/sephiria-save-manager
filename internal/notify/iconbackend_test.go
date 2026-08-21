package notify

import "testing"

// fakeIcon is a minimal IconBackend for tests: it records every
// ShowInfo/ShowError call so a test can assert on title/body/count
// without any real Win32 shell notification icon.
type fakeIcon struct {
	infoCalls  []string
	errorCalls []string
}

func (f *fakeIcon) ShowInfo(title, info string) error {
	f.infoCalls = append(f.infoCalls, title+"|"+info)
	return nil
}

func (f *fakeIcon) ShowError(title, info string) error {
	f.errorCalls = append(f.errorCalls, title+"|"+info)
	return nil
}

// nilIcon is a concrete IconBackend implementation whose zero value is a
// nil pointer, used to exercise the "typed nil wrapped in a non-nil
// interface" case isNilIcon exists to catch. Its methods would panic on
// a nil receiver if ever actually called, which is exactly what proves
// balloon() correctly treats it as absent rather than calling through.
type nilIcon struct{ *fakeIcon }

func TestBalloonDeliveredToFakeIcon(t *testing.T) {
	withFakeBeep(t)
	icon := &fakeIcon{}
	n := New(icon, false)

	n.Success("Snapshot taken", "Snapshot 3 - Moleland, floor 4, 12:00:00")
	n.Info("Nothing changed", "Already captured")
	n.Error("Restore failed", "the game is writing to it")

	if len(icon.infoCalls) != 2 {
		t.Fatalf("infoCalls = %v, want 2 entries (Success and Info)", icon.infoCalls)
	}
	if icon.infoCalls[0] != "Snapshot taken|Snapshot 3 - Moleland, floor 4, 12:00:00" {
		t.Errorf("infoCalls[0] = %q, unexpected", icon.infoCalls[0])
	}
	if len(icon.errorCalls) != 1 || icon.errorCalls[0] != "Restore failed|the game is writing to it" {
		t.Errorf("errorCalls = %v, unexpected", icon.errorCalls)
	}
}

func TestNewNormalizesTypedNilPointerInterface(t *testing.T) {
	withFakeBeep(t)

	var typedNil *nilIcon // a nil *nilIcon, not a nil interface
	n := New(typedNil, true)

	// If New/SetIcon had not normalized this, n.icon would be a non-nil
	// interface wrapping a nil *nilIcon, and this call would panic
	// dereferencing the embedded nil *fakeIcon. Reaching here at all,
	// with the sound cue still firing, is the assertion.
	n.Success("t", "b")
}

func TestSetIconNormalizesTypedNilPointerInterface(t *testing.T) {
	withFakeBeep(t)

	n := New(nil, true)
	var typedNil *nilIcon
	n.SetIcon(typedNil)

	n.Error("t", "b") // must not panic
}

func TestSetIconReplacesFakeIconThenBackToNil(t *testing.T) {
	withFakeBeep(t)

	icon := &fakeIcon{}
	n := New(nil, false)
	n.Success("before attach", "skipped, no icon yet")
	if len(icon.infoCalls) != 0 {
		t.Fatalf("icon should not have been touched before SetIcon: %v", icon.infoCalls)
	}

	n.SetIcon(icon)
	n.Success("after attach", "delivered")
	if len(icon.infoCalls) != 1 {
		t.Fatalf("infoCalls = %v, want exactly 1 after SetIcon", icon.infoCalls)
	}

	n.SetIcon(nil)
	n.Success("after detach", "skipped again")
	if len(icon.infoCalls) != 1 {
		t.Errorf("infoCalls = %v, want still 1 after SetIcon(nil)", icon.infoCalls)
	}
}
