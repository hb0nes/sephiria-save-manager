package screens

import (
	"bytes"
	"crypto/sha256"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/b0nes/sephiria-save-manager/internal/applog"
	"github.com/b0nes/sephiria-save-manager/internal/config"
	"github.com/b0nes/sephiria-save-manager/internal/notify"
	"github.com/b0nes/sephiria-save-manager/internal/profile"
	"github.com/b0nes/sephiria-save-manager/internal/savefile"
	"github.com/b0nes/sephiria-save-manager/internal/schema"
	"github.com/b0nes/sephiria-save-manager/internal/snapshot"
)

// fixturePath returns the path to a fixture under
// internal/savefile/testdata, relative to this package (ui/screens).
func fixturePath(name string) string {
	return filepath.Join("..", "..", "internal", "savefile", "testdata", name)
}

func loadFixture(t *testing.T, name string) *savefile.Document {
	t.Helper()
	doc, err := savefile.Load(fixturePath(name), savefile.DefaultKey())
	if err != nil {
		t.Fatalf("loading fixture %s: %v", name, err)
	}
	return doc
}

// --- FR-10: opening a save and saving it with no edits must produce a
// byte-identical file. This exercises exactly the editor's own load/save
// path: newLoadedDoc wraps savefile.Load's result (as loadSource does),
// and a save with no pending changes calls doc.Save directly (as saveIO's
// step 4 does for every save, edited or not). ---

func TestFR10NoOpSaveByteIdentical(t *testing.T) {
	fixtures := []string{
		"profile_2220.sav",
		"profile_2218.sav",
		"profile_backup_2220.sav",
		"run_town_stub.sav",
		"run_midrun_504.sav",
		"run_early_426.sav",
	}
	key := savefile.DefaultKey()

	for _, name := range fixtures {
		t.Run(name, func(t *testing.T) {
			origPath := fixturePath(name)
			origBytes, err := os.ReadFile(origPath)
			if err != nil {
				t.Fatalf("reading original fixture: %v", err)
			}

			doc, err := savefile.Load(origPath, key)
			if err != nil {
				t.Fatalf("Load: %v", err)
			}

			ld := newLoadedDoc(name, doc)
			if n := ld.changedCount(); n != 0 {
				t.Fatalf("fresh load reports %d change(s), want 0", n)
			}

			outPath := filepath.Join(t.TempDir(), name)
			if err := ld.doc.Save(outPath, key); err != nil {
				t.Fatalf("Save: %v", err)
			}

			gotBytes, err := os.ReadFile(outPath)
			if err != nil {
				t.Fatalf("reading saved file: %v", err)
			}

			origSum := sha256.Sum256(origBytes)
			gotSum := sha256.Sum256(gotBytes)
			if origSum != gotSum {
				t.Errorf("SHA-256 mismatch: got %x, want %x", gotSum, origSum)
			}
		})
	}
}

// --- F4: the editor's save routes through the atomic pair machinery ---

// TestEditorSaveRollsBackProfileWhenRunFileMoveFails is F4's regression
// test. It makes the run file's destination read-only so its move (the
// second of Store.WritePair's two moves) fails after the profile file's
// move already succeeded -- AT-9's exact scenario, reached here through a
// real filesystem fault rather than a test seam internal to package
// snapshot -- and confirms the profile file is rolled back to its
// pre-save bytes instead of left holding half of a new, mismatched pair.
func TestEditorSaveRollsBackProfileWhenRunFileMoveFails(t *testing.T) {
	e := newTestEditor(t)
	key := e.cfg.Key()

	profilePath := filepath.Join(e.saveDir, "SLOT1.sav")
	runPath := filepath.Join(e.saveDir, "SLOT1TMP.sav")
	origProfile, err := os.ReadFile(profilePath)
	if err != nil {
		t.Fatalf("reading original profile: %v", err)
	}
	origRun, err := os.ReadFile(runPath)
	if err != nil {
		t.Fatalf("reading original run file: %v", err)
	}

	profileDoc, err := savefile.Load(profilePath, key)
	if err != nil {
		t.Fatalf("Load profile: %v", err)
	}
	runDoc, err := savefile.Load(runPath, key)
	if err != nil {
		t.Fatalf("Load run: %v", err)
	}
	// A real edit, so the rolled-back bytes are provably the ORIGINAL
	// profile, not merely new bytes that happen to be identical.
	if err := profileDoc.Set("Sapphire", "999999"); err != nil {
		t.Fatalf("Set Sapphire: %v", err)
	}

	if err := os.Chmod(runPath, 0o444); err != nil {
		t.Fatalf("making run file read-only: %v", err)
	}
	t.Cleanup(func() { os.Chmod(runPath, 0o644) })

	preEditID, err := e.saveIO(true, e.saveDir, "SLOT1", key, profileDoc, runDoc, nil, nil)
	if err == nil {
		t.Fatalf("saveIO: expected an error from the read-only run file, got nil")
	}
	if preEditID == "" {
		t.Errorf("saveIO: preEditID is empty, want the pre-edit snapshot's ID even on a failed save")
	}

	gotProfile, err := os.ReadFile(profilePath)
	if err != nil {
		t.Fatalf("reading profile after failed save: %v", err)
	}
	if !bytes.Equal(gotProfile, origProfile) {
		t.Errorf("SLOT1.sav after a failed save was NOT rolled back to its pre-save bytes (F4)")
	}
	gotRun, err := os.ReadFile(runPath)
	if err != nil {
		t.Fatalf("reading run file after failed save: %v", err)
	}
	if !bytes.Equal(gotRun, origRun) {
		t.Errorf("SLOT1TMP.sav changed despite its move failing")
	}

	if matches, _ := filepath.Glob(filepath.Join(e.saveDir, "*.tmp-*")); len(matches) != 0 {
		t.Errorf("leftover .tmp-{pid} files after failed save: %v", matches)
	}
}

