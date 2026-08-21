//go:build windows

// This file (closegame_windows.go) implements the "Close game and restore"
// option of the game-running interlock modal: politely ask Sephiria to
// close by posting WM_CLOSE to its top-level windows, then wait for it to
// actually exit. It never force-kills -- TerminateProcess (or anything like
// it) is never called here, deliberately: a game forcibly killed mid-write
// is exactly the kind of corruption this whole app exists to protect
// against.
//
// internal/winproc exposes only "is Sephiria.exe running," not its process
// IDs or window handles, so sephiriaPIDs below duplicates just enough of its
// Toolhelp32 enumeration to get PIDs to target with WM_CLOSE.
// golang.org/x/sys/windows wraps EnumWindows, GetWindowThreadProcessId, and
// IsWindowVisible but not PostMessage, so PostMessage is loaded from
// user32.dll via NewLazySystemDLL, the same pattern internal/notify uses for
// MessageBeep.
package screens

import (
	"fmt"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/b0nes/sephiria-save-manager/internal/winproc"
)

const sephiriaImageName = "Sephiria.exe"

// wmClose is WM_CLOSE (winuser.h). Not present in golang.org/x/sys/windows'
// constant set, so it's spelled out directly here.
const wmClose = 0x0010

var (
	closeGameUser32DLL = windows.NewLazySystemDLL("user32.dll")
	postMessageProc    = closeGameUser32DLL.NewProc("PostMessageW")
)

// sephiriaPIDs returns the process IDs of every currently running
// Sephiria.exe process, via the same CreateToolhelp32Snapshot mechanism
// internal/winproc.SephiriaRunning uses.
func sephiriaPIDs() ([]uint32, error) {
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, fmt.Errorf("screens: CreateToolhelp32Snapshot: %w", err)
	}
	defer windows.CloseHandle(snap)

	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))

	var pids []uint32
	err = windows.Process32First(snap, &entry)
	for err == nil {
		name := windows.UTF16ToString(entry.ExeFile[:])
		if strings.EqualFold(name, sephiriaImageName) {
			pids = append(pids, entry.ProcessID)
		}
		err = windows.Process32Next(snap, &entry)
	}
	return pids, nil
}

// closeSephiriaWindows posts WM_CLOSE to every visible top-level window
// belonging to a running Sephiria.exe process, then polls
// winproc.SephiriaRunning until it reports the process gone or timeout
// elapses. exited is true only if the process was confirmed gone within
// timeout; the caller must not proceed with a restore (and must not try
// anything more forceful) when exited is false.
func closeSephiriaWindows(timeout time.Duration) (exited bool, err error) {
	pids, err := sephiriaPIDs()
	if err != nil {
		return false, err
	}
	if len(pids) == 0 {
		return true, nil // already not running
	}

	pidSet := make(map[uint32]bool, len(pids))
	for _, p := range pids {
		pidSet[p] = true
	}

	cb := windows.NewCallback(func(hwnd windows.HWND, _ uintptr) uintptr {
		var pid uint32
		windows.GetWindowThreadProcessId(hwnd, &pid)
		if pidSet[pid] && windows.IsWindowVisible(hwnd) {
			postMessageProc.Call(uintptr(hwnd), uintptr(wmClose), 0, 0)
		}
		return 1 // continue enumeration
	})
	if err := windows.EnumWindows(cb, nil); err != nil {
		return false, fmt.Errorf("screens: EnumWindows: %w", err)
	}

	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		running, err := winproc.SephiriaRunning()
		if err != nil {
			return false, err
		}
		if !running {
			return true, nil
		}
		time.Sleep(200 * time.Millisecond)
	}

	running, err := winproc.SephiriaRunning()
	if err != nil {
		return false, err
	}
	return !running, nil
}
