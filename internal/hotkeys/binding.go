// Package hotkeys registers global (system-wide) keyboard shortcuts via
// golang.design/x/hotkey and dispatches them to application callbacks
// through Manager. It owns parsing/formatting of the human-typed binding
// strings that live in config.json ("Ctrl+F5") and the OS registration
// mechanics; it has no idea what a "snapshot" or "restore" actually does --
// the caller supplies that as a plain func() via Manager.Register.
//
// The actual golang.design/x/hotkey calls (and therefore everything that
// references its Key/Modifier constants) live behind an unexported
// package-level func var, newHotkey, whose real implementation is
// Windows-only -- see hotkeys_windows.go for why (the constant sets
// differ per platform in ways that don't even share names) and
// hotkeys_other.go for the non-Windows stub that keeps this package
// buildable on any GOOS. Tests substitute newHotkey with a fake so that
// running `go test` never registers a real system-wide hotkey -- the same
// pattern internal/snapshot uses for sephiriaRunning and moveFile.
package hotkeys

import (
	"fmt"
	"strconv"
	"strings"
)

// Binding is a parsed key combination: up to four modifiers plus exactly
// one key, e.g. "Ctrl+Shift+F9". The zero value (IsZero() == true) means
// "no binding".
type Binding struct {
	Ctrl, Alt, Shift, Win bool
	Key                   string // canonical form: "F5", "A", "1", "Space", ...
}

// namedKeys maps a case-insensitive alias to the canonical spelling
// ParseBinding stores in Binding.Key and String() renders. Letters,
// digits, and F1-F20 are handled programmatically in canonicalKeyName
// below; this table covers everything else golang.design/x/hotkey's
// Windows build defines a named constant for (see hotkeys_windows.go).
var namedKeys = map[string]string{
	"SPACE":  "Space",
	"ENTER":  "Enter",
	"RETURN": "Enter",
	"ESC":    "Escape",
	"ESCAPE": "Escape",
	"TAB":    "Tab",
	"DEL":    "Delete",
	"DELETE": "Delete",
	"UP":     "Up",
	"DOWN":   "Down",
	"LEFT":   "Left",
	"RIGHT":  "Right",
}

// canonicalKeyName reports the canonical spelling of a key token
// (case-insensitive on input), and whether it names a recognized key at
// all. Recognized: single letters A-Z, single digits 0-9, F1 through
// F20 (golang.design/x/hotkey's Windows build has no F21+ constants --
// see hotkeys_windows.go), and the named keys in namedKeys.
func canonicalKeyName(tok string) (string, bool) {
	upper := strings.ToUpper(tok)

	if len(upper) == 1 {
		c := upper[0]
		if (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') {
			return string(c), true
		}
	}

	if len(upper) >= 2 && upper[0] == 'F' {
		if n, err := strconv.Atoi(upper[1:]); err == nil && n >= 1 && n <= 20 {
			return "F" + strconv.Itoa(n), true
		}
	}

	if canon, ok := namedKeys[upper]; ok {
		return canon, true
	}

	return "", false
}

// ParseBinding parses a human-typed binding string such as "Ctrl+F5" into
// a Binding. It is case-insensitive and tolerant of spaces around the
// "+" separators ("ctrl + f5" parses identically to "Ctrl+F5"). Modifier
// tokens are "ctrl"/"control", "alt", "shift", and "win"/"windows" --
// order in the input does not matter, String() always renders them back
// in canonical Ctrl, Alt, Shift, Win order.
//
// Exactly one non-modifier token is required and it must name a
// recognized key (see canonicalKeyName): ParseBinding rejects an empty
// string, modifiers with no key ("Ctrl", "Ctrl+"), an unrecognized key
// name ("NotAKey"), and more than one key token ("Ctrl+F5+F6").
func ParseBinding(s string) (Binding, error) {
	raw := strings.TrimSpace(s)
	if raw == "" {
		return Binding{}, fmt.Errorf("hotkeys: ParseBinding(%q): empty binding", s)
	}

	var b Binding
	var keyTok string
	haveKey := false

	for _, part := range strings.Split(raw, "+") {
		tok := strings.TrimSpace(part)
		if tok == "" {
			return Binding{}, fmt.Errorf("hotkeys: ParseBinding(%q): empty segment between '+'", s)
		}

		switch strings.ToUpper(tok) {
		case "CTRL", "CONTROL":
			b.Ctrl = true
		case "ALT":
			b.Alt = true
		case "SHIFT":
			b.Shift = true
		case "WIN", "WINDOWS":
			b.Win = true
		default:
			if haveKey {
				return Binding{}, fmt.Errorf("hotkeys: ParseBinding(%q): more than one key (%q and %q)", s, keyTok, tok)
			}
			canon, ok := canonicalKeyName(tok)
			if !ok {
				return Binding{}, fmt.Errorf("hotkeys: ParseBinding(%q): unrecognized key %q", s, tok)
			}
			keyTok = canon
			haveKey = true
		}
	}

	if !haveKey {
		return Binding{}, fmt.Errorf("hotkeys: ParseBinding(%q): no key given (modifiers only)", s)
	}

	b.Key = keyTok
	return b, nil
}

// String renders b in canonical form: modifiers in Ctrl, Alt, Shift, Win
// order, joined with "+", followed by the key. The zero Binding renders
// as "" (its Key is empty, so nothing is appended).
func (b Binding) String() string {
	var parts []string
	if b.Ctrl {
		parts = append(parts, "Ctrl")
	}
	if b.Alt {
		parts = append(parts, "Alt")
	}
	if b.Shift {
		parts = append(parts, "Shift")
	}
	if b.Win {
		parts = append(parts, "Win")
	}
	if b.Key != "" {
		parts = append(parts, b.Key)
	}
	return strings.Join(parts, "+")
}

// IsZero reports whether b is the zero value: no modifiers and no key,
// i.e. "no binding".
func (b Binding) IsZero() bool {
	return !b.Ctrl && !b.Alt && !b.Shift && !b.Win && b.Key == ""
}
