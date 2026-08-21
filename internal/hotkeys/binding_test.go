package hotkeys

import (
	"testing"

	"github.com/b0nes/sephiria-save-manager/internal/config"
)

// TestParseBindingRoundTrip covers the table from the build spec's Phase
// F section: a variety of inputs (mixed case, extra spaces, multiple
// modifiers) must parse to the expected Binding, and re-rendering that
// Binding with String() must produce the canonical form -- Ctrl, Alt,
// Shift, Win order, regardless of the order modifiers appeared in the
// input.
func TestParseBindingRoundTrip(t *testing.T) {
	tests := []struct {
		input string
		want  Binding
		want2 string // canonical String() form
	}{
		{"Ctrl+F5", Binding{Ctrl: true, Key: "F5"}, "Ctrl+F5"},
		{"ctrl + f5", Binding{Ctrl: true, Key: "F5"}, "Ctrl+F5"},
		{"Ctrl+Shift+F9", Binding{Ctrl: true, Shift: true, Key: "F9"}, "Ctrl+Shift+F9"},
		{"Alt+Win+A", Binding{Alt: true, Win: true, Key: "A"}, "Alt+Win+A"},
		// Canonical-order normalization: input order does not match
		// Ctrl,Alt,Shift,Win, but output order always does.
		{"Win+Shift+Alt+Ctrl+1", Binding{Ctrl: true, Alt: true, Shift: true, Win: true, Key: "1"}, "Ctrl+Alt+Shift+Win+1"},
		{"shift+ctrl+F10", Binding{Ctrl: true, Shift: true, Key: "F10"}, "Ctrl+Shift+F10"},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got, err := ParseBinding(tt.input)
			if err != nil {
				t.Fatalf("ParseBinding(%q): unexpected error: %v", tt.input, err)
			}
			if got != tt.want {
				t.Errorf("ParseBinding(%q) = %+v, want %+v", tt.input, got, tt.want)
			}
			if s := got.String(); s != tt.want2 {
				t.Errorf("ParseBinding(%q).String() = %q, want %q", tt.input, s, tt.want2)
			}
			// Reparsing the canonical form must reproduce the same
			// Binding -- a true round trip.
			reparsed, err := ParseBinding(tt.want2)
			if err != nil {
				t.Fatalf("ParseBinding(%q) [canonical form]: unexpected error: %v", tt.want2, err)
			}
			if reparsed != tt.want {
				t.Errorf("ParseBinding(%q) [canonical form] = %+v, want %+v", tt.want2, reparsed, tt.want)
			}
		})
	}
}

// TestParseBindingRejects covers every input ParseBinding must refuse:
// empty, modifiers with no key, an unrecognized key name, and more than
// one key token.
func TestParseBindingRejects(t *testing.T) {
	tests := []string{
		"",
		"   ",
		"Ctrl",
		"Ctrl+",
		"NotAKey",
		"Ctrl+F5+F6",
		"+F5",
		"Ctrl++F5",
	}

	for _, in := range tests {
		t.Run(in, func(t *testing.T) {
			if _, err := ParseBinding(in); err == nil {
				t.Errorf("ParseBinding(%q): want error, got nil", in)
			}
		})
	}
}

// TestIsZero checks the zero Binding reports IsZero true, and any parsed
// (necessarily non-empty) Binding reports it false.
func TestIsZero(t *testing.T) {
	var zero Binding
	if !zero.IsZero() {
		t.Errorf("zero Binding.IsZero() = false, want true")
	}

	b, err := ParseBinding("Ctrl+F5")
	if err != nil {
		t.Fatalf("ParseBinding: %v", err)
	}
	if b.IsZero() {
		t.Errorf("parsed Binding.IsZero() = true, want false")
	}
}

// TestDefaultBindingsParse checks that every hotkey binding string
// config.Default() ships is accepted by ParseBinding -- config and
// hotkeys must never drift out of sync on this point, since a default
// that fails to parse would silently leave an action unbound on first
// run.
func TestDefaultBindingsParse(t *testing.T) {
	cfg := config.Default()
	if len(cfg.Hotkeys) == 0 {
		t.Fatal("config.Default().Hotkeys is empty")
	}
	for action, raw := range cfg.Hotkeys {
		b, err := ParseBinding(raw)
		if err != nil {
			t.Errorf("ParseBinding(%q) for action %q: %v", raw, action, err)
			continue
		}
		if b.IsZero() {
			t.Errorf("ParseBinding(%q) for action %q: parsed to the zero Binding", raw, action)
		}
	}
}
