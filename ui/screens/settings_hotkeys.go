// This file (settings_hotkeys.go) is the Settings screen's hotkey capture
// rows: one read-only display box plus a "Change..." button per built-in
// action, and the logic that turns "the user pressed a key combination
// while a row was armed" into a hotkeys.Binding and applies it via
// internal/hotkeys.Manager.Rebind (falling back to Register the one time
// an action was never successfully registered at startup -- see
// rebindHotkey).
//
// Gio has no key-down callback to hook directly; this instead requests
// keyboard focus on the row when capture is armed
// (gtx.Execute(key.FocusCmd{...})) and polls gtx.Event with an empty-Name
// key.Filter (io/key's Filter.Name doc comment: "the empty Name matches
// every key not matched by any other filter"), which matches every key
// press while that row holds focus. gioKeyToken and isModifierName below
// take a plain gioui.org/io/key.Name, not a Gio widget, so they -- and
// settings_hotkeys_test.go, which exercises them -- need no display.
//
// One real capability gap, worth calling out: Gio's key.Name for a shifted
// printable key reports the SHIFTED character (e.g. Shift+1 reports "!",
// not "1" -- see io/key/key.go's doc comment), and gioui.org's Windows
// backend only defines named constants up to F12 (NameF1..NameF12), not
// F13-F24. Every one of this app's default bindings is an unshifted F-key
// (Ctrl+F5/F9/F10/F11), which capture correctly; a from-scratch rebind to
// F13+ or a Shift-bearing digit/symbol combination cannot be captured this
// way (golang.design/x/hotkey itself has the same F21-F24 gap, so this is
// not a new limitation).
package screens

import (
	"errors"
	"fmt"
	"image"
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/b0nes/sephiria-save-manager/internal/config"
	"github.com/b0nes/sephiria-save-manager/internal/hotkeys"
	"github.com/b0nes/sephiria-save-manager/ui/theme"
)

// defaultHotkeyBindingText looks up cfgKey's built-in default binding
// string (e.g. "Ctrl+F5") from config.Default, for a capture row whose
// config.json entry is blank -- mirrors main.go's startup registration,
// which falls back to the exact same default for the exact same reason.
func defaultHotkeyBindingText(cfgKey string) string {
	return config.Default().Hotkeys[cfgKey]
}

// HotkeyEntry describes one of the built-in hotkey actions the Settings
// screen offers a capture row for: its config.json key, its
// internal/hotkeys.Action identifier, a human label, and the callback to
// arm if Manager.Rebind's fast path can't be used because the action was
// never successfully registered at startup (see rebindHotkey). main.go
// builds the four built-in entries and passes them in via SettingsDeps,
// since the callbacks themselves (taking a snapshot, restoring, showing the
// window) belong to main.go's wiring, not to this screen.
type HotkeyEntry struct {
	CfgKey string
	Action hotkeys.Action
	Label  string
	Fn     func()
}

// hotkeyRow is one action's capture row state.
type hotkeyRow struct {
	entry HotkeyEntry

	display  string // currently shown binding text, or the capture prompt while armed
	armed    bool
	prevText string

	changeBtn widget.Clickable
}

func newHotkeyRow(entry HotkeyEntry, initial string) *hotkeyRow {
	return &hotkeyRow{entry: entry, display: initial}
}

// RefreshHotkeyDisplay syncs every row's displayed text with what's
// actually registered right now (Manager.Bindings()), showing "Not set"
// for an action main.go's startup registration was unable to register at
// all. Call once, after registering hotkeys.
func (s *Settings) RefreshHotkeyDisplay() {
	bindings := s.hotkeyMgr.Bindings()
	for _, row := range s.hotkeyRows {
		if row.armed {
			continue
		}
		if b, ok := bindings[row.entry.Action]; ok {
			row.display = b.String()
		} else {
			row.display = "Not set"
		}
	}
}

func (s *Settings) armHotkeyCapture(gtx layout.Context, row *hotkeyRow) {
	row.armed = true
	row.prevText = row.display
	row.display = "Press a key combination... (Esc to cancel)"
	gtx.Execute(key.FocusCmd{Tag: row})
}

// pollHotkeyCapture drains key events targeting row (registered via
// event.Op in layoutKeyCaptureBox), acting on them only while row is
// armed.
func (s *Settings) pollHotkeyCapture(gtx layout.Context, row *hotkeyRow) {
	for {
		evt, ok := gtx.Event(key.FocusFilter{Target: row}, key.Filter{Focus: row, Name: ""})
		if !ok {
			break
		}
		switch e := evt.(type) {
		case key.FocusEvent:
			if !e.Focus && row.armed {
				row.armed = false
				row.display = row.prevText
			}
		case key.Event:
			if !row.armed || e.State != key.Press {
				continue
			}
			if e.Name == key.NameEscape {
				row.armed = false
				row.display = row.prevText
				continue
			}
			if isModifierName(e.Name) {
				continue // still waiting for the real key
			}
			tok, ok := gioKeyToken(e.Name)
			if !ok {
				continue // not a key this app's hotkeys package recognizes; stay armed
			}

			var parts []string
			if e.Modifiers.Contain(key.ModCtrl) {
				parts = append(parts, "Ctrl")
			}
			if e.Modifiers.Contain(key.ModAlt) {
				parts = append(parts, "Alt")
			}
			if e.Modifiers.Contain(key.ModShift) {
				parts = append(parts, "Shift")
			}
			if e.Modifiers.Contain(key.ModSuper) {
				parts = append(parts, "Win")
			}
			parts = append(parts, tok)
			row.armed = false

			binding, err := hotkeys.ParseBinding(strings.Join(parts, "+"))
			if err != nil {
				row.display = row.prevText
				s.showError("Hotkey", err.Error())
				continue
			}
			s.applyHotkeyRebind(row, binding)
		}
	}
}

