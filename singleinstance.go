// This file (singleinstance.go) enforces that only one SephiriaSaveManager
// process runs at a time, and lets a second launch bring the first one's
// window to the front instead of doing anything else.
//
// The mutex half: a named mutex, Local\SephiriaSaveManager, via
// CreateMutexW. Per Win32's own documented contract, when the named mutex
// already exists, the call still SUCCEEDS (handle is valid, referencing the
// SAME kernel object) but err carries ERROR_ALREADY_EXISTS -- that is how a
// second launch detects the first instance instead of creating a fresh
// mutex.
//
// The "signal the first instance to show its window" half uses a second
// named kernel object, Local\SephiriaSaveManager_Show, purely as a wake-up
// signal: the first instance blocks on it in a background goroutine
// (waitForShowSignal) and calls onSignal from that goroutine, never the UI
// thread. A second launch just opens the same named event (CreateEvent on
// an existing name returns a handle to the existing object) and calls
// SetEvent once, then exits.
package main

import (
	"errors"
	"fmt"

	"golang.org/x/sys/windows"
)

const (
	instanceMutexName = `Local\SephiriaSaveManager`
	showEventName     = `Local\SephiriaSaveManager_Show`
)

// acquireSingleInstance creates (or, if another instance already holds it,
// opens a handle to) the named mutex mutexName. ok is true only if this
// call is the one that actually created it, i.e. this is the sole running
// instance -- callers must proceed with startup only when ok is true. When
// ok is false, another instance already holds the mutex: this function has
// already signaled it (via signalRunningInstance) to show its window, and
// the caller's only remaining job is to exit(0) immediately, with no error
// dialog -- a second launch while the app is already running is not a
// failure.
//
// On success (ok == true), release must be called exactly once, at
// shutdown, to close the mutex handle -- Windows destroys the underlying
// kernel object once every handle referencing it is closed and no process
// still holds it (CreateMutex never gives this process "ownership" in the
// WaitForSingleObject sense, since initialOwner is passed false below, so
// there is nothing to ReleaseMutex; closing the handle is the correct and
// complete cleanup).
func acquireSingleInstance(mutexName, eventName string) (release func(), ok bool, err error) {
	namePtr, err := windows.UTF16PtrFromString(mutexName)
	if err != nil {
		return nil, false, fmt.Errorf("single instance: encoding mutex name: %w", err)
	}

	handle, cerr := windows.CreateMutex(nil, false, namePtr)
	if handle == 0 {
		return nil, false, fmt.Errorf("single instance: CreateMutexW: %w", cerr)
	}

	if errors.Is(cerr, windows.ERROR_ALREADY_EXISTS) {
		signalRunningInstance(eventName)
		_ = windows.CloseHandle(handle)
		return nil, false, nil
	}

	release = func() { _ = windows.CloseHandle(handle) }
	return release, true, nil
}

// signalRunningInstance opens (or, if it somehow doesn't exist yet due to
// a startup race, creates) the named event waitForShowSignal listens on
// and signals it once, waking whichever instance is already running.
// Best-effort: a failure here just means that instance doesn't jump to
// the foreground -- it does NOT mean this (second, about-to-exit) launch
// fails or reports an error.
func signalRunningInstance(eventName string) {
	namePtr, err := windows.UTF16PtrFromString(eventName)
	if err != nil {
		return
	}
	// manualReset=false (auto-reset: WaitForSingleObject clears it after
	// waking exactly one waiter), initialState=false (nonsignaled).
	// CreateEvent on a name that already exists (the common case here --
	// the running instance created it first, in waitForShowSignal) simply
	// returns a handle to that same object; ERROR_ALREADY_EXISTS in that
	// case is expected and not treated as a failure.
	event, _ := windows.CreateEvent(nil, 0, 0, namePtr)
	if event == 0 {
		return
	}
	defer windows.CloseHandle(event)
	_ = windows.SetEvent(event)
}

// waitForShowSignal creates the named event a second launch signals (see
// signalRunningInstance) and, in its own goroutine that runs for the
// lifetime of the process, calls onSignal every time it fires. onSignal is
// called from that background goroutine, never the UI thread; main.go's
// caller marshals onto the UI thread the same way every other background
// goroutine in this app does (see ui/screens' asyncQueue).
//
// Returns an error only if the event itself couldn't be created at all; a
// nil return does not guarantee delivery of every future signal (Windows
// APIs, like any I/O, can fail transiently), but a failure here is still
// not fatal to the app itself -- only to a future second launch's ability
// to raise this window -- so main.go treats it as best-effort too.
func waitForShowSignal(eventName string, onSignal func()) error {
	namePtr, err := windows.UTF16PtrFromString(eventName)
	if err != nil {
		return fmt.Errorf("single instance: encoding event name: %w", err)
	}
	event, err := windows.CreateEvent(nil, 0, 0, namePtr)
	if event == 0 {
		return fmt.Errorf("single instance: CreateEventW: %w", err)
	}

	go func() {
		for {
			r, werr := windows.WaitForSingleObject(event, windows.INFINITE)
			if werr != nil || r != windows.WAIT_OBJECT_0 {
				return
			}
			onSignal()
		}
	}()
	return nil
}
