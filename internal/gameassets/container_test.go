package gameassets

import (
	"bytes"
	"encoding/binary"
	"errors"
	"testing"
)

// testObj is one object to place in a synthetic v22 file (see buildV22).
type testObj struct {
	pathID  int64
	classID int32
	data    []byte
}

// buildV22 assembles a minimal but structurally valid little-endian v22
// SerializedFile: a type table covering the given objects' classes, the
// object table, an empty script-type table, and the externals table.
// Ref types and user information are omitted, since ParseSerializedFile
// never reads them.
func buildV22(t *testing.T, objs []testObj, externals []string) []byte {
	t.Helper()

	var classIDs []int32
	classIndex := map[int32]int{}
	for _, o := range objs {
		if _, ok := classIndex[o.classID]; !ok {
			classIndex[o.classID] = len(classIDs)
			classIDs = append(classIDs, o.classID)
		}
	}

	var meta bytes.Buffer
	writeCStr(&meta, "6000.3.21f1")
	appendI32(&meta, 19) // target_platform
	meta.WriteByte(0)    // enableTypeTree = false

	appendI32(&meta, int32(len(classIDs)))
	for _, cid := range classIDs {
		appendI32(&meta, cid)
		meta.WriteByte(0)              // is_stripped_type
		meta.Write([]byte{0xff, 0xff}) // script_type_index = -1 (LE int16)
		if cid == classMonoBehaviour {
			meta.Write(make([]byte, 16)) // script_id
		}
		meta.Write(make([]byte, 16)) // old_type_hash
	}

	var data bytes.Buffer
	type placed struct {
		pathID  int64
		start   int64
		size    uint32
		typeIdx int32
	}
	var placedObjs []placed
	for _, o := range objs {
		pad := (4 - data.Len()%4) % 4
		data.Write(make([]byte, pad))
		start := int64(data.Len())
		data.Write(o.data)
		placedObjs = append(placedObjs, placed{o.pathID, start, uint32(len(o.data)), int32(classIndex[o.classID])})
	}

	appendI32(&meta, int32(len(placedObjs)))
	for _, p := range placedObjs {
		pad := (4 - meta.Len()%4) % 4
		meta.Write(make([]byte, pad))
		appendI64(&meta, p.pathID)
		appendI64(&meta, p.start)
		var sz [4]byte
		binary.LittleEndian.PutUint32(sz[:], p.size)
		meta.Write(sz[:])
		appendI32(&meta, p.typeIdx)
	}

	appendI32(&meta, 0) // script type count

	appendI32(&meta, int32(len(externals)))
	for _, p := range externals {
		writeCStr(&meta, "")
		meta.Write(make([]byte, 16)) // guid
		appendI32(&meta, 0)          // type
		writeCStr(&meta, p)
	}

	headerSize := int64(48)
	dataOffset := headerSize + int64(meta.Len())
	dataOffset += (16 - dataOffset%16) % 16
	fileSize := dataOffset + int64(data.Len())

	var out bytes.Buffer
	be := binary.BigEndian
	var u32 [4]byte
	out.Write(u32[:]) // metadata_size placeholder
	out.Write(u32[:]) // file_size placeholder
	be.PutUint32(u32[:], 22)
	out.Write(u32[:]) // version
	var zero4 [4]byte
	out.Write(zero4[:]) // data_offset placeholder
	out.WriteByte(0)    // endianFlag: 0 = little
	out.Write([]byte{0, 0, 0})
	be.PutUint32(u32[:], uint32(meta.Len()))
	out.Write(u32[:])
	var u64 [8]byte
	be.PutUint64(u64[:], uint64(fileSize))
	out.Write(u64[:])
	be.PutUint64(u64[:], uint64(dataOffset))
	out.Write(u64[:])
	be.PutUint64(u64[:], 0)
	out.Write(u64[:]) // unknown

	out.Write(meta.Bytes())
	for int64(out.Len()) < dataOffset {
		out.WriteByte(0)
	}
	out.Write(data.Bytes())
	return out.Bytes()
}