// rebindHotkey applies b to entry's action, preferring Manager.Rebind (its
// safety guarantee -- the previous binding stays live on failure -- is
// exactly what this screen surfaces) but falling back to Manager.Register
// when the action was never successfully registered in the first place.
func (s *Settings) rebindHotkey(entry HotkeyEntry, b hotkeys.Binding) error {
	if _, ok := s.hotkeyMgr.Bindings()[entry.Action]; ok {
		return s.hotkeyMgr.Rebind(entry.Action, b)
	}
	return s.hotkeyMgr.Register(entry.Action, b, entry.Fn)
}

// applyHotkeyRebind is rebindHotkey's caller-facing half: on success, it
// persists the new binding to config, re-displays it, and confirms via a
// notification, all immediately. On *hotkeys.ErrBindingTaken (or any other
// failure), it names which action failed and that the combination is in
// use, and restores the display to row.prevText -- the previous binding,
// which rebindHotkey guarantees is still live.
func (s *Settings) applyHotkeyRebind(row *hotkeyRow, b hotkeys.Binding) {
	err := s.rebindHotkey(row.entry, b)
	if err != nil {
		var taken *hotkeys.ErrBindingTaken
		if errors.As(err, &taken) {
			s.showError("Hotkey unavailable", fmt.Sprintf(
				"%s can't use %s - that combination is already in use (by another action in this app, or another application). %s keeps its previous binding: %s.",
				row.entry.Label, b, row.entry.Label, row.prevText))
		} else {
			s.showError("Hotkey unavailable", err.Error())
		}
		row.display = row.prevText
		return
	}

	s.cfg.Hotkeys[row.entry.CfgKey] = b.String()
	s.saveConfig()
	row.display = b.String()
	s.notifier.Info("Hotkey updated", fmt.Sprintf("%s is now %s.", row.entry.Label, b.String()))
}

// layoutKeyCaptureBox draws row's current display text inside a bordered
// box (the same BorderStrong-hairline treatment ui/screens/dialogs.go's
// renameEditorField and widgets.go's boxedTextField use) and registers it
// as an event.Op target every frame, so key.FocusCmd/key.Filter can
// address it by its own identity (row) regardless of whether capture is
// currently armed.
func layoutKeyCaptureBox(gtx layout.Context, th *theme.Theme, row *hotkeyRow) layout.Dimensions {
	widthPx := gtx.Dp(220)
	heightPx := gtx.Dp(th.Tokens.ButtonHeight)
	gtx.Constraints = layout.Exact(image.Pt(widthPx, heightPx))

	dims := layout.Stack{}.Layout(gtx,
		layout.Expanded(func(gtx layout.Context) layout.Dimensions {
			size := gtx.Constraints.Min
			paint.FillShape(gtx.Ops, th.Tokens.LineStrong, clip.Rect{Max: size}.Op())
			hair := 1
			inner := size.Sub(image.Pt(hair, hair))
			if inner.X < 0 {
				inner.X = 0
			}
			if inner.Y < 0 {
				inner.Y = 0
			}
			paint.FillShape(gtx.Ops, th.Tokens.Card, clip.Rect{Min: image.Pt(hair, hair), Max: inner}.Op())
			return layout.Dimensions{Size: size}
		}),
		layout.Stacked(func(gtx layout.Context) layout.Dimensions {
			return layout.UniformInset(theme.Space8).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
				lbl := material.Label(th.Material, th.Tokens.Body.Size, row.display)
				lbl.Color = th.Tokens.Ink
				lbl.MaxLines = 1
				return lbl.Layout(gtx)
			})
		}),
	)

	defer clip.Rect{Max: dims.Size}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, row)
	return dims
}

// --- pure key classification (see the file doc comment) ---

// isModifierName reports whether name is a bare modifier key press
// (Ctrl/Shift/Alt/Super/Command alone) -- capture ignores these and keeps
// waiting for the actual key that completes the combination.
func isModifierName(name key.Name) bool {
	switch name {
	case key.NameCtrl, key.NameShift, key.NameAlt, key.NameSuper, key.NameCommand:
		return true
	default:
		return false
	}
}

// gioKeyToken maps a Gio key.Name to the token spelling
// internal/hotkeys.ParseBinding accepts for it (e.g. "F5", "A", "Escape").
// ok is false for any key with no corresponding token (e.g. Home/End, a
// media key, or -- see the file doc comment -- an F-key beyond F12).
func gioKeyToken(name key.Name) (string, bool) {
	s := string(name)
	if len(s) == 1 {
		r := s[0]
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			return s, true
		}
		return "", false
	}
	switch name {
	case key.NameF1, key.NameF2, key.NameF3, key.NameF4, key.NameF5, key.NameF6,
		key.NameF7, key.NameF8, key.NameF9, key.NameF10, key.NameF11, key.NameF12:
		return s, true
	case key.NameSpace:
		return "Space", true
	case key.NameReturn, key.NameEnter:
		return "Enter", true
	case key.NameTab:
		return "Tab", true
	case key.NameDeleteBackward, key.NameDeleteForward:
		return "Delete", true
	case key.NameUpArrow:
		return "Up", true
	case key.NameDownArrow:
		return "Down", true
	case key.NameLeftArrow:
		return "Left", true
	case key.NameRightArrow:
		return "Right", true
	}
	return "", false
}
