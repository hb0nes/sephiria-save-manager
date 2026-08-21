package hotkeys

import (
	"errors"
	"sync"
	"sync/atomic"
	"testing"
)

// fakeHotkeyOS emulates, in-process, the one property of a real Win32
// RegisterHotKey call that Manager's tests actually depend on: two
// registrations for the SAME Binding cannot both succeed, whoever they
// belong to. It never touches any real OS API, so tests using it are
// fully hermetic -- see the package doc comment in binding.go.
type fakeHotkeyOS struct {
	mu    sync.Mutex
	taken map[Binding]bool
}

func newFakeHotkeyOS() *fakeHotkeyOS {
	return &fakeHotkeyOS{taken: make(map[Binding]bool)}
}

// newHotkey is installed as the package-level newHotkey var so Manager
// calls this instead of the real (Windows-only) defaultNewHotkey.
func (f *fakeHotkeyOS) newHotkey(b Binding) (hotkeyHandle, error) {
	return &fakeHandle{os: f, binding: b, down: make(chan struct{})}, nil
}

// fakeHandle is one fake hotkeyHandle. Register/Unregister mutate the
// shared fakeHotkeyOS registry; Keydown returns a channel a test can
// drive directly by sending on down (see the exported helper methods
// below) to simulate a keypress.
type fakeHandle struct {
	os      *fakeHotkeyOS
	binding Binding
	down    chan struct{}

	mu     sync.Mutex
	active bool
}

func (h *fakeHandle) Register() error {
	h.os.mu.Lock()
	defer h.os.mu.Unlock()
	if h.os.taken[h.binding] {
		return errors.New("fake: RegisterHotKey: ERROR_HOTKEY_ALREADY_REGISTERED")
	}
	h.os.taken[h.binding] = true
	h.mu.Lock()
	h.active = true
	h.mu.Unlock()
	return nil
}

func (h *fakeHandle) Unregister() error {
	h.os.mu.Lock()
	delete(h.os.taken, h.binding)
	h.os.mu.Unlock()

	h.mu.Lock()
	defer h.mu.Unlock()
	if h.active {
		h.active = false
		close(h.down)
	}
	return nil
}

func (h *fakeHandle) Keydown() <-chan struct{} { return h.down }

// press simulates one keydown event. It must only be called on a handle
// that Register() has already succeeded on, and never after Unregister.
func (h *fakeHandle) press() { h.down <- struct{}{} }

// withFakeHotkeyOS installs a fresh fakeHotkeyOS as the package-level
// newHotkey for the duration of the test and restores the real
// (production) value on cleanup.
func withFakeHotkeyOS(t *testing.T) *fakeHotkeyOS {
	t.Helper()
	f := newFakeHotkeyOS()
	orig := newHotkey
	newHotkey = f.newHotkey
	t.Cleanup(func() { newHotkey = orig })
	return f
}

// mustParse is ParseBinding, but fails the test immediately on error --
// every literal binding string used below is known-valid, so a failure
// here means the test itself is broken.
func mustParse(t *testing.T, s string) Binding {
	t.Helper()
	b, err := ParseBinding(s)
	if err != nil {
		t.Fatalf("ParseBinding(%q): %v", s, err)
	}
	return b
}

// TestRegisterCollisionSurfacesErrBindingTaken checks that registering
// two different Actions to the identical Binding fails the second
// Register call with *ErrBindingTaken naming that second action and
// binding, and leaves the first action's registration alone.
func TestRegisterCollisionSurfacesErrBindingTaken(t *testing.T) {
	withFakeHotkeyOS(t)

	m := NewManager()
	defer m.UnregisterAll()

	b := mustParse(t, "Ctrl+F5")

	if err := m.Register(ActionSnapshot, b, func() {}); err != nil {
		t.Fatalf("Register(ActionSnapshot): %v", err)
	}

	err := m.Register(ActionRestoreLatest, b, func() {})
	var taken *ErrBindingTaken
	if !errors.As(err, &taken) {
		t.Fatalf("Register(ActionRestoreLatest) with a taken binding: err = %v, want *ErrBindingTaken", err)
	}
	if taken.Action != ActionRestoreLatest {
		t.Errorf("ErrBindingTaken.Action = %q, want %q", taken.Action, ActionRestoreLatest)
	}
	if taken.Binding != b {
		t.Errorf("ErrBindingTaken.Binding = %v, want %v", taken.Binding, b)
	}

	// The first action's registration must be completely unaffected.
	got := m.Bindings()
	if got[ActionSnapshot] != b {
		t.Errorf("Bindings()[ActionSnapshot] = %v, want %v (unaffected by the failed second Register)", got[ActionSnapshot], b)
	}
	if _, ok := got[ActionRestoreLatest]; ok {
		t.Errorf("Bindings()[ActionRestoreLatest] exists, want absent (Register failed)")
	}
}

