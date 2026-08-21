package snapshot

import (
	"errors"
	"fmt"
)

// ErrNoChange is wrapped into the error Take returns when the profile and
// run files' hashes both match the slot's newest existing snapshot. Take
// still returns that snapshot's *Meta -- with TakenAt refreshed and
// persisted -- never nil; errors.Is(err, ErrNoChange) is how a caller
// tells this case apart from a freshly created snapshot. The UI renders
// it as "Already captured -- nothing has changed since the last
// snapshot."
var ErrNoChange = errors.New("snapshot: no change since last snapshot")

// ErrFileLocked is returned by Take when a save file could not be read
// after every retry (see retry.go) because another process -- the game,
// mid-write -- had it open: a Windows sharing violation. FileName is the
// bare filename (e.g. "SLOT1TMP.sav") for direct use in a UI message.
type ErrFileLocked struct {
	FileName string
	Path     string
	Err      error
}

func (e *ErrFileLocked) Error() string {
	return fmt.Sprintf("snapshot: couldn't read %s - the game is writing to it. Try again in a moment.", e.FileName)
}

func (e *ErrFileLocked) Unwrap() error { return e.Err }

// ErrInvalidSave is returned by Take when a save file's bytes were read
// successfully but failed to decrypt or parse as a valid Sephiria save --
// a half-written or corrupt file. Take validates both files fully in
// memory before writing anything to the store, so this error always means
// nothing was stored: "a snapshot of a half-written file is worse than no
// snapshot, because the user will trust it."
type ErrInvalidSave struct {
	FileName string
	Err      error
}

func (e *ErrInvalidSave) Error() string {
	return fmt.Sprintf("snapshot: %s is not a valid save file: %v", e.FileName, e.Err)
}

func (e *ErrInvalidSave) Unwrap() error { return e.Err }
