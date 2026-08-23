package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/b0nes/sephiria-save-manager/internal/config"
	"github.com/b0nes/sephiria-save-manager/internal/profile"
	"github.com/b0nes/sephiria-save-manager/internal/snapshot"
	"github.com/b0nes/sephiria-save-manager/internal/winproc"
)

// newTestApp builds an App over a scratch save dir seeded from fixtures
// and a scratch snapshot store. Never touches the real save directory.
func newTestApp(t *testing.T) *App {
	t.Helper()
	saveDir := t.TempDir()
	seedSaveDir(t, saveDir, "profile_2220.sav", "run_midrun_504.sav")

	cfg := config.Default()
	storeRoot := t.TempDir()
	a := &App{
		cfg:        cfg,
		store:      snapshot.NewStore(storeRoot, cfg.Key()),
		storeRoot:  storeRoot,
		saveDir:    saveDir,
		activeSlot: "SLOT1",
		slots:      []profile.Slot{{Name: "SLOT1", ProfileExists: true, RunExists: true}},
		ui:         uiState{Theme: defaultTheme, ActiveSlot: "SLOT1"},
	}
	return a
}

func seedSaveDir(t *testing.T, dir, profileFixture, runFixture string) {
	t.Helper()
	copyFixture(t, profileFixture, filepath.Join(dir, "SLOT1.sav"))
	copyFixture(t, runFixture, filepath.Join(dir, "SLOT1TMP.sav"))
}

func copyFixture(t *testing.T, name, dst string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(fixtureDir, name))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestTakeThenDedupe(t *testing.T) {
	a := newTestApp(t)

	res := a.doTake(snapshot.TriggerManual, "before boss")
	if res.Status != "ok" {
		t.Fatalf("first take: %+v", res)
	}
	if res.Snapshot == nil || !res.Snapshot.InRun {
		t.Fatalf("snapshot vm missing or not in-run: %+v", res.Snapshot)
	}
	if res.Snapshot.Label != "before boss" {
		t.Errorf("label = %q", res.Snapshot.Label)
	}

	res2 := a.doTake(snapshot.TriggerManual, "")
	if res2.Status != "unchanged" {
		t.Fatalf("identical take must dedupe: %+v", res2)
	}
	if res2.Message != copyNothingChanged {
		t.Errorf("dedupe message = %q", res2.Message)
	}

	tl, err := a.Timeline()
	if err != nil {
		t.Fatal(err)
	}
	if tl.TotalCount != 1 {
		t.Errorf("store holds %d snapshots, want 1", tl.TotalCount)
	}
}

func TestRestoreAndUndoRoundTrip(t *testing.T) {
	a := newTestApp(t)

	// State A: mid-run. Snapshot it.
	resA := a.doTake(snapshot.TriggerManual, "state A")
	if resA.Status != "ok" {
		t.Fatalf("take A: %+v", resA)
	}
	idA := resA.Snapshot.ID

	// Advance the live dir to state B and snapshot that too.
	seedSaveDir(t, a.saveDir, "profile_2218.sav", "run_early_426.sav")
	resB := a.doTake(snapshot.TriggerManual, "state B")
	if resB.Status != "ok" {
		t.Fatalf("take B: %+v", resB)
	}

	// Restore A (force: the interlock's process check is irrelevant here).
	restored := a.doRestore(idA, true)
	if restored.Status != "ok" {
		t.Fatalf("restore A: %+v", restored)
	}
	liveA, err := os.ReadFile(filepath.Join(a.saveDir, "SLOT1TMP.sav"))
	if err != nil {
		t.Fatal(err)
	}
	wantA, _ := os.ReadFile(filepath.Join(fixtureDir, "run_midrun_504.sav"))
	if string(liveA) != string(wantA) {
		t.Fatal("live run file does not match restored snapshot A")
	}

	if !a.undoAvailable("SLOT1") {
		t.Error("undo must be available after a restore")
	}

	// Undo: back to state B.
	undone := a.doUndo(true)
	if undone.Status != "ok" {
		t.Fatalf("undo: %+v", undone)
	}
	liveB, _ := os.ReadFile(filepath.Join(a.saveDir, "SLOT1TMP.sav"))
	wantB, _ := os.ReadFile(filepath.Join(fixtureDir, "run_early_426.sav"))
	if string(liveB) != string(wantB) {
		t.Fatal("undo did not bring back state B")
	}
}

