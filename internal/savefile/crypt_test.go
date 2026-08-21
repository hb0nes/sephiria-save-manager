package savefile

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// firstDiffOffset returns the index of the first byte at which a and b
// differ, or -1 if they are identical. If one is a prefix of the other, the
// offset of the shorter slice's length is returned.
func firstDiffOffset(a, b []byte) int {
	n := len(a)
	if len(b) < n {
		n = len(b)
	}
	for i := 0; i < n; i++ {
		if a[i] != b[i] {
			return i
		}
	}
	if len(a) != len(b) {
		return n
	}
	return -1
}

func mustReadFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("reading %s: %v", path, err)
	}
	return data
}

// TestRoundTripAllFixtures asserts Encrypt(Decrypt(f), key) == f byte-for-byte
// for every real .sav fixture. This is the AT-1 property for the crypto
// layer: everything downstream (the document round-trip in
// document_test.go) depends on this holding exactly.
func TestRoundTripAllFixtures(t *testing.T) {
	fixtures, err := filepath.Glob(filepath.Join("testdata", "*.sav"))
	if err != nil {
		t.Fatalf("globbing testdata: %v", err)
	}
	if len(fixtures) != 6 {
		t.Fatalf("expected 6 .sav fixtures in testdata/, found %d: %v", len(fixtures), fixtures)
	}

	key := DefaultKey()

	for _, path := range fixtures {
		path := path
		t.Run(filepath.Base(path), func(t *testing.T) {
			original := mustReadFile(t, path)

			plaintext, err := Decrypt(original, key)
			if err != nil {
				t.Fatalf("Decrypt: %v", err)
			}

			roundTripped, err := Encrypt(plaintext, key)
			if err != nil {
				t.Fatalf("Encrypt: %v", err)
			}

			if !bytes.Equal(roundTripped, original) {
				offset := firstDiffOffset(roundTripped, original)
				t.Fatalf("round-trip mismatch at offset %d (original len=%d, round-tripped len=%d)",
					offset, len(original), len(roundTripped))
			}
		})
	}
}

// TestDecryptRunTownStubMatchesGolden checks the decrypted plaintext of the
// smallest fixture against its golden decrypted copy, byte-for-byte.
func TestDecryptRunTownStubMatchesGolden(t *testing.T) {
	ciphertext := mustReadFile(t, filepath.Join("testdata", "run_town_stub.sav"))
	golden := mustReadFile(t, filepath.Join("testdata", "run_town_stub.plaintext.xml"))

	plaintext, err := Decrypt(ciphertext, DefaultKey())
	if err != nil {
		t.Fatalf("Decrypt: %v", err)
	}

	if !bytes.Equal(plaintext, golden) {
		offset := firstDiffOffset(plaintext, golden)
		t.Fatalf("decrypted plaintext mismatch at offset %d (golden len=%d, got len=%d)",
			offset, len(golden), len(plaintext))
	}
}

// TestDefaultKey checks the documented key bytes and that callers cannot
// mutate a shared backing array through the returned slice.
func TestDefaultKey(t *testing.T) {
	key := DefaultKey()
	if len(key) != 16 {
		t.Fatalf("DefaultKey() length = %d, want 16", len(key))
	}
	if string(key) != "Sephiria7K9xR2tL" {
		t.Fatalf("DefaultKey() = %q, want %q", key, "Sephiria7K9xR2tL")
	}

	key[0] = 'X'
	again := DefaultKey()
	if string(again) != "Sephiria7K9xR2tL" {
		t.Fatalf("DefaultKey() returned a shared/mutable backing array; got %q after mutating a previous copy", again)
	}
}

