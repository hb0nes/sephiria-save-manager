// Package profile discovers Sephiria save slots on disk: resolving the
// save directory (SaveDir, Windows-only -- see savedir_windows.go),
// validating a candidate directory (Validate), probing which slots exist
// (Slots), and reading the last-selected slot out of the plaintext
// Options.xml (SelectedSlot).
//
// This package knows nothing about the encrypted save contents beyond what
// Options.xml exposes in plaintext; parsing an actual SLOT*.sav belongs to
// callers using internal/savefile directly.
package profile

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/b0nes/sephiria-save-manager/internal/savefile"
)

// defaultSlot is what SelectedSlot returns whenever Options.xml can't be
// read or parsed, or has no SelectedProfile field.
const defaultSlot = "SLOT1"

// Slot describes one save slot (SLOT1, SLOT2, or SLOT3) within a save
// directory: the paths its profile and run files would have, and whether
// each currently exists on disk.
type Slot struct {
	Name string

	ProfilePath string // SLOT{N}.sav -- persistent profile, never the run
	RunPath     string // SLOT{N}TMP.sav -- the active run, if any

	ProfileExists bool
	RunExists     bool
}

// ValidationError describes precisely why a candidate save directory
// failed Validate, so a caller (the settings UI) can render an actionable
// message instead of a bare "invalid directory".
type ValidationError struct {
	Dir    string
	Reason string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("profile: invalid save directory %q: %s", e.Dir, e.Reason)
}

// Validate reports whether dir looks like a Sephiria save directory: it
// must exist, be a directory, and contain at least one file matching the
// glob SLOT?.sav (i.e. SLOT1.sav, SLOT2.sav, or SLOT3.sav -- exactly one
// character between "SLOT" and ".sav", which excludes backup and TMP
// files). On failure it returns a *ValidationError naming precisely what
// was missing.
func Validate(dir string) error {
	info, err := os.Stat(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return &ValidationError{Dir: dir, Reason: "directory does not exist"}
		}
		return &ValidationError{Dir: dir, Reason: fmt.Sprintf("cannot access directory: %v", err)}
	}
	if !info.IsDir() {
		return &ValidationError{Dir: dir, Reason: "path exists but is not a directory"}
	}

	matches, err := filepath.Glob(filepath.Join(dir, "SLOT?.sav"))
	if err != nil {
		// The only glob pattern we use is fixed and valid, but handle it
		// defensively rather than assuming.
		return &ValidationError{Dir: dir, Reason: fmt.Sprintf("scanning for SLOT?.sav: %v", err)}
	}
	if len(matches) == 0 {
		return &ValidationError{Dir: dir, Reason: "no SLOT1.sav, SLOT2.sav, or SLOT3.sav found"}
	}
	return nil
}

// Slots probes SLOT1, SLOT2, and SLOT3 within dir and reports which
// profile and run files exist for each, in that fixed order. It does not
// require dir to pass Validate -- callers that need that guarantee call
// Validate first.
func Slots(dir string) ([]Slot, error) {
	info, err := os.Stat(dir)
	if err != nil {
		return nil, fmt.Errorf("profile: Slots: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("profile: Slots: %q is not a directory", dir)
	}

	slots := make([]Slot, 0, 3)
	for i := 1; i <= 3; i++ {
		name := fmt.Sprintf("SLOT%d", i)
		s := Slot{
			Name:        name,
			ProfilePath: filepath.Join(dir, name+".sav"),
			RunPath:     filepath.Join(dir, name+"TMP.sav"),
		}
		s.ProfileExists = fileExists(s.ProfilePath)
		s.RunExists = fileExists(s.RunPath)
		slots = append(slots, s)
	}
	return slots, nil
}

// fileExists reports whether path exists and is a regular file (not a
// directory).
func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// SelectedSlot parses the plaintext Options.xml in dir for the field with
// key "SelectedProfile" and returns its value, falling back to "SLOT1" on
// any failure: a missing file, an unreadable file, a corrupt or
// unparseable document, or a document with no SelectedProfile field.
//
// Options.xml is NOT encrypted -- unlike a SLOT*.sav, it is plain UTF-8
// XML on disk -- but it shares the exact same DataContainer shape as a
// decrypted save, so savefile.Parse can be reused directly on its raw
// bytes with no decryption step.
func SelectedSlot(dir string) string {
	data, err := os.ReadFile(filepath.Join(dir, "Options.xml"))
	if err != nil {
		return defaultSlot
	}
	doc, err := savefile.Parse(data)
	if err != nil {
		return defaultSlot
	}
	f, ok := doc.Get("SelectedProfile")
	if !ok || f.Value == "" {
		return defaultSlot
	}
	return f.Value
}
