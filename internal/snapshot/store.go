package snapshot

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"github.com/b0nes/sephiria-save-manager/internal/savefile"
	"github.com/b0nes/sephiria-save-manager/internal/summary"
)

// metaFileName is meta.json's name inside a snapshot directory.
const metaFileName = "meta.json"

// Store is a snapshot store rooted at a single directory -- in production,
// %LOCALAPPDATA%\SephiriaSaveManager\snapshots -- laid out as
// {root}\{slot}\{id}\{SLOT{N}.sav, SLOT{N}TMP.sav, meta.json}. It never
// touches the game's own save directory except to read from it in Take.
//
// Store is safe for concurrent use: mu serializes Take, Restore, Delete,
// Prune, Pin, Rename, List and TotalSize, so a Take can never interleave
// with a Restore and store a mixed profile/run pair.
// Exported methods lock mu once and call an unexported, lock-free
// counterpart (take, list, delete, ...) for the real work; a method that
// needs another operation internally (Take inside Restore) calls that
// counterpart directly instead of re-locking, since sync.Mutex isn't
// reentrant.
type Store struct {
	root string
	key  []byte

	mu sync.Mutex
}

// NewStore returns a Store rooted at root, using key for decrypting and
// validating save files it captures. root need not exist yet -- Take
// creates it (and every directory under it) as needed.
func NewStore(root string, key []byte) *Store {
	return &Store{root: root, key: key}
}

// Paths returns the on-disk paths a snapshot's profile and run files have
// (or will have) inside the store, given its slot and id. It does not
// check that either file, or the snapshot itself, actually exists.
func (s *Store) Paths(slot, id string) (profilePath, runPath string) {
	dir := filepath.Join(s.root, slot, id)
	return filepath.Join(dir, slot+".sav"), filepath.Join(dir, slot+"TMP.sav")
}

// Take captures slot's current profile and run files from saveDir
// together as one snapshot. Order matters (see the build spec's Phase D
// spec):
//
//  1. Read both files, retrying on a Windows sharing violation.
//  2. Validate both in memory -- decrypt and parse -- before storing
//     anything: a snapshot of a half-written file is worse than no
//     snapshot.
//  3. Hash each file's raw bytes (SHA-256).
//  4. Dedupe against the slot's newest existing snapshot: if both hashes
//     match, no new snapshot is created -- the existing one's TakenAt is
//     refreshed and persisted, and it is returned alongside an error
//     wrapping ErrNoChange.
//  5. Copy both files verbatim -- never re-encoded -- into a fresh
//     snapshot directory.
//  6. Write meta.json last: its presence is the completion marker.
func (s *Store) Take(saveDir, slot string, trigger Trigger, label string) (*Meta, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.take(saveDir, slot, trigger, label)
}

