// Command SephiriaSaveManager snapshots, restores and edits Sephiria save
// data. This file wires together the single instance mutex and show-signal
// event (singleinstance.go), applog, config load, save directory resolution
// with the folder picker fallback, snapshot.DefaultRoot(), hotkey
// registration, and the Gio shell (ui/shell) with its real screens
// (ui/screens).
package main

import (
	"fmt"
	"os"
	"sync"

	"gioui.org/app"
	"gioui.org/io/system"
	"golang.org/x/sys/windows"

	"github.com/b0nes/sephiria-save-manager/internal/applog"
	"github.com/b0nes/sephiria-save-manager/internal/config"
	"github.com/b0nes/sephiria-save-manager/internal/hotkeys"
	"github.com/b0nes/sephiria-save-manager/internal/notify"
	"github.com/b0nes/sephiria-save-manager/internal/profile"
	"github.com/b0nes/sephiria-save-manager/internal/snapshot"
	"github.com/b0nes/sephiria-save-manager/ui/folderpicker"
	"github.com/b0nes/sephiria-save-manager/ui/screens"
	"github.com/b0nes/sephiria-save-manager/ui/shell"
	"github.com/b0nes/sephiria-save-manager/ui/theme"
	"github.com/b0nes/sephiria-save-manager/ui/tray"
)

// windowTitle is the Gio window's title bar text and the tray icon's
// tooltip prefix.
const windowTitle = "Sephiria Save Manager"

// windowManager owns the single, possibly-absent, OS-level Gio window this
// process shows at any moment. Gio's Windows backend does not intercept
// WM_CLOSE, so clicking the title bar's close button cannot be caught and
// turned into a hide; it really does destroy the OS window and end its Run
// loop. This is worked around, not avoided: the PROCESS keeps running
// (hotkeys stay registered, the tray icon stays live, and every screen's
// own in-memory state -- loaded documents, table selections, filter text --
// is untouched, since none of it lives on the window). "Show" (tray click,
// Ctrl+F11, or a second launch's signal) opens a brand new window against
// the SAME shell.Shell and screens if none is currently open, or raises the
// existing one (system.ActionRaise) if one already is. The net effect at
// the user's fingertips is exactly "closing hides to tray, hotkeys stay
// live" even though, underneath, it is closer to "destroy and recreate on
// demand" than a true hide.
type windowManager struct {
	mu  sync.Mutex
	win *app.Window
}

// requestShow raises the current window if one is open, or opens a new
// one against sh if not. Safe to call from any goroutine (tray callbacks
// and hotkey callbacks both run off the UI goroutine -- see
// internal/hotkeys.Manager's and ui/tray's own doc comments).
func (wm *windowManager) requestShow(sh *shell.Shell) {
	wm.mu.Lock()
	w := wm.win
	wm.mu.Unlock()
	if w != nil {
		w.Perform(system.ActionRaise)
		return
	}
	wm.open(sh)
}

// invalidate wakes the currently open window, if any, so a queued
// background result (see ui/screens' async/queueApply/drainPending
// pattern) gets applied on the next frame. Nil-safe when no window is
// open: the result is simply picked up the next time one opens.
func (wm *windowManager) invalidate() {
	wm.mu.Lock()
	w := wm.win
	wm.mu.Unlock()
	if w != nil {
		w.Invalidate()
	}
}

// open constructs a fresh *app.Window and drives it on its own goroutine
// (ui/shell.Run's own doc comment: each window's event loop runs off the
// app.Main goroutine) until it is destroyed, then clears wm.win so a
// later requestShow opens a new one instead of trying to raise a dead
// window.
func (wm *windowManager) open(sh *shell.Shell) {
	w := shell.NewWindow(windowTitle)
	wm.mu.Lock()
	wm.win = w
	wm.mu.Unlock()

	go func() {
		_ = runWindow(w, sh)
		wm.mu.Lock()
		if wm.win == w {
			wm.win = nil
		}
		wm.mu.Unlock()
	}()
}