func writeCStr(buf *bytes.Buffer, s string) {
	buf.WriteString(s)
	buf.WriteByte(0)
}

func TestParseSerializedFileRoundTrip(t *testing.T) {
	raw := buildV22(t, []testObj{
		{pathID: 100, classID: classMonoBehaviour, data: []byte("hello-mono")},
		{pathID: 200, classID: classSprite, data: []byte("sprite-body-longer")},
		{pathID: 300, classID: classTexture2D, data: bytes.Repeat([]byte{0xAB}, 37)},
	}, []string{`archive:/CAB-1234/sharedassets0.assets`, `sharedassets1.assets`})

	sf, err := ParseSerializedFile(raw)
	if err != nil {
		t.Fatalf("ParseSerializedFile: %v", err)
	}
	if len(sf.Objects) != 3 {
		t.Fatalf("len(Objects) = %d, want 3", len(sf.Objects))
	}
	mono, ok := sf.Objects[100]
	if !ok || mono.ClassID != classMonoBehaviour {
		t.Fatalf("object 100 = %+v, ok=%v", mono, ok)
	}
	if got := string(sf.ObjectData(mono)); got != "hello-mono" {
		t.Errorf("ObjectData(100) = %q, want %q", got, "hello-mono")
	}
	sprite, ok := sf.Objects[200]
	if !ok || sprite.ClassID != classSprite {
		t.Fatalf("object 200 = %+v, ok=%v", sprite, ok)
	}
	if got := string(sf.ObjectData(sprite)); got != "sprite-body-longer" {
		t.Errorf("ObjectData(200) = %q", got)
	}
	tex, ok := sf.Objects[300]
	if !ok || tex.ClassID != classTexture2D || tex.ByteSize != 37 {
		t.Fatalf("object 300 = %+v, ok=%v", tex, ok)
	}

	if len(sf.Externals) != 2 {
		t.Fatalf("len(Externals) = %d, want 2", len(sf.Externals))
	}
	if sf.Externals[0] != "sharedassets0.assets" {
		t.Errorf("Externals[0] = %q, want basename sharedassets0.assets", sf.Externals[0])
	}
	if sf.Externals[1] != "sharedassets1.assets" {
		t.Errorf("Externals[1] = %q", sf.Externals[1])
	}
	if sf.Endian != binary.LittleEndian {
		t.Errorf("Endian = %v, want LittleEndian", sf.Endian)
	}
}

func TestParseSerializedFileRejectsWrongVersion(t *testing.T) {
	raw := buildV22(t, nil, nil)
	// Patch the version field (big-endian u32 at offset 8) to something
	// other than 22.
	binary.BigEndian.PutUint32(raw[8:12], 21)
	_, err := ParseSerializedFile(raw)
	if err == nil {
		t.Fatal("expected an error for version 21")
	}
	var verErr *ErrUnsupportedVersion
	if !errors.As(err, &verErr) {
		t.Fatalf("error = %v, want *ErrUnsupportedVersion", err)
	}
	if verErr.Version != 21 {
		t.Errorf("Version = %d, want 21", verErr.Version)
	}
}

func TestParseSerializedFileRejectsTypeTree(t *testing.T) {
	raw := buildV22(t, []testObj{{pathID: 1, classID: classMonoBehaviour, data: []byte("x")}}, nil)
	// The enableTypeTree byte sits right after unity_version(cstr) +
	// target_platform(i32), i.e. at headerEnd(48) + len("6000.3.21f1\0") + 4.
	off := 48 + len("6000.3.21f1") + 1 + 4
	if raw[off] != 0 {
		t.Fatalf("test setup bug: expected enableTypeTree byte at %d to be 0, got %d", off, raw[off])
	}
	raw[off] = 1
	_, err := ParseSerializedFile(raw)
	if err == nil {
		t.Fatal("expected an error when enableTypeTree is set")
	}
}
