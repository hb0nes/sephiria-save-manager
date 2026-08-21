// This file (document.go) is the document model. It defines the in-memory
// shape of a parsed Sephiria save (Document, Field, ValueType) and the
// accessors (Get/Set/Has/Keys) plus Load/Save, which glue the crypto layer
// (crypt.go) to Parse/Render (parse.go, render.go). It knows nothing about
// XML syntax itself -- that lives in parse.go and render.go.
package savefile

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
)

// ValueType is the declared type of a Field's value, taken from its
// xsi:type attribute. Exactly four occur in observed save files.
type ValueType int

const (
	TypeBool ValueType = iota
	TypeInt
	TypeFloat
	TypeString
)

// String returns a short human-readable name for t ("bool", "int", "float",
// "string"). For the wire-form xsi:type string (e.g. "xsd:boolean"), see
// xsdType and ParseValueType.
func (t ValueType) String() string {
	switch t {
	case TypeBool:
		return "bool"
	case TypeInt:
		return "int"
	case TypeFloat:
		return "float"
	case TypeString:
		return "string"
	default:
		return fmt.Sprintf("ValueType(%d)", int(t))
	}
}

// xsdType returns the exact xsi:type attribute value every observed fixture
// uses for t, e.g. "xsd:boolean". render.go always emits this canonical
// form, regardless of what string the value was originally parsed from.
func (t ValueType) xsdType() (string, error) {
	switch t {
	case TypeBool:
		return "xsd:boolean", nil
	case TypeInt:
		return "xsd:int", nil
	case TypeFloat:
		return "xsd:float", nil
	case TypeString:
		return "xsd:string", nil
	default:
		return "", fmt.Errorf("savefile: unknown ValueType %d", int(t))
	}
}

// ParseValueType parses an xsi:type attribute value into a ValueType.
// "xsd:boolean", "xsd:int", "xsd:float", and "xsd:string" are the four
// forms observed in real save files; "xsd:bool" is also accepted as an
// alias for "xsd:boolean" though no fixture uses it.
func ParseValueType(s string) (ValueType, error) {
	switch s {
	case "xsd:boolean", "xsd:bool":
		return TypeBool, nil
	case "xsd:int":
		return TypeInt, nil
	case "xsd:float":
		return TypeFloat, nil
	case "xsd:string":
		return TypeString, nil
	default:
		return 0, fmt.Errorf("savefile: unknown xsi:type %q", s)
	}
}

// Field is one <Field> entry: a key, its declared type, and its value in
// exactly the string form it appeared in (and will be rendered in again).
// Value is NEVER reformatted -- a float that arrived as "21.7510757" must
// leave as "21.7510757"; Go's strconv and .NET's round-trip formatter
// disagree, so typed access must be layered on top of the string, never
// replace it.
type Field struct {
	Key   string
	Type  ValueType
	Value string

	// IsNil is true when the field was parsed from (or must render as) the
	// self-closing empty form: <value xsi:type="..." /> (note the space
	// before the slash). Every observed instance of this form is an empty
	// xsd:string field; render.go additionally treats ANY empty xsd:string
	// field as self-closing regardless of IsNil, since that is the rule
	// the game itself follows (see Set).
	IsNil bool
}

// Document is the parsed form of a Sephiria save's plaintext XML: a flat,
// ordered list of fields plus the serializedTypes list (always a single
// entry in every observed fixture, but stored as a slice since the format
// permits more). Fields is the storage; index is only a position index
// into Fields, never a second source of truth -- order lives in the slice.
type Document struct {
	Fields          []Field
	SerializedTypes []string

	index map[string]int // key -> position in Fields
}

// Get returns the field with the given key, and whether it was found.
func (d *Document) Get(key string) (Field, bool) {
	i, ok := d.index[key]
	if !ok {
		return Field{}, false
	}
	return d.Fields[i], true
}

