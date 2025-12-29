package etc2

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"testing"
)

func TestEncode_InvalidArgs(t *testing.T) {
	t.Parallel()

	_, err := Encode(nil, nil, 0, 1, 4, Options{Format: FormatRGB8})
	if err == nil {
		t.Fatalf("expected error")
	}

	rgba := make([]byte, 4*4)
	_, err = Encode(nil, rgba, 1, 1, 3, Options{Format: FormatRGB8})
	if err == nil {
		t.Fatalf("expected error")
	}

	_, err = Encode(nil, rgba[:0], 1, 1, 4, Options{Format: FormatRGB8})
	if err == nil {
		t.Fatalf("expected error")
	}

	_, err = Encode(nil, rgba, 1, 1, 4, Options{Format: Format(99)})
	if err == nil {
		t.Fatalf("expected error")
	}
}

func TestEncodeBlock_RoundTrip_BlackWhite(t *testing.T) {
	t.Parallel()

	type tc struct {
		name string
		rgba [4]byte
	}
	cases := []tc{
		{name: "black_rgba0", rgba: [4]byte{0, 0, 0, 0}},
		{name: "white_rgba255", rgba: [4]byte{255, 255, 255, 255}},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			var block [64]byte
			for i := 0; i < 16; i++ {
				j := i * 4
				block[j+0] = tt.rgba[0]
				block[j+1] = tt.rgba[1]
				block[j+2] = tt.rgba[2]
				block[j+3] = tt.rgba[3]
			}

			{
				var enc [8]byte
				EncodeBlockRGB8(&enc, &block, Options{Effort: 0})
				dec := decodeBlockRGB8(enc)
				want := block
				for i := 0; i < 16; i++ {
					want[i*4+3] = 0xFF
				}
				if dec != want {
					t.Fatalf("rgb8 round-trip mismatch")
				}
			}

			{
				var enc [16]byte
				EncodeBlockRGBA8(&enc, &block, Options{Effort: 0})
				dec := decodeBlockRGBA8(enc)
				if dec != block {
					t.Fatalf("rgba8 round-trip mismatch")
				}
			}
		})
	}
}

func TestEncode_RegressionHash(t *testing.T) {
	t.Parallel()

	const (
		w = 19
		h = 17
	)
	opaque := genRGBA(w, h, w*4, false)
	withAlpha := genRGBA(w, h, w*4, true)

	encRGB, err := Encode(nil, opaque, w, h, w*4, Options{Format: FormatRGB8, Effort: 40})
	if err != nil {
		t.Fatalf("Encode RGB8: %v", err)
	}
	sumRGB := sha256.Sum256(encRGB)
	gotRGB := hex.EncodeToString(sumRGB[:])
	const wantRGB = "4ba88d4973d90d8d77d5139e15c02340ae434f06971baaa881102f6c0475fedd"
	if gotRGB != wantRGB {
		t.Fatalf("rgb8 hash mismatch: got %s want %s", gotRGB, wantRGB)
	}

	encRGBA, err := Encode(nil, withAlpha, w, h, w*4, Options{Format: FormatRGBA8, Effort: 40})
	if err != nil {
		t.Fatalf("Encode RGBA8: %v", err)
	}
	sumRGBA := sha256.Sum256(encRGBA)
	gotRGBA := hex.EncodeToString(sumRGBA[:])
	const wantRGBA = "dd4418934ff1ab62361d43168e9fe0d971b80443823c2f4146d991a04ac53807"
	if gotRGBA != wantRGBA {
		t.Fatalf("rgba8 hash mismatch: got %s want %s", gotRGBA, wantRGBA)
	}
}

func genRGBA(width, height, stride int, varyAlpha bool) []byte {
	buf := make([]byte, stride*height)
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			i := y*stride + x*4
			buf[i+0] = uint8((x*17 + y*3) & 0xFF)
			buf[i+1] = uint8((x*5 + y*29) & 0xFF)
			buf[i+2] = uint8((x*11 + y*7) & 0xFF)
			if varyAlpha {
				buf[i+3] = uint8((x*13 + y*19) & 0xFF)
			} else {
				buf[i+3] = 0xFF
			}
		}
	}
	return buf
}

