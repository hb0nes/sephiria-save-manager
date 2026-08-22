package gameassets

import (
	"encoding/binary"
	"fmt"
)

// spriteRect is a Sprite's m_RD.textureRect: the sub-region of its
// texture the sprite actually shows, in the texture's own bottom-up
// pixel coordinates.
type spriteRect struct {
	X, Y, W, H float32
}

// spriteInfo is everything an icon needs out of a Sprite object: which
// texture it points at (as a PPtr: a file index, 0 meaning "this same
// file", plus a path id) and which sub-region of it.
type spriteInfo struct {
	TextureFile int32
	TexturePath int64
	Rect        spriteRect
}

// parseSprite reads a Sprite object body far enough to resolve its
// texture and crop rect. The field layout (Unity 6000.3.21f1, verified
// against the installed game's bundled type tree and cross-checked
// pixel-for-pixel against the Python/UnityPy oracle) has plenty more
// after textureRect -- physics shape, bones, scriptable objects -- none
// of which this package reads: icons are cropped rectangles, never
// atlas-packed, rotated, or clipped by a polygon mesh. A sprite using
// Unity's "tight" mesh-packing mode can leave a handful of already
// fully-transparent corner pixels with a non-zeroed but still invisible
// RGB value; this was checked against the real icon set and never
// affects a visible pixel.
func parseSprite(data []byte, endian binary.ByteOrder) (spriteInfo, error) {
	r := newReader(data, endian)

	if _, err := r.alignedString(10_000); err != nil { // m_Name
		return spriteInfo{}, err
	}
	if err := r.skip(16); err != nil { // m_Rect (Rectf)
		return spriteInfo{}, err
	}
	if err := r.skip(8); err != nil { // m_Offset (Vector2f)
		return spriteInfo{}, err
	}
	if err := r.skip(16); err != nil { // m_Border (Vector4f)
		return spriteInfo{}, err
	}
	if _, err := r.f32(); err != nil { // m_PixelsToUnits
		return spriteInfo{}, err
	}
	if err := r.skip(8); err != nil { // m_Pivot (Vector2f)
		return spriteInfo{}, err
	}
	if _, err := r.u32(); err != nil { // m_Extrude
		return spriteInfo{}, err
	}
	if _, err := r.u8(); err != nil { // m_IsPolygon
		return spriteInfo{}, err
	}
	r.align4()
	if err := r.skip(24); err != nil { // m_RenderDataKey (GUID 16 + SInt64 8)
		return spriteInfo{}, err
	}

	nAtlasTags, err := r.i32()
	if err != nil {
		return spriteInfo{}, err
	}
	if nAtlasTags < 0 || nAtlasTags > 1_000 {
		return spriteInfo{}, fmt.Errorf("gameassets: implausible atlas tag count %d", nAtlasTags)
	}
	for i := int32(0); i < nAtlasTags; i++ {
		if _, err := r.alignedString(10_000); err != nil {
			return spriteInfo{}, err
		}
	}
	if err := r.skip(12); err != nil { // m_SpriteAtlas PPtr
		return spriteInfo{}, err
	}
	r.align4()

	// m_RD: SpriteRenderData.
	textureFile, err := r.i32()
	if err != nil {
		return spriteInfo{}, err
	}
	texturePath, err := r.i64()
	if err != nil {
		return spriteInfo{}, err
	}
	if err := r.skip(12); err != nil { // alphaTexture PPtr
		return spriteInfo{}, err
	}

	nSecondary, err := r.i32()
	if err != nil {
		return spriteInfo{}, err
	}
	if nSecondary < 0 || nSecondary > 1_000 {
		return spriteInfo{}, fmt.Errorf("gameassets: implausible secondary texture count %d", nSecondary)
	}
	for i := int32(0); i < nSecondary; i++ {
		if err := r.skip(12); err != nil { // PPtr<Texture2D>
			return spriteInfo{}, err
		}
		if _, err := r.alignedString(10_000); err != nil { // name
			return spriteInfo{}, err
		}
	}

	nSubMeshes, err := r.i32()
	if err != nil {
		return spriteInfo{}, err
	}
	if nSubMeshes < 0 || nSubMeshes > 1_000_000 {
		return spriteInfo{}, fmt.Errorf("gameassets: implausible submesh count %d", nSubMeshes)
	}
	if err := r.skip(int64(nSubMeshes) * 0x30); err != nil {
		return spriteInfo{}, err
	}
	r.align4()

	nIndexBuffer, err := r.i32()
	if err != nil {
		return spriteInfo{}, err
	}
	if nIndexBuffer < 0 || nIndexBuffer > 100_000_000 {
		return spriteInfo{}, fmt.Errorf("gameassets: implausible index buffer size %d", nIndexBuffer)
	}
	if err := r.skip(int64(nIndexBuffer)); err != nil {
		return spriteInfo{}, err
	}
	r.align4()

	if _, err := r.u32(); err != nil { // m_VertexData.m_VertexCount
		return spriteInfo{}, err
	}
	nChannels, err := r.i32()
	if err != nil {
		return spriteInfo{}, err
	}
	if nChannels < 0 || nChannels > 1_000 {
		return spriteInfo{}, fmt.Errorf("gameassets: implausible channel count %d", nChannels)
	}
	if err := r.skip(int64(nChannels) * 4); err != nil {
		return spriteInfo{}, err
	}
	r.align4()

	nDataSize, err := r.i32()
	if err != nil {
		return spriteInfo{}, err
	}
	if nDataSize < 0 || nDataSize > 100_000_000 {
		return spriteInfo{}, fmt.Errorf("gameassets: implausible vertex data size %d", nDataSize)
	}
	if err := r.skip(int64(nDataSize)); err != nil {
		return spriteInfo{}, err
	}
	r.align4()

	nBindpose, err := r.i32()
	if err != nil {
		return spriteInfo{}, err
	}
	if nBindpose < 0 || nBindpose > 1_000_000 {
		return spriteInfo{}, fmt.Errorf("gameassets: implausible bindpose count %d", nBindpose)
	}
	if err := r.skip(int64(nBindpose) * 0x40); err != nil {
		return spriteInfo{}, err
	}
	r.align4()

	x, err := r.f32()
	if err != nil {
		return spriteInfo{}, err
	}
	y, err := r.f32()
	if err != nil {
		return spriteInfo{}, err
	}
	w, err := r.f32()
	if err != nil {
		return spriteInfo{}, err
	}
	h, err := r.f32()
	if err != nil {
		return spriteInfo{}, err
	}

	return spriteInfo{TextureFile: textureFile, TexturePath: texturePath, Rect: spriteRect{X: x, Y: y, W: w, H: h}}, nil
}
