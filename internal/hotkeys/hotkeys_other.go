//go:build !windows

// This file (hotkeys_other.go) is the non-Windows fallback for
// defaultNewHotkey: Sephiria and this manager only run on Windows, and
// the mapping from Binding to golang.design/x/hotkey's Key/Modifier
// constants is Windows-specific -- see hotkeys_windows.go's package
// comment for exactly how those constant sets diverge per platform
// (darwin has no ModAlt/ModWin; Linux/X11 has no ModAlt/ModWin either,
// using Mod1..Mod5 instead; a non-Windows, non-cgo build has no named
// constants at all). Rather than reference any of those platform-
// specific names here, this stub simply refuses every registration
// attempt with a clear error, which keeps `go vet ./...` and
// `go test ./...` buildable and runnable on any GOOS.
package hotkeys

import (
	"fmt"
	"runtime"
)

// defaultNewHotkey always fails on non-Windows platforms: see the file
// comment above for why.
func defaultNewHotkey(b Binding) (hotkeyHandle, error) {
	return nil, fmt.Errorf("hotkeys: global hotkeys are only supported on Windows (GOOS=%s)", runtime.GOOS)
}