// take is Take's lock-free implementation. Restore calls it directly
// (already holding s.mu for its whole duration) instead of calling Take,
// which would deadlock trying to lock a mutex it already holds.
func (s *Store) take(saveDir, slot string, trigger Trigger, label string) (*Meta, error) {
	profileSrc := filepath.Join(saveDir, slot+".sav")
	runSrc := filepath.Join(saveDir, slot+"TMP.sav")

	profileRaw, err := readFileWithRetry(profileSrc)
	if err != nil {
		return nil, fmt.Errorf("snapshot: Take(%s): %w", slot, err)
	}
	runRaw, err := readFileWithRetry(runSrc)
	if err != nil {
		return nil, fmt.Errorf("snapshot: Take(%s): %w", slot, err)
	}

	// Validate in memory before anything touches the store.
	profileDoc, err := decodeSave(profileRaw, s.key, filepath.Base(profileSrc))
	if err != nil {
		return nil, fmt.Errorf("snapshot: Take(%s): %w", slot, err)
	}
	runDoc, err := decodeSave(runRaw, s.key, filepath.Base(runSrc))
	if err != nil {
		return nil, fmt.Errorf("snapshot: Take(%s): %w", slot, err)
	}

	profileHash := sha256Hex(profileRaw)
	runHash := sha256Hex(runRaw)

	// Dedupe against the newest existing snapshot for this slot.
	existing, err := s.list(slot)
	if err != nil {
		return nil, fmt.Errorf("snapshot: Take(%s): %w", slot, err)
	}
	if len(existing) > 0 {
		latest := existing[0]
		if latest.Profile.SHA256 == profileHash && latest.Run.SHA256 == runHash {
			// TakenAt is deliberately left alone. It records when this content
			// was captured, and the content has not changed. Bumping it made an
			// untouched snapshot look as though it had just been re-taken,
			// which read to the user as the previous snapshot being silently
			// replaced. Nothing is written here at all.
			return &latest, fmt.Errorf("snapshot: Take(%s): %w", slot, ErrNoChange)
		}
	}

	id := newSnapshotID()
	dir := filepath.Join(s.root, slot, id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("snapshot: Take(%s): creating snapshot directory: %w", slot, err)
	}

	sum := summary.Extract(profileDoc, runDoc)
	meta := &Meta{
		ID:          id,
		Slot:        slot,
		TakenAt:     time.Now().UTC(),
		Trigger:     trigger,
		Label:       label,
		Pinned:      false,
		GameVersion: sum.Profile.GameVersion,
		SaveVersion: sum.Profile.SaveVersion,
		Summary:     sum,
		Profile:     FileMeta{SHA256: profileHash, Bytes: int64(len(profileRaw))},
		Run:         FileMeta{SHA256: runHash, Bytes: int64(len(runRaw))},
	}

	// Fsynced, not a plain os.WriteFile: meta.json below is the completion
	// marker, so the bytes underneath it must actually be on disk before
	// it's written, not just handed to the OS cache .
	profileDst, runDst := s.Paths(slot, id)
	if err := writeSyncedFile(profileDst, profileRaw); err != nil {
		os.RemoveAll(dir)
		return nil, fmt.Errorf("snapshot: Take(%s): writing %s: %w", slot, filepath.Base(profileDst), err)
	}
	if err := writeSyncedFile(runDst, runRaw); err != nil {
		os.RemoveAll(dir)
		return nil, fmt.Errorf("snapshot: Take(%s): writing %s: %w", slot, filepath.Base(runDst), err)
	}

	// meta.json last: its presence is the completion marker (see List /
	// scanSlot, which ignores any directory without one).
	if err := s.writeMeta(slot, id, meta); err != nil {
		os.RemoveAll(dir)
		return nil, fmt.Errorf("snapshot: Take(%s): %w", slot, err)
	}

	return meta, nil
}

// decodeSave decrypts and parses raw as a savefile.Document, wrapping any
// failure as an *ErrInvalidSave naming fileName.
func decodeSave(raw, key []byte, fileName string) (*savefile.Document, error) {
	plaintext, err := savefile.Decrypt(raw, key)
	if err != nil {
		return nil, &ErrInvalidSave{FileName: fileName, Err: err}
	}
	doc, err := savefile.Parse(plaintext)
	if err != nil {
		return nil, &ErrInvalidSave{FileName: fileName, Err: err}
	}
	return doc, nil
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// List returns every snapshot for slot, newest first, always, by scanning
// the slot's directory directly: any subdirectory without a readable
// meta.json is ignored (the file may not exist yet because Take was
// interrupted before writing it, or the directory may not even be a
// snapshot at all). A slot with no snapshots -- including one whose
// directory doesn't exist yet -- returns an empty, non-nil slice and no
// error.
func (s *Store) List(slot string) ([]Meta, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.list(slot)
}

// list is List's lock-free implementation, for callers already holding
// s.mu (Take's dedupe check, Prune).
func (s *Store) list(slot string) ([]Meta, error) {
	metas, err := s.scanSlot(slot)
	if err != nil {
		return nil, fmt.Errorf("snapshot: List(%s): %w", slot, err)
	}
	sortNewestFirst(metas)
	return metas, nil
}

// scanSlot walks {root}\{slot}\*\meta.json directly, skipping any entry
// that isn't a directory or whose meta.json is missing, unreadable, or
// fails to parse. Order is unspecified -- callers that need newest-first
// call sortNewestFirst.
func (s *Store) scanSlot(slot string) ([]Meta, error) {
	slotDir := filepath.Join(s.root, slot)
	entries, err := os.ReadDir(slotDir)
	if err != nil {
		if os.IsNotExist(err) {
			return []Meta{}, nil
		}
		return nil, fmt.Errorf("scanning %s: %w", slotDir, err)
	}

	metas := make([]Meta, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(slotDir, e.Name(), metaFileName))
		if err != nil {
			// No readable meta.json -- the snapshot never completed (or
			// isn't a snapshot directory at all). Ignore it.
			continue
		}
		var m Meta
		if err := json.Unmarshal(data, &m); err != nil {
			continue
		}
		metas = append(metas, m)
	}
	return metas, nil
}

