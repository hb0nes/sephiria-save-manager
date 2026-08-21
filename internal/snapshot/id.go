package snapshot

import (
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"time"
)

// newSnapshotID returns a new snapshot ID in the form
// "20260820-212142-a3f1": a local-time timestamp to the second, a dash,
// then 4 random hex digits so two snapshots taken within the same second
// never collide.
func newSnapshotID() string {
	var buf [2]byte
	if _, err := rand.Read(buf[:]); err != nil {
		// crypto/rand failing is extremely unlikely; fall back to the
		// clock's own nanoseconds rather than aborting the snapshot over
		// it.
		binary.BigEndian.PutUint16(buf[:], uint16(time.Now().UnixNano()))
	}
	return fmt.Sprintf("%s-%04x", time.Now().Format("20060102-150405"), binary.BigEndian.Uint16(buf[:]))
}
