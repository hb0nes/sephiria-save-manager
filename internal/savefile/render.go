// This file (render.go) is the byte-exact renderer. It hand-writes the
// document back to text -- it deliberately does NOT use encoding/xml, which
// cannot reproduce the fixed (and wrong) XML declaration, the literal
// 2/4/6-space indentation, the self-closing empty-string form, or CRLF line
// endings with no trailing newline.
package savefile

import "strings"

// Fixed, invariant boilerplate that appears verbatim in every observed
// Sephiria save's plaintext XML: the declaration, the DataContainer open/
// close tags, and the fields/serializedTypes wrapper lines. Only the
// <Field> entries and <string> entries vary between documents. Both
// parse.go and render.go use these same constants so the two stay
// inverses of each other by construction.
const (
	xmlDeclLine        = `<?xml version="1.0" encoding="utf-16"?>`
	dataContainerOpen  = `<DataContainer xmlns:xsd="http://www.w3.org/2001/XMLSchema" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance">`
	dataContainerClose = `</DataContainer>`

	fieldsOpenLine  = `  <fields>`
	fieldsCloseLine = `  </fields>`

	serializedOpenLine  = `  <serializedTypes>`
	serializedCloseLine = `  </serializedTypes>`

	fieldOpenLine  = `    <Field>`
	fieldCloseLine = `    </Field>`

	keyPrefix = "      <key>"
	keySuffix = "</key>"

	valuePrefix        = `      <value xsi:type="`
	valueSelfCloseTail = `" />`
	valueOpenTail      = `">`
	valueCloseTag      = `</value>`

	stringPrefix = "    <string>"
	stringSuffix = "</string>"
)

const crlf = "\r\n"

// Render serializes the document to bytes in the exact wire form: CRLF
// after every line, no trailing newline after the final </DataContainer>,
// literal-space indentation (2 for <fields>/<serializedTypes>, 4 for
// <Field>/<string>, 6 for <key>/<value>), and the self-closing empty-string
// form for xsd:string fields with no value.
func (d *Document) Render() []byte {
	var b strings.Builder
	// Rough capacity estimate (avg ~110 bytes/field observed) to avoid
	// repeated growth on the ~2200-field profile fixtures.
	b.Grow(256 + 110*len(d.Fields) + 96*len(d.SerializedTypes))

	b.WriteString(xmlDeclLine)
	b.WriteString(crlf)
	b.WriteString(dataContainerOpen)
	b.WriteString(crlf)
	b.WriteString(fieldsOpenLine)
	b.WriteString(crlf)

	for _, f := range d.Fields {
		b.WriteString(fieldOpenLine)
		b.WriteString(crlf)

		b.WriteString(keyPrefix)
		b.WriteString(escapeXML(f.Key))
		b.WriteString(keySuffix)
		b.WriteString(crlf)

		b.WriteString(valuePrefix)
		typ, err := f.Type.xsdType()
		if err != nil {
			// Render has no error return; a Field built by hand outside
			// Parse/Set with an out-of-range Type is a programmer error.
			// Fall back to a readable marker rather than panicking.
			typ = f.Type.String()
		}
		b.WriteString(typ)

		if isSelfClosing(f) {
			b.WriteString(valueSelfCloseTail)
		} else {
			b.WriteString(valueOpenTail)
			b.WriteString(escapeXML(f.Value))
			b.WriteString(valueCloseTag)
		}
		b.WriteString(crlf)

		b.WriteString(fieldCloseLine)
		b.WriteString(crlf)
	}

	b.WriteString(fieldsCloseLine)
	b.WriteString(crlf)
	b.WriteString(serializedOpenLine)
	b.WriteString(crlf)

	for _, s := range d.SerializedTypes {
		b.WriteString(stringPrefix)
		b.WriteString(escapeXML(s))
		b.WriteString(stringSuffix)
		b.WriteString(crlf)
	}

	b.WriteString(serializedCloseLine)
	b.WriteString(crlf)
	b.WriteString(dataContainerClose)
	// Deliberately no trailing newline.

	return []byte(b.String())
}

// isSelfClosing reports whether f must render in the self-closing empty
// form: <value xsi:type="..." /> (space before the slash). Every observed
// self-closing field is an empty xsd:string, and that is also the rule Set
// applies when a string field is cleared to "" -- so this is a pure
// function of the field's own (Type, Value) rather than relying solely on
// IsNil bookkeeping from the parser.
func isSelfClosing(f Field) bool {
	return f.IsNil || (f.Type == TypeString && f.Value == "")
}

// xmlEscaper escapes the three characters .NET's XmlWriter would escape in
// a text node. strings.Replacer performs a single simultaneous left-to-right
// pass, so this cannot double-escape (e.g. "&" is never re-escaped after
// becoming "&amp;").
var xmlEscaper = strings.NewReplacer(
	"&", "&amp;",
	"<", "&lt;",
	">", "&gt;",
)

func escapeXML(s string) string {
	return xmlEscaper.Replace(s)
}

// xmlUnescaper reverses xmlEscaper (plus &quot;/&apos; for completeness).
// Like the escaper, strings.Replacer's single-pass matching means an
// escaped ampersand is never unescaped twice: "&amp;lt;" -> "&lt;", not "<".
var xmlUnescaper = strings.NewReplacer(
	"&amp;", "&",
	"&lt;", "<",
	"&gt;", ">",
	"&quot;", `"`,
	"&apos;", "'",
)

func unescapeXML(s string) string {
	return xmlUnescaper.Replace(s)
}
