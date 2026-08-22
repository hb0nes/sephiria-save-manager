package gameassets

import (
	"bytes"
	"encoding/binary"
	"image"
	"math"
	"testing"
)

func appendU32(buf *bytes.Buffer, v uint32) {
	var b [4]byte
	binary.LittleEndian.PutUint32(b[:], v)
	buf.Write(b[:])
}

func appendU64(buf *bytes.Buffer, v uint64) {
	var b [8]byte
	binary.LittleEndian.PutUint64(b[:], v)
	buf.Write(b[:])
}

func appendF32(buf *bytes.Buffer, v float32) {
	appendU32(buf, math.Float32bits(v))
}

// buildTextureBody assembles a Texture2D body byte-for-byte as
// parseTexture2D expects it (field layout verified against Unity
// 6000.3.21f1's bundled type tree and cross-checked against the
// installed game -- see parseTexture2D's doc comment).
func buildTextureBody(name string, w, h int, format int32, imageData []byte, streamOffset uint64, streamSize uint32, streamPath string) []byte {
	var buf bytes.Buffer
	appendAlignedString(&buf, name)
	buf.WriteByte(0) // m_IsAlphaChannelOptional
	pad := (4 - buf.Len()%4) % 4
	buf.Write(make([]byte, pad))
	appendI32(&buf, int32(w))
	appendI32(&buf, int32(h))
	appendU32(&buf, uint32(len(imageData))) // m_CompleteImageSize
	appendI32(&buf, 0)                      // m_MipsStripped
	appendI32(&buf, format)
	appendI32(&buf, 1) // m_MipCount
	buf.WriteByte(1)   // m_IsReadable
	buf.WriteByte(0)   // m_IsPreProcessed
	buf.WriteByte(0)   // m_IgnoreMipmapLimit
	pad = (4 - buf.Len()%4) % 4
	buf.Write(make([]byte, pad))
	appendAlignedString(&buf, "") // m_MipmapLimitGroupName
	buf.WriteByte(0)              // m_StreamingMipmaps
	pad = (4 - buf.Len()%4) % 4
	buf.Write(make([]byte, pad))
	appendI32(&buf, 0) // m_StreamingMipmapsPriority
	appendI32(&buf, 1) // m_ImageCount
	appendI32(&buf, 2) // m_TextureDimension
	buf.Write(make([]byte, 0x18))
	appendI32(&buf, 0) // m_LightmapFormat
	appendI32(&buf, 0) // m_ColorSpace
	appendI32(&buf, 0) // m_PlatformBlob count
	pad = (4 - buf.Len()%4) % 4
	buf.Write(make([]byte, pad))

	appendI32(&buf, int32(len(imageData)))
	buf.Write(imageData)
	pad = (4 - buf.Len()%4) % 4
	buf.Write(make([]byte, pad))

	appendU64(&buf, streamOffset)
	appendU32(&buf, streamSize)
	appendAlignedString(&buf, streamPath)
	return buf.Bytes()
}

func TestParseTexture2DInlineRGBA32(t *testing.T) {
	pixels := []byte{
		1, 2, 3, 4, 5, 6, 7, 8,
		9, 10, 11, 12, 13, 14, 15, 16,
	}
	body := buildTextureBody("Icon", 2, 2, texFormatRGBA32, pixels, 0, 0, "")

	tex, err := parseTexture2D(body, binary.LittleEndian)
	if err != nil {
		t.Fatalf("parseTexture2D: %v", err)
	}
	if tex.Width != 2 || tex.Height != 2 {
		t.Errorf("size = %dx%d, want 2x2", tex.Width, tex.Height)
	}
	if tex.Format != texFormatRGBA32 {
		t.Errorf("Format = %d, want %d", tex.Format, texFormatRGBA32)
	}
	if tex.StreamPath != "" {
		t.Errorf("StreamPath = %q, want empty (inline texture)", tex.StreamPath)
	}
	if !bytes.Equal(tex.ImageData, pixels) {
		t.Errorf("ImageData = %v, want %v", tex.ImageData, pixels)
	}
}

