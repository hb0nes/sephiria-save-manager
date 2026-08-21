package snapshot

import (
	"testing"
	"time"

	"github.com/b0nes/sephiria-save-manager/internal/savefile"
)

// TestNFR2SnapshotLatencyUnderBudget is NFR-2's real, measured evidence:
// "snapshot completes in <250ms". It runs Store.Take against the largest
// real fixture pair (the 504-field mid-run save -- the worst case among
// the fixtures in internal/savefile/testdata) 20 times, each against a
// fresh store root so every call does the full read-validate-hash-copy
// path rather than short-circuiting through the dedupe path (which
// returns almost immediately and would make the number meaningless), and
// reports min/median/max wall-clock latency via t.Log so the numbers
// land in `go test -v` output verbatim -- not asserted, measured.
func TestNFR2SnapshotLatencyUnderBudget(t *testing.T) {
	saveDir := newSaveDir(t, "profile_2220.sav", "run_midrun_504.sav")

	const n = 20
	samples := make([]time.Duration, n)
	for i := 0; i < n; i++ {
		root := t.TempDir()
		store := NewStore(root, savefile.DefaultKey())

		start := time.Now()
		if _, err := store.Take(saveDir, "SLOT1", TriggerManual, ""); err != nil {
			t.Fatalf("Take iteration %d: %v", i, err)
		}
		samples[i] = time.Since(start)
	}

	sorted := append([]time.Duration(nil), samples...)
	for i := 1; i < len(sorted); i++ {
		for j := i; j > 0 && sorted[j] < sorted[j-1]; j-- {
			sorted[j], sorted[j-1] = sorted[j-1], sorted[j]
		}
	}
	min, max, median := sorted[0], sorted[len(sorted)-1], sorted[len(sorted)/2]

	t.Logf("NFR-2: Take(run_midrun_504.sav pair) over %d iterations: min=%v median=%v max=%v", n, min, median, max)
	for i, s := range samples {
		t.Logf("  iteration %2d: %v", i, s)
	}

	const budget = 250 * time.Millisecond
	if max > budget {
		t.Errorf("NFR-2 FAILED: max latency %v exceeds the 250ms budget", max)
	}
}
