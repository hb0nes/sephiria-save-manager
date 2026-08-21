// Command genicon synthesises SephiriaSaveManager's application icon and
// writes it as a valid multi-size Windows .ico file. There is no image
// tooling available in this environment (no ImageMagick, no GIMP, no
// online converter), so the glyph is drawn programmatically -- flat
// rounded-square background plus a two-colour floppy-disk silhouette --
// and the .ico container (ICONDIR / ICONDIRENTRY / BITMAPINFOHEADER, one
// 32-bit BGRA DIB per size) is assembled by hand, byte for byte, per the
// documented ICO format. See the build spec's Phase J section.
//
// Usage:
//
//	go run ./tools/genicon -o SephiriaSaveManager.ico
//
// Run once; the output is committed. Re-run and re-commit only if the
// glyph itself changes.
package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
)

// accent is the flat background / shutter-band colour (a strong, dark
// "checkpoint" blue). body is the floppy-disk silhouette colour. Two flat
// colours, deliberately: legible at 16px means no gradients, no
// anti-aliasing, no fine detail that mushes at small sizes.
var accent = color.NRGBA{R: 0x2E, G: 0x4A, B: 0x8A, A: 0xFF}
var body = color.NRGBA{R: 0xF5, G: 0xF3, B: 0xEE, A: 0xFF}

// sizes are the icon dimensions Windows expects: 16 for list views and
// the title bar, 32 for the desktop/taskbar at 100% DPI, 48 for large
// icon views, 256 for Explorer's extra-large view and jump lists (and the
// size Windows scales down from at fractional DPI).
var sizes = []int{16, 32, 48, 256}

func main() {
	out := flag.String("o", "SephiriaSaveManager.ico", "output .ico path")
	flag.Parse()

	data := buildICO()
	if err := os.WriteFile(*out, data, 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "genicon: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("wrote %s (%d bytes, sizes %v)\n", *out, len(data), sizes)
}

// drawGlyph renders the icon glyph at size n x n: a rounded-square accent
// background behind a white floppy-disk silhouette (a square with its
// top-right corner cut at 45 degrees, plus a horizontal "shutter" band
// near the top) -- a simple, high-contrast save/checkpoint mark.
func drawGlyph(n int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, n, n))
	fn := float64(n)

	r := fn * 0.16
	if r < 1.5 {
		r = 1.5
	}
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			fx, fy := float64(x)+0.5, float64(y)+0.5
			if insideRoundedSquare(fx, fy, fn, r) {
				img.SetNRGBA(x, y, accent)
			}
		}
	}

	m := fn * 0.12
	w := fn - 2*m
	c := w * 0.42 // corner-cut size

	inFloppy := func(fx, fy float64) bool {
		if fx < 0 || fy < 0 || fx > w || fy > w {
			return false
		}
		return !(fx-fy > w-c) // corner cut away
	}

	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			fx, fy := float64(x)+0.5-m, float64(y)+0.5-m
			if inFloppy(fx, fy) {
				img.SetNRGBA(x, y, body)
			}
		}
	}

	bandTop, bandBottom := w*0.14, w*0.46
	bandLeft, bandRight := w*0.14, w*0.90
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			fx, fy := float64(x)+0.5-m, float64(y)+0.5-m
			if !inFloppy(fx, fy) {
				continue
			}
			if fx >= bandLeft && fx <= bandRight && fy >= bandTop && fy <= bandBottom {
				img.SetNRGBA(x, y, accent)
			}
		}
	}

	return img
}

// insideRoundedSquare reports whether point (x,y) lies inside an n x n
// square with corner radius r (a rounded rect via the standard
// "clamp to core, else distance-to-corner-centre" test).
func insideRoundedSquare(x, y, n, r float64) bool {
	if x >= r && x <= n-r {
		return y >= 0 && y <= n
	}
	if y >= r && y <= n-r {
		return x >= 0 && x <= n
	}
	var cx, cy float64
	if x < r {
		cx = r
	} else {
		cx = n - r
	}
	if y < r {
		cy = r
	} else {
		cy = n - r
	}
	dx, dy := x-cx, y-cy
	return dx*dx+dy*dy <= r*r
}