func TestRestoreLatestSkipsPreRestore(t *testing.T) {
	a := newTestApp(t)

	resA := a.doTake(snapshot.TriggerManual, "A")
	if resA.Status != "ok" {
		t.Fatal(resA.Message)
	}
	seedSaveDir(t, a.saveDir, "profile_2218.sav", "run_early_426.sav")
	resB := a.doTake(snapshot.TriggerManual, "B")
	if resB.Status != "ok" {
		t.Fatal(resB.Message)
	}
	// Restoring A leaves a pre-restore snapshot of B's bytes as the newest
	// entry... except B's bytes are already stored, so it dedupes. Either
	// way, RestoreLatest afterwards must pick a real snapshot, not a
	// pre-restore one, and succeed.
	if res := a.doRestore(resA.Snapshot.ID, true); res.Status != "ok" {
		t.Fatal(res.Message)
	}
	res := a.doRestoreLatest(true)
	if res.Status != "ok" {
		t.Fatalf("restore latest: %+v", res)
	}
	if res.Snapshot.Trigger == string(snapshot.TriggerPreRestore) {
		t.Error("restore latest picked a pre-restore snapshot")
	}
}

func TestDetailFromStore(t *testing.T) {
	a := newTestApp(t)
	res := a.doTake(snapshot.TriggerManual, "")
	if res.Status != "ok" {
		t.Fatal(res.Message)
	}
	d, err := a.Detail(res.Snapshot.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !d.HasInventory || d.ItemCount == 0 {
		t.Errorf("detail = %+v", d)
	}
}

func TestEditorLoadAndSave(t *testing.T) {
	if running, err := winproc.SephiriaRunning(); err == nil && running {
		t.Skip("Sephiria is running; editor save is interlocked")
	}
	a := newTestApp(t)

	vm, err := a.EditorLoad()
	if err != nil {
		t.Fatal(err)
	}
	if len(vm.Groups) == 0 {
		t.Fatal("no curated groups")
	}
	if !vm.InRun {
		t.Error("mid-run fixture must load as in-run")
	}

	// Find the gold field and change it.
	var gold *EditorFieldVM
	for gi := range vm.Groups {
		for fi := range vm.Groups[gi].Fields {
			if vm.Groups[gi].Fields[fi].Key == "Player0Money" {
				gold = &vm.Groups[gi].Fields[fi]
			}
		}
	}
	if gold == nil || !gold.Present || gold.File != "run" {
		t.Fatalf("Player0Money not usable: %+v", gold)
	}

	res := a.EditorSave([]ChangeVM{{File: "run", Key: "Player0Money", Value: "12345"}})
	if res.Status != "ok" {
		t.Fatalf("editor save: %+v", res)
	}

	// The value landed and a pre-edit snapshot exists.
	live := a.Live()
	if live.Gold != 12345 {
		t.Errorf("gold = %d, want 12345", live.Gold)
	}
	tl, _ := a.Timeline()
	foundPreEdit := false
	for _, g := range tl.Runs {
		for _, s := range g.Snapshots {
			if s.Trigger == string(snapshot.TriggerPreEdit) {
				foundPreEdit = true
			}
		}
	}
	if !foundPreEdit {
		t.Error("editor save must snapshot the previous state first")
	}
}

func TestEditorSaveRejectsBadValue(t *testing.T) {
	a := newTestApp(t)
	res := a.EditorSave([]ChangeVM{{File: "run", Key: "Player0Money", Value: "not-a-number"}})
	if res.Status != "error" {
		t.Fatalf("bad value must be rejected: %+v", res)
	}
	// Nothing was written.
	live := a.Live()
	if live.Gold == 0 {
		t.Error("live save unreadable after rejected edit")
	}
}

func TestEditorRawCoversBothFiles(t *testing.T) {
	a := newTestApp(t)
	rows, err := a.EditorRaw()
	if err != nil {
		t.Fatal(err)
	}
	var run, prof int
	for _, r := range rows {
		switch r.File {
		case "run":
			run++
		case "profile":
			prof++
		}
	}
	if run != 504 || prof != 2220 {
		t.Errorf("raw rows = %d run / %d profile, want 504/2220 (fixture sizes)", run, prof)
	}
}
