// Package gameassets reads Unity SerializedFile v22 containers -- the
// on-disk format every .assets and levelN file in Sephiria's build uses
// -- well enough to enumerate objects and resolve PPtrs across files.
// Nothing else: no type tree parsing (the game ships without them, see
// below), no version other than 22, no write path.
//
// The byte layout was derived from UnityPy's SerializedFile.py and
// ObjectReader.py (github.com/K0lb3/UnityPy) and cross-checked field by
// field against the installed game's own files; see the package tests.
package gameassets

import (
	"encoding/binary"
	"fmt"
	"path"
	"strings"
)

// Unity ClassID values this package cares about. Sephiria ships with
// type trees disabled (m_EnableTypeTree = false in every file probed),
// so class identity comes only from these fixed IDs, never from a
// per-file type tree.
const (
	classTexture2D     = 28
	classMonoBehaviour = 114
	classSprite        = 213
)

// Object is one entry from a SerializedFile's object table: enough to
// slice out its raw serialized bytes and know its class.
type Object struct {
	PathID    int64
	ByteStart int64
	ByteSize  uint32
	ClassID   int32
}

// SerializedFile is a parsed v22 container.
type SerializedFile struct {
	Endian binary.ByteOrder
	// UnityVersion is the editor build that produced the file, e.g.
	// "6000.3.21f1". Used to report the detected game version, since
	// Sephiria_Data/app.info holds only the company and product name.
	UnityVersion string
	// Objects indexes every object in the file by path ID.
	Objects map[int64]Object
	// Externals is the file's dependency table, in order (1-based PPtr
	// file indices index into this slice as Externals[fileID-1]),
	// reduced to basenames since that is all path resolution needs.
	Externals []string

	data []byte
}

// ObjectData returns o's raw serialized bytes.
func (sf *SerializedFile) ObjectData(o Object) []byte {
	return sf.data[o.ByteStart : o.ByteStart+int64(o.ByteSize)]
}

// ErrUnsupportedVersion is returned by ParseSerializedFile for any
// SerializedFile whose declared version is not 22, the only version this
// package (and the installed game) knows about.
type ErrUnsupportedVersion struct{ Version uint32 }

func (e *ErrUnsupportedVersion) Error() string {
	return fmt.Sprintf("gameassets: unsupported SerializedFile version %d (only 22 is supported)", e.Version)
}

// ErrTypeTreePresent is returned if a file carries its own type tree.
// This package has no type tree parser: Sephiria's build never enables
// one, so a file that does is a surprise worth failing loudly on rather
// than silently misreading.
var errTypeTreePresent = fmt.Errorf("gameassets: file has an embedded type tree, which this reader cannot parse")

