package gameassets

import (
	"encoding/binary"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
)

// Texture2D pixel formats this package can decode -- the only ones the
// installed game's icon textures use. Anything else is reported and
// skipped, never guessed at.
const (
	texFormatAlpha8 = 1
	texFormatRGB24  = 3
	texFormatRGBA32 = 4
)

// textureInfo is what an icon needs out of a Texture2D object: its
// dimensions, pixel format, and its pixel bytes -- either inline
// (ImageData) or streamed to a sidecar .resS file (StreamPath).
type textureInfo struct {
	Width, Height int
	Format        int32
	ImageData     []byte
	StreamPath    string // resS basename; "" when the pixels are inline
	StreamOffset  uint64
	StreamSize    uint32
}

// parseTexture2D reads a Texture2D object body far enough to decode an
// icon: dimensions, pixel format, and either inline pixel bytes or a
// streamed offset/size. Everything else -- platform texture settings,
// mip streaming priority, and so on -- is skipped, never interpreted:
// icons are single-mip standalone textures, never atlases.
func parseTexture2D(data []byte, endian binary.ByteOrder) (textureInfo, error) {
	r := newReader(data, endian)

	if _, err := r.alignedString(10_000); err != nil { // m_Name
		return textureInfo{}, err
	}
	if _, err := r.u8(); err != nil { // m_IsAlphaChannelOptional
		return textureInfo{}, err
	}
	r.align4()
	width, err := r.i32()
	if err != nil {
		return textureInfo{}, err
	}
	height, err := r.i32()
	if err != nil {
		return textureInfo{}, err
	}
	if _, err := r.u32(); err != nil { // m_CompleteImageSize
		return textureInfo{}, err
	}
	if _, err := r.i32(); err != nil { // m_MipsStripped
		return textureInfo{}, err
	}
	format, err := r.i32() // m_TextureFormat
	if err != nil {
		return textureInfo{}, err
	}
	if _, err := r.i32(); err != nil { // m_MipCount
		return textureInfo{}, err
	}
	if _, err := r.u8(); err != nil { // m_IsReadable (no align)
		return textureInfo{}, err
	}
	if _, err := r.u8(); err != nil { // m_IsPreProcessed (no align)
		return textureInfo{}, err
	}
	if _, err := r.u8(); err != nil { // m_IgnoreMipmapLimit
		return textureInfo{}, err
	}
	r.align4()
	if _, err := r.alignedString(10_000); err != nil { // m_MipmapLimitGroupName
		return textureInfo{}, err
	}
	if _, err := r.u8(); err != nil { // m_StreamingMipmaps
		return textureInfo{}, err
	}
	r.align4()
	if _, err := r.i32(); err != nil { // m_StreamingMipmapsPriority
		return textureInfo{}, err
	}
	if _, err := r.i32(); err != nil { // m_ImageCount
		return textureInfo{}, err
	}
	if _, err := r.i32(); err != nil { // m_TextureDimension
		return textureInfo{}, err
	}
	if err := r.skip(0x18); err != nil { // GLTextureSettings
		return textureInfo{}, err
	}
	if _, err := r.i32(); err != nil { // m_LightmapFormat
		return textureInfo{}, err
	}
	if _, err := r.i32(); err != nil { // m_ColorSpace
		return textureInfo{}, err
	}
	nPlatformBlob, err := r.i32()
	if err != nil {
		return textureInfo{}, err
	}
	if nPlatformBlob < 0 || nPlatformBlob > 10_000_000 {
		return textureInfo{}, fmt.Errorf("gameassets: implausible platform blob size %d", nPlatformBlob)
	}
	if err := r.skip(int64(nPlatformBlob)); err != nil {
		return textureInfo{}, err
	}
	r.align4()

	nImage, err := r.i32()
	if err != nil {
		return textureInfo{}, err
	}
	if nImage < 0 || nImage > 200_000_000 {
		return textureInfo{}, fmt.Errorf("gameassets: implausible image data size %d", nImage)
	}
	imageData, err := r.bytes(int(nImage))
	if err != nil {
		return textureInfo{}, err
	}
	r.align4()

	streamOffset, err := r.u64()
	if err != nil {
		return textureInfo{}, err
	}
	streamSize, err := r.u32()
	if err != nil {
		return textureInfo{}, err
	}
	streamPath, err := r.alignedString(10_000)
	if err != nil {
		return textureInfo{}, err
	}
	if streamPath != "" {
		streamPath = externalBaseName(streamPath)
	}

	return textureInfo{
		Width: int(width), Height: int(height), Format: format,
		ImageData: imageData, StreamPath: streamPath,
		StreamOffset: streamOffset, StreamSize: streamSize,
	}, nil
}

