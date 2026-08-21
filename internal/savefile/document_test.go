package savefile

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// writeFile writes data to path, failing the test on error.
func writeFile(t *testing.T, path string, data []byte) error {
	t.Helper()
	return os.WriteFile(path, data, 0o644)
}

// mustReadDir lists dir's entries, failing the test on error.
func mustReadDir(t *testing.T, dir string) []os.DirEntry {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("reading dir %s: %v", dir, err)
	}
	return entries
}

// diffContext renders ~60 bytes of context on either side of offset in a
// and b, for failure messages that let a human eyeball a mismatch without
// dumping whole documents.
func diffContext(a, b []byte, offset int) string {
	const radius = 60
	start := offset - radius
	if start < 0 {
		start = 0
	}
	end := func(buf []byte) int {
		e := offset + radius
		if e > len(buf) {
			e = len(buf)
		}
		return e
	}
	return "\n--- a[" + strconv.Itoa(start) + ":" + strconv.Itoa(end(a)) + "] ---\n" + string(a[start:end(a)]) +
		"\n--- b[" + strconv.Itoa(start) + ":" + strconv.Itoa(end(b)) + "] ---\n" + string(b[start:end(b)])
}

// allFixtures returns the 6 .sav fixture paths, failing the test if there
// are not exactly 6 (mirrors the guard in crypt_test.go).
func allFixtures(t *testing.T) []string {
	t.Helper()
	fixtures, err := filepath.Glob(filepath.Join("testdata", "*.sav"))
	if err != nil {
		t.Fatalf("globbing testdata: %v", err)
	}
	if len(fixtures) != 6 {
		t.Fatalf("expected 6 .sav fixtures in testdata/, found %d: %v", len(fixtures), fixtures)
	}
	return fixtures
}

// TestDocumentRoundTripAllFixtures is AT-1, the load-bearing property of
// the whole package: for every fixture, Parse(Decrypt(f)).Render() must be
// byte-identical to Decrypt(f), and Encrypt(that render) must be
// byte-identical to the original file bytes.
//
// Named "Document..." rather than plain "TestRoundTripAllFixtures" because
// that name is already taken by crypt_test.go's crypto-only round trip
// (Encrypt(Decrypt(f)) == f, with no parsing involved) in this same
// package.
func TestDocumentRoundTripAllFixtures(t *testing.T) {
	key := DefaultKey()

	for _, path := range allFixtures(t) {
		path := path
		t.Run(filepath.Base(path), func(t *testing.T) {
			original := mustReadFile(t, path)

			plaintext, err := Decrypt(original, key)
			if err != nil {
				t.Fatalf("Decrypt: %v", err)
			}

			doc, err := Parse(plaintext)
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}

			rendered := doc.Render()
			if !equalBytes(rendered, plaintext) {
				offset := firstDiffOffset(rendered, plaintext)
				t.Fatalf("Render() not byte-identical to decrypted plaintext at offset %d (plaintext len=%d, rendered len=%d)%s",
					offset, len(plaintext), len(rendered), diffContext(rendered, plaintext, offset))
			}

			reencrypted, err := Encrypt(rendered, key)
			if err != nil {
				t.Fatalf("Encrypt: %v", err)
			}
			if !equalBytes(reencrypted, original) {
				offset := firstDiffOffset(reencrypted, original)
				t.Fatalf("Encrypt(Render()) not byte-identical to original file at offset %d (original len=%d, got len=%d)",
					offset, len(original), len(reencrypted))
			}
		})
	}
}