// sortNewestFirst sorts metas in place, newest TakenAt first, breaking
// ties by ID (which embeds a timestamp) so the order is deterministic even
// when two snapshots share a TakenAt value.
func sortNewestFirst(metas []Meta) {
	sort.Slice(metas, func(i, j int) bool {
		if !metas[i].TakenAt.Equal(metas[j].TakenAt) {
			return metas[i].TakenAt.After(metas[j].TakenAt)
		}
		return metas[i].ID > metas[j].ID
	})
}

// Get reads a single snapshot's metadata by slot and id.
func (s *Store) Get(slot, id string) (*Meta, error) {
	path := filepath.Join(s.root, slot, id, metaFileName)
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("snapshot: Get(%s, %s): %w", slot, id, err)
	}
	var m Meta
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("snapshot: Get(%s, %s): parsing meta.json: %w", slot, id, err)
	}
	return &m, nil
}

// Delete permanently removes a snapshot's entire directory (both .sav
// files and meta.json).
func (s *Store) Delete(slot, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.delete(slot, id)
}

// delete is Delete's lock-free implementation, for Prune (already holding
// s.mu).
func (s *Store) delete(slot, id string) error {
	dir := filepath.Join(s.root, slot, id)
	if _, err := os.Stat(dir); err != nil {
		return fmt.Errorf("snapshot: Delete(%s, %s): %w", slot, id, err)
	}
	if err := os.RemoveAll(dir); err != nil {
		return fmt.Errorf("snapshot: Delete(%s, %s): %w", slot, id, err)
	}
	return nil
}

// Pin sets a snapshot's Pinned flag, persisting it to meta.json. A pinned
// snapshot is never deleted by Prune.
func (s *Store) Pin(slot, id string, pinned bool) error {
	return s.updateMeta(slot, id, func(m *Meta) { m.Pinned = pinned })
}

// Rename sets a snapshot's Label, persisting it to meta.json.
func (s *Store) Rename(slot, id, label string) error {
	return s.updateMeta(slot, id, func(m *Meta) { m.Label = label })
}

// updateMeta reads a snapshot's meta.json, applies mutate, and writes it
// back atomically. Locks s.mu for the whole read-modify-write so a
// concurrent Pin/Rename/Delete can't interleave with it.
func (s *Store) updateMeta(slot, id string, mutate func(*Meta)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, err := s.Get(slot, id)
	if err != nil {
		return fmt.Errorf("snapshot: updating %s/%s: %w", slot, id, err)
	}
	mutate(m)
	if err := s.writeMeta(slot, id, m); err != nil {
		return fmt.Errorf("snapshot: updating %s/%s: %w", slot, id, err)
	}
	return nil
}

// writeMeta marshals m as JSON and writes it to
// {root}\{slot}\{id}\meta.json atomically (temp file, fsync, rename).
func (s *Store) writeMeta(slot, id string, m *Meta) error {
	dir := filepath.Join(s.root, slot, id)
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return fmt.Errorf("encoding meta.json: %w", err)
	}
	if err := atomicWriteFile(dir, metaFileName, data); err != nil {
		return fmt.Errorf("writing meta.json: %w", err)
	}
	return nil
}

