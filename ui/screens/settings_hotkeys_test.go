package screens

import (
	"testing"

	"gioui.org/io/key"
)

// TestGioKeyTokenLettersDigits checks the ASCII-aligned fast path (letters
// and digits) round-trip to the exact single-character token
// hotkeys.ParseBinding expects.
func TestGioKeyTokenLettersDigits(t *testing.T) {
	cases := map[key.Name]string{
		"A": "A", "Z": "Z", "M": "M",
		"0": "0", "9": "9", "5": "5",
	}
	for name, want := range cases {
		got, ok := gioKeyToken(name)
		if !ok {
			t.Errorf("gioKeyToken(%q) ok = false, want true", name)
			continue
		}
		if got != want {
			t.Errorf("gioKeyToken(%q) = %q, want %q", name, got, want)
		}
	}
}

// TestGioKeyTokenFunctionKeys checks F1..F12, the full range Gio's Windows
// backend defines a named key.Name constant for -- see the file doc
// comment on settings_hotkeys.go for why F13+ is out of reach here.
func TestGioKeyTokenFunctionKeys(t *testing.T) {
	cases := []key.Name{
		key.NameF1, key.NameF2, key.NameF3, key.NameF4, key.NameF5, key.NameF6,
		key.NameF7, key.NameF8, key.NameF9, key.NameF10, key.NameF11, key.NameF12,
	}
	for _, name := range cases {
		got, ok := gioKeyToken(name)
		if !ok {
			t.Fatalf("gioKeyToken(%q) ok = false, want true", name)
		}
		if got != string(name) {
			t.Errorf("gioKeyToken(%q) = %q, want %q", name, got, string(name))
		}
	}
}

// TestGioKeyTokenNamedKeys checks the handful of non-alphanumeric keys this
// app supports (matching the token spellings internal/hotkeys.
// canonicalKeyName's namedKeys table accepts).
func TestGioKeyTokenNamedKeys(t *testing.T) {
	cases := map[key.Name]string{
		key.NameSpace:          "Space",
		key.NameReturn:         "Enter",
		key.NameEnter:          "Enter",
		key.NameTab:            "Tab",
		key.NameDeleteBackward: "Delete",
		key.NameDeleteForward:  "Delete",
		key.NameUpArrow:        "Up",
		key.NameDownArrow:      "Down",
		key.NameLeftArrow:      "Left",
		key.NameRightArrow:     "Right",
	}
	for name, want := range cases {
		got, ok := gioKeyToken(name)
		if !ok {
			t.Errorf("gioKeyToken(%q) ok = false, want true", name)
			continue
		}
		if got != want {
			t.Errorf("gioKeyToken(%q) = %q, want %q", name, got, want)
		}
	}
}

// TestGioKeyTokenUnrecognizedKey checks a key.Name with no corresponding
// token (e.g. Home, or a shifted symbol) reports ok == false rather than
// some garbage token.
func TestGioKeyTokenUnrecognizedKey(t *testing.T) {
	cases := []key.Name{key.NameHome, key.NameEnd, key.NamePageUp, "!", "@"}
	for _, name := range cases {
		if _, ok := gioKeyToken(name); ok {
			t.Errorf("gioKeyToken(%q) ok = true, want false", name)
		}
	}
}

// TestIsModifierName checks every bare modifier key press this app cares
// about is classified as a modifier (capture must wait past it, not treat
// it as the completed combination), and that a handful of ordinary keys
// are not.
func TestIsModifierName(t *testing.T) {
	modifiers := []key.Name{key.NameCtrl, key.NameShift, key.NameAlt, key.NameSuper, key.NameCommand}
	for _, name := range modifiers {
		if !isModifierName(name) {
			t.Errorf("isModifierName(%q) = false, want true", name)
		}
	}

	nonModifiers := []key.Name{"A", "5", key.NameF1, key.NameSpace, key.NameEscape, key.NameReturn}
	for _, name := range nonModifiers {
		if isModifierName(name) {
			t.Errorf("isModifierName(%q) = true, want false", name)
		}
	}
}

// TestDefaultHotkeyBindingText checks the fallback text a fresh capture
// row shows when config.json has no binding for that action yet matches
// config.Default's binding for the same key -- the same default main.go's
// startup registration falls back to, so what the Settings screen
// displays before any rebind never lies about what's actually registered.
func TestDefaultHotkeyBindingText(t *testing.T) {
	cases := map[string]string{
		"snapshot":       "Ctrl+F5",
		"restore_latest": "Ctrl+F9",
		"undo":           "Ctrl+F10",
		"show":           "Ctrl+F11",
	}
	for cfgKey, want := range cases {
		if got := defaultHotkeyBindingText(cfgKey); got != want {
			t.Errorf("defaultHotkeyBindingText(%q) = %q, want %q", cfgKey, got, want)
		}
	}
}
