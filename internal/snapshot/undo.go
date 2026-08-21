package snapshot

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// undoFileName is the undo pointer's name inside a slot directory:
// {root}/{slot}/undo.json.
const undoFileName = "undo.json"

// undoPointer is undo.json's contents: which snapshot Undo should restore
// to. Restore writes this after every successful restore so Undo does not
// have to infer the target from Trigger -- Take's dedupe path can return
// an existing snapshot whose Trigger was never "pre-restore" (see Take's
// and Restore's own comments), which a trigger scan alone misses.
type undoPointer struct {
	SnapshotID string `json:"snapshotId"`
}

// writeUndoPointer records id as slot's undo target. Best effort: a
// failure here does not undo the restore that already succeeded, it only
// means Undo falls back to the trigger scan.
func (s *Store) writeUndoPointer(slot, id string) error {
	dir := filepath.Join(s.root, slot)
	data, err := json.Marshal(undoPointer{SnapshotID: id})
	if err != nil {
		return fmt.Errorf("encoding undo.json: %w", err)
	}
	return atomicWriteFile(dir, undoFileName, data)
}

// readUndoPointer reads slot's undo target. ok is false, with no error,
// when undo.json does not exist -- a store written before this pointer
// existed, or a slot that has never been restored -- so the caller falls
// back to the trigger scan.
func (s *Store) readUndoPointer(slot string) (id string, ok bool, err error) {
	data, err := os.ReadFile(filepath.Join(s.root, slot, undoFileName))
	if err != nil {
		if os.IsNotExist(err) {
			return "", false, nil
		}
		return "", false, fmt.Errorf("reading undo.json: %w", err)
	}
	var p undoPointer
	if err := json.Unmarshal(data, &p); err != nil {
		return "", false, fmt.Errorf("parsing undo.json: %w", err)
	}
	if p.SnapshotID == "" {
		return "", false, nil
	}
	return p.SnapshotID, true, nil
}
