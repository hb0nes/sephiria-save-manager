// This file (editor_doc.go) holds the Editor screen's document-editing
// core: pure logic layered on top of *savefile.Document that editor.go,
// editor_curated.go and editor_raw.go drive. None of it touches Gio, so it
// is fully unit-testable without a display -- see editor_test.go.
//
// loadedDoc wraps one loaded file (either half of a SLOT{N} pair) with a
// snapshot of its field values as they were at load time, so the editor can
// always answer "what changed" and "revert this field" without a second
// copy of the whole document.
package screens

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/b0nes/sephiria-save-manager/internal/savefile"
	"github.com/b0nes/sephiria-save-manager/internal/schema"
)

// loadedDoc is one loaded save file (a profile or a run file) plus a
// snapshot of its fields as they were the moment it was loaded. All reads
// and writes the editor performs go through this type, never directly
// against doc.Fields, so "what changed" stays authoritative.
type loadedDoc struct {
	fileName string // bare file name, e.g. "SLOT1.sav" -- for messages
	doc      *savefile.Document

	// original is a copy of every field as it existed at load time (or as
	// of the last resetBaseline, called after a successful save). A key
	// present here but not in doc.Fields was deleted; a key in doc.Fields
	// but not here was added; a key in both with a differing Value or Type
	// was modified.
	original map[string]savefile.Field
}

// newLoadedDoc wraps doc, capturing its current fields as the baseline
// "original" state.
func newLoadedDoc(fileName string, doc *savefile.Document) *loadedDoc {
	ld := &loadedDoc{fileName: fileName, doc: doc}
	ld.resetBaseline()
	return ld
}

// resetBaseline re-captures doc's current fields as the new "original"
// state, zeroing out every pending change. Called once at load, and again
// after a successful save (the just-written state is the new baseline --
// "changed" should mean "changed since the file on disk", not "changed
// since the app started").
func (ld *loadedDoc) resetBaseline() {
	orig := make(map[string]savefile.Field, len(ld.doc.Fields))
	for _, f := range ld.doc.Fields {
		orig[f.Key] = f
	}
	ld.original = orig
}

// fieldChange describes one field's difference from its baseline: either a
// new/changed Value, or Deleted entirely.
type fieldChange struct {
	Key     string
	Deleted bool
	Value   string // meaningful only when !Deleted
}

// changes returns every field that differs from ld's baseline: modified or
// newly added fields, in current document order, followed by deleted
// fields (fields present at load time but no longer in the document),
// sorted by key for determinism.
func (ld *loadedDoc) changes() []fieldChange {
	var out []fieldChange
	seen := make(map[string]bool, len(ld.doc.Fields))
	for _, f := range ld.doc.Fields {
		seen[f.Key] = true
		orig, existed := ld.original[f.Key]
		if !existed || orig.Value != f.Value || orig.Type != f.Type {
			out = append(out, fieldChange{Key: f.Key, Value: f.Value})
		}
	}
	var deleted []string
	for k := range ld.original {
		if !seen[k] {
			deleted = append(deleted, k)
		}
	}
	sort.Strings(deleted)
	for _, k := range deleted {
		out = append(out, fieldChange{Key: k, Deleted: true})
	}
	return out
}

// changedCount is len(ld.changes()), computed directly rather than via
// changes() to avoid allocating a slice just to count it.
func (ld *loadedDoc) changedCount() int {
	n := 0
	seen := make(map[string]bool, len(ld.doc.Fields))
	for _, f := range ld.doc.Fields {
		seen[f.Key] = true
		orig, existed := ld.original[f.Key]
		if !existed || orig.Value != f.Value || orig.Type != f.Type {
			n++
		}
	}
	for k := range ld.original {
		if !seen[k] {
			n++
		}
	}
	return n
}

// isChanged reports whether key currently differs from ld's baseline
// (modified, added, or deleted).
func (ld *loadedDoc) isChanged(key string) bool {
	f, has := ld.doc.Get(key)
	orig, existed := ld.original[key]
	switch {
	case has && existed:
		return f.Value != orig.Value || f.Type != orig.Type
	case has && !existed:
		return true // added
	case !has && existed:
		return true // deleted
	default:
		return false // never existed, doesn't exist now -- not a real key
	}
}

