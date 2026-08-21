package profile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestSelectedSlotRealFixture checks SelectedSlot against the real
// plaintext Options.xml fixture, which contains SelectedProfile = SLOT1.
func TestSelectedSlotRealFixture(t *testing.T) {
	dir := "testdata"
	got := SelectedSlot(dir)
	if got != "SLOT1" {
		t.Fatalf("SelectedSlot(%q) = %q, want %q", dir, got, "SLOT1")
	}
}

// TestSelectedSlotFallsBackToDefault covers the failure modes SelectedSlot
// must swallow rather than propagate: a directory with no Options.xml at
// all, and one whose Options.xml is corrupt/unparseable. Both must return
// the default "SLOT1", never an error or a panic.
func TestSelectedSlotFallsBackToDefault(t *testing.T) {
	t.Run("missing Options.xml", func(t *testing.T) {
		dir := t.TempDir() // empty, no Options.xml
		got := SelectedSlot(dir)
		if got != "SLOT1" {
			t.Fatalf("SelectedSlot(missing) = %q, want %q", got, "SLOT1")
		}
	})

	t.Run("corrupt Options.xml", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "Options.xml")
		if err := os.WriteFile(path, []byte("this is not xml at all { garbage"), 0o644); err != nil {
			t.Fatalf("writing corrupt Options.xml: %v", err)
		}
		got := SelectedSlot(dir)
		if got != "SLOT1" {
			t.Fatalf("SelectedSlot(corrupt) = %q, want %q", got, "SLOT1")
		}
	})

	t.Run("well-formed document missing SelectedProfile field", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "Options.xml")
		doc := "<?xml version=\"1.0\" encoding=\"utf-16\"?>\r\n" +
			"<DataContainer xmlns:xsd=\"http://www.w3.org/2001/XMLSchema\" xmlns:xsi=\"http://www.w3.org/2001/XMLSchema-instance\">\r\n" +
			"  <fields>\r\n" +
			"    <Field>\r\n" +
			"      <key>Version</key>\r\n" +
			"      <value xsi:type=\"xsd:string\">1.0.29</value>\r\n" +
			"    </Field>\r\n" +
			"  </fields>\r\n" +
			"  <serializedTypes>\r\n" +
			"    <string>System.String, mscorlib, Version=4.0.0.0, Culture=neutral, PublicKeyToken=b77a5c561934e089</string>\r\n" +
			"  </serializedTypes>\r\n" +
			"</DataContainer>"
		if err := os.WriteFile(path, []byte(doc), 0o644); err != nil {
			t.Fatalf("writing Options.xml: %v", err)
		}
		got := SelectedSlot(dir)
		if got != "SLOT1" {
			t.Fatalf("SelectedSlot(no SelectedProfile field) = %q, want %q", got, "SLOT1")
		}
	})
}

// TestValidateAcceptsDirWithSlotFile checks that Validate accepts a temp
// dir containing a SLOT1.sav (contents are irrelevant to Validate -- it
// only checks for the file's existence, never decrypts it).
func TestValidateAcceptsDirWithSlotFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "SLOT1.sav"), []byte("irrelevant"), 0o644); err != nil {
		t.Fatalf("writing SLOT1.sav: %v", err)
	}
	if err := Validate(dir); err != nil {
		t.Fatalf("Validate(dir with SLOT1.sav) = %v, want nil", err)
	}
}

// TestValidateRejectsEmptyDir checks that Validate rejects an empty temp
// dir, and that the returned error names the problem (so the UI can render
// an actionable message) via a *ValidationError.
func TestValidateRejectsEmptyDir(t *testing.T) {
	dir := t.TempDir()
	err := Validate(dir)
	if err == nil {
		t.Fatalf("Validate(empty dir): expected error, got nil")
	}
	ve, ok := err.(*ValidationError)
	if !ok {
		t.Fatalf("Validate(empty dir): error type = %T, want *ValidationError", err)
	}
	if !strings.Contains(ve.Reason, "SLOT") {
		t.Fatalf("ValidationError.Reason = %q, does not name the missing SLOT?.sav problem", ve.Reason)
	}
	if ve.Dir != dir {
		t.Fatalf("ValidationError.Dir = %q, want %q", ve.Dir, dir)
	}
}