func TestParseTexture2DStreamed(t *testing.T) {
	body := buildTextureBody("Icon", 4, 4, texFormatAlpha8, nil, 12345, 16, "sharedassets0.assets.resS")
	tex, err := parseTexture2D(body, binary.LittleEndian)
	if err != nil {
		t.Fatalf("parseTexture2D: %v", err)
	}
	if tex.StreamPath != "sharedassets0.assets.resS" {
		t.Errorf("StreamPath = %q", tex.StreamPath)
	}
	if tex.StreamOffset != 12345 || tex.StreamSize != 16 {
		t.Errorf("StreamOffset/Size = %d/%d, want 12345/16", tex.StreamOffset, tex.StreamSize)
	}
}

// TestDecodeIconCropAndFlip builds a tiny 3x2 RGBA32 texture with a
// distinct color per pixel, crops it to a 2x1 sub-rect, and checks the
// result against a hand-computed expectation: Unity rows are bottom-up
// (row 0 of the raw buffer is the texture's bottom edge) and the crop
// rect shares that coordinate system, so cropping happens before the
// final top-to-bottom flip, not after.
func TestDecodeIconCropAndFlip(t *testing.T) {
	// Raw buffer, row-major, row 0 = bottom of the texture:
	//   row0 (bottom): (0,0,0) (1,1,1) (2,2,2)
	//   row1 (top):    (10,10,10) (11,11,11) (12,12,12)
	px := func(v byte) []byte { return []byte{v, v, v, 255} }
	var pixels []byte
	for _, v := range []byte{0, 1, 2, 10, 11, 12} {
		pixels = append(pixels, px(v)...)
	}
	tex := textureInfo{Width: 3, Height: 2, Format: texFormatRGBA32, ImageData: pixels}

	// Crop to x in [1,3), y in [0,1) -- i.e. columns 1 and 2 of the
	// bottom row only.
	rect := spriteRect{X: 1, Y: 0, W: 2, H: 1}
	img, err := decodeIcon(tex, tex.ImageData, rect)
	if err != nil {
		t.Fatalf("decodeIcon: %v", err)
	}
	nrgba, ok := img.(*image.NRGBA)
	if !ok {
		t.Fatalf("decodeIcon returned %T, want *image.NRGBA", img)
	}
	if nrgba.Rect.Dx() != 2 || nrgba.Rect.Dy() != 1 {
		t.Fatalf("cropped size = %dx%d, want 2x1", nrgba.Rect.Dx(), nrgba.Rect.Dy())
	}
	// The bottom row becomes the only (and therefore also the top) row
	// after flipping; columns 1,2 of it are values 1 and 2.
	if got := nrgba.Pix[0]; got != 1 {
		t.Errorf("pixel (0,0) = %d, want 1", got)
	}
	if got := nrgba.Pix[4]; got != 2 {
		t.Errorf("pixel (1,0) = %d, want 2", got)
	}
}

// TestDecodeIconFullRectNoOp checks the common case (the sprite's rect
// covers the whole texture, > 98% of real icons): the result is simply
// the whole texture, flipped, with no cropping artifacts.
func TestDecodeIconFullRectNoOp(t *testing.T) {
	pixels := []byte{
		1, 1, 1, 255, 2, 2, 2, 255,
		3, 3, 3, 255, 4, 4, 4, 255,
	}
	tex := textureInfo{Width: 2, Height: 2, Format: texFormatRGBA32, ImageData: pixels}
	img, err := decodeIcon(tex, tex.ImageData, spriteRect{X: 0, Y: 0, W: 2, H: 2})
	if err != nil {
		t.Fatalf("decodeIcon: %v", err)
	}
	nrgba := img.(*image.NRGBA)
	// Row 0 of the raw buffer (values 1,2) is the texture's bottom edge,
	// so after flipping it must be the LAST output row.
	if got := nrgba.Pix[nrgba.PixOffset(0, 1)]; got != 1 {
		t.Errorf("bottom-left after flip = %d, want 1", got)
	}
	if got := nrgba.Pix[nrgba.PixOffset(0, 0)]; got != 3 {
		t.Errorf("top-left after flip = %d, want 3", got)
	}
}