// --- loadedDoc: changes, revert, add, delete, resetBaseline ---

func TestLoadedDocNoChangesInitially(t *testing.T) {
	ld := newLoadedDoc("run_midrun_504.sav", loadFixture(t, "run_midrun_504.sav"))
	if n := ld.changedCount(); n != 0 {
		t.Fatalf("changedCount() = %d, want 0", n)
	}
	if len(ld.changes()) != 0 {
		t.Fatalf("changes() = %v, want empty", ld.changes())
	}
	if ld.isChanged("Player0HP") {
		t.Error("isChanged(\"Player0HP\") = true, want false")
	}
}

func TestLoadedDocSetValueTracksChange(t *testing.T) {
	ld := newLoadedDoc("run_midrun_504.sav", loadFixture(t, "run_midrun_504.sav"))

	if err := ld.setValue("Player0MP", "999"); err != nil {
		t.Fatalf("setValue: %v", err)
	}
	if !ld.isChanged("Player0MP") {
		t.Error("isChanged(\"Player0MP\") = false after edit, want true")
	}
	if n := ld.changedCount(); n != 1 {
		t.Fatalf("changedCount() = %d, want 1", n)
	}
	changes := ld.changes()
	if len(changes) != 1 || changes[0].Key != "Player0MP" || changes[0].Value != "999" || changes[0].Deleted {
		t.Fatalf("changes() = %+v, want [{Player0MP false 999}]", changes)
	}

	// Setting it back to the original value un-marks it as changed.
	if err := ld.setValue("Player0MP", "75"); err != nil {
		t.Fatalf("setValue back: %v", err)
	}
	if ld.isChanged("Player0MP") {
		t.Error("isChanged(\"Player0MP\") = true after reverting to original value, want false")
	}
	if n := ld.changedCount(); n != 0 {
		t.Fatalf("changedCount() = %d after reverting to original value, want 0", n)
	}
}

func TestLoadedDocSetValueRejectsWrongType(t *testing.T) {
	ld := newLoadedDoc("run_midrun_504.sav", loadFixture(t, "run_midrun_504.sav"))
	if err := ld.setValue("Player0MP", "not a number"); err == nil {
		t.Error("setValue with a non-numeric value on an int field = nil error, want error")
	}
	if ld.isChanged("Player0MP") {
		t.Error("a rejected setValue should not mark the field changed")
	}
}

func TestLoadedDocRevertModified(t *testing.T) {
	ld := newLoadedDoc("run_midrun_504.sav", loadFixture(t, "run_midrun_504.sav"))
	if err := ld.setValue("Player0Money", "1"); err != nil {
		t.Fatal(err)
	}
	if err := ld.revert("Player0Money"); err != nil {
		t.Fatalf("revert: %v", err)
	}
	f, ok := ld.doc.Get("Player0Money")
	if !ok || f.Value != "97642" {
		t.Fatalf("after revert, Player0Money = %+v, want original value 97642", f)
	}
	if ld.isChanged("Player0Money") {
		t.Error("isChanged after revert = true, want false")
	}
}