// ParseSerializedFile parses a v22 SerializedFile far enough to enumerate
// its objects and externals: header, unity/platform/type-tree flags, the
// type table, the object table, the script-type table (skipped), and the
// externals table. Ref types and user information (which follow the
// externals table) are never read -- nothing here needs them.
func ParseSerializedFile(raw []byte) (*SerializedFile, error) {
	// The first 16 bytes (metadata_size/file_size/version/data_offset
	// placeholders) and the handful of fields re-read below for v22 are
	// always big-endian, regardless of the file's own declared
	// endianness -- a well-known SerializedFile quirk. reader.ord is not
	// yet known at this point, so read these directly.
	be := binary.BigEndian
	if len(raw) < 48 {
		return nil, fmt.Errorf("gameassets: file too small to hold a v22 header (%d bytes)", len(raw))
	}
	// Header (48 bytes, all big-endian): 4 placeholder u32s (metadata
	// size, file size, version, data offset -- superseded below), then
	// endianFlag(1) + reserved(3), then the real metadata_size(u32),
	// file_size(i64), data_offset(i64), unknown(i64).
	version := be.Uint32(raw[8:12])
	if version != 22 {
		return nil, &ErrUnsupportedVersion{Version: version}
	}
	endianFlag := raw[16]
	// raw[17:20] reserved, raw[20:24] real metadata_size, raw[24:32]
	// real file_size -- neither is needed past this point.
	dataOffset := int64(be.Uint64(raw[32:40]))
	headerEnd := int64(48)

	endian := binary.ByteOrder(binary.LittleEndian)
	if endianFlag != 0 {
		endian = binary.BigEndian
	}

	r := newReader(raw, endian)
	r.pos = headerEnd

	unityVersion, err := r.cstr()
	if err != nil {
		return nil, fmt.Errorf("gameassets: reading unity version: %w", err)
	}
	if _, err := r.i32(); err != nil { // target_platform
		return nil, fmt.Errorf("gameassets: reading target platform: %w", err)
	}
	enableTypeTree, err := r.u8()
	if err != nil {
		return nil, fmt.Errorf("gameassets: reading enableTypeTree: %w", err)
	}
	if enableTypeTree != 0 {
		return nil, errTypeTreePresent
	}

	typeCount, err := r.i32()
	if err != nil {
		return nil, fmt.Errorf("gameassets: reading type count: %w", err)
	}
	if typeCount < 0 || typeCount > 1_000_000 {
		return nil, fmt.Errorf("gameassets: implausible type count %d", typeCount)
	}
	types := make([]int32, typeCount)
	for i := range types {
		classID, err := r.i32()
		if err != nil {
			return nil, fmt.Errorf("gameassets: reading type %d class id: %w", i, err)
		}
		if _, err := r.u8(); err != nil { // is_stripped_type
			return nil, err
		}
		scriptTypeIndex, err := r.i16()
		if err != nil {
			return nil, err
		}
		_ = scriptTypeIndex
		if classID == classMonoBehaviour {
			if err := r.skip(16); err != nil { // script_id (Hash128)
				return nil, err
			}
		}
		if err := r.skip(16); err != nil { // old_type_hash (Hash128)
			return nil, err
		}
		types[i] = classID
	}

	objectCount, err := r.i32()
	if err != nil {
		return nil, fmt.Errorf("gameassets: reading object count: %w", err)
	}
	if objectCount < 0 || objectCount > 50_000_000 {
		return nil, fmt.Errorf("gameassets: implausible object count %d", objectCount)
	}
	objects := make(map[int64]Object, objectCount)
	for i := int32(0); i < objectCount; i++ {
		r.align4()
		pathID, err := r.i64()
		if err != nil {
			return nil, fmt.Errorf("gameassets: reading object %d path id: %w", i, err)
		}
		byteStart, err := r.i64()
		if err != nil {
			return nil, err
		}
		byteStart += dataOffset
		byteSize, err := r.u32()
		if err != nil {
			return nil, err
		}
		typeIndex, err := r.i32()
		if err != nil {
			return nil, err
		}
		if typeIndex < 0 || int(typeIndex) >= len(types) {
			return nil, fmt.Errorf("gameassets: object %d has out-of-range type index %d", i, typeIndex)
		}
		if byteStart < 0 || byteStart+int64(byteSize) > int64(len(raw)) {
			return nil, fmt.Errorf("gameassets: object %d body [%d,%d) is outside the file", i, byteStart, byteStart+int64(byteSize))
		}
		objects[pathID] = Object{PathID: pathID, ByteStart: byteStart, ByteSize: byteSize, ClassID: types[typeIndex]}
	}

	scriptCount, err := r.i32()
	if err != nil {
		return nil, fmt.Errorf("gameassets: reading script type count: %w", err)
	}
	if scriptCount < 0 || scriptCount > 1_000_000 {
		return nil, fmt.Errorf("gameassets: implausible script type count %d", scriptCount)
	}
	for i := int32(0); i < scriptCount; i++ {
		if _, err := r.i32(); err != nil { // local_serialized_file_index
			return nil, err
		}
		r.align4()
		if _, err := r.i64(); err != nil { // local_identifier_in_file
			return nil, err
		}
	}

	externalsCount, err := r.i32()
	if err != nil {
		return nil, fmt.Errorf("gameassets: reading externals count: %w", err)
	}
	if externalsCount < 0 || externalsCount > 100_000 {
		return nil, fmt.Errorf("gameassets: implausible externals count %d", externalsCount)
	}
	externals := make([]string, externalsCount)
	for i := int32(0); i < externalsCount; i++ {
		if _, err := r.cstr(); err != nil { // temp_empty
			return nil, err
		}
		if err := r.skip(16); err != nil { // guid
			return nil, err
		}
		if _, err := r.i32(); err != nil { // type
			return nil, err
		}
		p, err := r.cstr() // path
		if err != nil {
			return nil, err
		}
		externals[i] = externalBaseName(p)
	}
	// Ref types and user information follow; nothing here needs them, so
	// parsing stops.

	return &SerializedFile{Endian: endian, UnityVersion: unityVersion, Objects: objects, Externals: externals, data: raw}, nil
}

// externalBaseName reduces an external file entry's path (which may be
// Windows- or POSIX-separated, absolute or archive-relative) to its
// final component, the form every candidate file is looked up by.
func externalBaseName(p string) string {
	p = strings.ReplaceAll(p, "\\", "/")
	return path.Base(p)
}
