package main

import (
	"fmt"
	"os"
	"testing"
	"time"
)

// testNames returns a mutex/event name pair unique to this test run --
// never the real Local\SephiriaSaveManager / Local\SephiriaSaveManager_Show
// names main() uses -- so these tests can neither collide with, nor be
// affected by, a real instance of the app that happens to be running on
// this machine while `go test` runs.
func testNames(t *testing.T) (mutexName, eventName string) {
	t.Helper()
	base := fmt.Sprintf(`Local\SSMTest_%s_%d_%d`, t.Name(), os.Getpid(), time.Now().UnixNano())
	return base, base + "_Show"
}

// TestAcquireSingleInstanceFirstCallSucceeds checks the straightforward
// case: nobody else holds the mutex, so acquireSingleInstance reports
// ok == true and hands back a working release func.
func TestAcquireSingleInstanceFirstCallSucceeds(t *testing.T) {
	mutexName, eventName := testNames(t)

	release, ok, err := acquireSingleInstance(mutexName, eventName)
	if err != nil {
		t.Fatalf("acquireSingleInstance: %v", err)
	}
	if !ok {
		t.Fatalf("acquireSingleInstance: ok = false, want true (nothing else holds this mutex)")
	}
	if release == nil {
		t.Fatalf("acquireSingleInstance: release = nil, want a cleanup func")
	}
	release()
}

// TestAcquireSingleInstanceSecondCallDetectsFirst checks the core
// requirement: while the first handle is still held, a second call with
// the SAME names reports ok == false and no error -- a second launch is
// not a failure, just "someone else already has this."
func TestAcquireSingleInstanceSecondCallDetectsFirst(t *testing.T) {
	mutexName, eventName := testNames(t)

	release1, ok1, err1 := acquireSingleInstance(mutexName, eventName)
	if err1 != nil || !ok1 {
		t.Fatalf("first acquire: ok=%v err=%v, want ok=true err=nil", ok1, err1)
	}
	defer release1()

	release2, ok2, err2 := acquireSingleInstance(mutexName, eventName)
	if err2 != nil {
		t.Fatalf("second acquire: unexpected error %v", err2)
	}
	if ok2 {
		t.Fatalf("second acquire: ok = true, want false (the mutex is already held)")
		release2()
	}
}

// TestAcquireSingleInstanceAfterReleaseSucceedsAgain checks that releasing
// the mutex (closing its handle, with nothing else holding it) actually
// frees the name: a THIRD call after release must succeed just like the
// first did, confirming release really did clean up rather than leak the
// kernel object.
func TestAcquireSingleInstanceAfterReleaseSucceedsAgain(t *testing.T) {
	mutexName, eventName := testNames(t)

	release1, ok1, err1 := acquireSingleInstance(mutexName, eventName)
	if err1 != nil || !ok1 {
		t.Fatalf("first acquire: ok=%v err=%v", ok1, err1)
	}
	release1()

	release2, ok2, err2 := acquireSingleInstance(mutexName, eventName)
	if err2 != nil {
		t.Fatalf("acquire after release: unexpected error %v", err2)
	}
	if !ok2 {
		t.Fatalf("acquire after release: ok = false, want true (the mutex was freed)")
	}
	release2()
}

// TestSignalWakesListener exercises the cross-process "show your window"
// signal end to end, using a plain callback instead of a real window (this
// headless test environment has no message loop and must never launch the
// GUI): waitForShowSignal's listener goroutine and signalRunningInstance's
// one-shot signal, wired through the same named-event pair a real second
// launch would use.
func TestSignalWakesListener(t *testing.T) {
	_, eventName := testNames(t)

	got := make(chan struct{}, 1)
	if err := waitForShowSignal(eventName, func() { got <- struct{}{} }); err != nil {
		t.Fatalf("waitForShowSignal: %v", err)
	}

	signalRunningInstance(eventName)

	select {
	case <-got:
	case <-time.After(5 * time.Second):
		t.Fatal("listener was not signaled within 5s")
	}
}

// TestSignalWakesListenerMultipleTimes checks the listener keeps waiting
// (auto-reset event, re-armed each iteration) rather than firing once and
// going silent -- a player could plausibly double-launch the app more
// than once in a session.
func TestSignalWakesListenerMultipleTimes(t *testing.T) {
	_, eventName := testNames(t)

	got := make(chan struct{}, 4)
	if err := waitForShowSignal(eventName, func() { got <- struct{}{} }); err != nil {
		t.Fatalf("waitForShowSignal: %v", err)
	}

	for i := 0; i < 3; i++ {
		signalRunningInstance(eventName)
		select {
		case <-got:
		case <-time.After(5 * time.Second):
			t.Fatalf("listener was not signaled on iteration %d within 5s", i)
		}
	}
}

// TestSignalRunningInstanceWithoutListenerDoesNotPanic checks that
// signaling an event nobody is waiting on (e.g. a race where the first
// instance hasn't called waitForShowSignal yet) is harmless: it just
// creates the event and sets it, ready for whenever a listener does show
// up.
func TestSignalRunningInstanceWithoutListenerDoesNotPanic(t *testing.T) {
	_, eventName := testNames(t)
	signalRunningInstance(eventName) // must not panic
}