var (
	pixelOrderFlip0 = [16]uint8{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15}
	pixelOrderFlip1 = [16]uint8{0, 1, 4, 5, 8, 9, 12, 13, 2, 3, 6, 7, 10, 11, 14, 15}
)

func decodeSelectors(selBits uint32, i int) uint8 {
	msb := (selBits >> uint(i^8)) & 1
	lsb := (selBits >> uint((16+i)^8)) & 1
	return uint8((msb << 1) | lsb)
}

func sign3(v uint32) int {
	v &= 7
	if v&4 != 0 {
		return int(v) - 8
	}
	return int(v)
}

func decodeBlockRGB8(src [8]byte) [64]byte {
	b := binary.LittleEndian.Uint64(src[:])
	lo := uint32(b)
	sel := uint32(b >> 32)

	flip := (lo>>24)&1 != 0
	diff := (lo>>25)&1 != 0
	cw2 := int((lo >> 26) & 7)
	cw1 := int((lo >> 29) & 7)

	var r1, g1, b1 int
	var r2, g2, b2 int
	if diff {
		dr := sign3(lo >> 0)
		dg := sign3(lo >> 8)
		db := sign3(lo >> 16)

		r1 = int((lo >> 3) & 31)
		g1 = int((lo >> 11) & 31)
		b1 = int((lo >> 19) & 31)
		r2 = r1 + dr
		g2 = g1 + dg
		b2 = b1 + db

		r1 = expand5(r1)
		g1 = expand5(g1)
		b1 = expand5(b1)
		r2 = expand5(r2)
		g2 = expand5(g2)
		b2 = expand5(b2)
	} else {
		r2 = expand4(int((lo >> 0) & 15))
		r1 = expand4(int((lo >> 4) & 15))
		g2 = expand4(int((lo >> 8) & 15))
		g1 = expand4(int((lo >> 12) & 15))
		b2 = expand4(int((lo >> 16) & 15))
		b1 = expand4(int((lo >> 20) & 15))
	}

	var decoded [16]rgba8
	order := pixelOrderFlip0
	if flip {
		order = pixelOrderFlip1
	}

	for idx := 0; idx < 16; idx++ {
		pix := int(order[idx])
		cw := cw2
		br, bg, bb := r2, g2, b2
		if idx < 8 {
			cw = cw1
			br, bg, bb = r1, g1, b1
		}
		s := int(decodeSelectors(sel, pix))
		d := cwTable[cw][s]
		decoded[pix] = rgba8{
			r: uint8(clamp255(br + d)),
			g: uint8(clamp255(bg + d)),
			b: uint8(clamp255(bb + d)),
			a: 0xFF,
		}
	}

	var out [64]byte
	for y := 0; y < 4; y++ {
		for x := 0; x < 4; x++ {
			i := x*4 + y
			j := (y*4 + x) * 4
			p := decoded[i]
			out[j+0] = p.r
			out[j+1] = p.g
			out[j+2] = p.b
			out[j+3] = p.a
		}
	}
	return out
}

func decodeBlockRGBA8(src [16]byte) [64]byte {
	var out [64]byte

	// Alpha.
	base := int(src[0])
	table := int(src[1] & 0x0F)
	mult := int((src[1] >> 4) & 0x0F)

	selBits := uint64(src[2])<<40 | uint64(src[3])<<32 | uint64(src[4])<<24 | uint64(src[5])<<16 | uint64(src[6])<<8 | uint64(src[7])

	var alpha [16]uint8
	for i := 0; i < 16; i++ {
		sel := int((selBits >> uint(45-3*i)) & 7)
		a := base + mult*int(alphaModifierTable[table][sel])
		alpha[i] = uint8(clamp255(a))
	}

	// Color.
	var colorBytes [8]byte
	copy(colorBytes[:], src[8:16])
	color := decodeBlockRGB8(colorBytes)

	// Merge alpha (internal ordering).
	for y := 0; y < 4; y++ {
		for x := 0; x < 4; x++ {
			i := x*4 + y
			j := (y*4 + x) * 4
			out[j+0] = color[j+0]
			out[j+1] = color[j+1]
			out[j+2] = color[j+2]
			out[j+3] = alpha[i]
		}
	}

	return out
}
