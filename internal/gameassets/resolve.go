package gameassets

import (
	"fmt"
	"image"
	"image/png"
	"os"
)

// resolveExternal resolves a PPtr file index (0 meaning "the same file
// as srcFile") to the SerializedFile it refers to, through srcFile's
// externals table.
func resolveExternal(files map[string]*SerializedFile, srcFile string, fileIndex int32) (name string, sf *SerializedFile, ok bool) {
	if fileIndex == 0 {
		return srcFile, files[srcFile], files[srcFile] != nil
	}
	src, ok := files[srcFile]
	if !ok {
		return "", nil, false
	}
	i := int(fileIndex) - 1
	if i < 0 || i >= len(src.Externals) {
		return "", nil, false
	}
	name = src.Externals[i]
	sf, ok = files[name]
	return name, sf, ok
}

// resolveIcon follows an item's icon PPtr (iconFile/iconPath, found in
// srcFile) through a Sprite to its Texture2D, decodes it, and crops and
// flips it into a ready-to-save icon image. On failure it returns a nil
// image and a short reason -- mirroring the Python extractor's
// icon_missing diagnostics -- rather than guessing.
func resolveIcon(files map[string]*SerializedFile, gameDataDir, srcFile string, iconFile int32, iconPath int64) (image.Image, string) {
	if iconPath <= 0 {
		return nil, "no icon reference"
	}

	targetName, targetSF, ok := resolveExternal(files, srcFile, iconFile)
	if !ok {
		return nil, fmt.Sprintf("external file index %d not loaded", iconFile)
	}
	spriteObj, ok := targetSF.Objects[iconPath]
	if !ok || spriteObj.ClassID != classSprite {
		return nil, fmt.Sprintf("path %d is not a sprite in %s", iconPath, targetName)
	}
	sprite, err := parseSprite(targetSF.ObjectData(spriteObj), targetSF.Endian)
	if err != nil {
		return nil, fmt.Sprintf("parsing sprite: %v", err)
	}

	texName, texSF, ok := resolveExternal(files, targetName, sprite.TextureFile)
	if !ok {
		return nil, fmt.Sprintf("external file index %d not loaded", sprite.TextureFile)
	}
	texObj, ok := texSF.Objects[sprite.TexturePath]
	if !ok || texObj.ClassID != classTexture2D {
		return nil, fmt.Sprintf("path %d is not a Texture2D in %s", sprite.TexturePath, texName)
	}
	tex, err := parseTexture2D(texSF.ObjectData(texObj), texSF.Endian)
	if err != nil {
		return nil, fmt.Sprintf("parsing texture: %v", err)
	}

	pixels := tex.ImageData
	if tex.StreamPath != "" {
		pixels, err = readStreamData(gameDataDir, tex.StreamPath, tex.StreamOffset, tex.StreamSize)
		if err != nil {
			return nil, fmt.Sprintf("reading streamed data (%s): %v", tex.StreamPath, err)
		}
	}

	img, err := decodeIcon(tex, pixels, sprite.Rect)
	if err != nil {
		return nil, fmt.Sprintf("decoding: %v", err)
	}
	return img, ""
}

// savePNG encodes img as a PNG at path, creating (or truncating) the
// file.
func savePNG(path string, img image.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
