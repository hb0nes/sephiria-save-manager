// Command genicon synthesises SephiriaSaveManager's application icon and
// writes it as a multi-size Windows .ico plus a large .png. The glyph is
// drawn programmatically because no image tooling is available here, and
// the .ico container is assembled by hand per the documented format.
//
// Usage:
//
//	go run ./tools/genicon -ico build/windows/icon.ico -png build/appicon.png
//
// Run when the glyph changes; the output is committed.
package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
)

// The mark is a floppy disk inside a counter-clockwise arrow: save, and
// rewind. Colours follow Sephiria's own palette, earth and moss over a
// near black ground, so the tool reads as belonging to the game.
var (
	cGround  = color.NRGBA{R: 0x10, G: 0x16, B: 0x0f, A: 0xff}
	cArrow   = color.NRGBA{R: 0x7f, G: 0xc9, B: 0x5a, A: 0xff}
	cOutline = color.NRGBA{R: 0x17, G: 0x1a, B: 0x14, A: 0xff}
	cBody    = color.NRGBA{R: 0xe8, G: 0xe2, B: 0xd2, A: 0xff}
	cShutter = color.NRGBA{R: 0x8d, G: 0x96, B: 0x86, A: 0xff}
	cLabel   = color.NRGBA{R: 0x6f, G: 0xb0, B: 0x4e, A: 0xff}
)

// floppy is drawn on a 16x16 grid so its edges stay square at any scale:
// K outline, B body, S shutter, L label.
var floppy = []string{
	"................",
	".KKKKKKKKKKKKKK.",
	".KBBSSSSSSBBBBK.",
	".KBBSKKKKSBBBBK.",
	".KBBSKKKKSBBBBK.",
	".KBBSSSSSSBBBBK.",
	".KBBBBBBBBBBBBK.",
	".KBBBBBBBBBBBBK.",
	".KBLLLLLLLLLLBK.",
	".KBLLLLLLLLLLBK.",
	".KBLLLLLLLLLLBK.",
	".KBLLLLLLLLLLBK.",
	".KBLLLLLLLLLLBK.",
	".KBBBBBBBBBBBBK.",
	".KKKKKKKKKKKKKK.",
	"................",
}

// Geometry in unit space, tuned by rendering every target size and
// checking the arrow clears the floppy without touching it.
const (
	cornerRadius = 0.215
	arcRadius    = 0.395
	arcStroke    = 0.090
	arcStartDeg  = 200
	arcSweepDeg  = 300
	headLenMul   = 1.65
	headHalfMul  = 0.72
	floppySide   = 0.50
	ss           = 8 // supersample factor per axis
)

// sizes are the dimensions Windows selects between: 16 and 20 for list
// views and title bars, 24 to 48 for the taskbar across DPI scales, and
// 64 to 256 for Explorer's large views and jump lists.
var sizes = []int{16, 20, 24, 32, 40, 48, 64, 128, 256}