func main() {
	// Single instance (the build spec Phase I), before anything else: if
	// another instance is already running, this signals it to show its
	// window and this process should exit immediately without doing any
	// of the rest of startup (no UI, no hotkeys, nothing). See
	// singleinstance.go for the mechanism and why it's built the way it
	// is.
	releaseInstance, ok, err := acquireSingleInstance(instanceMutexName, showEventName)
	if err != nil {
		fmt.Fprintf(os.Stderr, "SephiriaSaveManager: checking for another running instance: %v\n", err)
		os.Exit(1)
	}
	if !ok {
		// Another instance is already running; it's been signaled to show
		// itself. This is not a failure -- no error dialog, exit 0.
		os.Exit(0)
	}

	cfg, err := config.Load()
	if err != nil {
		fatalDialog("SephiriaSaveManager", fmt.Sprintf("Could not load settings: %v", err))
		os.Exit(1)
	}

	// NFR-6's rotating log. Open never returns an error -- see
	// internal/applog's package doc comment on "degrade silently".
	logger := applog.Open()

	saveDir, err := resolveSaveDir(cfg)
	if err != nil {
		os.Exit(1) // resolveSaveDir has already told the user why.
	}

	// snapshot.DefaultRoot(), never config.Dir() directly -- see
	// the build spec's Phase D section.
	root, err := snapshot.DefaultRoot()
	if err != nil {
		fatalDialog("SephiriaSaveManager", fmt.Sprintf("Could not resolve the snapshot store location: %v", err))
		os.Exit(1)
	}
	store := snapshot.NewStore(root, cfg.Key())

	liveSlots, initialSlot, err := resolveSlots(saveDir)
	if err != nil {
		fatalDialog("SephiriaSaveManager", err.Error())
		os.Exit(1)
	}

	// F5: a restore (or editor save) interrupted between its two moves
	// leaves a journal behind (internal/snapshot/journal.go). Offer
	// recovery before anything else opens.
	checkIncompleteRestores(store, saveDir, liveSlots, logger)

	// notify.New(nil, ...): the tray icon doesn't exist yet (it's built
	// below, after the screens and hotkeys) -- a nil icon simply skips
	// the balloon (see internal/notify's own doc comment).
	notifier := notify.New(nil, cfg.SoundEnabled)

	th := theme.New()
	wm := &windowManager{}

	snapScreen := screens.NewSnapshots(screens.Deps{
		Store: store, Config: cfg, Notifier: notifier, Logger: logger,
		SaveDir: saveDir, Slots: liveSlots, Slot: initialSlot,
		Invalidate: wm.invalidate,
	})
	editorScreen := screens.NewEditor(screens.EditorDeps{
		Store: store, Config: cfg, Notifier: notifier, Logger: logger,
		SaveDir: saveDir, Slots: liveSlots, Slot: initialSlot,
		SelectedForEditor: snapScreen.SelectedForEditor,
		Invalidate:        wm.invalidate,
	})

	// sh is declared before it's built so the hotkey entries and tray
	// handlers below can close over it: their "show the window" action
	// needs *shell.Shell, but *shell.Shell needs the Settings screen,
	// which needs the fully-registered hotkey entries first. The closures
	// only read sh when actually invoked (a hotkey press or a tray
	// click), always after this function has finished assigning it.
	var sh *shell.Shell

	hotkeyMgr := hotkeys.NewManager()
	entries := []screens.HotkeyEntry{
		{CfgKey: "snapshot", Action: hotkeys.ActionSnapshot, Label: "Snapshot", Fn: snapScreen.OnHotkeySnapshot},
		{CfgKey: "restore_latest", Action: hotkeys.ActionRestoreLatest, Label: "Restore latest", Fn: snapScreen.OnHotkeyRestoreLatest},
		{CfgKey: "undo", Action: hotkeys.ActionUndo, Label: "Undo", Fn: snapScreen.OnHotkeyUndo},
		{CfgKey: "show", Action: hotkeys.ActionShow, Label: "Show window", Fn: func() { wm.requestShow(sh) }},
	}
	registerHotkeys(hotkeyMgr, cfg, logger, notifier, entries)

	settingsScreen := screens.NewSettings(screens.SettingsDeps{
		Config: cfg, HotkeyMgr: hotkeyMgr, Notifier: notifier,
		SaveDir: saveDir, HotkeyEntries: entries,
		OnSaveDirChanged: func(dir string) {
			slots, slot, err := resolveSlots(dir)
			if err != nil {
				return // Settings already validated dir; a failure here is best-effort only.
			}
			snapScreen.SetSaveDir(dir, slots, slot)
			editorScreen.SetSaveDir(dir, slots, slot)
		},
	})
	// Now that hotkeyMgr has real registrations (registerHotkeys just
	// ran), correct the Settings screen's capture rows -- built a moment
	// ago from config.json's raw text alone -- to what's really live.
	settingsScreen.RefreshHotkeyDisplay()

	sh = shell.New(th, snapScreen, editorScreen, settingsScreen)
	sh.Logger = logger
	// EditorIndex is 1 in nav order (Snapshots, Editor, Settings) -- see
	// the shell.New call above.
	snapScreen.EditorIndex = 1
	snapScreen.Navigate = sh.Navigate

	// trayIcon is declared before tray.New so OnQuit below can close over
	// it: tray.New's own return value isn't assigned until after the
	// Handlers literal (containing OnQuit) has already been built, the
	// same forward-reference reason sh is predeclared above.
	var trayIcon *tray.Icon
	trayIcon, err = tray.New(windowTitle, tray.Handlers{
		OnShow:          func() { wm.requestShow(sh) },
		OnSnapshotNow:   snapScreen.OnHotkeySnapshot,
		OnRestoreLatest: snapScreen.OnHotkeyRestoreLatest,
		OnQuit: func() {
			// Quit from the tray is the only real exit; app.Main never
			// returns on Windows, so this goroutine's os.Exit is what
			// ends the process.
			//
			// Cleanup runs on its own goroutine: OnQuit fires on the
			// tray's message loop thread, and trayIcon.Close blocks
			// until that same thread pumps the WM_CLOSE it posts.
			// Closing inline here would block that thread from ever
			// pumping it, deadlocking against itself.
			go func() {
				hotkeyMgr.UnregisterAll()
				trayIcon.Close()
				releaseInstance()
				os.Exit(0)
			}()
		},
	})
	if err != nil {
		fatalDialog("SephiriaSaveManager", fmt.Sprintf("Could not create the tray icon: %v", err))
		os.Exit(1)
	}
	// Always clean up the tray icon on exit: Close removes it from the
	// shell (NIM_DELETE) so a ghost entry never lingers. The only paths
	// that end this process are the tray Quit handler above (which exits
	// before this ever runs) and an unhandled panic, so this is a
	// best-effort safety net registered for completeness, not the
	// primary cleanup path.
	defer trayIcon.Close()
	notifier.SetIcon(trayIcon)

	snapScreen.Start()

	// A second launch, from here on, wakes this instance and brings its
	// window to the front instead of starting a second process. See
	// singleinstance.go.
	if err := waitForShowSignal(showEventName, func() { wm.requestShow(sh) }); err != nil {
		// Best-effort only (see waitForShowSignal's doc comment): a
		// future second launch just won't be able to raise this window.
		fmt.Fprintf(os.Stderr, "SephiriaSaveManager: could not arm the second-launch signal: %v\n", err)
	}

	wm.open(sh)

	// app.Main must be called last and blocks forever on Windows (its own
	// doc comment); it is what actually pumps the platform message loop
	// every app.Window (present and future) needs.
	app.Main()
}

