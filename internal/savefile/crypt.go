// Package savefile implements the Sephiria save file container format:
// base64(AES-128-CBC(pkcs7(utf8(xml)))) with a fixed all-zero IV.
//
// This file (crypt.go) is the crypto layer only. It knows nothing about the
// XML document schema -- see parse.go/render.go for that.
package savefile

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"errors"
	"fmt"
)

// blockSize is the AES block size in bytes. AES-128-CBC always uses 16-byte
// blocks regardless of key length.
const blockSize = aes.BlockSize // 16

// defaultKeyString is the fixed 16-ASCII-byte AES-128 key used for every
// Sephiria save file.
const defaultKeyString = "Sephiria7K9xR2tL"

// Sentinel errors for crypt failures. Wrap with fmt.Errorf("...: %w", Err...)
// so callers can use errors.Is.
var (
	// ErrEmptyInput is returned when the input to Decrypt or Encrypt is empty.
	ErrEmptyInput = errors.New("savefile: empty input")

	// ErrInvalidLength is returned when decoded ciphertext length is not a
	// positive multiple of the AES block size (16 bytes).
	ErrInvalidLength = errors.New("savefile: decoded ciphertext length is not a multiple of the block size")

	// ErrInvalidPadding is returned when PKCS#7 padding fails to validate.
	ErrInvalidPadding = errors.New("savefile: invalid PKCS#7 padding")

	// ErrInvalidKeyLength is returned when the supplied key is not exactly
	// 16 bytes (AES-128).
	ErrInvalidKeyLength = errors.New("savefile: key must be 16 bytes for AES-128")
)

// DefaultKey returns the 16 ASCII-byte AES-128 key used for every Sephiria
// save file: "Sephiria7K9xR2tL". A fresh copy is returned each call so
// callers cannot mutate a shared backing array.
func DefaultKey() []byte {
	return []byte(defaultKeyString)
}

// zeroIV is the fixed 16-zero-byte IV used for every save file. It is never
// random and never prepended to the ciphertext.
var zeroIV = make([]byte, blockSize)

// Decrypt reverses the Sephiria save container: base64 decode, AES-128-CBC
// decrypt with a fixed all-zero IV, then validate and strip PKCS#7 padding.
//
// ciphertext is the raw file bytes (base64 text, tolerant of surrounding
// whitespace). key must be exactly 16 bytes.
func Decrypt(ciphertext []byte, key []byte) ([]byte, error) {
	if len(ciphertext) == 0 {
		return nil, ErrEmptyInput
	}
	if len(key) != blockSize {
		return nil, fmt.Errorf("%w: got %d bytes", ErrInvalidKeyLength, len(key))
	}

	trimmed := bytes.TrimSpace(ciphertext)
	if len(trimmed) == 0 {
		return nil, ErrEmptyInput
	}

	raw, err := base64.StdEncoding.DecodeString(string(trimmed))
	if err != nil {
		return nil, fmt.Errorf("savefile: base64 decode: %w", err)
	}
	if len(raw) == 0 {
		return nil, ErrEmptyInput
	}
	if len(raw)%blockSize != 0 {
		return nil, fmt.Errorf("%w: decoded length %d", ErrInvalidLength, len(raw))
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		// key length is already validated above, but keep this defensive.
		return nil, fmt.Errorf("savefile: creating AES cipher: %w", err)
	}

	plain := make([]byte, len(raw))
	mode := cipher.NewCBCDecrypter(block, zeroIV)
	mode.CryptBlocks(plain, raw)

	return stripPKCS7(plain)
}

// Encrypt applies the Sephiria save container to plaintext: PKCS#7 pad,
// AES-128-CBC encrypt with a fixed all-zero IV, then base64 encode with the
// standard alphabet and no line breaks.
//
// key must be exactly 16 bytes.
func Encrypt(plaintext []byte, key []byte) ([]byte, error) {
	if len(plaintext) == 0 {
		return nil, ErrEmptyInput
	}
	if len(key) != blockSize {
		return nil, fmt.Errorf("%w: got %d bytes", ErrInvalidKeyLength, len(key))
	}

	padded := addPKCS7(plaintext, blockSize)

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("savefile: creating AES cipher: %w", err)
	}

	cipherBytes := make([]byte, len(padded))
	mode := cipher.NewCBCEncrypter(block, zeroIV)
	mode.CryptBlocks(cipherBytes, padded)

	encoded := base64.StdEncoding.EncodeToString(cipherBytes)
	return []byte(encoded), nil
}

// addPKCS7 pads data to a multiple of size using PKCS#7. If data is already
// block-aligned, a full block of padding is added (per the save format notes:
// "padding = PKCS#7, always present (a full 16-byte block when already
// aligned)").
func addPKCS7(data []byte, size int) []byte {
	padLen := size - (len(data) % size)
	if padLen == 0 {
		padLen = size
	}
	padded := make([]byte, len(data)+padLen)
	copy(padded, data)
	for i := len(data); i < len(padded); i++ {
		padded[i] = byte(padLen)
	}
	return padded
}

// stripPKCS7 validates and removes PKCS#7 padding from data. Every padding
// byte is checked; a padding length of 0 or greater than the block size is
// rejected.
func stripPKCS7(data []byte) ([]byte, error) {
	if len(data) == 0 || len(data)%blockSize != 0 {
		return nil, fmt.Errorf("%w: length %d", ErrInvalidPadding, len(data))
	}

	padLen := int(data[len(data)-1])
	if padLen == 0 || padLen > blockSize {
		return nil, fmt.Errorf("%w: pad length %d", ErrInvalidPadding, padLen)
	}
	if padLen > len(data) {
		return nil, fmt.Errorf("%w: pad length %d exceeds data length %d", ErrInvalidPadding, padLen, len(data))
	}

	start := len(data) - padLen
	for i := start; i < len(data); i++ {
		if data[i] != byte(padLen) {
			return nil, fmt.Errorf("%w: byte at offset %d is %#02x, want %#02x", ErrInvalidPadding, i, data[i], byte(padLen))
		}
	}

	return data[:start], nil
}
