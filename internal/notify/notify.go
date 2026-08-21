// Package notify shows user feedback for a hotkey triggered action through
// two channels: a taskbar balloon via an IconBackend, and a system sound via
// MessageBeep. Balloons are suppressed while a game owns the display
// exclusively, so the sound cue is the only channel guaranteed to reach a
// player in fullscreen; settings copy should say so next to the sound toggle.
//
// This file has no _windows.go suffix but is Windows only: MessageBeep is
// loaded from user32.dll below.
package notify

import (
	"reflect"
	"sync"
	"sync/atomic"

	"golang.org/x/sys/windows"
)

// IconBackend is the balloon channel a Notifier shows Success/Info/Error
// through.
type IconBackend interface {
	ShowInfo(title, info string) error
	ShowError(title, info string) error
}

// golang.org/x/sys/windows does not wrap MessageBeep, so it is loaded
// directly from user32.dll here.
var (
	user32   = windows.NewLazySystemDLL("user32.dll")
	beepProc = user32.NewProc("MessageBeep")
)

// messageBeep calls the real Win32 MessageBeep. It is a package level var so
// tests can substitute a no-op and assert on the requested uType.
var messageBeep = func(uType uint32) {
	_, _, _ = beepProc.Call(uintptr(uType))
}

// Sound uType values MessageBeep accepts, one per Notifier severity so each
// is audibly distinct.
const (
	soundSuccess = windows.MB_ICONASTERISK
	soundInfo    = windows.MB_OK
	soundError   = windows.MB_ICONHAND
)

// Notifier shows a balloon (if it has a live tray icon) and/or plays a
// severity specific sound for a completed or failed action. The zero value
// is not usable; construct with New. Safe for concurrent use: every method
// may be called from any goroutine, including a background worker reporting
// a hotkey result while no window exists to marshal onto.
type Notifier struct {
	iconMu sync.Mutex
	icon   IconBackend
	sound  atomic.Bool
}

// New returns a Notifier that shows balloons through icon (if non-nil) and
// plays a sound on every call when soundEnabled is true.
func New(icon IconBackend, soundEnabled bool) *Notifier {
	n := &Notifier{}
	n.SetIcon(icon)
	n.sound.Store(soundEnabled)
	return n
}

// SetSoundEnabled toggles the sound cue independently of the balloon.
func (n *Notifier) SetSoundEnabled(enabled bool) {
	n.sound.Store(enabled)
}

// SetIcon attaches icon as the balloon channel, replacing whatever this
// Notifier was constructed with. Safe to call from any goroutine.
func (n *Notifier) SetIcon(icon IconBackend) {
	if isNilIcon(icon) {
		icon = nil
	}
	n.iconMu.Lock()
	n.icon = icon
	n.iconMu.Unlock()
}

// isNilIcon also catches a non-nil interface wrapping a nil pointer, which
// == nil would miss.
func isNilIcon(icon IconBackend) bool {
	if icon == nil {
		return true
	}
	v := reflect.ValueOf(icon)
	switch v.Kind() {
	case reflect.Ptr, reflect.Map, reflect.Slice, reflect.Chan, reflect.Func, reflect.Interface:
		return v.IsNil()
	default:
		return false
	}
}

// Success reports a completed action: an info balloon plus the success sound.
func (n *Notifier) Success(title, body string) {
	n.balloon(title, body, false)
	n.beep(soundSuccess)
}

// Info reports a neutral message: an info balloon plus the info sound.
func (n *Notifier) Info(title, body string) {
	n.balloon(title, body, false)
	n.beep(soundInfo)
}

// Error reports a failed action: an error balloon plus the error sound.
func (n *Notifier) Error(title, body string) {
	n.balloon(title, body, true)
	n.beep(soundError)
}

// balloon shows title/body via n.icon, if set. Display failures are not
// reported: this is best effort, the sound cue is the guarantee.
func (n *Notifier) balloon(title, body string, isError bool) {
	n.iconMu.Lock()
	icon := n.icon
	n.iconMu.Unlock()
	if icon == nil {
		return
	}
	if isError {
		_ = icon.ShowError(title, body)
		return
	}
	_ = icon.ShowInfo(title, body)
}

// beep plays uType via MessageBeep, unless sound is currently disabled.
func (n *Notifier) beep(uType uint32) {
	if !n.sound.Load() {
		return
	}
	messageBeep(uType)
}