func TestLoadedDocAddAndDeleteField(t *testing.T) {
	ld := newLoadedDoc("run_midrun_504.sav", loadFixture(t, "run_midrun_504.sav"))

	if err := ld.addField("MyNewField", savefile.TypeInt, "42"); err != nil {
		t.Fatalf("addField: %v", err)
	}
	f, ok := ld.doc.Get("MyNewField")
	if !ok || f.Value != "42" || f.Type != savefile.TypeInt {
		t.Fatalf("MyNewField after add = %+v, ok=%v", f, ok)
	}
	if !ld.isChanged("MyNewField") {
		t.Error("a newly added field should be reported as changed")
	}

	// Adding a duplicate key must fail.
	if err := ld.addField("MyNewField", savefile.TypeInt, "1"); err == nil {
		t.Error("addField with a duplicate key = nil error, want error")
	}

	// Render must still be well-formed after the structural edit (resync
	// round-tripped through Render/Parse without error, and the document
	// still parses).
	rendered := ld.doc.Render()
	if _, err := savefile.Parse(rendered); err != nil {
		t.Fatalf("document does not parse after addField: %v", err)
	}

	if err := ld.deleteField("MyNewField"); err != nil {
		t.Fatalf("deleteField: %v", err)
	}
	if ld.doc.Has("MyNewField") {
		t.Error("MyNewField still present after deleteField")
	}
	if ld.isChanged("MyNewField") {
		t.Error("a field added then deleted within the same session should show no net change")
	}
}

func TestLoadedDocDeleteExistingFieldIsChange(t *testing.T) {
	ld := newLoadedDoc("run_midrun_504.sav", loadFixture(t, "run_midrun_504.sav"))
	if err := ld.deleteField("Player0RerollDice"); err != nil {
		t.Fatalf("deleteField: %v", err)
	}
	if !ld.isChanged("Player0RerollDice") {
		t.Error("deleting a pre-existing field should be reported as changed")
	}
	changes := ld.changes()
	found := false
	for _, c := range changes {
		if c.Key == "Player0RerollDice" {
			found = true
			if !c.Deleted {
				t.Error("change for a deleted field should have Deleted=true")
			}
		}
	}
	if !found {
		t.Error("deleted field not present in changes()")
	}

	// Revert re-adds it with its original value.
	if err := ld.revert("Player0RerollDice"); err != nil {
		t.Fatalf("revert: %v", err)
	}
	f, ok := ld.doc.Get("Player0RerollDice")
	if !ok || f.Value != "9986" {
		t.Fatalf("after reverting a delete, Player0RerollDice = %+v, want original 9986", f)
	}
}

func TestLoadedDocRevertAll(t *testing.T) {
	ld := newLoadedDoc("run_midrun_504.sav", loadFixture(t, "run_midrun_504.sav"))
	origKeys := len(ld.doc.Fields)

	if err := ld.setValue("Player0Money", "1"); err != nil {
		t.Fatal(err)
	}
	if err := ld.addField("Extra", savefile.TypeBool, "true"); err != nil {
		t.Fatal(err)
	}
	if err := ld.deleteField("Player0RerollDice"); err != nil {
		t.Fatal(err)
	}
	if ld.changedCount() != 3 {
		t.Fatalf("changedCount() = %d before revertAll, want 3", ld.changedCount())
	}

	if err := ld.revertAll(); err != nil {
		t.Fatalf("revertAll: %v", err)
	}
	if n := ld.changedCount(); n != 0 {
		t.Fatalf("changedCount() = %d after revertAll, want 0", n)
	}
	if len(ld.doc.Fields) != origKeys {
		t.Fatalf("field count after revertAll = %d, want original %d", len(ld.doc.Fields), origKeys)
	}
	f, ok := ld.doc.Get("Player0Money")
	if !ok || f.Value != "97642" {
		t.Fatalf("Player0Money after revertAll = %+v, want original 97642", f)
	}
}

func TestLoadedDocResetBaseline(t *testing.T) {
	ld := newLoadedDoc("run_midrun_504.sav", loadFixture(t, "run_midrun_504.sav"))
	if err := ld.setValue("Player0Money", "1"); err != nil {
		t.Fatal(err)
	}
	if ld.changedCount() != 1 {
		t.Fatalf("changedCount() = %d, want 1", ld.changedCount())
	}
	ld.resetBaseline()
	if n := ld.changedCount(); n != 0 {
		t.Fatalf("changedCount() after resetBaseline = %d, want 0 (the new baseline is the post-save state)", n)
	}
	// Reverting after resetBaseline restores to the NEW baseline (1), not
	// the original load-time value.
	if err := ld.setValue("Player0Money", "2"); err != nil {
		t.Fatal(err)
	}
	if err := ld.revert("Player0Money"); err != nil {
		t.Fatal(err)
	}
	f, _ := ld.doc.Get("Player0Money")
	if f.Value != "1" {
		t.Errorf("Player0Money after revert post-resetBaseline = %q, want %q", f.Value, "1")
	}
}