func equalBytes(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// TestSetIntFieldOnlyChangesThatField is AT-2: changing one int field via
// Set and re-rendering must alter exactly that field's value line and
// leave every other line byte-identical.
func TestSetIntFieldOnlyChangesThatField(t *testing.T) {
	original := mustReadFile(t, filepath.Join("testdata", "run_town_stub.sav"))
	plaintext, err := Decrypt(original, DefaultKey())
	if err != nil {
		t.Fatalf("Decrypt: %v", err)
	}
	doc, err := Parse(plaintext)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	before, ok := doc.Get("SaveVersion")
	if !ok {
		t.Fatalf("fixture is missing expected field SaveVersion")
	}
	if before.Type != TypeInt {
		t.Fatalf("SaveVersion type = %v, want TypeInt", before.Type)
	}
	if before.Value == "999" {
		t.Fatalf("test setup: fixture already has the value we're about to set")
	}

	if err := doc.Set("SaveVersion", "999"); err != nil {
		t.Fatalf("Set: %v", err)
	}

	rendered := doc.Render()

	origLines := strings.Split(string(plaintext), "\r\n")
	newLines := strings.Split(string(rendered), "\r\n")
	if len(origLines) != len(newLines) {
		t.Fatalf("line count changed: %d -> %d", len(origLines), len(newLines))
	}

	var diffLines []int
	for i := range origLines {
		if origLines[i] != newLines[i] {
			diffLines = append(diffLines, i)
		}
	}

	if len(diffLines) != 1 {
		t.Fatalf("expected exactly 1 differing line, got %d: %v", len(diffLines), diffLines)
	}

	changedIdx := diffLines[0]
	// The line immediately above the changed line must be SaveVersion's <key>.
	if changedIdx == 0 || origLines[changedIdx-1] != keyPrefix+"SaveVersion"+keySuffix {
		t.Fatalf("the single differing line (index %d, %q) is not SaveVersion's value line (preceding line: %q)",
			changedIdx, origLines[changedIdx], origLines[changedIdx-1])
	}
	wantOld := `      <value xsi:type="xsd:int">` + before.Value + `</value>`
	wantNew := `      <value xsi:type="xsd:int">999</value>`
	if origLines[changedIdx] != wantOld {
		t.Fatalf("original value line = %q, want %q", origLines[changedIdx], wantOld)
	}
	if newLines[changedIdx] != wantNew {
		t.Fatalf("new value line = %q, want %q", newLines[changedIdx], wantNew)
	}

	// And Get reflects the change.
	after, ok := doc.Get("SaveVersion")
	if !ok || after.Value != "999" {
		t.Fatalf("Get(SaveVersion) after Set = %+v, ok=%v", after, ok)
	}
}

// TestSelfClosingEmptyString is AT-3: the self-closing empty-string form
// <value xsi:type="xsd:string" /> (space before the slash) must survive a
// round trip exactly, and profile_2220.sav must contain exactly 11 of them.
func TestSelfClosingEmptyString(t *testing.T) {
	original := mustReadFile(t, filepath.Join("testdata", "profile_2220.sav"))
	plaintext, err := Decrypt(original, DefaultKey())
	if err != nil {
		t.Fatalf("Decrypt: %v", err)
	}
	doc, err := Parse(plaintext)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	var nilCount int
	for _, f := range doc.Fields {
		if f.IsNil {
			nilCount++
			if f.Type != TypeString {
				t.Errorf("self-closing field %q has Type %v, want TypeString", f.Key, f.Type)
			}
			if f.Value != "" {
				t.Errorf("self-closing field %q has Value %q, want empty", f.Key, f.Value)
			}
		}
	}
	if nilCount != 11 {
		t.Fatalf("self-closing (IsNil) field count = %d, want 11", nilCount)
	}

	rendered := doc.Render()
	renderedCount := strings.Count(string(rendered), `xsi:type="xsd:string" />`)
	if renderedCount != 11 {
		t.Fatalf("rendered self-closing form count = %d, want 11", renderedCount)
	}
	// And, as a sanity check on the exact spacing, the non-spaced variant
	// must never appear.
	if strings.Contains(string(rendered), `xsi:type="xsd:string"/>`) {
		t.Fatalf("rendered output contains a self-closing form missing the space before />")
	}

	if !equalBytes(rendered, plaintext) {
		offset := firstDiffOffset(rendered, plaintext)
		t.Fatalf("round trip not byte-identical at offset %d%s", offset, diffContext(rendered, plaintext, offset))
	}
}

// TestPlayer0HPAndPlayTimeUntouched is AT-4: specific float fields in
// run_midrun_504.sav must retain their exact original string form, and the
// document as a whole must render byte-identical when those fields (and
// everything else) are never touched.
func TestPlayer0HPAndPlayTimeUntouched(t *testing.T) {
	original := mustReadFile(t, filepath.Join("testdata", "run_midrun_504.sav"))
	plaintext, err := Decrypt(original, DefaultKey())
	if err != nil {
		t.Fatalf("Decrypt: %v", err)
	}
	doc, err := Parse(plaintext)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	hp, ok := doc.Get("Player0HP")
	if !ok {
		t.Fatalf("missing Player0HP")
	}
	if hp.Type != TypeFloat {
		t.Fatalf("Player0HP type = %v, want TypeFloat", hp.Type)
	}
	if hp.Value != "21.7510757" {
		t.Fatalf("Player0HP value = %q, want %q", hp.Value, "21.7510757")
	}

	playTime, ok := doc.Get("PlayTime")
	if !ok {
		t.Fatalf("missing PlayTime")
	}
	if playTime.Type != TypeFloat {
		t.Fatalf("PlayTime type = %v, want TypeFloat", playTime.Type)
	}
	if playTime.Value != "1542.7373" {
		t.Fatalf("PlayTime value = %q, want %q", playTime.Value, "1542.7373")
	}

	rendered := doc.Render()
	if !equalBytes(rendered, plaintext) {
		offset := firstDiffOffset(rendered, plaintext)
		t.Fatalf("round trip (fields untouched) not byte-identical at offset %d%s", offset, diffContext(rendered, plaintext, offset))
	}
}

// TestTypeCountsPerFixture checks the per-type field counts documented in
// the save format notes for the profile and run_midrun fixtures.
func TestTypeCountsPerFixture(t *testing.T) {
	tests := []struct {
		file                                     string
		wantBool, wantInt, wantString, wantFloat int
	}{
		{"profile_2220.sav", 1840, 332, 48, 0},
		{"run_midrun_504.sav", 3, 315, 173, 13},
	}

	for _, tc := range tests {
		tc := tc
		t.Run(tc.file, func(t *testing.T) {
			plaintext, err := Decrypt(mustReadFile(t, filepath.Join("testdata", tc.file)), DefaultKey())
			if err != nil {
				t.Fatalf("Decrypt: %v", err)
			}
			doc, err := Parse(plaintext)
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}

			var nb, ni, ns, nf int
			for _, f := range doc.Fields {
				switch f.Type {
				case TypeBool:
					nb++
				case TypeInt:
					ni++
				case TypeString:
					ns++
				case TypeFloat:
					nf++
				default:
					t.Errorf("field %q has unknown type %v", f.Key, f.Type)
				}
			}

			if nb != tc.wantBool || ni != tc.wantInt || ns != tc.wantString || nf != tc.wantFloat {
				t.Fatalf("counts = {bool:%d int:%d string:%d float:%d}, want {bool:%d int:%d string:%d float:%d}",
					nb, ni, ns, nf, tc.wantBool, tc.wantInt, tc.wantString, tc.wantFloat)
			}
		})
	}
}

