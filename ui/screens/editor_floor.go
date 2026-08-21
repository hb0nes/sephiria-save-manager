// This file (editor_floor.go) handles the one field family the save format notes
// calls out as special: Floor{i}, a string field holding single-line,
// minified JSON (see the save format notes, "Floor* values contain JSON inside a
// string field"). The raw tab edits these in a multi-line monospace box for
// readability, via a Format action that pretty-prints, and always
// re-minifies to one line before the value is committed -- a literal
// newline in a field value would corrupt internal/savefile's line-oriented
// wire format (see parse.go), quite apart from the save format's own
// requirement that the stored form stay single-line.
//
// Both helpers are pure and operate on the raw JSON token stream
// (encoding/json's Indent/Compact), never unmarshaling into Go values --
// so, like savefile's own float handling, a number's exact textual form
// (e.g. a coordinate with many decimal digits) is preserved rather than
// reformatted.
package screens

import (
	"bytes"
	"encoding/json"
	"strings"
)

// isFloorFieldKey reports whether key is one of the Floor{i} fields (Floor0,
// Floor1, ...), as opposed to the unrelated FloorCount field or any other
// key that merely starts with "Floor".
func isFloorFieldKey(key string) bool {
	const prefix = "Floor"
	if !strings.HasPrefix(key, prefix) {
		return false
	}
	rest := key[len(prefix):]
	if rest == "" {
		return false
	}
	for _, r := range rest {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// prettyPrintFloorJSON pretty-prints minified JSON for the raw tab's Floor*
// editor box. It fails (rather than guessing) if v isn't valid JSON --
// callers should fall back to showing v verbatim in that case, since it
// means the stored value isn't the well-formed JSON the save format notes
// describes and this app must not silently "fix" it.
func prettyPrintFloorJSON(v string) (string, error) {
	var buf bytes.Buffer
	if err := json.Indent(&buf, []byte(v), "", "  "); err != nil {
		return "", err
	}
	return buf.String(), nil
}

// minifyFloorJSON re-minifies (possibly pretty-printed, possibly edited)
// JSON back to the single-line form the save format requires. Called
// unconditionally before a Floor* field's edit is committed -- see
// Editor.commitRawApply in editor_raw.go.
func minifyFloorJSON(v string) (string, error) {
	var buf bytes.Buffer
	if err := json.Compact(&buf, []byte(v)); err != nil {
		return "", err
	}
	return buf.String(), nil
}
