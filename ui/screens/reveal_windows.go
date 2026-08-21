//go:build windows

// This file (reveal_windows.go) implements "Reveal in Explorer": run
// "explorer.exe /select,{path}" (the only documented way to open Explorer
// with one file pre-highlighted), then find the Explorer window that
// produced, and raise it so it is not left behind this app's own window.
//
// Finding it is less direct than it sounds, because /select is usually
// served by the ALREADY-RUNNING Explorer process (Windows funnels folder
// windows through one shell process), not by the short-lived explorer.exe
// process this package starts -- that process typically hands off the
// request and exits almost immediately. Waiting on its PID and enumerating
// ITS windows would therefore find nothing most of the time. Instead this
// snapshots which top-level Explorer folder windows (window class
// "CabinetWClass") exist right before launching, then polls briefly
// afterward for one that is new, and raises that one.
//
// Raising it is done with plain SetForegroundWindow, after first calling
// AllowSetForegroundWindow(ASFW_ANY): Windows normally refuses
// SetForegroundWindow for a window belonging to a process that isn't the
// one the user is currently interacting with, and ASFW_ANY tells the
// system to allow the very next SetForegroundWindow call from any process
// regardless of that rule -- which is exactly the one call this function
// makes. Neither function is wrapped by golang.org/x/sys/windows, so both
// are loaded from user32.dll via NewLazySystemDLL.
//
// Everything here is best effort and fire-and-forget: nothing is reported
// back to the caller, and a failure to find or raise the window (e.g.
// Explorer itself failing to open) just means the window stays wherever
// the shell put it.
package screens

import (
	"fmt"
	"os/exec"
	"time"

	"golang.org/x/sys/windows"
)

// asfwAny is ASFW_ANY (winuser.h): passed to AllowSetForegroundWindow to
// permit the next SetForegroundWindow call from any process, not just one
// specific process ID. Not present in golang.org/x/sys/windows' constant
// set, so it's spelled out directly here.
const asfwAny = 0xFFFFFFFF

// explorerWindowClass is the window class Windows Explorer uses for a
// folder window ("Cabinet" window), the class /select and folder-browsing
// Explorer windows both use.
const explorerWindowClass = "CabinetWClass"

var (
	revealUser32DLL              = windows.NewLazySystemDLL("user32.dll")
	allowSetForegroundWindowProc = revealUser32DLL.NewProc("AllowSetForegroundWindow")
	setForegroundWindowProc      = revealUser32DLL.NewProc("SetForegroundWindow")
)

// revealInExplorer opens Windows Explorer with path pre-selected, then
// raises the resulting Explorer window so it is not left behind this app's
// own window -- see the file doc comment for the approach and why it can't
// simply wait on explorer.exe's own PID. Intended to be run on its own
// goroutine (the caller does this): it polls for up to two seconds, which
// must never block the UI.
func revealInExplorer(path string) {
	before := explorerWindows()

	cmd := exec.Command("explorer.exe", fmt.Sprintf("/select,%s", path))
	if err := cmd.Start(); err != nil {
		return
	}

	allowSetForegroundWindowProc.Call(uintptr(asfwAny))

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		for hwnd := range explorerWindows() {
			if !before[hwnd] {
				setForegroundWindowProc.Call(uintptr(hwnd))
				return
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// explorerWindows returns every currently visible top-level window whose
// window class is explorerWindowClass (a Windows Explorer folder window).
func explorerWindows() map[windows.HWND]bool {
	found := make(map[windows.HWND]bool)
	cb := windows.NewCallback(func(hwnd windows.HWND, _ uintptr) uintptr {
		if windows.IsWindowVisible(hwnd) && windowClassName(hwnd) == explorerWindowClass {
			found[hwnd] = true
		}
		return 1 // continue enumeration
	})
	_ = windows.EnumWindows(cb, nil)
	return found
}

// windowClassName returns hwnd's window class name, or "" on failure.
func windowClassName(hwnd windows.HWND) string {
	buf := make([]uint16, 256)
	n, err := windows.GetClassName(hwnd, &buf[0], int32(len(buf)))
	if err != nil || n <= 0 {
		return ""
	}
	return windows.UTF16ToString(buf[:n])
}
