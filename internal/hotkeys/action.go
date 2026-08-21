package hotkeys

// Action identifies one of the fixed set of things a global hotkey can
// trigger. main.go wires each Action to real UI behavior (taking a
// snapshot, restoring, etc.); this package only knows the name and lets
// callers attach an arbitrary func() to it via Manager.Register.
type Action string

// The four built-in actions, matching the four keys config.Default's
// Hotkeys map uses ("snapshot", "restore_latest", "undo", "show") --
// keep these string values in sync with internal/config's Default if
// either ever changes.
const (
	ActionSnapshot      Action = "snapshot"
	ActionRestoreLatest Action = "restore_latest"
	ActionUndo          Action = "undo"
	ActionShow          Action = "show"
)