// TestValidateRejectsMissingDir checks Validate's message for a directory
// that does not exist at all, distinct from an empty-but-existing one.
func TestValidateRejectsMissingDir(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "does-not-exist")
	err := Validate(dir)
	if err == nil {
		t.Fatalf("Validate(nonexistent dir): expected error, got nil")
	}
	ve, ok := err.(*ValidationError)
	if !ok {
		t.Fatalf("Validate(nonexistent dir): error type = %T, want *ValidationError", err)
	}
	if !strings.Contains(ve.Reason, "not exist") {
		t.Fatalf("ValidationError.Reason = %q, does not name the missing-directory problem", ve.Reason)
	}
}

// TestValidateIgnoresNonMatchingFiles checks that files which are close to
// but do not match SLOT?.sav (a TMP file, a backup, a differently-named
// file) do not satisfy Validate on their own.
func TestValidateIgnoresNonMatchingFiles(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"SLOT1TMP.sav", "SLOT1backup_20260101.sav", "Options.xml", "SLOT10.sav"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644); err != nil {
			t.Fatalf("writing %s: %v", name, err)
		}
	}
	if err := Validate(dir); err == nil {
		t.Fatalf("Validate(dir with only non-matching files): expected error, got nil")
	}

	// Now add a genuine SLOT?.sav and confirm it now passes.
	if err := os.WriteFile(filepath.Join(dir, "SLOT2.sav"), []byte("x"), 0o644); err != nil {
		t.Fatalf("writing SLOT2.sav: %v", err)
	}
	if err := Validate(dir); err != nil {
		t.Fatalf("Validate(dir with SLOT2.sav added) = %v, want nil", err)
	}
}

// TestSlotsReportsWhichFilesExist populates a temp dir with a deliberately
// partial set of slot files and checks Slots reports existence correctly
// per slot, per file kind (profile vs. run), preserving SLOT1/2/3 order.
func TestSlotsReportsWhichFilesExist(t *testing.T) {
	dir := t.TempDir()

	// SLOT1: both profile and run exist.
	// SLOT2: only profile exists (no run in progress -- but note a real
	// save dir would still have a 920-byte stub TMP file; this test is
	// about Slots' existence probing, not the game's actual behavior).
	// SLOT3: neither exists.
	write := func(name string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o644); err != nil {
			t.Fatalf("writing %s: %v", name, err)
		}
	}
	write("SLOT1.sav")
	write("SLOT1TMP.sav")
	write("SLOT2.sav")

	slots, err := Slots(dir)
	if err != nil {
		t.Fatalf("Slots: %v", err)
	}
	if len(slots) != 3 {
		t.Fatalf("Slots returned %d entries, want 3", len(slots))
	}

	wantNames := []string{"SLOT1", "SLOT2", "SLOT3"}
	for i, s := range slots {
		if s.Name != wantNames[i] {
			t.Fatalf("slots[%d].Name = %q, want %q (order must be SLOT1, SLOT2, SLOT3)", i, s.Name, wantNames[i])
		}
	}

	if !slots[0].ProfileExists || !slots[0].RunExists {
		t.Errorf("SLOT1 = %+v, want both ProfileExists and RunExists true", slots[0])
	}
	if !slots[1].ProfileExists || slots[1].RunExists {
		t.Errorf("SLOT2 = %+v, want ProfileExists=true RunExists=false", slots[1])
	}
	if slots[2].ProfileExists || slots[2].RunExists {
		t.Errorf("SLOT3 = %+v, want both false", slots[2])
	}

	// Paths must be joined under dir with the expected filenames.
	if slots[0].ProfilePath != filepath.Join(dir, "SLOT1.sav") {
		t.Errorf("SLOT1.ProfilePath = %q, want %q", slots[0].ProfilePath, filepath.Join(dir, "SLOT1.sav"))
	}
	if slots[0].RunPath != filepath.Join(dir, "SLOT1TMP.sav") {
		t.Errorf("SLOT1.RunPath = %q, want %q", slots[0].RunPath, filepath.Join(dir, "SLOT1TMP.sav"))
	}
}

// TestSlotsErrorsOnMissingDir checks that Slots surfaces an error (rather
// than silently reporting all-false) when the directory itself doesn't
// exist, distinguishing "no dir" from "dir exists but is empty".
func TestSlotsErrorsOnMissingDir(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "does-not-exist")
	if _, err := Slots(dir); err == nil {
		t.Fatalf("Slots(nonexistent dir): expected error, got nil")
	}
}