// --- validateChanges / verifyChangesApplied ---

func TestValidateChangesCatchesOutOfBoundsCatalogField(t *testing.T) {
	changes := []fieldChange{{Key: "Player0Level", Value: "150"}} // catalog bound is 1-99
	key, err := validateChanges(changes)
	if err == nil {
		t.Fatal("validateChanges = nil error for an out-of-bounds catalog field, want error")
	}
	if key != "Player0Level" {
		t.Errorf("offending key = %q, want %q", key, "Player0Level")
	}
}

func TestValidateChangesIgnoresNonCatalogKeys(t *testing.T) {
	changes := []fieldChange{{Key: "Player0Weapon", Value: "999999"}} // unbounded in the catalog
	if key, err := validateChanges(changes); err != nil {
		t.Errorf("validateChanges = (%q, %v), want no error for an unbounded catalog field", key, err)
	}
	changes = []fieldChange{{Key: "SomeRawOnlyField", Value: "anything"}}
	if key, err := validateChanges(changes); err != nil {
		t.Errorf("validateChanges = (%q, %v), want no error for a non-catalog key", key, err)
	}
}

func TestValidateChangesSkipsDeletedEntries(t *testing.T) {
	changes := []fieldChange{{Key: "Player0Level", Deleted: true}}
	if key, err := validateChanges(changes); err != nil {
		t.Errorf("validateChanges of a Deleted change = (%q, %v), want no error (nothing to validate)", key, err)
	}
}

func TestValidateChangesFocusesFirstOffender(t *testing.T) {
	changes := []fieldChange{
		{Key: "Player0Money", Value: "100"}, // fine
		{Key: "Player0Level", Value: "0"},   // below Min 1 -- first offender
		{Key: "Player0Level", Value: "150"}, // also bad, but not first
	}
	key, err := validateChanges(changes)
	if err == nil || key != "Player0Level" {
		t.Fatalf("validateChanges = (%q, %v), want the first offending key", key, err)
	}
}

func TestVerifyChangesAppliedSucceeds(t *testing.T) {
	doc := loadFixture(t, "run_midrun_504.sav")
	changes := []fieldChange{{Key: "Player0HP", Value: "21.7510757"}}
	if err := verifyChangesApplied(doc, changes); err != nil {
		t.Errorf("verifyChangesApplied = %v, want nil (value matches)", err)
	}
}

func TestVerifyChangesAppliedCatchesMismatch(t *testing.T) {
	doc := loadFixture(t, "run_midrun_504.sav")
	changes := []fieldChange{{Key: "Player0HP", Value: "99.0"}}
	if err := verifyChangesApplied(doc, changes); err == nil {
		t.Error("verifyChangesApplied = nil, want error (value does not match)")
	}
}

func TestVerifyChangesAppliedCatchesMissingField(t *testing.T) {
	doc := loadFixture(t, "run_midrun_504.sav")
	changes := []fieldChange{{Key: "DoesNotExist", Value: "1"}}
	if err := verifyChangesApplied(doc, changes); err == nil {
		t.Error("verifyChangesApplied = nil, want error (field missing)")
	}
}

func TestVerifyChangesAppliedDeleted(t *testing.T) {
	doc := loadFixture(t, "run_midrun_504.sav")
	// Player0MP genuinely exists, so a Deleted change referring to it must
	// be reported as a mismatch (it's supposed to be gone).
	changes := []fieldChange{{Key: "Player0MP", Deleted: true}}
	if err := verifyChangesApplied(doc, changes); err == nil {
		t.Error("verifyChangesApplied = nil for a Deleted change on a field that still exists, want error")
	}
	changes = []fieldChange{{Key: "DoesNotExist", Deleted: true}}
	if err := verifyChangesApplied(doc, changes); err != nil {
		t.Errorf("verifyChangesApplied = %v for a Deleted change on a genuinely absent field, want nil", err)
	}
}

// --- rawRows: filter, document order, change marker ---

