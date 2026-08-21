package winproc

import "testing"

// TestProcessRunningUnknownImageReturnsFalse checks the common case: an
// image name that certainly isn't running reports false with no error, on
// every platform (the real Windows enumeration and the non-Windows stub
// alike).
func TestProcessRunningUnknownImageReturnsFalse(t *testing.T) {
	running, err := ProcessRunning("this-process-definitely-does-not-exist-sephiria-save-manager-test.exe")
	if err != nil {
		t.Fatalf("ProcessRunning(bogus): unexpected error: %v", err)
	}
	if running {
		t.Errorf("ProcessRunning(bogus) = true, want false")
	}
}

// TestSephiriaRunningDoesNotError only checks that the call succeeds. It
// deliberately does not assert the boolean either way: this may run on a
// machine where Sephiria.exe genuinely is running.
func TestSephiriaRunningDoesNotError(t *testing.T) {
	if _, err := SephiriaRunning(); err != nil {
		t.Fatalf("SephiriaRunning: unexpected error: %v", err)
	}
}
