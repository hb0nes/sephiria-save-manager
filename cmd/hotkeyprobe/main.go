// Command hotkeyprobe is a manual test harness for internal/hotkeys: it
// registers the four default global hotkeys from config.Default(),
// prints a line each time one fires, and exits cleanly when the "show"
// hotkey (Ctrl+F11 by default) is pressed.
//
// It is for a human to run interactively -- it is NOT run as part of
// `go test ./...` or `go vet ./...`, and internal/hotkeys' own tests
// never touch the real OS hotkey API (see manager_test.go, which
// substitutes a fake). This is the only place in the codebase that
// actually calls golang.design/x/hotkey for real.
//
// It touches no save data, no config.json, and no snapshot store --
// only config.Default()'s in-memory hotkey binding strings and
// internal/hotkeys.Manager.
//
// Build (does not need to run in this session):
//
//	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -o hotkeyprobe.exe ./cmd/hotkeyprobe
//
// Run on a real Windows session, then press Ctrl+F5 / Ctrl+F9 / Ctrl+F10
// to see each fire, and Ctrl+F11 to exit. It also exits on its own after
// an idle timeout so an unattended run doesn't hold hotkeys forever.
package main

import (
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/b0nes/sephiria-save-manager/internal/config"
	"github.com/b0nes/sephiria-save-manager/internal/hotkeys"
)

// idleTimeout bounds how long hotkeyprobe waits for the "show" hotkey
// before giving up and exiting on its own, so a forgotten run doesn't
// hold four global hotkeys hostage indefinitely.
const idleTimeout = 10 * time.Minute

func main() {
	cfg := config.Default()
	m := hotkeys.NewManager()
	defer m.UnregisterAll()

	done := make(chan struct{})
	var closeOnce sync.Once

	register := func(action hotkeys.Action, fn func()) {
		raw, ok := cfg.Hotkeys[string(action)]
		if !ok {
			fmt.Fprintf(os.Stderr, "hotkeyprobe: config.Default() has no binding for action %q\n", action)
			os.Exit(1)
		}
		b, err := hotkeys.ParseBinding(raw)
		if err != nil {
			fmt.Fprintf(os.Stderr, "hotkeyprobe: ParseBinding(%q) for action %q: %v\n", raw, action, err)
			os.Exit(1)
		}
		if err := m.Register(action, b, fn); err != nil {
			fmt.Fprintf(os.Stderr, "hotkeyprobe: Register(%s, %s): %v\n", action, b, err)
			os.Exit(1)
		}
		fmt.Printf("registered %-16s -> %s\n", action, b)
	}

	register(hotkeys.ActionSnapshot, func() { fmt.Println("fired: snapshot") })
	register(hotkeys.ActionRestoreLatest, func() { fmt.Println("fired: restore_latest") })
	register(hotkeys.ActionUndo, func() { fmt.Println("fired: undo") })
	register(hotkeys.ActionShow, func() {
		fmt.Println("fired: show -- exiting")
		closeOnce.Do(func() { close(done) })
	})

	fmt.Println("hotkeyprobe running. Press the hotkeys above; Ctrl+F11 (show) exits.")

	select {
	case <-done:
	case <-time.After(idleTimeout):
		fmt.Printf("hotkeyprobe: no show hotkey after %s, exiting\n", idleTimeout)
	}
}