// maxPreRestoreKeep bounds how many pre-restore snapshots prunePreRestore
// keeps per slot: unlike every other trigger,
// pre-restore snapshots are permanently exempt from Prune's max-count pass
// below, so without a separate cap they accumulate one per restore forever.
// Undo only ever needs the newest one (see undo.json's undoPointer); a
// handful is safety margin, not a requirement.
const maxPreRestoreKeep = 5

// Prune deletes a slot's oldest snapshots, oldest first, until at most max
// remain -- but it never deletes a Pinned snapshot or one whose Trigger is
// "pre-restore", even if that means more than max snapshots remain
// afterward. Pre-restore snapshots have their own, separate cap: see
// prunePreRestore. It returns how many were actually deleted in total.
//
// Prune is never called automatically (in particular, never from inside
// Take): the caller schedules it explicitly so a hotkey press never blocks
// on deletion.
func (s *Store) Prune(slot string, max int) (deleted int, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if max < 0 {
		max = 0
	}
	metas, err := s.list(slot) // newest first
	if err != nil {
		return 0, fmt.Errorf("snapshot: Prune(%s): %w", slot, err)
	}

	preDeleted, metas, err := s.prunePreRestore(slot, metas)
	deleted += preDeleted
	if err != nil {
		return deleted, fmt.Errorf("snapshot: Prune(%s): %w", slot, err)
	}

	kept := 0
	for i := len(metas) - 1; i >= 0 && len(metas)-kept > max; i-- {
		m := metas[i]
		if m.Pinned || m.Trigger == TriggerPreRestore {
			continue
		}
		if err := s.delete(slot, m.ID); err != nil {
			return deleted, fmt.Errorf("snapshot: Prune(%s): %w", slot, err)
		}
		deleted++
		kept++
	}
	return deleted, nil
}

// prunePreRestore deletes slot's pre-restore snapshots beyond the most
// recent maxPreRestoreKeep, oldest first; a pinned one is exempt, same as
// in Prune's own pass. metas must be newest-first (as List returns it) and
// is not mutated; the snapshots that remain are returned, still
// newest-first, for Prune's max-count pass to run over next.
func (s *Store) prunePreRestore(slot string, metas []Meta) (deleted int, remaining []Meta, err error) {
	remaining = make([]Meta, 0, len(metas))
	kept := 0
	for _, m := range metas {
		if m.Trigger == TriggerPreRestore && !m.Pinned {
			kept++
			if kept > maxPreRestoreKeep {
				if err := s.delete(slot, m.ID); err != nil {
					return deleted, remaining, err
				}
				deleted++
				continue
			}
		}
		remaining = append(remaining, m)
	}
	return deleted, remaining, nil
}

// TotalSize returns the combined size, in bytes, of every snapshot's
// profile and run files (not counting meta.json, which is negligible) for
// slot.
func (s *Store) TotalSize(slot string) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	metas, err := s.scanSlot(slot)
	if err != nil {
		return 0, fmt.Errorf("snapshot: TotalSize(%s): %w", slot, err)
	}
	var total int64
	for _, m := range metas {
		total += m.Profile.Bytes + m.Run.Bytes
	}
	return total, nil
}

// atomicWriteFile writes data to {dir}\{name}, creating dir if necessary,
// via a temp file in dir that is synced, closed, then renamed over the
// destination -- so a crash or power loss never leaves a partially
// written file at the destination path. Mirrors internal/config's and
// internal/savefile's own Save methods.
func atomicWriteFile(dir, name string, data []byte) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("creating %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, "."+name+"-tmp-*")
	if err != nil {
		return fmt.Errorf("creating temp file: %w", err)
	}
	tmpPath := tmp.Name()

	cleanup := true
	defer func() {
		if cleanup {
			tmp.Close()
			os.Remove(tmpPath)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		return fmt.Errorf("writing temp file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		return fmt.Errorf("fsync temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("closing temp file: %w", err)
	}

	if err := os.Rename(tmpPath, filepath.Join(dir, name)); err != nil {
		return fmt.Errorf("renaming temp file into place: %w", err)
	}
	cleanup = false
	return nil
}