func TestRawRowsBasics(t *testing.T) {
	ld := newLoadedDoc("run_midrun_504.sav", loadFixture(t, "run_midrun_504.sav"))
	m := newRawRows()
	m.setDoc(ld)

	total := m.rowCount()
	if total == 0 {
		t.Fatal("rowCount() = 0, want > 0")
	}
	if total != len(ld.doc.Fields) {
		t.Errorf("rowCount() = %d, want %d (all fields, no filter)", total, len(ld.doc.Fields))
	}

	row, ok := m.RowForKey("Player0HP")
	if !ok {
		t.Fatal("RowForKey(\"Player0HP\") not found")
	}
	if got := m.cellText(row, rawColKey); got != "Player0HP" {
		t.Errorf("cellText(row, rawColKey) = %v, want %q", got, "Player0HP")
	}
	if got := m.cellText(row, rawColType); got != "float" {
		t.Errorf("cellText(row, rawColType) = %v, want %q", got, "float")
	}
	if got := m.cellText(row, rawColValue); got != "21.7510757" {
		t.Errorf("cellText(row, rawColValue) = %v, want %q", got, "21.7510757")
	}
	if got := m.cellText(row, rawColMarker); got != "" {
		t.Errorf("cellText(row, rawColMarker) = %v, want empty before any edit", got)
	}
}

func TestRawRowsNeverReSorted(t *testing.T) {
	ld := newLoadedDoc("run_midrun_504.sav", loadFixture(t, "run_midrun_504.sav"))
	m := newRawRows()
	m.setDoc(ld)

	// visible must be strictly increasing indexes into ld.doc.Fields --
	// i.e. exactly document order, never re-sorted (e.g. alphabetically).
	prev := -1
	for _, idx := range m.visible {
		if idx <= prev {
			t.Fatalf("visible indexes not in strictly increasing document order: %v", m.visible)
		}
		prev = idx
	}
	// Spot-check: the very first field in the raw fixture's Keys() must be
	// row 0 with no filter applied.
	if m.rowCount() == 0 {
		t.Fatal("no rows")
	}
	firstKey, _ := m.fieldAt(0)
	if firstKey.Key != ld.doc.Fields[0].Key {
		t.Errorf("row 0 key = %q, want the document's first field %q", firstKey.Key, ld.doc.Fields[0].Key)
	}
}

func TestRawRowsFilterMatchesKeyAndValue(t *testing.T) {
	ld := newLoadedDoc("run_midrun_504.sav", loadFixture(t, "run_midrun_504.sav"))
	m := newRawRows()
	m.setDoc(ld)
	total := m.rowCount()

	m.setFilter("player0hp") // case-insensitive key match
	if m.rowCount() != 1 {
		t.Fatalf("rowCount() after key filter = %d, want 1", m.rowCount())
	}
	f, _ := m.fieldAt(0)
	if f.Key != "Player0HP" {
		t.Errorf("filtered row key = %q, want Player0HP", f.Key)
	}

	m.setFilter("21.7510757") // value match
	if m.rowCount() < 1 {
		t.Fatal("rowCount() after value filter = 0, want at least the Player0HP row")
	}
	found := false
	for i := 0; i < m.rowCount(); i++ {
		if f, _ := m.fieldAt(i); f.Key == "Player0HP" {
			found = true
		}
	}
	if !found {
		t.Error("value filter \"21.7510757\" did not match Player0HP")
	}

	m.setFilter("")
	if m.rowCount() != total {
		t.Errorf("rowCount() after clearing filter = %d, want original %d", m.rowCount(), total)
	}

	m.setFilter("this substring matches nothing at all, surely")
	if m.rowCount() != 0 {
		t.Errorf("rowCount() for a non-matching filter = %d, want 0", m.rowCount())
	}
}

func TestRawRowsChangeMarker(t *testing.T) {
	ld := newLoadedDoc("run_midrun_504.sav", loadFixture(t, "run_midrun_504.sav"))
	m := newRawRows()
	m.setDoc(ld)

	row, ok := m.RowForKey("Player0MP")
	if !ok {
		t.Fatal("RowForKey(\"Player0MP\") not found")
	}
	if got := m.cellText(row, rawColMarker); got != "" {
		t.Errorf("marker before edit = %v, want empty", got)
	}

	if err := ld.setValue("Player0MP", "999"); err != nil {
		t.Fatal(err)
	}
	m.refresh()

	row, ok = m.RowForKey("Player0MP")
	if !ok {
		t.Fatal("RowForKey(\"Player0MP\") not found after edit")
	}
	if got := m.cellText(row, rawColMarker); got != "●" {
		t.Errorf("marker after edit = %v, want \"●\"", got)
	}
	if got := m.cellText(row, rawColValue); got != "999" {
		t.Errorf("value column after edit = %v, want \"999\"", got)
	}
}