func main() {
	icoPath := flag.String("ico", "build/windows/icon.ico", "output .ico path")
	pngPath := flag.String("png", "", "optional large .png output path")
	pngSize := flag.Int("pngsize", 1024, "size of the .png output")
	flag.Parse()

	data := buildICO()
	if err := os.WriteFile(*icoPath, data, 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "genicon: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("wrote %s (%d bytes, sizes %v)\n", *icoPath, len(data), sizes)

	if *pngPath != "" {
		if err := os.WriteFile(*pngPath, encodePNG(drawGlyph(*pngSize)), 0o644); err != nil {
			fmt.Fprintf(os.Stderr, "genicon: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("wrote %s (%dpx)\n", *pngPath, *pngSize)
	}
}

// gridColour maps a floppy grid character to its colour.
func gridColour(ch byte) (color.NRGBA, bool) {
	switch ch {
	case 'K':
		return cOutline, true
	case 'B':
		return cBody, true
	case 'S':
		return cShutter, true
	case 'L':
		return cLabel, true
	}
	return color.NRGBA{}, false
}

// drawGlyph renders the icon at n x n. Everything is rasterised into a
// buffer ss times larger and box-filtered down, which anti-aliases the
// arrow without softening the floppy's square pixels at large sizes.
func drawGlyph(n int) *image.NRGBA {
	big := n * ss
	buf := image.NewNRGBA(image.Rect(0, 0, big, big))

	inner, outer := arcRadius-arcStroke/2, arcRadius+arcStroke/2
	endA := (arcStartDeg + arcSweepDeg) * math.Pi / 180
	// Arc end point with its tangent and radial axes, in screen
	// coordinates where y grows downward.
	hx, hy := 0.5+arcRadius*math.Cos(endA), 0.5-arcRadius*math.Sin(endA)
	tx, ty := -math.Sin(endA), -math.Cos(endA)
	rx, ry := math.Cos(endA), -math.Sin(endA)
	tipLen := arcStroke * headLenMul
	halfW := arcStroke * headLenMul * headHalfMul
	lo := 0.5 - floppySide/2

	for py := 0; py < big; py++ {
		for px := 0; px < big; px++ {
			x := (float64(px) + 0.5) / float64(big)
			y := (float64(py) + 0.5) / float64(big)
			if !insideRoundedSquare(x, y, cornerRadius) {
				continue
			}
			c := cGround

			gx := int((x - lo) / floppySide * 16)
			gy := int((y - lo) / floppySide * 16)
			if gx >= 0 && gx < 16 && gy >= 0 && gy < 16 {
				if fc, ok := gridColour(floppy[gy][gx]); ok {
					c = fc
				}
			}

			dx, dy := x-0.5, 0.5-y
			d := math.Hypot(dx, dy)
			if d >= inner && d <= outer {
				a := math.Atan2(dy, dx) * 180 / math.Pi
				if math.Mod(a-arcStartDeg+720, 360) <= arcSweepDeg {
					c = cArrow
				}
			}
			// Arrow head: isoceles triangle, base across the arc's end,
			// tip along the tangent so it points the way the arc sweeps.
			ax, ay := x-hx, y-hy
			along := ax*tx + ay*ty
			across := ax*rx + ay*ry
			if along >= 0 && along <= tipLen && math.Abs(across) <= halfW*(1-along/tipLen) {
				c = cArrow
			}
			buf.SetNRGBA(px, py, c)
		}
	}
	return downsample(buf, n)
}

// insideRoundedSquare reports whether unit-space (x, y) falls inside a
// rounded square inscribed in the unit box with the given corner radius.
func insideRoundedSquare(x, y, r float64) bool {
	cx, cy := math.Abs(x-0.5), math.Abs(y-0.5)
	lim := 0.5 - r
	if cx <= lim || cy <= lim {
		return true
	}
	dx, dy := cx-lim, cy-lim
	return dx*dx+dy*dy <= r*r
}

// downsample box-filters the oversampled buffer to n x n, averaging
// colour weighted by alpha so transparent pixels do not drag the edges
// toward black.
func downsample(src *image.NRGBA, n int) *image.NRGBA {
	dst := image.NewNRGBA(image.Rect(0, 0, n, n))
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			var r, g, b, a float64
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					c := src.NRGBAAt(x*ss+sx, y*ss+sy)
					af := float64(c.A) / 255
					r += float64(c.R) * af
					g += float64(c.G) * af
					b += float64(c.B) * af
					a += af
				}
			}
			if a == 0 {
				dst.SetNRGBA(x, y, color.NRGBA{})
				continue
			}
			dst.SetNRGBA(x, y, color.NRGBA{
				R: uint8(math.Round(r / a)),
				G: uint8(math.Round(g / a)),
				B: uint8(math.Round(b / a)),
				A: uint8(math.Round(255 * a / float64(ss*ss))),
			})
		}
	}
	return dst
}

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
