package notify

import (
	"sync"
	"testing"
)

// withFakeBeep substitutes messageBeep with a recorder for the duration
// of the test, so no test ever actually calls Win32 MessageBeep (no
// audible beep, no dependency on a sound device being present in
// whatever environment `go test` runs in), and returns a func reporting
// how many times -- and with which uType values -- it was "played".
func withFakeBeep(t *testing.T) *beepRecorder {
	t.Helper()
	r := &beepRecorder{}
	orig := messageBeep
	messageBeep = r.record
	t.Cleanup(func() { messageBeep = orig })
	return r
}

type beepRecorder struct {
	mu     sync.Mutex
	played []uint32
}

func (r *beepRecorder) record(uType uint32) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.played = append(r.played, uType)
}

func (r *beepRecorder) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.played)
}

func (r *beepRecorder) last() uint32 {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.played) == 0 {
		return 0
	}
	return r.played[len(r.played)-1]
}

// TestNilIconDoesNotPanic is the central requirement for this package:
// Phase G/I may construct a Notifier before any real tray icon exists,
// and tests always do. All three severities must be no-ops on the
// balloon side and never panic, regardless of sound settings.
func TestNilIconDoesNotPanic(t *testing.T) {
	withFakeBeep(t)

	n := New(nil, true)

	n.Success("title", "body")
	n.Info("title", "body")
	n.Error("title", "body")

	n2 := New(nil, false)
	n2.Success("title", "body")
	n2.Info("title", "body")
	n2.Error("title", "body")
}

// TestSoundPlaysWhenEnabled checks each severity plays exactly one beep
// when sound is enabled, and that the three severities use distinct
// uType values (see the soundSuccess/soundInfo/soundError constants).
func TestSoundPlaysWhenEnabled(t *testing.T) {
	r := withFakeBeep(t)
	n := New(nil, true)

	n.Success("t", "b")
	if r.count() != 1 || r.last() != soundSuccess {
		t.Fatalf("after Success: played = %v, want exactly [%d]", r.played, soundSuccess)
	}

	n.Info("t", "b")
	if r.count() != 2 || r.last() != soundInfo {
		t.Fatalf("after Info: played = %v, want last element %d", r.played, soundInfo)
	}

	n.Error("t", "b")
	if r.count() != 3 || r.last() != soundError {
		t.Fatalf("after Error: played = %v, want last element %d", r.played, soundError)
	}

	if soundSuccess == soundInfo || soundInfo == soundError || soundSuccess == soundError {
		t.Errorf("soundSuccess=%d soundInfo=%d soundError=%d: severities must use distinct sounds", soundSuccess, soundInfo, soundError)
	}
}

// TestSoundSuppressedWhenDisabled checks that sound off (via New or
// SetSoundEnabled) means no beep at all, on every severity.
func TestSoundSuppressedWhenDisabled(t *testing.T) {
	r := withFakeBeep(t)
	n := New(nil, false)

	n.Success("t", "b")
	n.Info("t", "b")
	n.Error("t", "b")

	if got := r.count(); got != 0 {
		t.Errorf("sound disabled at construction: played %d beeps, want 0", got)
	}

	n2 := New(nil, true)
	n2.SetSoundEnabled(false)
	n2.Success("t", "b")
	if got := r.count(); got != 0 {
		t.Errorf("sound disabled via SetSoundEnabled: played %d beeps, want 0", got)
	}

	n2.SetSoundEnabled(true)
	n2.Success("t", "b")
	if got := r.count(); got != 1 {
		t.Errorf("sound re-enabled via SetSoundEnabled: played %d beeps, want 1", got)
	}
}
