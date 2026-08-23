// App wiring: config, applog, save directory resolution, snapshot store,
// tray icon, notifier, global hotkeys, and the game-process poller.
// Frontend-callable methods live in bindings.go.
package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/b0nes/sephiria-save-manager/internal/applog"
	"github.com/b0nes/sephiria-save-manager/internal/config"
	"github.com/b0nes/sephiria-save-manager/internal/hotkeys"
	"github.com/b0nes/sephiria-save-manager/internal/notify"
	"github.com/b0nes/sephiria-save-manager/internal/profile"
	"github.com/b0nes/sephiria-save-manager/internal/snapshot"
	"github.com/b0nes/sephiria-save-manager/internal/winproc"
	"github.com/b0nes/sephiria-save-manager/internal/tray"
)

const appVersion = "2.0.0"

// App is the Wails-bound application object. One instance per process.
type App struct {
	ctx context.Context

	mu         sync.Mutex // guards the mutable fields below
	cfg        *config.Config
	saveDir    string
	saveDirErr string
	slots      []profile.Slot
	activeSlot string
	ui         uiState

	store     *snapshot.Store
	storeRoot string
	logger    *applog.Logger
	notifier  *notify.Notifier
	hotkeyMgr *hotkeys.Manager
	trayIcon  *tray.Icon

	pollStop chan struct{}

	// gameRunning is the poller's last observation, for change detection.
	gameRunning bool
}

func NewApp() *App {
	return &App{}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	a.logger = applog.Open()

	fresh := !configFileExists()
	cfg, err := config.Load()
	if err != nil {
		// A corrupt config.json should not kill the app; run on defaults
		// and surface it in the log.
		a.logger.Log("config", "", "", "failed", err)
		cfg = config.Default()
	}
	if fresh {
		// Restore while the game runs is the ordinary path: quit to the
		// main menu, restore, load from the menu. internal/config is
		// frozen with a cautious default, so flip it here, only on a
		// fresh install, never over an existing user's choice.
		cfg.AllowRestoreWhileGameRunning = true
		if err := cfg.Save(); err != nil {
			a.logger.Log("config", "", "", "failed", err)
		}
	}
	a.cfg = cfg

	a.ui = loadUIState(uiStateDir())

	root, err := snapshot.DefaultRoot()
	if err != nil {
		// Without a store root nothing below works; keep the app up so the
		// frontend can show the error.
		a.saveDirErr = fmt.Sprintf("Could not resolve the snapshot store location: %v", err)
		return
	}
	a.store = snapshot.NewStore(root, cfg.Key())
	a.storeRoot = root

	a.resolveSaveDir()

	a.notifier = notify.New(nil, cfg.SoundEnabled)

	icon, err := tray.New(windowTitle, tray.Handlers{
		OnShow:          a.showWindow,
		OnSnapshotNow:   a.hotkeySnapshot,
		OnRestoreLatest: a.hotkeyRestoreLatest,
		OnQuit:          a.quit,
	})
	if err != nil {
		a.logger.Log("tray", "", "", "failed", err)
	} else {
		a.trayIcon = icon
		a.notifier.SetIcon(icon)
	}

	a.hotkeyMgr = hotkeys.NewManager()
	a.registerHotkeys()

	a.pollStop = make(chan struct{})
	go a.pollGame()
}

func (a *App) shutdown(ctx context.Context) {
	if a.pollStop != nil {
		close(a.pollStop)
	}
	if a.hotkeyMgr != nil {
		a.hotkeyMgr.UnregisterAll()
	}
	if a.trayIcon != nil {
		a.trayIcon.Close()
	}
}

func (a *App) onSecondInstance(data options.SecondInstanceData) {
	a.showWindow()
}

func (a *App) showWindow() {
	if a.ctx == nil {
		return
	}
	runtime.WindowShow(a.ctx)
	runtime.WindowUnminimise(a.ctx)
}

// quit is the tray menu's Quit: the only deliberate exit path. Cleanup
// runs off the tray thread because Icon.Close blocks until the tray's own
// message loop drains, which would deadlock inline (see main.go on master).
func (a *App) quit() {
	go func() {
		if a.hotkeyMgr != nil {
			a.hotkeyMgr.UnregisterAll()
		}
		if a.trayIcon != nil {
			a.trayIcon.Close()
		}
		runtime.Quit(a.ctx)
	}()
}

// resolveSaveDir fills saveDir/saveDirErr/slots/activeSlot from config or
// auto-resolution. Callers hold no lock; this takes it.
func (a *App) resolveSaveDir() {
	a.mu.Lock()
	defer a.mu.Unlock()

	dir := a.cfg.SaveDirOverride
	if dir == "" {
		if d, err := profile.SaveDir(); err == nil {
			dir = d
		}
	}
	a.applySaveDirLocked(dir)
}

