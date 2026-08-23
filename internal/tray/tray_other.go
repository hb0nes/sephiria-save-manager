//go:build !windows

package tray

import "errors"

// errUnsupported is returned by every Icon method on a platform this
// package has no real backend for. SephiriaSaveManager only ships for
// Windows (see CLAUDE.md), so this file exists purely so internal/tray, and
// anything that imports it, still builds and vets cleanly under
// go vet ./... run from a non Windows GOOS.
var errUnsupported = errors.New("tray: not supported on this platform")

// Handlers mirrors tray_windows.go's Handlers so callers compile
// unchanged regardless of GOOS.
type Handlers struct {
	OnShow          func()
	OnSnapshotNow   func()
	OnRestoreLatest func()
	OnQuit          func()
}

// Icon is a no-op stand in for the real Windows tray icon.
type Icon struct{}

// New always fails on a non Windows platform: there is nothing to create
// a tray icon against. internal/notify tolerates a nil icon (see its
// SetIcon doc comment), so callers on this platform simply run with
// balloons disabled.
func New(tooltip string, h Handlers) (*Icon, error) {
	return nil, errUnsupported
}

// ShowInfo is a no-op; see New.
func (i *Icon) ShowInfo(title, body string) error { return errUnsupported }

// ShowWarning is a no-op; see New.
func (i *Icon) ShowWarning(title, body string) error { return errUnsupported }

// ShowError is a no-op; see New.
func (i *Icon) ShowError(title, body string) error { return errUnsupported }

// SetToolTip is a no-op; see New.
func (i *Icon) SetToolTip(text string) error { return errUnsupported }

// Close is a no-op; see New.
func (i *Icon) Close() error { return nil }