func TestRawRowsEmpty(t *testing.T) {
	m := newRawRows()
	if got := m.rowCount(); got != 0 {
		t.Errorf("rowCount() on an unbound model = %d, want 0", got)
	}
	if got := m.cellText(0, rawColKey); got != "" {
		t.Errorf("cellText on an unbound model = %v, want empty", got)
	}
	if _, ok := m.RowForKey("anything"); ok {
		t.Error("RowForKey on an unbound model = ok, want not found")
	}
}

// --- Floor* JSON: isFloorFieldKey, pretty-print/minify round trip ---

func TestIsFloorFieldKey(t *testing.T) {
	cases := map[string]bool{
		"Floor0":     true,
		"Floor45":    true,
		"Floor":      false,
		"FloorCount": false,
		"Floors":     false,
		"Player0HP":  false,
		"Floor0Name": false,
	}
	for key, want := range cases {
		if got := isFloorFieldKey(key); got != want {
			t.Errorf("isFloorFieldKey(%q) = %v, want %v", key, got, want)
		}
	}
}

// TestFloorJSONRoundTrip is the exact property the build spec Phase H
// requires: "Floor* pretty-print -> minify round-trips to the original
// string exactly." It exercises this against a real Floor{i} value pulled
// from the run_midrun_504.sav fixture, not a hand-written example.
func TestFloorJSONRoundTrip(t *testing.T) {
	doc := loadFixture(t, "run_midrun_504.sav")

	tested := 0
	for _, key := range doc.Keys() {
		if !isFloorFieldKey(key) {
			continue
		}
		f, _ := doc.Get(key)
		original := f.Value

		pretty, err := prettyPrintFloorJSON(original)
		if err != nil {
			t.Fatalf("%s: prettyPrintFloorJSON: %v", key, err)
		}
		if pretty == original {
			t.Errorf("%s: pretty-printed form equals the minified original -- test fixture value may not be real JSON", key)
		}

		minified, err := minifyFloorJSON(pretty)
		if err != nil {
			t.Fatalf("%s: minifyFloorJSON: %v", key, err)
		}
		if minified != original {
			t.Errorf("%s: round trip mismatch:\n  original: %s\n  got:      %s", key, original, minified)
		}

		tested++
		if tested >= 5 {
			break // a handful of real fixture values is enough to prove the property
		}
	}
	if tested == 0 {
		t.Fatal("no Floor{i} fields found in the fixture -- test is not exercising anything")
	}
}

func TestMinifyFloorJSONRejectsInvalidJSON(t *testing.T) {
	if _, err := minifyFloorJSON("{not valid json"); err == nil {
		t.Error("minifyFloorJSON of invalid JSON = nil error, want error")
	}
}

// --- fileForGroup ---

func TestFileForGroup(t *testing.T) {
	cases := map[string]editorFile{
		"Current run": fileRun,
		"Player":      fileRun,
		"Profile":     fileProfile,
		"Difficulty":  fileProfile,
	}
	for group, want := range cases {
		if got := fileForGroup(group); got != want {
			t.Errorf("fileForGroup(%q) = %v, want %v", group, got, want)
		}
	}
}

// --- validateLiteral (used by addField) ---

func TestValidateLiteral(t *testing.T) {
	cases := []struct {
		typ   savefile.ValueType
		value string
		want  bool // true = should be accepted
	}{
		{savefile.TypeBool, "true", true},
		{savefile.TypeBool, "false", true},
		{savefile.TypeBool, "1", false},
		{savefile.TypeInt, "42", true},
		{savefile.TypeInt, "-1", true},
		{savefile.TypeInt, "1.5", false},
		{savefile.TypeInt, "abc", false},
		{savefile.TypeFloat, "1.5", true},
		{savefile.TypeFloat, "abc", false},
		{savefile.TypeString, "", true},
		{savefile.TypeString, "anything", true},
		{savefile.TypeString, "line1\nline2", false},
	}
	for _, c := range cases {
		err := validateLiteral(c.typ, c.value)
		got := err == nil
		if got != c.want {
			t.Errorf("validateLiteral(%v, %q) accepted=%v (err=%v), want accepted=%v", c.typ, c.value, got, err, c.want)
		}
	}
}

// --- sliderNorm / sliderValue round trip ---