// applySaveDirLocked validates dir and, when valid, loads its slots and
// picks the active one. Caller holds a.mu.
func (a *App) applySaveDirLocked(dir string) {
	a.saveDir = dir
	a.saveDirErr = ""
	a.slots = nil
	if dir == "" {
		a.saveDirErr = "No Sephiria save folder found."
		return
	}
	if err := profile.Validate(dir); err != nil {
		a.saveDirErr = err.Error()
		return
	}
	all, err := profile.Slots(dir)
	if err != nil {
		a.saveDirErr = fmt.Sprintf("listing save slots: %v", err)
		return
	}
	var kept []profile.Slot
	for _, sl := range all {
		if sl.ProfileExists {
			kept = append(kept, sl)
		}
	}
	if len(kept) == 0 {
		a.saveDirErr = fmt.Sprintf("no SLOT1.sav, SLOT2.sav, or SLOT3.sav found in %s", dir)
		return
	}
	a.slots = kept

	want := a.ui.ActiveSlot
	if !slotExists(kept, want) {
		want = profile.SelectedSlot(dir)
	}
	if !slotExists(kept, want) {
		want = kept[0].Name
	}
	a.activeSlot = want
}

// configFileExists reports whether config.json already exists, i.e.
// whether this is a fresh install with no persisted settings yet.
func configFileExists() bool {
	dir, err := config.Dir()
	if err != nil {
		return false
	}
	_, err = os.Stat(filepath.Join(dir, "config.json"))
	return err == nil
}

func slotExists(slots []profile.Slot, name string) bool {
	for _, s := range slots {
		if s.Name == name {
			return true
		}
	}
	return false
}

// snapshotDir returns the current save dir and active slot under lock.
func (a *App) target() (saveDir, slot string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.saveDir, a.activeSlot
}

// pollGame watches for the game process appearing or vanishing and tells
// the frontend, which gates restore affordances on it.
func (a *App) pollGame() {
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-a.pollStop:
			return
		case <-tick.C:
			running, err := winproc.SephiriaRunning()
			if err != nil {
				continue
			}
			a.mu.Lock()
			changed := running != a.gameRunning
			a.gameRunning = running
			a.mu.Unlock()
			if changed && a.ctx != nil {
				runtime.EventsEmit(a.ctx, "game", running)
			}
		}
	}
}

// emitChanged tells the frontend a slot's snapshots or live state changed.
func (a *App) emitChanged(slot string) {
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "changed", slot)
	}
}

// --- global hotkey handlers ---
// These run on hotkey manager goroutines while the window is usually
// hidden and the game fullscreen: feedback goes through the notifier
// (balloon and sound), and an event is emitted so a visible window
// animates the result too.

func (a *App) registerHotkeys() {
	entries := []struct {
		cfgKey string
		action hotkeys.Action
		fn     func()
	}{
		{"snapshot", hotkeys.ActionSnapshot, a.hotkeySnapshot},
		{"restore_latest", hotkeys.ActionRestoreLatest, a.hotkeyRestoreLatest},
		{"undo", hotkeys.ActionUndo, a.hotkeyUndo},
		{"show", hotkeys.ActionShow, a.showWindow},
	}
	defaults := config.Default().Hotkeys
	for _, e := range entries {
		raw := a.cfg.Hotkeys[e.cfgKey]
		if raw == "" {
			raw = defaults[e.cfgKey]
		}
		binding, err := hotkeys.ParseBinding(raw)
		if err != nil {
			a.notifier.Error("Hotkey not set", fmt.Sprintf("%s (%q): %v", e.action, raw, err))
			a.logger.Log("hotkey", "", "", "failed", fmt.Errorf("%s: parsing %q: %w", e.action, raw, err))
			continue
		}
		if err := a.hotkeyMgr.Register(e.action, binding, e.fn); err != nil {
			a.notifier.Error("Hotkey unavailable", err.Error())
			a.logger.Log("hotkey", "", "", "failed", err)
		}
	}
}

func (a *App) hotkeySnapshot() {
	res := a.doTake(snapshot.TriggerHotkey, "")
	switch res.Status {
	case "ok":
		a.notifier.Success("Snapshot saved", res.Message)
	case "unchanged":
		a.notifier.Info("Nothing to capture", res.Message)
	default:
		a.notifier.Error("Snapshot failed", res.Message)
	}
	a.emitHotkey("snapshot", res)
}

func (a *App) hotkeyRestoreLatest() {
	res := a.doRestoreLatest(false)
	switch res.Status {
	case "ok":
		a.notifier.Success("Restored", res.Message)
	case "blocked":
		a.notifier.Error("Restore blocked", res.Message)
	default:
		a.notifier.Error("Restore failed", res.Message)
	}
	a.emitHotkey("restore", res)
}

func (a *App) hotkeyUndo() {
	res := a.doUndo(false)
	switch res.Status {
	case "ok":
		a.notifier.Success("Restore undone", res.Message)
	case "blocked":
		a.notifier.Error("Undo blocked", res.Message)
	default:
		a.notifier.Error("Undo failed", res.Message)
	}
	a.emitHotkey("undo", res)
}

func (a *App) emitHotkey(kind string, res ActionResult) {
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "hotkey", map[string]interface{}{
			"kind":   kind,
			"result": res,
		})
	}
}