// TestSetRejectsInvalidTypeAndUnknownKey covers Set's validation: a value
// that doesn't match the field's declared type, and an unknown key.
func TestSetRejectsInvalidTypeAndUnknownKey(t *testing.T) {
	plaintext, err := Decrypt(mustReadFile(t, filepath.Join("testdata", "run_town_stub.sav")), DefaultKey())
	if err != nil {
		t.Fatalf("Decrypt: %v", err)
	}
	doc, err := Parse(plaintext)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	before, ok := doc.Get("SaveVersion")
	if !ok {
		t.Fatalf("missing SaveVersion")
	}

	if err := doc.Set("SaveVersion", "abc"); err == nil {
		t.Fatalf("Set(SaveVersion, \"abc\"): expected error, got nil")
	}
	if err := doc.Set("SaveVersion", "1.5"); err == nil {
		t.Fatalf("Set(SaveVersion, \"1.5\"): expected error (not a valid xsd:int), got nil")
	}
	if err := doc.Set("NoSuchKey", "5"); err == nil {
		t.Fatalf("Set(NoSuchKey, ...): expected error, got nil")
	}

	// A failed Set must leave the field unchanged.
	after, ok := doc.Get("SaveVersion")
	if !ok || after != before {
		t.Fatalf("SaveVersion changed after failed Set calls: before=%+v after=%+v (ok=%v)", before, after, ok)
	}

	// Sanity: a valid Set on the same field succeeds.
	if err := doc.Set("SaveVersion", "3"); err != nil {
		t.Fatalf("Set(SaveVersion, \"3\"): unexpected error: %v", err)
	}
}

