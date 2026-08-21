// This file (hotkeys_windows.go) is the real, Windows-only glue between
// Binding and golang.design/x/hotkey. A few of that library's behaviors are
// worth stating plainly, since they shape this file:
//
//   - hotkey.New(mods []Modifier, key Key) *Hotkey never fails; it just
//     builds the struct and its event channels. All the real work,
//     including any failure, happens in (*Hotkey).Register().
//   - On Windows, (*Hotkey).register() spawns its own goroutine that locks
//     an OS thread and runs its own polling loop to receive WM_HOTKEY, so
//     nothing in this package needs to pump a message loop or run on any
//     particular goroutine (unlike macOS, where the library requires the
//     mainthread package). Register() briefly blocks until that goroutine
//     completes the real Win32 RegisterHotKey call, then returns.
//   - A registration failure surfaces as one generic, unexported error --
//     there is no exported sentinel to errors.Is against -- so Manager
//     (see manager.go) treats ANY error from Register() as "this binding
//     is taken" and wraps it in *ErrBindingTaken, the only documented
//     failure mode.
//   - Key/Modifier constant NAMES differ by platform (ModAlt/ModWin here,
//     ModOption/ModCmd on darwin, Mod1..Mod5 on x11 with no ModAlt/ModWin
//     at all), which is why this file carries a windows build tag and
//     hotkeys_other.go never references any of these names.
//
// This file's _windows.go suffix restricts it to GOOS=windows implicitly,
// so no explicit //go:build tag is needed.
package hotkeys

import (
	"fmt"
	"strconv"

	"golang.design/x/hotkey"
)

// defaultNewHotkey is the production newHotkey: it maps b to
// golang.design/x/hotkey's Modifier/Key values and constructs (but does
// not yet register) the real OS handle.
func defaultNewHotkey(b Binding) (hotkeyHandle, error) {
	key, ok := hotkeyKeyFor(b.Key)
	if !ok {
		return nil, fmt.Errorf("hotkeys: %q is not a key golang.design/x/hotkey recognizes on Windows", b.Key)
	}

	var mods []hotkey.Modifier
	if b.Ctrl {
		mods = append(mods, hotkey.ModCtrl)
	}
	if b.Alt {
		mods = append(mods, hotkey.ModAlt)
	}
	if b.Shift {
		mods = append(mods, hotkey.ModShift)
	}
	if b.Win {
		mods = append(mods, hotkey.ModWin)
	}

	hk := hotkey.New(mods, key)
	w := &winHotkey{hk: hk, down: make(chan struct{})}

	// Forward hk's own (unbounded, never-blocking-the-producer -- see
	// golang.design/x/hotkey's newEventChan) keydown channel onto our
	// plain struct{} channel. This goroutine exits, closing w.down, once
	// hk.Keydown() closes -- which golang.design/x/hotkey does inside
	// Unregister(). Starting it here (before Register is even called) is
	// fine: hk.Keydown() is valid immediately after hotkey.New.
	go func() {
		for range hk.Keydown() {
			w.down <- struct{}{}
		}
		close(w.down)
	}()

	return w, nil
}

// winHotkey adapts *hotkey.Hotkey to the hotkeyHandle interface Manager
// uses.
type winHotkey struct {
	hk   *hotkey.Hotkey
	down chan struct{}
}

func (w *winHotkey) Register() error          { return w.hk.Register() }
func (w *winHotkey) Unregister() error        { return w.hk.Unregister() }
func (w *winHotkey) Keydown() <-chan struct{} { return w.down }

// hotkeyKeyFor maps a canonical Binding.Key string (as produced by
// ParseBinding / canonicalKeyName in binding.go: a single letter, a
// single digit, "F1".."F20", or one of the names in namedKeys) to the
// matching golang.design/x/hotkey virtual-key constant. It returns false
// for anything canonicalKeyName would never produce.
func hotkeyKeyFor(name string) (hotkey.Key, bool) {
	if len(name) == 1 {
		c := name[0]
		switch {
		case c >= 'A' && c <= 'Z':
			// VK_A..VK_Z are contiguous and ASCII-aligned (0x41-0x5A).
			return hotkey.KeyA + hotkey.Key(c-'A'), true
		case c >= '0' && c <= '9':
			// VK_0..VK_9 are contiguous and ASCII-aligned (0x30-0x39).
			return hotkey.Key0 + hotkey.Key(c-'0'), true
		}
	}

	if len(name) >= 2 && name[0] == 'F' {
		if n, err := strconv.Atoi(name[1:]); err == nil {
			if k, ok := fKeys[n]; ok {
				return k, true
			}
		}
	}

	if k, ok := namedHotkeyKeys[name]; ok {
		return k, true
	}

	return 0, false
}

var fKeys = map[int]hotkey.Key{
	1: hotkey.KeyF1, 2: hotkey.KeyF2, 3: hotkey.KeyF3, 4: hotkey.KeyF4,
	5: hotkey.KeyF5, 6: hotkey.KeyF6, 7: hotkey.KeyF7, 8: hotkey.KeyF8,
	9: hotkey.KeyF9, 10: hotkey.KeyF10, 11: hotkey.KeyF11, 12: hotkey.KeyF12,
	13: hotkey.KeyF13, 14: hotkey.KeyF14, 15: hotkey.KeyF15, 16: hotkey.KeyF16,
	17: hotkey.KeyF17, 18: hotkey.KeyF18, 19: hotkey.KeyF19, 20: hotkey.KeyF20,
}

var namedHotkeyKeys = map[string]hotkey.Key{
	"Space":  hotkey.KeySpace,
	"Enter":  hotkey.KeyReturn,
	"Escape": hotkey.KeyEscape,
	"Tab":    hotkey.KeyTab,
	"Delete": hotkey.KeyDelete,
	"Up":     hotkey.KeyUp,
	"Down":   hotkey.KeyDown,
	"Left":   hotkey.KeyLeft,
	"Right":  hotkey.KeyRight,
}
