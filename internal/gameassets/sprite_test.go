package gameassets

import (
	"bytes"
	"encoding/binary"
	"testing"
)

// buildSpriteBody assembles a Sprite body byte-for-byte as parseSprite
// expects it, with every dynamic array (atlas tags, secondary textures,
// submeshes, index buffer, vertex channels/data, bindposes) empty --
// the ordinary case for a standalone, non-atlased icon sprite.
func buildSpriteBody(name string, textureFile int32, texturePath int64, rectX, rectY, rectW, rectH float32) []byte {
	var buf bytes.Buffer
	appendAlignedString(&buf, name)
	buf.Write(make([]byte, 16)) // m_Rect
	buf.Write(make([]byte, 8))  // m_Offset
	buf.Write(make([]byte, 16)) // m_Border
	appendF32(&buf, 100)        // m_PixelsToUnits
	buf.Write(make([]byte, 8))  // m_Pivot
	appendU32(&buf, 0)          // m_Extrude
	buf.WriteByte(0)            // m_IsPolygon
	pad := (4 - buf.Len()%4) % 4
	buf.Write(make([]byte, pad))
	buf.Write(make([]byte, 24)) // m_RenderDataKey
	appendI32(&buf, 0)          // m_AtlasTags count
	buf.Write(make([]byte, 12)) // m_SpriteAtlas PPtr
	pad = (4 - buf.Len()%4) % 4
	buf.Write(make([]byte, pad))

	// m_RD: SpriteRenderData
	appendI32(&buf, textureFile)
	appendI64(&buf, texturePath)
	buf.Write(make([]byte, 12)) // alphaTexture PPtr
	appendI32(&buf, 0)          // secondaryTextures count
	appendI32(&buf, 0)          // m_SubMeshes count
	pad = (4 - buf.Len()%4) % 4
	buf.Write(make([]byte, pad))
	appendI32(&buf, 0) // m_IndexBuffer count
	pad = (4 - buf.Len()%4) % 4
	buf.Write(make([]byte, pad))
	appendU32(&buf, 0) // m_VertexData.m_VertexCount
	appendI32(&buf, 0) // m_Channels count
	pad = (4 - buf.Len()%4) % 4
	buf.Write(make([]byte, pad))
	appendI32(&buf, 0) // m_DataSize count
	pad = (4 - buf.Len()%4) % 4
	buf.Write(make([]byte, pad))
	appendI32(&buf, 0) // m_Bindpose count
	pad = (4 - buf.Len()%4) % 4
	buf.Write(make([]byte, pad))

	appendF32(&buf, rectX)
	appendF32(&buf, rectY)
	appendF32(&buf, rectW)
	appendF32(&buf, rectH)
	return buf.Bytes()
}

func TestParseSpriteSameFileFullRect(t *testing.T) {
	body := buildSpriteBody("Valiya", 0, 8167, 0, 0, 18, 18)
	sp, err := parseSprite(body, binary.LittleEndian)
	if err != nil {
		t.Fatalf("parseSprite: %v", err)
	}
	if sp.TextureFile != 0 || sp.TexturePath != 8167 {
		t.Errorf("texture PPtr = (%d, %d), want (0, 8167)", sp.TextureFile, sp.TexturePath)
	}
	if sp.Rect != (spriteRect{X: 0, Y: 0, W: 18, H: 18}) {
		t.Errorf("Rect = %+v", sp.Rect)
	}
}

func TestParseSpriteExternalFileSubRect(t *testing.T) {
	body := buildSpriteBody("Slate00", 2, 11956, 9.076120376586914, 0, 32.92388153076172, 32.92387771606445)
	sp, err := parseSprite(body, binary.LittleEndian)
	if err != nil {
		t.Fatalf("parseSprite: %v", err)
	}
	if sp.TextureFile != 2 || sp.TexturePath != 11956 {
		t.Errorf("texture PPtr = (%d, %d), want (2, 11956)", sp.TextureFile, sp.TexturePath)
	}
	if sp.Rect.X != 9.076120376586914 {
		t.Errorf("Rect.X = %v", sp.Rect.X)
	}
}