// setValue commits a new value for an existing field, via
// savefile.Document.Set -- the authoritative, type-strict validator (it
// rejects e.g. a non-numeric string for an xsd:int field). This is the ONLY
// way a field's value should be changed after load; callers (the curated
// and raw tabs) apply their own friendlier pre-checks first (see
// Editor.commitFieldEdit in editor.go) but must not bypass this for the
// final commit.
func (ld *loadedDoc) setValue(key, value string) error {
	return ld.doc.Set(key, value)
}

// resync re-renders and re-parses the document so its internal key->index
// map (unexported inside internal/savefile, and this phase must not modify
// that package) stays consistent after a direct mutation of doc.Fields.
// Render()/Parse() are the only public operations that rebuild that index
// correctly, so every structural edit (addField, deleteField, and revert's
// re-insert/removal) ends with this round trip.
func (ld *loadedDoc) resync() error {
	rendered := ld.doc.Render()
	newDoc, err := savefile.Parse(rendered)
	if err != nil {
		return fmt.Errorf("screens: re-parsing %s after a structural edit: %w", ld.fileName, err)
	}
	ld.doc = newDoc
	return nil
}

// removeField deletes the field named key from doc.Fields in place, if
// present. It does not resync -- callers that need a consistent index
// afterward (addField, deleteField, revert) call resync() themselves once,
// after every Fields mutation they need to make.
func (ld *loadedDoc) removeField(key string) {
	fields := ld.doc.Fields
	for i, f := range fields {
		if f.Key == key {
			ld.doc.Fields = append(fields[:i], fields[i+1:]...)
			return
		}
	}
}

// addField appends a brand-new field to the document and resyncs. It
// refuses if key already exists -- savefile.Parse itself rejects a
// document with a duplicate key, so this must never be allowed to reach
// that point.
func (ld *loadedDoc) addField(key string, typ savefile.ValueType, value string) error {
	if ld.doc.Has(key) {
		return fmt.Errorf("%q already exists", key)
	}
	if err := validateLiteral(typ, value); err != nil {
		return err
	}
	ld.doc.Fields = append(ld.doc.Fields, savefile.Field{
		Key: key, Type: typ, Value: value,
		IsNil: typ == savefile.TypeString && value == "",
	})
	return ld.resync()
}

// deleteField removes an existing field and resyncs.
func (ld *loadedDoc) deleteField(key string) error {
	if !ld.doc.Has(key) {
		return fmt.Errorf("%q does not exist", key)
	}
	ld.removeField(key)
	return ld.resync()
}

// revert undoes a single field's change relative to ld's baseline: restores
// a modified field's original value, re-adds a deleted field (appended at
// the end -- exact original position isn't preserved, since FR-10 only
// requires an untouched load/save round trip to be byte-identical, not a
// revert-after-delete), or removes an added field entirely. A no-op if key
// isn't currently changed.
func (ld *loadedDoc) revert(key string) error {
	orig, existed := ld.original[key]
	_, has := ld.doc.Get(key)

	switch {
	case existed && has:
		return ld.setValue(key, orig.Value)
	case existed && !has:
		ld.doc.Fields = append(ld.doc.Fields, orig)
		return ld.resync()
	case !existed && has:
		ld.removeField(key)
		return ld.resync()
	default:
		return nil // never existed, doesn't exist now: nothing to revert
	}
}

// revertAll discards every pending change, restoring doc to exactly ld's
// baseline (added fields removed, deleted fields restored, modified fields
// reset, in original document order).
func (ld *loadedDoc) revertAll() error {
	var fields []savefile.Field
	seen := make(map[string]bool, len(ld.original))
	for _, f := range ld.doc.Fields {
		if orig, existed := ld.original[f.Key]; existed {
			fields = append(fields, orig)
			seen[f.Key] = true
		}
		// fields not in original (added) are simply dropped.
	}
	// Any original field not visited above (i.e. it was deleted) needs to
	// be restored. Since original has no ordering of its own, append
	// deleted keys at the end, sorted for determinism -- matching
	// changes()'s own convention for deleted fields.
	var missing []string
	for k := range ld.original {
		if !seen[k] {
			missing = append(missing, k)
		}
	}
	sort.Strings(missing)
	for _, k := range missing {
		fields = append(fields, ld.original[k])
	}

	ld.doc.Fields = fields
	return ld.resync()
}

