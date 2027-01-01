//go:build ignore

// Draws the QOOK mark and writes it as a Windows resource that "go build" links
// into the executable. Run after changing the mark: go run mkicon.go
package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
)

var (
	paper = color.NRGBA{0xf4, 0xf3, 0xef, 255}
	ink   = color.NRGBA{0x19, 0x19, 0x19, 255}
	red   = color.NRGBA{0xc8, 0x2e, 0x25, 255}
)

// at returns the colour of a point on the 32 unit canvas shared with the favicon.
func at(x, y float64) color.NRGBA {
	const corner = 7
	dx, dy := math.Max(math.Max(corner-x, x-(32-corner)), 0), math.Max(math.Max(corner-y, y-(32-corner)), 0)
	switch {
	case math.Hypot(dx, dy) > corner:
		return color.NRGBA{}
	case math.Hypot(x-25, y-23) <= 3:
		return red
	case math.Abs(math.Hypot(x-13, y-15)-7) <= 2:
		return ink
	}
	return paper
}

// draw smooths edges by averaging 8×8 samples in each pixel.
func draw(size int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	for py := range size {
		for px := range size {
			var r, g, b, a int
			for i := range 64 {
				c := at((float64(px)+(float64(i%8)+.5)/8)*32/float64(size), (float64(py)+(float64(i/8)+.5)/8)*32/float64(size))
				r, g, b, a = r+int(c.R)*int(c.A), g+int(c.G)*int(c.A), b+int(c.B)*int(c.A), a+int(c.A)
			}
			if a > 0 {
				img.SetNRGBA(px, py, color.NRGBA{uint8(r / a), uint8(g / a), uint8(b / a), uint8(a / 64)})
			}
		}
	}
	return img
}

func le(values ...any) []byte {
	var b bytes.Buffer
	for _, v := range values {
		binary.Write(&b, binary.LittleEndian, v)
	}
	return b.Bytes()
}

// icon encodes one size: PNG for 256 pixels, a classic bitmap below that.
func icon(size int) []byte {
	img := draw(size)
	if size == 256 {
		var b bytes.Buffer
		png.Encode(&b, img)
		return b.Bytes()
	}
	b := le(uint32(40), int32(size), int32(size*2), uint16(1), uint16(32), [6]uint32{})
	for y := size - 1; y >= 0; y-- {
		for x := range size {
			c := img.NRGBAAt(x, y)
			b = append(b, c.B, c.G, c.R, c.A)
		}
	}
	return append(b, make([]byte, (size+31)/32*4*size)...)
}

type resource struct {
	kind, id uint32
	data     []byte
}

func main() {
	sizes := []int{16, 24, 32, 48, 64, 256}
	var list []resource
	group := le(uint16(0), uint16(1), uint16(len(sizes)))
	for i, size := range sizes {
		data := icon(size)
		list = append(list, resource{3, uint32(i + 1), data}) // RT_ICON
		group = append(group, le(uint8(size), uint8(size), uint8(0), uint8(0), uint16(1), uint16(32), uint32(len(data)), uint16(i+1))...)
	}
	list = append(list, resource{14, 1, group}) // RT_GROUP_ICON

	// The .rsrc tree is type → id → language → data entry.
	const dir, entry = 16, 8
	kinds := []uint32{3, 14}
	count := func(kind uint32) (n int) {
		for _, r := range list {
			if r.kind == kind {
				n++
			}
		}
		return
	}
	header := func(n int) []byte { return le(uint32(0), uint32(0), uint32(0), uint16(0), uint16(n)) }
	idDirs := dir + entry*len(kinds)
	langDirs := idDirs
	for _, k := range kinds {
		langDirs += dir + entry*count(k)
	}
	entries := langDirs + len(list)*(dir+entry)
	data := entries + len(list)*16

	sec := header(len(kinds))
	next := idDirs
	for _, k := range kinds {
		sec = append(sec, le(k, uint32(next)|1<<31)...)
		next += dir + entry*count(k)
	}
	i := 0
	for _, k := range kinds {
		sec = append(sec, header(count(k))...)
		for _, r := range list {
			if r.kind == k {
				sec = append(sec, le(r.id, uint32(langDirs+i*(dir+entry))|1<<31)...)
				i++
			}
		}
	}
	for i := range list {
		sec = append(sec, header(1)...)
		sec = append(sec, le(uint32(0x409), uint32(entries+i*16))...)
	}
	var blobs, relocs []byte
	for i, r := range list {
		sec = append(sec, le(uint32(data+len(blobs)), uint32(len(r.data)), uint32(0), uint32(0))...)
		// Each data offset becomes an address when linked (IMAGE_REL_AMD64_ADDR32NB).
		relocs = append(relocs, le(uint32(entries+i*16), uint32(0), uint16(3))...)
		blobs = append(append(blobs, r.data...), make([]byte, (8-len(r.data)%8)%8)...)
	}
	sec = append(sec, blobs...)

	const start = 20 + 40
	out := le(uint16(0x8664), uint16(1), uint32(0), uint32(start+len(sec)+len(relocs)), uint32(1), uint16(0), uint16(0))
	out = append(out, le([8]byte{'.', 'r', 's', 'r', 'c'}, uint32(0), uint32(0), uint32(len(sec)), uint32(start), uint32(start+len(sec)), uint32(0), uint16(len(list)), uint16(0), uint32(0x40000040))...)
	out = append(append(out, sec...), relocs...)
	// One section symbol for the relocations, then an empty string table.
	out = append(out, le([8]byte{'.', 'r', 's', 'r', 'c'}, uint32(0), int16(1), uint16(0), uint8(3), uint8(0), uint32(4))...)
	if err := os.WriteFile("rsrc_windows_amd64.syso", out, 0644); err != nil {
		panic(err)
	}
	preview, _ := os.Create(os.TempDir() + "/qook-icon.png")
	defer preview.Close()
	png.Encode(preview, draw(256))
}