// buildICO renders every size in sizes and assembles them into a
// complete, valid .ico file: an ICONDIR header, one ICONDIRENTRY per
// size, then each image's payload, in that order. 16/32/48px images are
// stored as a 40-byte BITMAPINFOHEADER + 32-bit BGRA colour data + 1bpp
// AND mask (the classic raw ICO format). The 256px image is stored as a
// plain embedded PNG instead: real-world testing here (loading the
// generated file back via System.Drawing.Icon) showed a raw
// BITMAPINFOHEADER-based 256x256 entry silently fails to resolve at its
// true size -- Windows' own icon guidance is explicit that 256px images
// must be PNG-compressed (icon readers since Vista special-case this: an
// image payload starting with the PNG signature is decoded as PNG,
// bypassing BITMAPINFOHEADER entirely), so this is not a stylistic
// choice. This is written directly against the ICO format (no
// image/x/ico-style library exists in the stdlib)'s
// Phase J instruction to synthesise the file format by hand.
func buildICO() []byte {
	type rendered struct {
		size int
		dib  []byte // BITMAPINFOHEADER+DIB (small sizes) or a raw PNG (256px)
	}

	var images []rendered
	for _, s := range sizes {
		img := drawGlyph(s)
		var payload []byte
		if s >= 256 {
			payload = encodePNG(img)
		} else {
			payload = encodeDIB(img)
		}
		images = append(images, rendered{size: s, dib: payload})
	}

	var buf bytes.Buffer

	// ICONDIR
	binary.Write(&buf, binary.LittleEndian, uint16(0)) // reserved
	binary.Write(&buf, binary.LittleEndian, uint16(1)) // type = icon
	binary.Write(&buf, binary.LittleEndian, uint16(len(images)))

	headerSize := 6 + 16*len(images)
	offset := uint32(headerSize)

	// ICONDIRENTRY array
	for _, im := range images {
		dim := byte(im.size)
		if im.size >= 256 {
			dim = 0
		}
		buf.WriteByte(dim)
		buf.WriteByte(dim)
		buf.WriteByte(0)                                    // colorCount: N/A at >=8bpp
		buf.WriteByte(0)                                    // reserved
		binary.Write(&buf, binary.LittleEndian, uint16(1))  // planes
		binary.Write(&buf, binary.LittleEndian, uint16(32)) // bitCount
		binary.Write(&buf, binary.LittleEndian, uint32(len(im.dib)))
		binary.Write(&buf, binary.LittleEndian, offset)
		offset += uint32(len(im.dib))
	}

	// Image data, same order as the directory entries.
	for _, im := range images {
		buf.Write(im.dib)
	}

	return buf.Bytes()
}

// encodePNG renders img as a plain PNG (RGBA, so still 32 bits/pixel --
// PNG has no separate BGRA order, but the decoded pixel format is
// equivalent). Used only for the 256px entry; see buildICO's doc comment.
func encodePNG(img *image.NRGBA) []byte {
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		panic(err) // encoding an in-memory NRGBA cannot fail
	}
	return buf.Bytes()
}

// encodeDIB renders one icon image's payload: a 40-byte BITMAPINFOHEADER
// followed by bottom-up 32-bit BGRA colour data and a bottom-up 1bpp AND
// mask (row-padded to a 4-byte boundary), exactly what an ICONDIRENTRY's
// dwImageOffset must point to for a modern (Vista+) 32bpp icon image.
func encodeDIB(img *image.NRGBA) []byte {
	size := img.Bounds().Dx() // square images only

	var buf bytes.Buffer

	// BITMAPINFOHEADER. biHeight is doubled per the ICO convention (XOR
	// height + AND height combined), even though only the XOR half is
	// actually present at biBitCount=32 -- readers expect this.
	binary.Write(&buf, binary.LittleEndian, uint32(40))          // biSize
	binary.Write(&buf, binary.LittleEndian, int32(size))         // biWidth
	binary.Write(&buf, binary.LittleEndian, int32(size*2))       // biHeight
	binary.Write(&buf, binary.LittleEndian, uint16(1))           // biPlanes
	binary.Write(&buf, binary.LittleEndian, uint16(32))          // biBitCount
	binary.Write(&buf, binary.LittleEndian, uint32(0))           // biCompression = BI_RGB
	binary.Write(&buf, binary.LittleEndian, uint32(size*size*4)) // biSizeImage (XOR data size)
	binary.Write(&buf, binary.LittleEndian, int32(0))            // biXPelsPerMeter
	binary.Write(&buf, binary.LittleEndian, int32(0))            // biYPelsPerMeter
	binary.Write(&buf, binary.LittleEndian, uint32(0))           // biClrUsed
	binary.Write(&buf, binary.LittleEndian, uint32(0))           // biClrImportant

	// XOR colour data: bottom-up rows, 4 bytes/pixel (B, G, R, A). Width*4
	// is always a multiple of 4, so no row padding is needed here.
	for y := size - 1; y >= 0; y-- {
		for x := 0; x < size; x++ {
			c := img.NRGBAAt(x, y)
			buf.WriteByte(c.B)
			buf.WriteByte(c.G)
			buf.WriteByte(c.R)
			buf.WriteByte(c.A)
		}
	}

	// AND mask: bottom-up, 1 bit/pixel, MSB-first, each row padded to a
	// 4-byte boundary. Set (1) = transparent, clear (0) = opaque; derived
	// from alpha so legacy consumers that honour the mask instead of the
	// alpha channel still render the rounded corners as transparent
	// rather than solid black.
	rowBytes := ((size + 31) / 32) * 4
	for y := size - 1; y >= 0; y-- {
		row := make([]byte, rowBytes)
		for x := 0; x < size; x++ {
			if img.NRGBAAt(x, y).A == 0 {
				row[x/8] |= 0x80 >> uint(x%8)
			}
		}
		buf.Write(row)
	}

	return buf.Bytes()
}