// TestSetTypeValidationPerType exercises Set's validation across all four
// ValueTypes using a small synthetic document.
func TestSetTypeValidationPerType(t *testing.T) {
	doc := mustParse(t, minimalDocWithFields(t, []rawField{
		{"B", "xsd:boolean", "true"},
		{"I", "xsd:int", "5"},
		{"F", "xsd:float", "5.5"},
		{"S", "xsd:string", "hello"},
	}))

	// Valid sets.
	for _, tc := range []struct{ key, value string }{
		{"B", "false"},
		{"I", "-2147483648"}, // int32 min
		{"I", "2147483647"},  // int32 max
		{"F", "0"},
		{"F", "-1.5e2"},
		{"S", ""},
		{"S", "anything at all"},
	} {
		if err := doc.Set(tc.key, tc.value); err != nil {
			t.Errorf("Set(%q, %q): unexpected error: %v", tc.key, tc.value, err)
		}
	}

	// Invalid sets: value doesn't match the field's declared type.
	for _, tc := range []struct{ key, value string }{
		{"B", "TRUE"},
		{"B", "1"},
		{"B", "yes"},
		{"I", "abc"},
		{"I", "1.5"},
		{"I", "2147483648"}, // overflows int32
		{"F", "abc"},
	} {
		if err := doc.Set(tc.key, tc.value); err == nil {
			t.Errorf("Set(%q, %q): expected error, got nil", tc.key, tc.value)
		}
	}

	// Setting the string field to "" must mark it IsNil (self-closing) and
	// setting it back to non-empty must clear that.
	if err := doc.Set("S", ""); err != nil {
		t.Fatalf("Set(S, \"\"): %v", err)
	}
	f, _ := doc.Get("S")
	if !f.IsNil || f.Value != "" {
		t.Fatalf("Get(S) after Set(\"\") = %+v, want IsNil=true Value=\"\"", f)
	}
	if err := doc.Set("S", "back"); err != nil {
		t.Fatalf("Set(S, \"back\"): %v", err)
	}
	f, _ = doc.Get("S")
	if f.IsNil || f.Value != "back" {
		t.Fatalf("Get(S) after Set(\"back\") = %+v, want IsNil=false Value=\"back\"", f)
	}
}

// TestParseErrors covers the required failure modes: truncated input,
// missing </DataContainer>, and a <value> with no xsi:type.
func TestParseErrors(t *testing.T) {
	valid := minimalDocWithFields(t, []rawField{{"Foo", "xsd:int", "42"}})
	if _, err := Parse(valid); err != nil {
		t.Fatalf("sanity: minimal valid doc failed to parse: %v", err)
	}

	t.Run("empty input", func(t *testing.T) {
		if _, err := Parse(nil); err == nil {
			t.Fatalf("Parse(nil): expected error, got nil")
		}
	})

	t.Run("truncated document", func(t *testing.T) {
		truncated := valid[:len(valid)/2]
		if _, err := Parse(truncated); err == nil {
			t.Fatalf("Parse(truncated): expected error, got nil")
		}
	})

	t.Run("truncated mid-field (real fixture)", func(t *testing.T) {
		plaintext, err := Decrypt(mustReadFile(t, filepath.Join("testdata", "run_town_stub.sav")), DefaultKey())
		if err != nil {
			t.Fatalf("Decrypt: %v", err)
		}
		cut := plaintext[:len(plaintext)-40]
		if _, err := Parse(cut); err == nil {
			t.Fatalf("Parse(truncated real fixture): expected error, got nil")
		}
	})

	t.Run("missing closing DataContainer tag", func(t *testing.T) {
		s := string(valid)
		if !strings.HasSuffix(s, dataContainerClose) {
			t.Fatalf("test setup: valid doc doesn't end with %q", dataContainerClose)
		}
		broken := strings.TrimSuffix(s, crlf+dataContainerClose)
		// broken now ends right after </serializedTypes> with no closing
		// DataContainer tag at all.
		_, err := Parse([]byte(broken))
		if err == nil {
			t.Fatalf("Parse(missing </DataContainer>): expected error, got nil")
		}
		if _, ok := err.(*ParseError); !ok {
			t.Fatalf("Parse(missing </DataContainer>): error type = %T, want *ParseError", err)
		}
	})

	t.Run("value with no xsi:type", func(t *testing.T) {
		s := string(valid)
		broken := strings.Replace(s, `<value xsi:type="xsd:int">42</value>`, `<value>42</value>`, 1)
		if broken == s {
			t.Fatalf("test setup: replacement did not match anything")
		}
		if _, err := Parse([]byte(broken)); err == nil {
			t.Fatalf("Parse(<value> with no xsi:type): expected error, got nil")
		}
	})

	t.Run("duplicate key", func(t *testing.T) {
		dup := minimalDocWithFields(t, []rawField{
			{"Foo", "xsd:int", "1"},
			{"Foo", "xsd:int", "2"},
		})
		if _, err := Parse(dup); err == nil {
			t.Fatalf("Parse(duplicate key): expected error, got nil")
		}
	})
}