// TestDecryptErrors is table-driven over the required failure modes.
func TestDecryptErrors(t *testing.T) {
	// A valid one-block plaintext, encrypted normally, to derive well-formed
	// inputs that we then deliberately break.
	validPlaintext := []byte("0123456789abcdef") // 16 bytes
	validCiphertext, err := Encrypt(validPlaintext, DefaultKey())
	if err != nil {
		t.Fatalf("setup Encrypt: %v", err)
	}

	validRaw, err := base64.StdEncoding.DecodeString(string(validCiphertext))
	if err != nil {
		t.Fatalf("setup base64 decode: %v", err)
	}
	if len(validRaw)%blockSize != 0 || len(validRaw) == 0 {
		t.Fatalf("setup: validRaw length %d is not a positive multiple of %d", len(validRaw), blockSize)
	}

	// Truncated ciphertext: drop one byte so the decoded length is no
	// longer a multiple of the block size.
	truncatedRaw := validRaw[:len(validRaw)-1]
	truncated := []byte(base64.StdEncoding.EncodeToString(truncatedRaw))

	// Corrupt padding: build a two-block plaintext whose second block is
	// NOT valid PKCS#7 (claims pad length 4, but one of those 4 bytes is
	// wrong), then encrypt it directly (bypassing our own Encrypt, which
	// would never produce invalid padding). AES-CBC decryption is exact, so
	// Decrypt will recover this exact plaintext and stripPKCS7 must reject
	// it deterministically - no reliance on ciphertext-corruption avalanche
	// effects.
	badPlaintext := make([]byte, 2*blockSize)
	copy(badPlaintext[:blockSize], []byte("AAAAAAAAAAAAAAAA"))
	for i := blockSize; i < 2*blockSize; i++ {
		badPlaintext[i] = 4 // claims 4 bytes of padding
	}
	badPlaintext[2*blockSize-2] = 9 // corrupt one of those 4 bytes

	block, err := aes.NewCipher(DefaultKey())
	if err != nil {
		t.Fatalf("setup aes.NewCipher: %v", err)
	}
	badRaw := make([]byte, len(badPlaintext))
	cipher.NewCBCEncrypter(block, zeroIV).CryptBlocks(badRaw, badPlaintext)
	corruptPadding := []byte(base64.StdEncoding.EncodeToString(badRaw))

	tests := []struct {
		name       string
		ciphertext []byte
		key        []byte
		wantErr    error // nil means "any non-nil error is acceptable"
	}{
		{
			name:       "empty input",
			ciphertext: []byte{},
			key:        DefaultKey(),
			wantErr:    ErrEmptyInput,
		},
		{
			name:       "whitespace-only input",
			ciphertext: []byte("   \r\n\t  "),
			key:        DefaultKey(),
			wantErr:    ErrEmptyInput,
		},
		{
			name:       "non-base64 input",
			ciphertext: []byte("!!! this is not valid base64 !!!"),
			key:        DefaultKey(),
			wantErr:    nil,
		},
		{
			name:       "truncated ciphertext (not a multiple of 16)",
			ciphertext: truncated,
			key:        DefaultKey(),
			wantErr:    ErrInvalidLength,
		},
		{
			name:       "corrupt PKCS#7 padding",
			ciphertext: corruptPadding,
			key:        DefaultKey(),
			wantErr:    ErrInvalidPadding,
		},
		{
			name:       "15-byte key",
			ciphertext: validCiphertext,
			key:        DefaultKey()[:15],
			wantErr:    ErrInvalidKeyLength,
		},
	}

	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			_, err := Decrypt(tc.ciphertext, tc.key)
			if err == nil {
				t.Fatalf("Decrypt(%s): expected an error, got nil", tc.name)
			}
			if tc.wantErr != nil && !errors.Is(err, tc.wantErr) {
				t.Fatalf("Decrypt(%s): error = %v, want errors.Is match for %v", tc.name, err, tc.wantErr)
			}
		})
	}
}

// TestEncryptErrors covers Encrypt's own input validation (empty plaintext,
// wrong key length) independent of Decrypt.
func TestEncryptErrors(t *testing.T) {
	tests := []struct {
		name      string
		plaintext []byte
		key       []byte
		wantErr   error
	}{
		{
			name:      "empty input",
			plaintext: []byte{},
			key:       DefaultKey(),
			wantErr:   ErrEmptyInput,
		},
		{
			name:      "15-byte key",
			plaintext: []byte("some plaintext"),
			key:       DefaultKey()[:15],
			wantErr:   ErrInvalidKeyLength,
		},
	}

	for _, tc := range tests {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			_, err := Encrypt(tc.plaintext, tc.key)
			if err == nil {
				t.Fatalf("Encrypt(%s): expected an error, got nil", tc.name)
			}
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("Encrypt(%s): error = %v, want errors.Is match for %v", tc.name, err, tc.wantErr)
			}
		})
	}
}

// TestDecryptToleratesSurroundingWhitespace proves reads tolerate whitespace
// around the base64 payload / task instructions.
func TestDecryptToleratesSurroundingWhitespace(t *testing.T) {
	original := mustReadFile(t, filepath.Join("testdata", "run_town_stub.sav"))

	wrapped := append([]byte("  \r\n\t"), original...)
	wrapped = append(wrapped, []byte("\n \t ")...)

	want, err := Decrypt(original, DefaultKey())
	if err != nil {
		t.Fatalf("Decrypt(original): %v", err)
	}
	got, err := Decrypt(wrapped, DefaultKey())
	if err != nil {
		t.Fatalf("Decrypt(wrapped): %v", err)
	}

	if !bytes.Equal(got, want) {
		offset := firstDiffOffset(got, want)
		t.Fatalf("whitespace-wrapped decrypt mismatch at offset %d", offset)
	}
}

// TestEncryptPadsEvenWhenBlockAligned proves a full 16-byte padding block is
// appended even when the plaintext is already a multiple of the block size,
// per the save format notes ("padding = PKCS#7, always present (a full 16-byte
// block when already aligned)").
func TestEncryptPadsEvenWhenBlockAligned(t *testing.T) {
	plaintext := bytes.Repeat([]byte("X"), blockSize) // exactly 16 bytes
	if len(plaintext) != 16 {
		t.Fatalf("setup: plaintext length = %d, want 16", len(plaintext))
	}

	ciphertext, err := Encrypt(plaintext, DefaultKey())
	if err != nil {
		t.Fatalf("Encrypt: %v", err)
	}

	raw, err := base64.StdEncoding.DecodeString(string(ciphertext))
	if err != nil {
		t.Fatalf("base64 decode of Encrypt output: %v", err)
	}
	if len(raw) != 32 {
		t.Fatalf("decoded ciphertext length = %d, want 32 (16 data + 16 full padding block)", len(raw))
	}

	// And it must still round-trip cleanly back to the original plaintext.
	decrypted, err := Decrypt(ciphertext, DefaultKey())
	if err != nil {
		t.Fatalf("Decrypt: %v", err)
	}
	if !bytes.Equal(decrypted, plaintext) {
		t.Fatalf("round-trip mismatch: got %q, want %q", decrypted, plaintext)
	}
}
