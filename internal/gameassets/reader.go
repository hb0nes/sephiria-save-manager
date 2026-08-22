package gameassets

import (
	"encoding/binary"
	"fmt"
	"math"
)

// byteReader is a small forward-only cursor over a byte slice, with the
// two string encodings a v22 SerializedFile mixes: null-terminated (the
// container's own metadata: version strings, external paths) and
// length-prefixed-then-4-byte-aligned (every string inside an object's
// serialized body). ord is set once the file's declared endianness is
// known; header fields before that point are always big-endian and are
// read directly with encoding/binary instead.
type byteReader struct {
	data []byte
	pos  int64
	ord  binary.ByteOrder
}

func newReader(data []byte, ord binary.ByteOrder) *byteReader {
	return &byteReader{data: data, ord: ord}
}

func (r *byteReader) require(n int64) error {
	if r.pos < 0 || n < 0 || r.pos+n > int64(len(r.data)) {
		return fmt.Errorf("gameassets: read past end of buffer (pos=%d, want=%d, len=%d)", r.pos, n, len(r.data))
	}
	return nil
}

func (r *byteReader) align4() {
	r.pos += (4 - r.pos%4) % 4
}

func (r *byteReader) skip(n int64) error {
	if err := r.require(n); err != nil {
		return err
	}
	r.pos += n
	return nil
}

func (r *byteReader) bytes(n int) ([]byte, error) {
	if err := r.require(int64(n)); err != nil {
		return nil, err
	}
	b := r.data[r.pos : r.pos+int64(n)]
	r.pos += int64(n)
	return b, nil
}

func (r *byteReader) u8() (byte, error) {
	if err := r.require(1); err != nil {
		return 0, err
	}
	b := r.data[r.pos]
	r.pos++
	return b, nil
}

func (r *byteReader) i16() (int16, error) {
	if err := r.require(2); err != nil {
		return 0, err
	}
	v := int16(r.ord.Uint16(r.data[r.pos:]))
	r.pos += 2
	return v, nil
}

func (r *byteReader) i32() (int32, error) {
	if err := r.require(4); err != nil {
		return 0, err
	}
	v := int32(r.ord.Uint32(r.data[r.pos:]))
	r.pos += 4
	return v, nil
}

func (r *byteReader) u32() (uint32, error) {
	if err := r.require(4); err != nil {
		return 0, err
	}
	v := r.ord.Uint32(r.data[r.pos:])
	r.pos += 4
	return v, nil
}

func (r *byteReader) i64() (int64, error) {
	if err := r.require(8); err != nil {
		return 0, err
	}
	v := int64(r.ord.Uint64(r.data[r.pos:]))
	r.pos += 8
	return v, nil
}

func (r *byteReader) u64() (uint64, error) {
	if err := r.require(8); err != nil {
		return 0, err
	}
	v := r.ord.Uint64(r.data[r.pos:])
	r.pos += 8
	return v, nil
}

func (r *byteReader) f32() (float32, error) {
	v, err := r.u32()
	if err != nil {
		return 0, err
	}
	return math.Float32frombits(v), nil
}

// cstr reads a null-terminated string (container metadata encoding: no
// length prefix, no alignment).
func (r *byteReader) cstr() (string, error) {
	start := r.pos
	for {
		if err := r.require(1); err != nil {
			return "", fmt.Errorf("gameassets: unterminated string at %d: %w", start, err)
		}
		if r.data[r.pos] == 0 {
			s := string(r.data[start:r.pos])
			r.pos++
			return s, nil
		}
		r.pos++
	}
}

// alignedString reads an object body string: a little/big-endian (per
// ord) int32 length, that many UTF-8 bytes, then padding to the next
// 4-byte boundary. maxLen guards against a misaligned read producing a
// huge bogus length.
func (r *byteReader) alignedString(maxLen int32) (string, error) {
	n, err := r.i32()
	if err != nil {
		return "", err
	}
	if n < 0 || n > maxLen {
		return "", fmt.Errorf("gameassets: implausible string length %d", n)
	}
	b, err := r.bytes(int(n))
	if err != nil {
		return "", err
	}
	s := string(b)
	r.align4()
	return s, nil
}
