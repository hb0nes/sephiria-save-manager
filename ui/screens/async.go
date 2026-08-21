package screens

import "sync"

// maxPending caps how many apply closures can accumulate in an asyncQueue
// while no window is open to drain it (Snapshots' periodic 5s refresh keeps
// queuing regardless). Each queued closure only overwrites UI state with
// its own freshly read snapshot of it, so dropping the oldest never loses
// anything a later one doesn't already replace.
const maxPending = 20

// asyncQueue is the goroutine-plus-apply-queue plumbing every screen uses
// to keep disk and syscall work off the UI/render goroutine: run starts
// work on its own goroutine, then queues the closure it returns to apply on
// the next Layout call and wakes the window so that frame actually
// happens. T is the screen the queued closures apply to (*Snapshots,
// *Editor, ...); a screen embeds one, sets Invalidate once at construction,
// and calls drain once at the top of its own Layout.
//
// This is only for screen-triggered paths. Phase 1
// deliberately moved the hotkey paths (OnHotkeySnapshot,
// OnHotkeyRestoreLatest, OnHotkeyUndo, ...) onto plain goroutines that
// report through s.notifier/s.logger directly instead of a queue, so
// notifications fire even while no window is open to drain one -- see
// ui/screens/actions.go's file doc comment. Do not route a hotkey path
// through asyncQueue.
type asyncQueue[T any] struct {
	// Invalidate wakes the owning window so a queued apply closure gets run
	// on the next Layout call. Nil-safe: tests, and any caller with no
	// window yet, may leave it unset.
	Invalidate func()

	mu      sync.Mutex
	pending []func(T)
}

// run runs work on its own goroutine, then queues its returned apply
// closure (if non-nil). work must not touch the screen directly -- close
// over whatever inputs it needs (already read on the UI thread before run
// was called) and return a closure that applies the result; that closure is
// what actually touches the screen, and it only ever runs from drain, i.e.
// on the UI/render goroutine.
func (q *asyncQueue[T]) run(work func() func(T)) {
	go func() {
		if apply := work(); apply != nil {
			q.queue(apply)
		}
	}()
}

// queue appends apply and wakes the window up. Safe to call from any
// goroutine.
func (q *asyncQueue[T]) queue(apply func(T)) {
	q.mu.Lock()
	q.pending = append(q.pending, apply)
	if len(q.pending) > maxPending {
		q.pending = q.pending[len(q.pending)-maxPending:]
	}
	q.mu.Unlock()
	if q.Invalidate != nil {
		q.Invalidate()
	}
}

// drain applies every queued closure, in order, to recv. Call once at the
// top of every Layout.
func (q *asyncQueue[T]) drain(recv T) {
	q.mu.Lock()
	pending := q.pending
	q.pending = nil
	q.mu.Unlock()
	for _, apply := range pending {
		apply(recv)
	}
}