// TestRebindToTakenBindingKeepsOriginalLive checks the Rebind-specific
// safety property called out in the build spec §5.5: rebinding an action
// to a combination that's already taken must leave that action's
// ORIGINAL binding live and reported by Bindings(), never silently
// unbound.
func TestRebindToTakenBindingKeepsOriginalLive(t *testing.T) {
	withFakeHotkeyOS(t)

	m := NewManager()
	defer m.UnregisterAll()

	original := mustParse(t, "Ctrl+F5")
	other := mustParse(t, "Ctrl+F9")

	if err := m.Register(ActionSnapshot, original, func() {}); err != nil {
		t.Fatalf("Register(ActionSnapshot): %v", err)
	}
	if err := m.Register(ActionRestoreLatest, other, func() {}); err != nil {
		t.Fatalf("Register(ActionRestoreLatest): %v", err)
	}

	err := m.Rebind(ActionSnapshot, other) // already held by ActionRestoreLatest
	var taken *ErrBindingTaken
	if !errors.As(err, &taken) {
		t.Fatalf("Rebind(ActionSnapshot, taken binding): err = %v, want *ErrBindingTaken", err)
	}

	got := m.Bindings()
	if got[ActionSnapshot] != original {
		t.Errorf("Bindings()[ActionSnapshot] = %v, want %v (original binding must survive a failed Rebind)", got[ActionSnapshot], original)
	}
	if got[ActionRestoreLatest] != other {
		t.Errorf("Bindings()[ActionRestoreLatest] = %v, want %v (unaffected)", got[ActionRestoreLatest], other)
	}
}

// TestRebindSuccessReplacesBinding is the positive counterpart: a Rebind
// to a free combination must take effect and be reflected in Bindings().
func TestRebindSuccessReplacesBinding(t *testing.T) {
	withFakeHotkeyOS(t)

	m := NewManager()
	defer m.UnregisterAll()

	original := mustParse(t, "Ctrl+F5")
	next := mustParse(t, "Ctrl+F9")

	if err := m.Register(ActionSnapshot, original, func() {}); err != nil {
		t.Fatalf("Register: %v", err)
	}
	if err := m.Rebind(ActionSnapshot, next); err != nil {
		t.Fatalf("Rebind: %v", err)
	}

	got := m.Bindings()
	if got[ActionSnapshot] != next {
		t.Errorf("Bindings()[ActionSnapshot] = %v, want %v", got[ActionSnapshot], next)
	}

	// The original binding must have been freed, since it was replaced,
	// not left dangling: rebinding a DIFFERENT action to it must now
	// succeed.
	if err := m.Register(ActionRestoreLatest, original, func() {}); err != nil {
		t.Errorf("Register(ActionRestoreLatest, original binding) after Rebind freed it: %v", err)
	}
}

// TestUnregisterAllTwiceDoesNotPanic checks UnregisterAll's documented
// idempotence.
func TestUnregisterAllTwiceDoesNotPanic(t *testing.T) {
	withFakeHotkeyOS(t)

	m := NewManager()
	if err := m.Register(ActionSnapshot, mustParse(t, "Ctrl+F5"), func() {}); err != nil {
		t.Fatalf("Register: %v", err)
	}

	m.UnregisterAll()
	m.UnregisterAll() // must not panic

	if got := m.Bindings(); len(got) != 0 {
		t.Errorf("Bindings() after UnregisterAll = %v, want empty", got)
	}
}

// TestZeroManagerDoesNotPanic checks every method is safe to call on a
// Manager that was never constructed via NewManager.
func TestZeroManagerDoesNotPanic(t *testing.T) {
	var m Manager

	m.UnregisterAll() // must not panic on nil internal state

	if got := m.Bindings(); len(got) != 0 {
		t.Errorf("zero Manager Bindings() = %v, want empty", got)
	}
	if err := m.Unregister(ActionSnapshot); err != nil {
		t.Errorf("zero Manager Unregister(unregistered action) = %v, want nil", err)
	}
}

// TestDropsOverlappingPresses checks the documented per-Action
// serialization policy: while one invocation of fn is running, further
// keydown events are DROPPED, not queued -- see Manager.Register's doc
// comment. The test keeps the first invocation deliberately blocked
// (on <-release) for its entire duration, which makes every one of the
// three presses sent during that window provably dropped regardless of
// drain-goroutine scheduling: busy cannot have been reset to false until
// release is sent, and that send happens only after all three presses
// have already been delivered to the fake handle.
func TestDropsOverlappingPresses(t *testing.T) {
	orig := newHotkey
	fh := &fakeHandle{os: newFakeHotkeyOS(), binding: mustParse(t, "Ctrl+F5"), down: make(chan struct{})}
	newHotkey = func(Binding) (hotkeyHandle, error) { return fh, nil }
	t.Cleanup(func() { newHotkey = orig })

	m := NewManager()
	defer m.UnregisterAll()

	var calls int32
	started := make(chan struct{}, 1)
	release := make(chan struct{})

	err := m.Register(ActionSnapshot, fh.binding, func() {
		atomic.AddInt32(&calls, 1)
		started <- struct{}{}
		<-release
	})
	if err != nil {
		t.Fatalf("Register: %v", err)
	}

	fh.press()
	<-started // first invocation confirmed running (and blocked on release)

	fh.press()
	fh.press()
	fh.press()

	release <- struct{}{} // let the first (only) invocation finish

	if got := atomic.LoadInt32(&calls); got != 1 {
		t.Errorf("calls = %d, want exactly 1 (three presses sent while busy must all be dropped)", got)
	}
}
