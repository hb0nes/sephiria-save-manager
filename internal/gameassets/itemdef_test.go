package gameassets

import (
	"bytes"
	"encoding/binary"
	"testing"
)

// appendAlignedString writes a v22 object-body string: little-endian
// int32 length, the UTF-8 bytes, then padding to a 4-byte boundary --
// mirroring alignedString's reader side.
func appendAlignedString(buf *bytes.Buffer, s string) {
	var n [4]byte
	binary.LittleEndian.PutUint32(n[:], uint32(len(s)))
	buf.Write(n[:])
	buf.WriteString(s)
	pad := (4 - buf.Len()%4) % 4
	buf.Write(make([]byte, pad))
}

func appendI32(buf *bytes.Buffer, v int32) {
	var b [4]byte
	binary.LittleEndian.PutUint32(b[:], uint32(v))
	buf.Write(b[:])
}

func appendI64(buf *bytes.Buffer, v int64) {
	var b [8]byte
	binary.LittleEndian.PutUint64(b[:], uint64(v))
	buf.Write(b[:])
}

// buildItemBody assembles a MonoBehaviour body byte-for-byte as
// parseItemDef expects it: GameObject PPtr(12), m_Enabled(4), m_Script
// PPtr(12), m_Name, activeType(4), id(4), aName key, aFlavorText key,
// categories, cost(4), customCost(4), rarity(4), icon PPtr(4+8).
func buildItemBody(name, nameKey, flavorKey string, categories []string, rarity, id, iconFile int32, iconPath int64) []byte {
	var buf bytes.Buffer
	buf.Write(make([]byte, 28)) // GameObject PPtr + m_Enabled + m_Script PPtr
	appendAlignedString(&buf, name)
	appendI32(&buf, 0) // activeType
	appendI32(&buf, id)
	appendAlignedString(&buf, nameKey)
	appendAlignedString(&buf, flavorKey)
	appendI32(&buf, int32(len(categories)))
	for _, c := range categories {
		appendAlignedString(&buf, c)
	}
	appendI32(&buf, 0) // cost
	appendI32(&buf, 0) // customCost
	appendI32(&buf, rarity)
	appendI32(&buf, iconFile)
	appendI64(&buf, iconPath)
	return buf.Bytes()
}

func TestParseItemDefWellFormed(t *testing.T) {
	body := buildItemBody("1112_SweepRange_Enhanced", "Item_SweepRange_Enhanced_Name", "Item_SweepRange_Enhanced_Flavor",
		[]string{"STURDY"}, 3, 1112, 0, 34935)

	def, ok := parseItemDef(body, binary.LittleEndian)
	if !ok {
		t.Fatalf("parseItemDef rejected a well-formed body")
	}
	if def.ID != 1112 {
		t.Errorf("ID = %d, want 1112", def.ID)
	}
	if def.Symbol != "SweepRange_Enhanced" {
		t.Errorf("Symbol = %q, want SweepRange_Enhanced", def.Symbol)
	}
	if def.NameKey != "Item_SweepRange_Enhanced_Name" {
		t.Errorf("NameKey = %q", def.NameKey)
	}
	if len(def.Categories) != 1 || def.Categories[0] != "STURDY" {
		t.Errorf("Categories = %v", def.Categories)
	}
	if def.Rarity != 3 {
		t.Errorf("Rarity = %d, want 3", def.Rarity)
	}
	if def.IconPath != 34935 {
		t.Errorf("IconPath = %d, want 34935", def.IconPath)
	}
}

func TestParseItemDefStoneTabletPrefix(t *testing.T) {
	// Tablets carry the name key Item_StoneTablet_{Foo}_Name (verified
	// against the installed game's en-US.json); magic charms point at
	// Skill_{nnnn}_Name. Both must still match nameKeyRe.
	body := buildItemBody("2001_Tablet_Foo", "Item_StoneTablet_Foo_Name", "", nil, 0, 2001, 0, 0)
	def, ok := parseItemDef(body, binary.LittleEndian)
	if !ok {
		t.Fatalf("Item_StoneTablet_-prefixed name key was rejected")
	}
	if def.NameKey != "Item_StoneTablet_Foo_Name" {
		t.Errorf("NameKey = %q", def.NameKey)
	}

	body2 := buildItemBody("3050_Charm", "Skill_3050_Name", "", nil, 1, 3050, 0, 0)
	def2, ok2 := parseItemDef(body2, binary.LittleEndian)
	if !ok2 {
		t.Fatalf("Skill_{nnnn}_Name key was rejected")
	}
	if def2.NameKey != "Skill_3050_Name" {
		t.Errorf("NameKey = %q", def2.NameKey)
	}
}

func TestParseItemDefRejectsSurprises(t *testing.T) {
	cases := []struct {
		name string
		body []byte
	}{
		{"name without id prefix", buildItemBody("NotAnEntityName", "Item_Foo_Name", "", nil, 0, 0, 0, 0)},
		{"id mismatch between name and field", func() []byte {
			b := buildItemBody("1112_Foo", "Item_Foo_Name", "", nil, 0, 9999, 0, 0)
			return b
		}()},
		{"name key not matching Item|Skill pattern", buildItemBody("1112_Foo", "SomethingElse_Name", "", nil, 0, 1112, 0, 0)},
		{"too short to hold the fixed prefix", make([]byte, 10)},
		{"category count implausibly large", func() []byte {
			var buf bytes.Buffer
			buf.Write(make([]byte, 28))
			appendAlignedString(&buf, "1112_Foo")
			appendI32(&buf, 0) // activeType
			appendI32(&buf, 1112)
			appendAlignedString(&buf, "Item_Foo_Name")
			appendAlignedString(&buf, "")
			appendI32(&buf, 999) // implausible category count
			return buf.Bytes()
		}()},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, ok := parseItemDef(c.body, binary.LittleEndian); ok {
				t.Errorf("expected rejection, got a parsed item")
			}
		})
	}
}
