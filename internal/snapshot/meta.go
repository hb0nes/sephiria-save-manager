// Package snapshot is the snapshot store. A snapshot always captures a save
// slot's profile (SLOT{N}.sav) and run (SLOT{N}TMP.sav) files together --
// see the save format notes, "the two files are a pair": the run file references
// item instance IDs and a Player0Guid that only make sense paired with the
// profile saved alongside it, so this package never stores or offers one
// without the other.
//
// Snapshots live under
// %LOCALAPPDATA%\SephiriaSaveManager\snapshots\{SLOT}\{id}\, never inside
// the game's own save directory, because the game prunes that directory
// itself.
package snapshot

import (
	"time"

	"github.com/b0nes/sephiria-save-manager/internal/summary"
)

// Trigger records why a snapshot was taken.
type Trigger string

const (
	TriggerHotkey     Trigger = "hotkey"
	TriggerManual     Trigger = "manual"
	TriggerPreRestore Trigger = "pre-restore"
	TriggerPreEdit    Trigger = "pre-edit"
)

// FileMeta records one stored file's integrity fingerprint: the SHA-256
// and length of its raw, on-disk (encrypted) bytes -- the exact bytes
// Take copied into the store, never a re-encoded copy. Get/Delete/etc.
// callers that need to verify a stored file hasn't changed compare
// against this, not against re-hashing after a round trip through
// savefile.
type FileMeta struct {
	SHA256 string `json:"sha256"`
	Bytes  int64  `json:"bytes"`
}

// Meta is one snapshot's metadata, persisted as meta.json inside its
// snapshot directory:
// %LOCALAPPDATA%\SephiriaSaveManager\snapshots\{Slot}\{ID}\meta.json.
//
// Its presence on disk is the completion marker for the snapshot as a
// whole: Take writes the two .sav files first and meta.json last, and List
// (and every other reader) ignores any snapshot directory that doesn't have
// a readable meta.json (see TestListIgnoresDirectoryWithoutMeta).
type Meta struct {
	ID   string `json:"id"`
	Slot string `json:"slot"`

	TakenAt time.Time `json:"takenAt"`
	Trigger Trigger   `json:"trigger"`
	Label   string    `json:"label"`
	Pinned  bool      `json:"pinned"`

	GameVersion string `json:"gameVersion"`
	SaveVersion int    `json:"saveVersion"`

	Summary summary.Summary `json:"summary"`

	Profile FileMeta `json:"profile"`
	Run     FileMeta `json:"run"`
}
