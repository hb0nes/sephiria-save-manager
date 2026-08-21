// This file (parse.go) is the parser. The wire format is rigid and fully
// known, so this is a hand-rolled line-oriented
// scanner rather than a general XML parser: every element of interest
// occupies exactly one line, with fixed indentation, between the fixed
// boilerplate lines also used by render.go. Parse and Render are built from
// the same constants so they stay exact inverses of each other.
package savefile

import (
	"fmt"
	"strings"
)

// ParseError describes a failure to parse a document, including the
// 1-based line number (in the CRLF-split plaintext) at which the problem
// was detected. A line number of 0 means the error is not tied to a
// specific line (e.g. a completely empty document).
type ParseError struct {
	Line int
	Msg  string
}

func (e *ParseError) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("savefile: parse error at line %d: %s", e.Line, e.Msg)
	}
	return fmt.Sprintf("savefile: parse error: %s", e.Msg)
}

func parseErrf(line int, format string, args ...any) error {
	return &ParseError{Line: line, Msg: fmt.Sprintf(format, args...)}
}

// lineScanner walks the CRLF-split lines of a document, tracking the
// 1-based line number of the line most recently returned by next().
type lineScanner struct {
	lines []string
	idx   int // number of lines already consumed
}

func (s *lineScanner) next() (string, bool) {
	if s.idx >= len(s.lines) {
		return "", false
	}
	l := s.lines[s.idx]
	s.idx++
	return l, true
}

// lineNo is the 1-based line number of the line most recently returned by
// next(), or of the line that WOULD be returned next if next() has not
// been called yet (used when reporting "unexpected end of document").
func (s *lineScanner) lineNo() int {
	if s.idx == 0 {
		return 1
	}
	return s.idx
}

// expectLine consumes one line and requires it equal want exactly, or
// returns a ParseError naming what was expected.
func (s *lineScanner) expectLine(want, what string) error {
	line, ok := s.next()
	if !ok {
		return parseErrf(s.lineNo(), "unexpected end of document, expected %s (%q)", what, want)
	}
	if line != want {
		return parseErrf(s.lineNo(), "expected %s (%q), got %q", what, want, line)
	}
	return nil
}

// Parse parses the plaintext (decrypted, UTF-8) XML document into a
// Document. It validates the fixed structural boilerplate (declaration,
// DataContainer/fields/serializedTypes wrapper lines) and every <Field>
// and <string> entry, returning a *ParseError identifying the offending
// line for any deviation -- including truncation, a missing
// </DataContainer>, and a <value> with no xsi:type.
func Parse(plaintext []byte) (*Document, error) {
	if len(plaintext) == 0 {
		return nil, parseErrf(0, "empty document")
	}

	text := string(plaintext)
	// The document has no trailing newline, so the final split element is
	// the last real line (normally "</DataContainer>"). If the input DOES
	// have a trailing CRLF, that shows up as an extra empty trailing
	// element and is caught below as unexpected trailing content.
	lines := strings.Split(text, "\r\n")

	s := &lineScanner{lines: lines}

	if err := s.expectLine(xmlDeclLine, "the XML declaration"); err != nil {
		return nil, err
	}
	if err := s.expectLine(dataContainerOpen, "the <DataContainer> open tag"); err != nil {
		return nil, err
	}
	if err := s.expectLine(fieldsOpenLine, "<fields>"); err != nil {
		return nil, err
	}

	doc := &Document{index: make(map[string]int)}

	for {
		line, ok := s.next()
		if !ok {
			return nil, parseErrf(s.lineNo(), "unexpected end of document inside <fields>, expected %q or %q", fieldOpenLine, fieldsCloseLine)
		}
		if line == fieldsCloseLine {
			break
		}
		if line != fieldOpenLine {
			return nil, parseErrf(s.lineNo(), "expected %q or %q, got %q", fieldOpenLine, fieldsCloseLine, line)
		}

		field, err := parseField(s)
		if err != nil {
			return nil, err
		}

		if _, dup := doc.index[field.Key]; dup {
			return nil, parseErrf(s.lineNo(), "duplicate key %q", field.Key)
		}
		doc.index[field.Key] = len(doc.Fields)
		doc.Fields = append(doc.Fields, field)
	}

	if err := s.expectLine(serializedOpenLine, "<serializedTypes>"); err != nil {
		return nil, err
	}

	for {
		line, ok := s.next()
		if !ok {
			return nil, parseErrf(s.lineNo(), "unexpected end of document inside <serializedTypes>, expected a <string> entry or %q", serializedCloseLine)
		}
		if line == serializedCloseLine {
			break
		}
		str, err := parseStringLine(line, s.lineNo())
		if err != nil {
			return nil, err
		}
		doc.SerializedTypes = append(doc.SerializedTypes, str)
	}

	if err := s.expectLine(dataContainerClose, "the </DataContainer> close tag"); err != nil {
		return nil, err
	}

	if s.idx != len(s.lines) {
		return nil, parseErrf(s.lineNo()+1, "unexpected trailing content after %q", dataContainerClose)
	}

	return doc, nil
}