// readStreamData reads a texture's pixel bytes out of its sidecar .resS
// file, which sits next to the .assets/levelN files in gameDataDir and
// holds nothing but flat, uncompressed data blobs at fixed offsets. This
// is a plain read, not a decoder: whatever format the bytes are in is
// still decoded by decodeIcon afterwards.
func readStreamData(gameDataDir, resSBaseName string, offset uint64, size uint32) ([]byte, error) {
	f, err := os.Open(filepath.Join(gameDataDir, resSBaseName))
	if err != nil {
		return nil, err
	}
	defer f.Close()
	buf := make([]byte, size)
	if _, err := f.ReadAt(buf, int64(offset)); err != nil {
		return nil, fmt.Errorf("gameassets: reading %s at %d: %w", resSBaseName, offset, err)
	}
	return buf, nil
}

// decodeIcon decodes tex's pixel bytes, crops to rect, and flips to
// normal top-down row order for image/png. pixels is tex.ImageData for
// an inline texture, or whatever readStreamData returned for a streamed
// one.
func decodeIcon(tex textureInfo, pixels []byte, rect spriteRect) (image.Image, error) {
	var img *image.NRGBA
	switch tex.Format {
	case texFormatRGBA32:
		if len(pixels) < tex.Width*tex.Height*4 {
			return nil, fmt.Errorf("gameassets: RGBA32 data too short (%d bytes for %dx%d)", len(pixels), tex.Width, tex.Height)
		}
		img = decodeRGBA32(tex.Width, tex.Height, pixels)
	case texFormatAlpha8:
		if len(pixels) < tex.Width*tex.Height {
			return nil, fmt.Errorf("gameassets: Alpha8 data too short (%d bytes for %dx%d)", len(pixels), tex.Width, tex.Height)
		}
		img = decodeAlpha8(tex.Width, tex.Height, pixels)
	case texFormatRGB24:
		if len(pixels) < tex.Width*tex.Height*3 {
			return nil, fmt.Errorf("gameassets: RGB24 data too short (%d bytes for %dx%d)", len(pixels), tex.Width, tex.Height)
		}
		img = decodeRGB24(tex.Width, tex.Height, pixels)
	default:
		return nil, fmt.Errorf("gameassets: unsupported texture format %d", tex.Format)
	}

	// Crop box coordinates are rounded independently -- matching
	// Pillow's own box rounding (int(round(v)) per coordinate), which
	// the Python oracle this was verified against uses -- on the
	// not-yet-flipped buffer: Unity's rect and the raw decoded buffer
	// share the same bottom-up row order, so no y-axis conversion is
	// needed before cropping.
	left := roundToInt(rect.X)
	top := roundToInt(rect.Y)
	right := roundToInt(rect.X + rect.W)
	bottom := roundToInt(rect.Y + rect.H)
	if left != 0 || top != 0 || right != tex.Width || bottom != tex.Height {
		if left < 0 || top < 0 || right > tex.Width || bottom > tex.Height || right <= left || bottom <= top {
			return nil, fmt.Errorf("gameassets: crop rect [%d,%d,%d,%d) outside %dx%d texture", left, top, right, bottom, tex.Width, tex.Height)
		}
		img = cropNRGBA(img, left, top, right, bottom)
	}
	return flipVertical(img), nil
}

func decodeRGBA32(w, h int, data []byte) *image.NRGBA {
	pix := make([]byte, w*h*4)
	copy(pix, data[:w*h*4])
	return &image.NRGBA{Pix: pix, Stride: w * 4, Rect: image.Rect(0, 0, w, h)}
}

func decodeRGB24(w, h int, data []byte) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < w*h; i++ {
		img.Pix[i*4+0] = data[i*3+0]
		img.Pix[i*4+1] = data[i*3+1]
		img.Pix[i*4+2] = data[i*3+2]
		img.Pix[i*4+3] = 255
	}
	return img
}

func decodeAlpha8(w, h int, data []byte) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < w*h; i++ {
		a := data[i]
		img.Pix[i*4+0] = 255
		img.Pix[i*4+1] = 255
		img.Pix[i*4+2] = 255
		img.Pix[i*4+3] = a
	}
	return img
}

// cropNRGBA returns the [left,top)-[right,bottom) sub-image of img as a
// fresh, tightly-packed image (never a sub-slice view: the result is
// encoded standalone).
func cropNRGBA(img *image.NRGBA, left, top, right, bottom int) *image.NRGBA {
	w, h := right-left, bottom-top
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		srcOff := img.PixOffset(left, top+y)
		dstOff := out.PixOffset(0, y)
		copy(out.Pix[dstOff:dstOff+w*4], img.Pix[srcOff:srcOff+w*4])
	}
	return out
}

// flipVertical returns img flipped top-to-bottom: Unity stores texture
// rows bottom-up, image/png expects top-down.
func flipVertical(img *image.NRGBA) *image.NRGBA {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		srcOff := img.PixOffset(0, y)
		dstOff := out.PixOffset(0, h-1-y)
		copy(out.Pix[dstOff:dstOff+w*4], img.Pix[srcOff:srcOff+w*4])
	}
	return out
}

// roundToInt rounds v to the nearest integer, half away from zero
// (math.Round). Pillow's own box rounding uses Python's round()
// (half-to-even) instead; the two disagree only exactly on a .5
// boundary, which no rect encountered in the installed game hits.
func roundToInt(v float32) int {
	return int(math.Round(float64(v)))
}