// Has reports whether key exists in the document.
func (d *Document) Has(key string) bool {
	_, ok := d.index[key]
	return ok
}

// Keys returns every field key, in document order.
func (d *Document) Keys() []string {
	keys := make([]string, len(d.Fields))
	for i, f := range d.Fields {
		keys[i] = f.Key
	}
	return keys
}

// Set updates the value of an existing field in place, preserving its
// position in the document and its declared Type. value must be a valid
// literal for that Type (e.g. "true"/"false" for TypeBool, a base-10
// int32 for TypeInt) or Set returns an error and leaves the field
// unchanged. Set returns an error for a key the document does not have --
// it never creates fields.
//
// Setting an xsd:string field to "" marks it IsNil so it renders in the
// self-closing form, matching every empty string observed in real save
// files.
func (d *Document) Set(key, value string) error {
	i, ok := d.index[key]
	if !ok {
		return fmt.Errorf("savefile: Set: unknown key %q", key)
	}
	f := &d.Fields[i]
	if err := validateValue(f.Type, value); err != nil {
		return fmt.Errorf("savefile: Set(%q): %w", key, err)
	}
	f.Value = value
	f.IsNil = f.Type == TypeString && value == ""
	return nil
}

// validateValue reports whether value is a valid literal for t.
func validateValue(t ValueType, value string) error {
	switch t {
	case TypeBool:
		if value != "true" && value != "false" {
			return fmt.Errorf("value %q is not a valid xsd:boolean (want \"true\" or \"false\")", value)
		}
	case TypeInt:
		if _, err := strconv.ParseInt(value, 10, 32); err != nil {
			return fmt.Errorf("value %q is not a valid xsd:int: %w", value, err)
		}
	case TypeFloat:
		if _, err := strconv.ParseFloat(value, 64); err != nil {
			return fmt.Errorf("value %q is not a valid xsd:float: %w", value, err)
		}
	case TypeString:
		// Any string, including "", is valid.
	default:
		return fmt.Errorf("unknown ValueType %d", int(t))
	}
	return nil
}

// Load reads path, decrypts it with key, and parses the result into a
// Document.
func Load(path string, key []byte) (*Document, error) {
	ciphertext, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("savefile: Load: reading %s: %w", path, err)
	}
	plaintext, err := Decrypt(ciphertext, key)
	if err != nil {
		return nil, fmt.Errorf("savefile: Load: decrypting %s: %w", path, err)
	}
	doc, err := Parse(plaintext)
	if err != nil {
		return nil, fmt.Errorf("savefile: Load: parsing %s: %w", path, err)
	}
	return doc, nil
}

// Save renders and encrypts the document, then writes it to path
// atomically: write ciphertext to a temp file in the same directory, fsync,
// close, then os.Rename over the destination. internal/snapshot's restore
// path hardens this further with MoveFileEx for Windows-specific
// replace-in-place semantics; this is the cross-platform baseline.
func (d *Document) Save(path string, key []byte) error {
	plaintext := d.Render()
	ciphertext, err := Encrypt(plaintext, key)
	if err != nil {
		return fmt.Errorf("savefile: Save: encrypting: %w", err)
	}

	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".savefile-tmp-*")
	if err != nil {
		return fmt.Errorf("savefile: Save: creating temp file: %w", err)
	}
	tmpPath := tmp.Name()

	// Ensure the temp file never lingers if any step below fails.
	cleanup := true
	defer func() {
		if cleanup {
			tmp.Close()
			os.Remove(tmpPath)
		}
	}()

	if _, err := tmp.Write(ciphertext); err != nil {
		return fmt.Errorf("savefile: Save: writing temp file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		return fmt.Errorf("savefile: Save: fsync temp file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("savefile: Save: closing temp file: %w", err)
	}

	if err := os.Rename(tmpPath, path); err != nil {
		return fmt.Errorf("savefile: Save: renaming temp file into place: %w", err)
	}
	cleanup = false
	return nil
}