// runWindow drives w's event loop until the window is destroyed. It is a
// thin wrapper over ui/shell.Run today, kept as its own named function so a
// future per-frame hook has one place to live.
func runWindow(w *app.Window, sh *shell.Shell) error {
	return shell.Run(w, sh)
}

// resolveSlots lists dir's save slots and picks the initial one: only slots
// whose profile file actually exists are kept, and the initially selected
// slot comes from Options.xml (profile.SelectedSlot), falling back to the
// first available slot if that one isn't actually present.
func resolveSlots(dir string) (slots []profile.Slot, slot string, err error) {
	all, err := profile.Slots(dir)
	if err != nil {
		return nil, "", fmt.Errorf("listing save slots in %s: %w", dir, err)
	}
	var kept []profile.Slot
	for _, sl := range all {
		if sl.ProfileExists {
			kept = append(kept, sl)
		}
	}
	if len(kept) == 0 {
		return nil, "", fmt.Errorf("no SLOT1.sav, SLOT2.sav, or SLOT3.sav found in %s", dir)
	}
	selected := profile.SelectedSlot(dir)
	if !hasSlot(kept, selected) {
		selected = kept[0].Name
	}
	return kept, selected, nil
}

func hasSlot(slots []profile.Slot, name string) bool {
	for _, s := range slots {
		if s.Name == name {
			return true
		}
	}
	return false
}