func TestSliderNormValueRoundTrip(t *testing.T) {
	fs, ok := schema.Lookup("Player0Level") // ControlSlider, Min 1, Max 99
	if !ok {
		t.Fatal("schema.Lookup(\"Player0Level\") not found")
	}
	for _, n := range []int{1, 11, 50, 99} {
		pos := sliderNorm(fs, strconv.Itoa(n))
		got := sliderValue(fs, pos)
		if got != n {
			t.Errorf("sliderValue(sliderNorm(%d)) = %d, want %d", n, got, n)
		}
	}
}

// --- headless layout smoke tests ---

func newTestEditor(t *testing.T) *Editor {
	t.Helper()
	// The real fixture key, not an arbitrary placeholder: unlike this
	// package's other headless-layout tests, TestEditorSaveRollsBack...
	// (F4) actually calls Take against saveDir's real fixture bytes, which
	// only decrypt with the key they were encrypted with.
	store := snapshot.NewStore(t.TempDir(), savefile.DefaultKey())
	cfg := config.Default()
	logger := applog.OpenAt(t.TempDir(), nil)
	t.Cleanup(logger.Close)

	saveDir := t.TempDir()
	// Copy a real profile+run fixture pair into saveDir as SLOT1.sav /
	// SLOT1TMP.sav so a Live load has something real to read.
	writeFixtureAs(t, "profile_2220.sav", filepath.Join(saveDir, "SLOT1.sav"))
	writeFixtureAs(t, "run_midrun_504.sav", filepath.Join(saveDir, "SLOT1TMP.sav"))

	return NewEditor(EditorDeps{
		Store:    store,
		Config:   cfg,
		Notifier: notify.New(nil, false),
		Logger:   logger,
		SaveDir:  saveDir,
		Slots:    []profile.Slot{{Name: "SLOT1"}},
		Slot:     "SLOT1",
	})
}

func writeFixtureAs(t *testing.T, fixtureName, destPath string) {
	t.Helper()
	data, err := os.ReadFile(fixturePath(fixtureName))
	if err != nil {
		t.Fatalf("reading fixture %s: %v", fixtureName, err)
	}
	if err := os.WriteFile(destPath, data, 0o644); err != nil {
		t.Fatalf("writing %s: %v", destPath, err)
	}
}

func TestEditorTitle(t *testing.T) {
	e := newTestEditor(t)
	if got := e.Title(); got != "Editor" {
		t.Errorf("Title() = %q, want %q", got, "Editor")
	}
}

func TestEditorLayoutBeforeLoadSaneDimensions(t *testing.T) {
	e := newTestEditor(t)
	th := newTestTheme()
	gtx := newTestGtx(1100, 720)
	dims := e.Layout(gtx, th)
	if dims.Size.X <= 0 || dims.Size.Y <= 0 {
		t.Fatalf("editor layout dims (unloaded) not sane: %+v", dims)
	}
}

func TestEditorLayoutAfterLoadSaneDimensions(t *testing.T) {
	e := newTestEditor(t)
	th := newTestTheme()
	gtx := newTestGtx(1200, 800)

	// First Layout call triggers the async Live load; wait for it to land
	// by repeatedly draining the pending-apply queue (the same thing a
	// later Layout call would do, but polled here so the test doesn't
	// depend on a fixed sleep).
	e.Layout(gtx, th)
	waitForCondition(t, func() bool {
		e.drainPending()
		return e.loaded
	})

	dims := e.Layout(newTestGtx(1200, 800), th)
	if dims.Size.X <= 0 || dims.Size.Y <= 0 {
		t.Fatalf("editor layout dims (loaded) not sane: %+v", dims)
	}

	// Switch to the Raw tier and lay out again.
	e.tab = editorTabRaw
	dims = e.Layout(newTestGtx(1200, 800), th)
	if dims.Size.X <= 0 || dims.Size.Y <= 0 {
		t.Fatalf("editor layout dims (raw tier) not sane: %+v", dims)
	}
}