// parseField consumes the <key>/<value>/</Field> lines of one Field entry;
// the caller has already consumed the opening <Field> line.
func parseField(s *lineScanner) (Field, error) {
	keyLine, ok := s.next()
	if !ok {
		return Field{}, parseErrf(s.lineNo(), "unexpected end of document, expected a <key> line")
	}
	key, err := parseKeyLine(keyLine, s.lineNo())
	if err != nil {
		return Field{}, err
	}

	valueLine, ok := s.next()
	if !ok {
		return Field{}, parseErrf(s.lineNo(), "unexpected end of document, expected a <value> line")
	}
	vtype, value, isNil, err := parseValueLine(valueLine, s.lineNo())
	if err != nil {
		return Field{}, err
	}

	if err := s.expectLine(fieldCloseLine, "</Field>"); err != nil {
		return Field{}, err
	}

	return Field{Key: key, Type: vtype, Value: value, IsNil: isNil}, nil
}

// parseKeyLine parses a "      <key>KEY</key>" line.
func parseKeyLine(line string, lineNo int) (string, error) {
	if !strings.HasPrefix(line, keyPrefix) || !strings.HasSuffix(line, keySuffix) ||
		len(line) < len(keyPrefix)+len(keySuffix) {
		return "", parseErrf(lineNo, "malformed <key> line: %q", line)
	}
	inner := line[len(keyPrefix) : len(line)-len(keySuffix)]
	return unescapeXML(inner), nil
}

// parseValueLine parses a "      <value xsi:type=\"...\">VALUE</value>"
// line or its self-closing form "      <value xsi:type=\"...\" />".
func parseValueLine(line string, lineNo int) (vtype ValueType, value string, isNil bool, err error) {
	if !strings.HasPrefix(line, valuePrefix) {
		return 0, "", false, parseErrf(lineNo, "malformed <value> line, missing xsi:type attribute: %q", line)
	}
	rest := line[len(valuePrefix):]

	// rest starts right after the opening quote of the xsi:type value;
	// find its closing quote.
	qi := strings.IndexByte(rest, '"')
	if qi < 0 {
		return 0, "", false, parseErrf(lineNo, "malformed <value> line, unterminated xsi:type attribute: %q", line)
	}
	typeStr := rest[:qi]
	vtype, terr := ParseValueType(typeStr)
	if terr != nil {
		return 0, "", false, parseErrf(lineNo, "malformed <value> line: %v", terr)
	}

	after := rest[qi+1:]
	switch {
	case after == " />":
		return vtype, "", true, nil
	case strings.HasPrefix(after, ">") && strings.HasSuffix(after, valueCloseTag) && len(after) >= 1+len(valueCloseTag):
		inner := after[1 : len(after)-len(valueCloseTag)]
		return vtype, unescapeXML(inner), false, nil
	default:
		return 0, "", false, parseErrf(lineNo, "malformed <value> line, expected self-closing or %q-terminated form: %q", valueCloseTag, line)
	}
}

// parseStringLine parses a "    <string>...</string>" serializedTypes
// entry line.
func parseStringLine(line string, lineNo int) (string, error) {
	if !strings.HasPrefix(line, stringPrefix) || !strings.HasSuffix(line, stringSuffix) ||
		len(line) < len(stringPrefix)+len(stringSuffix) {
		return "", parseErrf(lineNo, "malformed <string> line: %q", line)
	}
	inner := line[len(stringPrefix) : len(line)-len(stringSuffix)]
	return unescapeXML(inner), nil
}