// registerHotkeys registers the four built-in hotkey actions from cfg
// (falling back to config.Default's binding for any action missing or
// blank in cfg.Hotkeys). A binding that fails to register is reported via
// notifier and logged, and the app keeps running with that one action
// unbound rather than failing to start.
func registerHotkeys(mgr *hotkeys.Manager, cfg *config.Config, logger *applog.Logger, notifier *notify.Notifier, entries []screens.HotkeyEntry) {
	defaults := config.Default().Hotkeys
	for _, e := range entries {
		raw := cfg.Hotkeys[e.CfgKey]
		if raw == "" {
			raw = defaults[e.CfgKey]
		}
		binding, err := hotkeys.ParseBinding(raw)
		if err != nil {
			notifier.Error("Hotkey not set", fmt.Sprintf("%s (%q): %v", e.Action, raw, err))
			logger.Log("hotkey", "", "", "failed", fmt.Errorf("%s: parsing %q: %w", e.Action, raw, err))
			continue
		}
		if err := mgr.Register(e.Action, binding, e.Fn); err != nil {
			notifier.Error("Hotkey unavailable", err.Error())
			logger.Log("hotkey", "", "", "failed", err)
		}
	}
}

// resolveSaveDir determines which directory holds Sephiria's save files:
// cfg.SaveDirOverride if set, otherwise the auto-resolved known-folder
// location. If the resolved (or overridden) directory doesn't validate as
// a Sephiria save directory, this asks the user to pick one via
// ui/folderpicker instead of just failing outright, and persists a
// validated choice to config so they aren't asked again next launch.
func resolveSaveDir(cfg *config.Config) (string, error) {
	dir := cfg.SaveDirOverride
	if dir == "" {
		if d, err := profile.SaveDir(); err == nil {
			dir = d
		}
	}

	if dir != "" {
		if err := profile.Validate(dir); err == nil {
			return dir, nil
		}
	}

	for {
		picked, ok := folderpicker.Browse("Select your Sephiria save folder (contains SLOT1.sav, SLOT2.sav, or SLOT3.sav)", dir)
		if !ok {
			fatalDialog("SephiriaSaveManager", "No save directory selected. SephiriaSaveManager cannot start without one.")
			return "", fmt.Errorf("no save directory selected")
		}

		if err := profile.Validate(picked); err != nil {
			fatalDialog("That doesn't look like a Sephiria save folder",
				fmt.Sprintf("%v\n\nPick the folder that directly contains SLOT1.sav, SLOT2.sav, or SLOT3.sav.", err))
			dir = picked
			continue
		}

		cfg.SaveDirOverride = picked
		if err := cfg.Save(); err != nil {
			fatalDialog("SephiriaSaveManager", fmt.Sprintf("Could not save settings: %v", err))
		}
		return picked, nil
	}
}

// fatalDialog shows a plain Win32 MessageBoxW: used only before the Gio
// window exists (or after a fatal startup failure that means it never
// will), when there is no shell.Shell / screen to route an error modal
// through yet. golang.org/x/sys/windows wraps MessageBoxW directly, so no
// hand rolled DLL binding is needed here (unlike ui/tray and
// ui/folderpicker's own Shell_NotifyIconW / SHBrowseForFolderW, neither of
// which x/sys/windows wraps).
func fatalDialog(title, body string) {
	titlePtr, err := windows.UTF16PtrFromString(title)
	if err != nil {
		return
	}
	bodyPtr, err := windows.UTF16PtrFromString(body)
	if err != nil {
		return
	}
	_, _ = windows.MessageBox(0, bodyPtr, titlePtr, windows.MB_OK|windows.MB_ICONERROR)
}