// TestLoadSaveRoundTrip round-trips Load/Save through a real temp file.
func TestLoadSaveRoundTrip(t *testing.T) {
	dir := t.TempDir()
	original := mustReadFile(t, filepath.Join("testdata", "run_town_stub.sav"))
	path := filepath.Join(dir, "SLOT1TMP.sav")
	if err := writeFile(t, path, original); err != nil {
		t.Fatalf("writing fixture into temp dir: %v", err)
	}

	doc, err := Load(path, DefaultKey())
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	// Saving right back with no changes must reproduce the original file
	// byte-for-byte (this is AT-1's property exercised through the
	// Load/Save path instead of Parse/Render directly).
	if err := doc.Save(path, DefaultKey()); err != nil {
		t.Fatalf("Save: %v", err)
	}
	roundTripped := mustReadFile(t, path)
	if !equalBytes(roundTripped, original) {
		offset := firstDiffOffset(roundTripped, original)
		t.Fatalf("Load->Save round trip not byte-identical at offset %d%s", offset, diffContext(roundTripped, original, offset))
	}

	// No stray temp files left behind in the directory.
	entries := mustReadDir(t, dir)
	if len(entries) != 1 {
		t.Fatalf("temp dir has %d entries after Save, want 1: %v", len(entries), entries)
	}

	// A change persists through Save -> Load.
	if err := doc.Set("SaveVersion", "42"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if err := doc.Save(path, DefaultKey()); err != nil {
		t.Fatalf("Save (after edit): %v", err)
	}
	doc2, err := Load(path, DefaultKey())
	if err != nil {
		t.Fatalf("Load (after edit): %v", err)
	}
	f, ok := doc2.Get("SaveVersion")
	if !ok || f.Value != "42" {
		t.Fatalf("Get(SaveVersion) after Save/Load = %+v, ok=%v, want Value=42", f, ok)
	}
}

// TestHasKeysGet covers the basic accessors.
func TestHasKeysGet(t *testing.T) {
	doc := mustParse(t, minimalDocWithFields(t, []rawField{
		{"A", "xsd:int", "1"},
		{"B", "xsd:string", "hi"},
		{"C", "xsd:boolean", "true"},
	}))

	if !doc.Has("A") || !doc.Has("B") || !doc.Has("C") {
		t.Fatalf("Has() false for a known key")
	}
	if doc.Has("Z") {
		t.Fatalf("Has(Z) = true, want false")
	}

	keys := doc.Keys()
	want := []string{"A", "B", "C"}
	if len(keys) != len(want) {
		t.Fatalf("Keys() = %v, want %v", keys, want)
	}
	for i := range want {
		if keys[i] != want[i] {
			t.Fatalf("Keys()[%d] = %q, want %q", i, keys[i], want[i])
		}
	}

	if _, ok := doc.Get("Z"); ok {
		t.Fatalf("Get(Z) ok = true, want false")
	}
	f, ok := doc.Get("B")
	if !ok || f.Value != "hi" || f.Type != TypeString {
		t.Fatalf("Get(B) = %+v, ok=%v", f, ok)
	}
}

// TestFixtureValuesContainNoXMLSpecialChars verifies the assumption
// the save format notes relies on: no fixture's field values (or serializedTypes
// strings) contain a bare '&', '<', or '>' that escaping would alter. If
// this ever stops holding for a real fixture, AT-1 would also fail loudly,
// but this pins the assumption down directly and explicitly.
func TestFixtureValuesContainNoXMLSpecialChars(t *testing.T) {
	for _, path := range allFixtures(t) {
		path := path
		t.Run(filepath.Base(path), func(t *testing.T) {
			plaintext, err := Decrypt(mustReadFile(t, path), DefaultKey())
			if err != nil {
				t.Fatalf("Decrypt: %v", err)
			}
			doc, err := Parse(plaintext)
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			for _, f := range doc.Fields {
				if escapeXML(f.Value) != f.Value {
					t.Errorf("field %q value contains an XML special character: %q", f.Key, f.Value)
				}
				if escapeXML(f.Key) != f.Key {
					t.Errorf("field key contains an XML special character: %q", f.Key)
				}
			}
			for _, s := range doc.SerializedTypes {
				if escapeXML(s) != s {
					t.Errorf("serializedTypes entry contains an XML special character: %q", s)
				}
			}
		})
	}
}

// TestEscapingRoundTrip proves user-entered values containing '&', '<',
// '>' survive Set -> Render -> Parse -> Get intact, and that the
// intermediate rendered bytes actually contain escaped entities (i.e.
// escaping isn't a silent no-op).
func TestEscapingRoundTrip(t *testing.T) {
	doc := mustParse(t, minimalDocWithFields(t, []rawField{{"S", "xsd:string", "plain"}}))

	const tricky = `Tom & Jerry <says> "hi" & <bye>`
	if err := doc.Set("S", tricky); err != nil {
		t.Fatalf("Set: %v", err)
	}

	rendered := doc.Render()
	renderedStr := string(rendered)
	if strings.Contains(renderedStr, tricky) {
		t.Fatalf("rendered output contains the raw unescaped value; escaping did not run")
	}
	if !strings.Contains(renderedStr, "&amp;") || !strings.Contains(renderedStr, "&lt;") || !strings.Contains(renderedStr, "&gt;") {
		t.Fatalf("rendered output missing expected escaped entities: %s", renderedStr)
	}

	reparsed, err := Parse(rendered)
	if err != nil {
		t.Fatalf("Parse(rendered): %v", err)
	}
	f, ok := reparsed.Get("S")
	if !ok || f.Value != tricky {
		t.Fatalf("Get(S) after round trip = %q, ok=%v, want %q", f.Value, ok, tricky)
	}
}

// --- test helpers for building small synthetic documents ---

type rawField struct {
	key, xsdType, value string
}

// minimalDocWithFields builds a complete, well-formed document (in the
// exact wire form render.go produces) containing the given fields, for
// tests that need a small synthetic document instead of a full fixture.
func minimalDocWithFields(t *testing.T, fields []rawField) []byte {
	t.Helper()
	var b strings.Builder
	b.WriteString(xmlDeclLine)
	b.WriteString(crlf)
	b.WriteString(dataContainerOpen)
	b.WriteString(crlf)
	b.WriteString(fieldsOpenLine)
	b.WriteString(crlf)
	for _, f := range fields {
		b.WriteString(fieldOpenLine)
		b.WriteString(crlf)
		b.WriteString(keyPrefix)
		b.WriteString(f.key)
		b.WriteString(keySuffix)
		b.WriteString(crlf)
		b.WriteString(`      <value xsi:type="`)
		b.WriteString(f.xsdType)
		if f.value == "" && f.xsdType == "xsd:string" {
			b.WriteString(`" />`)
		} else {
			b.WriteString(`">`)
			b.WriteString(f.value)
			b.WriteString(`</value>`)
		}
		b.WriteString(crlf)
		b.WriteString(fieldCloseLine)
		b.WriteString(crlf)
	}
	b.WriteString(fieldsCloseLine)
	b.WriteString(crlf)
	b.WriteString(serializedOpenLine)
	b.WriteString(crlf)
	b.WriteString(stringPrefix)
	b.WriteString("System.String, mscorlib, Version=4.0.0.0, Culture=neutral, PublicKeyToken=b77a5c561934e089")
	b.WriteString(stringSuffix)
	b.WriteString(crlf)
	b.WriteString(serializedCloseLine)
	b.WriteString(crlf)
	b.WriteString(dataContainerClose)
	return []byte(b.String())
}

func mustParse(t *testing.T, plaintext []byte) *Document {
	t.Helper()
	doc, err := Parse(plaintext)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return doc
}
