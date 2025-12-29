package etc1

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

func TestEncode_InvalidArgs(t *testing.T) {
	t.Parallel()

	_, err := Encode(nil, nil, 0, 1, 4, Options{})
	if err == nil {
		t.Fatalf("expected error")
	}

	rgba := make([]byte, 4*4)
	_, err = Encode(nil, rgba, 1, 1, 3, Options{})
	if err == nil {
		t.Fatalf("expected error")
	}

	_, err = Encode(nil, rgba[:0], 1, 1, 4, Options{})
	if err == nil {
		t.Fatalf("expected error")
	}
}

func TestEncodeBlock_RoundTrip_BlackWhite(t *testing.T) {
	t.Parallel()

	type tc struct {
		name string
		v    byte
	}
	cases := []tc{
		{name: "black", v: 0},
		{name: "white", v: 255},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			var block [64]byte
			for i := 0; i < 16; i++ {
				j := i * 4
				block[j+0] = tt.v
				block[j+1] = tt.v
				block[j+2] = tt.v
				block[j+3] = 255
			}

			var enc [8]byte
			EncodeBlock(&enc, &block, Options{Quality: QualityHigh})

			dec := decodeBlock(enc)
			for i := 0; i < 16; i++ {
				j := i * 4
				if dec[j+0] != tt.v || dec[j+1] != tt.v || dec[j+2] != tt.v || dec[j+3] != 255 {
					t.Fatalf("round-trip mismatch at pixel %d: got rgba=(%d,%d,%d,%d) want (%d,%d,%d,%d)",
						i, dec[j+0], dec[j+1], dec[j+2], dec[j+3], tt.v, tt.v, tt.v, 255)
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
	rgba := genRGBA(w, h, w*4)
	enc, err := Encode(nil, rgba, w, h, w*4, Options{Quality: QualityHigh})
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}

	sum := sha256.Sum256(enc)
	got := hex.EncodeToString(sum[:])
	const want = "bcad887d42797d5f519a82a7e6c84a7c94c368a8a63b94fef184624b90c6bd09"
	if got != want {
		t.Fatalf("hash mismatch: got %s want %s", got, want)
	}
}

func genRGBA(width, height, stride int) []byte {
	buf := make([]byte, stride*height)
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			i := y*stride + x*4
			buf[i+0] = uint8((x*17 + y*3) & 0xFF)
			buf[i+1] = uint8((x*5 + y*29) & 0xFF)
			buf[i+2] = uint8((x*11 + y*7) & 0xFF)
			buf[i+3] = 0xFF
		}
	}
	return buf
}

var etc1ToSelectorIndex = [4]uint8{2, 3, 1, 0}

func decodeBlock(src [8]byte) [64]byte {
	flip := (src[3] & 1) != 0
	diff := (src[3] & 2) != 0
	table0 := int((src[3] >> 5) & 7)
	table1 := int((src[3] >> 2) & 7)

	var br0, bg0, bb0 int
	var br1, bg1, bb1 int
	if diff {
		r0 := int(src[0] >> 3)
		g0 := int(src[1] >> 3)
		b0 := int(src[2] >> 3)

		dr := int(src[0] & 7)
		dg := int(src[1] & 7)
		db := int(src[2] & 7)
		if dr >= 4 {
			dr -= 8
		}
		if dg >= 4 {
			dg -= 8
		}
		if db >= 4 {
			db -= 8
		}

		r1 := r0 + dr
		g1 := g0 + dg
		b1 := b0 + db

		br0, bg0, bb0 = (r0<<3)|(r0>>2), (g0<<3)|(g0>>2), (b0<<3)|(b0>>2)
		br1, bg1, bb1 = (r1<<3)|(r1>>2), (g1<<3)|(g1>>2), (b1<<3)|(b1>>2)
	} else {
		r0 := int(src[0] >> 4)
		r1 := int(src[0] & 0xF)
		g0 := int(src[1] >> 4)
		g1 := int(src[1] & 0xF)
		b0 := int(src[2] >> 4)
		b1 := int(src[2] & 0xF)

		br0, bg0, bb0 = (r0<<4)|r0, (g0<<4)|g0, (b0<<4)|b0
		br1, bg1, bb1 = (r1<<4)|r1, (g1<<4)|g1, (b1<<4)|b1
	}

	var out [64]byte
	for y := 0; y < 4; y++ {
		for x := 0; x < 4; x++ {
			subblock := 0
			if flip {
				if y >= 2 {
					subblock = 1
				}
			} else {
				if x >= 2 {
					subblock = 1
				}
			}

			baseR, baseG, baseB := br0, bg0, bb0
			table := table0
			if subblock == 1 {
				baseR, baseG, baseB = br1, bg1, bb1
				table = table1
			}

			bitIndex := x*4 + y
			byteBitOfs := bitIndex & 7
			lsbByte := 7 - (bitIndex >> 3)
			lsb := (src[lsbByte] >> byteBitOfs) & 1
			msb := (src[lsbByte-2] >> byteBitOfs) & 1
			val := lsb | (msb << 1)
			selector := etc1ToSelectorIndex[val]

			mod := intenTables[table][selector]
			r := clampByte(baseR + mod)
			g := clampByte(baseG + mod)
			b := clampByte(baseB + mod)

			i := (y*4 + x) * 4
			out[i+0] = byte(r)
			out[i+1] = byte(g)
			out[i+2] = byte(b)
			out[i+3] = 0xFF
		}
	}

	return out
}
