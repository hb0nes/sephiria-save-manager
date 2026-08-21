// This file (journal.go) is the on-disk half: a marker that a pair write
// (atomicPairWrite, restore.go) is in flight, so a crash or power loss
// between its two moves is detectable at next launch instead of invisible.
package snapshot

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// restoreJournalFileName is the pair-write-in-flight marker's name inside a
// slot directory: {root}/{slot}/restore-in-progress.json.
const restoreJournalFileName = "restore-in-progress.json"

// restoreJournal is restore-in-progress.json's contents: which snapshot
// represents saveDir's state right before the pair write that was in
// flight when this was written.
type restoreJournal struct {
	SnapshotID string    `json:"snapshotId"`
	StartedAt  time.Time `json:"startedAt"`
}

// writeRestoreJournal records id as slot's in-flight pair write. Best
// effort: a failure here does not block the write already in progress, it
// only means a crash during that write can't be detected at next launch.
func (s *Store) writeRestoreJournal(slot, id string) error {
	dir := filepath.Join(s.root, slot)
	data, err := json.Marshal(restoreJournal{SnapshotID: id, StartedAt: time.Now().UTC()})
	if err != nil {
		return fmt.Errorf("encoding %s: %w", restoreJournalFileName, err)
	}
	return atomicWriteFile(dir, restoreJournalFileName, data)
}

// clearRestoreJournal removes slot's journal, if any. Called only once
// saveDir's live pair is known coherent again (the write finished, or its
// rollback did) -- best effort, since a failure here just leaves a stale
// file that IncompleteRestore's existence check below still can't misfire
// on, as it also confirms the pointed-to snapshot exists.
func (s *Store) clearRestoreJournal(slot string) {
	_ = os.Remove(filepath.Join(s.root, slot, restoreJournalFileName))
}

// IncompleteRestore reports whether slot has a pair write that started but
// never finished: a crash or power loss between atomicPairWrite's two
// moves. ok is true only when the journal exists AND still names a
// snapshot that actually exists in the store, so a journal a later,
// clean write failed to clear can't misreport a healthy slot as broken.
// snapshotID, when ok, is the snapshot the caller should offer to restore.
func (s *Store) IncompleteRestore(slot string) (snapshotID string, ok bool, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	data, err := os.ReadFile(filepath.Join(s.root, slot, restoreJournalFileName))
	if err != nil {
		if os.IsNotExist(err) {
			return "", false, nil
		}
		return "", false, fmt.Errorf("snapshot: IncompleteRestore(%s): reading journal: %w", slot, err)
	}
	var j restoreJournal
	if err := json.Unmarshal(data, &j); err != nil {
		return "", false, fmt.Errorf("snapshot: IncompleteRestore(%s): parsing journal: %w", slot, err)
	}
	if j.SnapshotID == "" {
		return "", false, nil
	}
	if _, err := s.Get(slot, j.SnapshotID); err != nil {
		return "", false, nil
	}
	return j.SnapshotID, true, nil
}