// TestEditorRawTableAtScaledNarrowWindow is the Raw tier's counterpart to
// ui/screens/snapshots_test.go's TestSnapshotsLayoutAtScaledNarrowWindow:
// the design spec's "the window opens too narrow" bug applies here too, and
// worse, since rawTableColumns has more columns (Marker/Key/Type/Value)
// than the snapshot table and the Raw tab also shares its row with a fixed
// 300dp edit panel (see layoutRawTab), leaving the table even less room.
// This lays the real Editor screen out, switched to the Raw tab, at the
// content width a ~863dp wide scaled window (the reported ~1.5x DPI case)
// would actually hand it, and checks the whole screen's rendered width
// still exactly matches its container: nothing -- table included -- paints
// past that edge. See ui/components/table_test.go for direct coverage of
// how components.Table resolves column widths under this kind of
// pressure.
func TestEditorRawTableAtScaledNarrowWindow(t *testing.T) {
	e := newTestEditor(t)
	th := newTestTheme()

	w := scaledWindowContentWidth(863)
	const scaledWindowHeight = 546

	// First Layout call triggers the async Live load; wait for it to land
	// the same way TestEditorLayoutAfterLoadSaneDimensions does.
	e.Layout(newTestGtx(w, scaledWindowHeight), th)
	waitForCondition(t, func() bool {
		e.drainPending()
		return e.loaded
	})

	e.tab = editorTabRaw
	dims := e.Layout(newTestGtx(w, scaledWindowHeight), th)

	if dims.Size.X != w || dims.Size.Y != scaledWindowHeight {
		t.Fatalf("Editor.Layout (Raw tab) at the scaled down window's content size = %+v, want exactly %dx%d (nothing may overflow its container)", dims, w, scaledWindowHeight)
	}
}

func waitForCondition(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("condition never became true")
}

// --- curated tab scrollbar: the design spec's "editor scrollbar jumps
// around while scrolling" fix ---

// TestCuratedScrollbarLengthConvergesAndStopsJumping is the regression
// guard for the design spec's "editor scrollbar jumps around while
// scrolling" bug. It scrolls the curated tab's list through its entire
// content, one viewport height at a time (a short 300px viewport, so the
// Difficulty group -- 17 slider fields, far taller than the 3 field
// Profile/Player groups -- definitely scrolls in and back out of view
// during the walk), recording widget.List's own Position.Length after
// every step.
//
// gioui.org/layout.List's stock Length estimate is the average height of
// only the items CURRENTLY laid out, extrapolated across every item: as
// the walk passes Difficulty and then leaves it, that average -- and so
// Length -- would shrink right back down, which is what made the
// scrollbar thumb visibly jump. layoutCuratedScrollList's fix (a
// measured-heights cache substituted for Position.Length, see its own doc
// comment) must instead make Length only ever grow, and once every group
// has been measured at least once, stop changing altogether regardless of
// which groups are on screen -- which is what this test asserts, rather
// than only checking "dimensions are sane".
func TestCuratedScrollbarLengthConvergesAndStopsJumping(t *testing.T) {
	e := newTestEditor(t)
	th := newTestTheme()
	const viewportW, viewportH = 1000, 300

	e.Layout(newTestGtx(viewportW, viewportH), th)
	waitForCondition(t, func() bool {
		e.drainPending()
		return e.loaded
	})
	if e.tab != editorTabCurated {
		t.Fatalf("tab = %v, want editorTabCurated (default) for this test", e.tab)
	}
	if len(e.curatedGroups) < 2 {
		t.Fatalf("only %d curated group(s); this test needs several groups of unequal height to be meaningful", len(e.curatedGroups))
	}

	var lengths []int
	for i := 0; i < 60; i++ {
		e.curatedList.Position.Offset += viewportH
		e.Layout(newTestGtx(viewportW, viewportH), th)
		lengths = append(lengths, e.curatedList.Position.Length)
	}

	for i, h := range e.curatedGroupHeights {
		if h <= 0 {
			t.Fatalf("group %d (%q) was never measured after scrolling all the way through the list; widen the scroll walk or the viewport", i, e.curatedGroups[i].name)
		}
	}

	// Never shrinks: the stock per frame average estimate would dip every
	// time a tall group scrolled back out of the visible set.
	for i := 1; i < len(lengths); i++ {
		if lengths[i] < lengths[i-1] {
			t.Errorf("Position.Length shrank from %d to %d between scroll steps %d and %d: the thumb jumping bug", lengths[i-1], lengths[i], i-1, i)
		}
	}

	// Converges: once every group is known, Length must be the exact sum
	// of measured heights and stay there, whichever group the viewport is
	// currently showing.
	want := measuredListLength(e.curatedGroupHeights)
	last := lengths[len(lengths)-1]
	if last != want {
		t.Errorf("final Position.Length = %d, want exactly measuredListLength() = %d", last, want)
	}
	for i := len(lengths) - 5; i < len(lengths); i++ {
		if lengths[i] != want {
			t.Errorf("Position.Length at scroll step %d = %d, want it stable at %d once every group is measured (this is what stops the thumb jumping)", i, lengths[i], want)
		}
	}
}