// validateLiteral reports whether value is a syntactically valid literal
// for typ, independent of any live Document -- used by addField before a
// key exists to Set against. It mirrors savefile's own per-type rules
// (the save format's four value types) without importing anything
// unexported from that package.
func validateLiteral(typ savefile.ValueType, value string) error {
	switch typ {
	case savefile.TypeBool:
		if value != "true" && value != "false" {
			return fmt.Errorf("value %q is not a valid xsd:boolean (want \"true\" or \"false\")", value)
		}
	case savefile.TypeInt:
		spec := schema.FieldSpec{Key: "(new field)", Control: schema.ControlNumber}
		if err := spec.Validate(value); err != nil {
			return err
		}
	case savefile.TypeFloat:
		// Reuse the same numeric parsing schema.FieldSpec.Validate applies
		// to a float field, without needing a real catalog entry: an
		// unexported isFloat flag can't be set from this package, so parse
		// directly instead.
		if _, err := parseFloatLiteral(value); err != nil {
			return fmt.Errorf("value %q is not a valid xsd:float: %w", value, err)
		}
	case savefile.TypeString:
		// Any string, including "", is valid -- but it must not contain a
		// line break (see schema.FieldSpec.validateLine's doc comment: the
		// wire format is line-oriented).
		if containsLineBreak(value) {
			return fmt.Errorf("value cannot contain a line break")
		}
	default:
		return fmt.Errorf("unknown value type %v", typ)
	}
	return nil
}

// parseFloatLiteral parses v as a float64, the same as strconv.ParseFloat --
// broken out to a named helper so validateLiteral's TypeFloat case reads
// as intent rather than a bare strconv call.
func parseFloatLiteral(v string) (float64, error) {
	return strconv.ParseFloat(v, 64)
}

// containsLineBreak reports whether v contains a literal CR or LF, either
// of which would corrupt internal/savefile's line-oriented wire format if
// embedded in a field value (see parse.go: one <Field> occupies a fixed set
// of lines).
func containsLineBreak(v string) bool {
	return strings.ContainsAny(v, "\r\n")
}

// validateChanges runs schema.FieldSpec.Validate against every change that
// has a catalog entry. Changes to keys outside the catalog were already
// validated, strictly, at the moment they were committed to the document
// (loadedDoc.setValue / Document.Set, or validateLiteral for a brand-new
// field) -- this is the extra, schema-aware pass the Editor's save flow
// runs first (the editor spec: "validate every change against its
// FieldSpec and focus the first offender on failure"). It returns the key
// of the first offending field and the validation error, or ("", nil) if
// every catalog-covered change passes.
func validateChanges(changes []fieldChange) (offendingKey string, err error) {
	for _, c := range changes {
		if c.Deleted {
			continue // no value to validate
		}
		spec, ok := schema.Lookup(c.Key)
		if !ok {
			continue
		}
		if verr := spec.Validate(c.Value); verr != nil {
			return c.Key, verr
		}
	}
	return "", nil
}

// verifyChangesApplied is the Editor's save flow's last step: "read the
// file back, decrypt, and confirm the changed fields hold the intended
// values." doc is freshly loaded from the just-written file; changes is
// what the save was supposed to apply. It returns an error naming the
// first field that doesn't match, or nil if every change is confirmed.
func verifyChangesApplied(doc *savefile.Document, changes []fieldChange) error {
	for _, c := range changes {
		f, ok := doc.Get(c.Key)
		if c.Deleted {
			if ok {
				return fmt.Errorf("%s: expected to be deleted, but is still present after saving", c.Key)
			}
			continue
		}
		if !ok {
			return fmt.Errorf("%s: expected value %q, but the field is missing after saving", c.Key, c.Value)
		}
		if f.Value != c.Value {
			return fmt.Errorf("%s: expected value %q, got %q after saving", c.Key, c.Value, f.Value)
		}
	}
	return nil
}

// encryptDoc renders and encrypts doc -- the same first step
// savefile.Document.Save performs, without writing it to disk. saveIO
// stages the resulting bytes itself, through Store.WritePair, instead of
// writing each file independently.
func encryptDoc(doc *savefile.Document, key []byte) ([]byte, error) {
	return savefile.Encrypt(doc.Render(), key)
}
