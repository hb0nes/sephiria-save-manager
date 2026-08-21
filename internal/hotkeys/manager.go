package hotkeys

import (
	"fmt"
	"sync"
	"sync/atomic"
)

// hotkeyHandle abstracts the one real OS hotkey object (golang.design/
// x/hotkey's *hotkey.Hotkey, wrapped -- see hotkeys_windows.go) that
// Manager needs: register it, unregister it, and drain its keydown
// events. Keydown must return the SAME channel on every call and that
// channel must be closed once Unregister has completed, so Manager's
// drain loop (see drain, below) can simply `for range` it and rely on
// the loop exiting by itself when the hotkey goes away.
type hotkeyHandle interface {
	Register() error
	Unregister() error
	Keydown() <-chan struct{}
}

// newHotkey constructs the real hotkeyHandle for a Binding. It is a
// package-level variable -- not called directly -- so tests can
// substitute a fake and never touch a real system-wide hotkey (see the
// package doc comment in binding.go). Production callers get
// defaultNewHotkey, whose real body is Windows-only; see
// hotkeys_windows.go / hotkeys_other.go.
var newHotkey = defaultNewHotkey

// ErrBindingTaken is returned by Manager.Register and Manager.Rebind when
// the OS refuses to register Binding for Action -- almost always because
// the exact key combination is already registered by another
// application (or, just as validly from the OS's point of view, by a
// different Action in this same Manager: RegisterHotKey has no concept
// of "the same app registering twice is fine"). Err carries whatever the
// underlying golang.design/x/hotkey call returned, when available.
type ErrBindingTaken struct {
	Action  Action
	Binding Binding
	Err     error
}

func (e *ErrBindingTaken) Error() string {
	return fmt.Sprintf("hotkeys: cannot bind %s to %s: already in use by another application", e.Action, e.Binding)
}

func (e *ErrBindingTaken) Unwrap() error { return e.Err }

// managedHotkey is everything Manager tracks for one registered Action:
// the binding it was registered with, the live OS handle, the callback
// to invoke, and the busy flag drain uses to serialize invocations.
type managedHotkey struct {
	binding Binding
	handle  hotkeyHandle
	fn      func()
	busy    atomic.Bool
}

// Manager owns the set of currently-registered global hotkeys, one per
// Action. The zero Manager is usable directly (all methods are safe to
// call on it; Register lazily initializes internal state), matching
// NewManager()'s result in every observable way.
type Manager struct {
	mu      sync.Mutex
	entries map[Action]*managedHotkey
}

// NewManager returns a ready-to-use Manager with no hotkeys registered.
func NewManager() *Manager {
	return &Manager{entries: make(map[Action]*managedHotkey)}
}

// Register binds Action a to Binding b and arms fn to run on every
// keydown, replacing a's previous binding (if any) only after the new
// one is confirmed live -- see swapLocked. fn must not be nil and b must
// not be the zero Binding.
//
// On success, Register starts a goroutine that drains the hotkey's
// keydown events and invokes fn once per press. Invocations are
// serialized per Action and never allowed to block that goroutine: fn
// runs in its own further goroutine, and while one invocation is still
// running, any keydown that arrives is DROPPED (not queued) rather than
// piling up or blocking -- a user mashing the snapshot hotkey while a
// slow snapshot is already in flight gets one snapshot, not a queue of
// them.
//
// On failure, Register returns *ErrBindingTaken and a's previous binding
// (if it had one) is left exactly as it was.
func (m *Manager) Register(a Action, b Binding, fn func()) error {
	if fn == nil {
		return fmt.Errorf("hotkeys: Register(%s): nil handler", a)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.swapLocked(a, b, fn)
}

// Rebind re-registers Action a (which must already be registered, via
// Register) under a new Binding, reusing its existing handler. If the
// new binding fails to register (typically *ErrBindingTaken), a's
// previous binding is left live and unchanged -- Rebind never leaves an
// action silently unbound.
func (m *Manager) Rebind(a Action, b Binding) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	old, ok := m.entries[a]
	if !ok {
		return fmt.Errorf("hotkeys: Rebind(%s): action is not registered (call Register first)", a)
	}
	return m.swapLocked(a, b, old.fn)
}

// swapLocked does the actual register-then-replace work shared by
// Register and Rebind. m.mu must already be held. It registers a brand
// new handle for (a, b, fn) FIRST; only once that succeeds does it store
// it in m.entries and unregister whatever handle a had before. This
// ordering is the entire safety property Rebind promises: a failure
// here never touches m.entries[a], so the old entry (if any) is
// untouched and Bindings() still reports it.
func (m *Manager) swapLocked(a Action, b Binding, fn func()) error {
	if b.IsZero() {
		return fmt.Errorf("hotkeys: %s: empty binding", a)
	}

	handle, err := newHotkey(b)
	if err != nil {
		return fmt.Errorf("hotkeys: %s: %w", a, err)
	}
	if err := handle.Register(); err != nil {
		return &ErrBindingTaken{Action: a, Binding: b, Err: err}
	}

	e := &managedHotkey{binding: b, handle: handle, fn: fn}

	old := m.entries[a]
	if m.entries == nil {
		m.entries = make(map[Action]*managedHotkey)
	}
	m.entries[a] = e
	go m.drain(e)

	if old != nil {
		_ = old.handle.Unregister()
	}
	return nil
}

// drain runs for the lifetime of one managedHotkey: it reads keydown
// events one at a time and, for each, either starts fn in its own
// goroutine (if no invocation of fn is currently running for this
// Action) or drops the event (if one is). It returns -- ending the
// goroutine -- once e.handle's keydown channel is closed, which
// hotkeyHandle's contract guarantees happens when Unregister completes.
func (m *Manager) drain(e *managedHotkey) {
	for range e.handle.Keydown() {
		if !e.busy.CompareAndSwap(false, true) {
			continue // an invocation is already running: drop this press
		}
		go func() {
			defer e.busy.Store(false)
			e.fn()
		}()
	}
}

// Unregister removes Action a's hotkey, if it has one. Unregistering an
// Action that was never registered (or already unregistered) is a no-op,
// not an error.
func (m *Manager) Unregister(a Action) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	e, ok := m.entries[a]
	if !ok {
		return nil
	}
	delete(m.entries, a)
	return e.handle.Unregister()
}

// UnregisterAll unregisters every currently-registered Action. It is
// safe to call on a zero Manager (nothing to do) and safe to call more
// than once (the second call finds nothing left to unregister).
func (m *Manager) UnregisterAll() {
	m.mu.Lock()
	defer m.mu.Unlock()

	for a, e := range m.entries {
		_ = e.handle.Unregister()
		delete(m.entries, a)
	}
}

// Bindings returns a snapshot of every currently-registered Action's
// Binding. Mutating the returned map does not affect m.
func (m *Manager) Bindings() map[Action]Binding {
	m.mu.Lock()
	defer m.mu.Unlock()

	out := make(map[Action]Binding, len(m.entries))
	for a, e := range m.entries {
		out[a] = e.binding
	}
	return out
}
