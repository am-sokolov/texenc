package dxt5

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
		name        string
		r, g, b, a  byte
		expectEqual bool
	}
	cases := []tc{
		{name: "black", r: 0, g: 0, b: 0, a: 0, expectEqual: true},
		{name: "white", r: 255, g: 255, b: 255, a: 255, expectEqual: true},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			var block [64]byte
			for i := 0; i < 16; i++ {
				j := i * 4
				block[j+0] = tt.r
				block[j+1] = tt.g
				block[j+2] = tt.b
				block[j+3] = tt.a
			}

			var enc [16]byte
			EncodeBlock(&enc, &block, Options{Quality: QualityFast})

			dec := decodeBlock(enc)
			if tt.expectEqual && dec != block {
				t.Fatalf("round-trip mismatch")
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
	rgba := genRGBA(w, h, w*4, true)
	enc, err := Encode(nil, rgba, w, h, w*4, Options{Quality: QualityFast})
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}

	sum := sha256.Sum256(enc)
	got := hex.EncodeToString(sum[:])
	const want = "664c0084d9d814693c05fe7426f2832788f4b9053d6eebfc5abd3a4295b47409"
	if got != want {
		t.Fatalf("hash mismatch: got %s want %s", got, want)
	}
}

func TestEncode_RegressionHash_AlphaOptimized_Normal(t *testing.T) {
	t.Parallel()

	const (
		w = 19
		h = 17
	)
	rgba := genRGBA(w, h, w*4, true)
	enc, err := Encode(nil, rgba, w, h, w*4, Options{
		Quality:                QualityFast,
		AlphaQuality:           AlphaQualityNormal,
		UseBothAlphaBlockTypes: true,
	})
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}

	sum := sha256.Sum256(enc)
	got := hex.EncodeToString(sum[:])
	const want = "0bed6abe3764959ef79ac02f56cc345617ed52101fb244a9d08435f5eee8eabe"
	if got != want {
		t.Fatalf("hash mismatch: got %s want %s", got, want)
	}
}

func TestEncode_RegressionHash_AlphaOptimized_Uber(t *testing.T) {
	t.Parallel()

	const (
		w = 19
		h = 17
	)
	rgba := genRGBA(w, h, w*4, true)
	enc, err := Encode(nil, rgba, w, h, w*4, Options{
		Quality:                QualityFast,
		AlphaQuality:           AlphaQualityUber,
		UseBothAlphaBlockTypes: true,
	})
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}

	sum := sha256.Sum256(enc)
	got := hex.EncodeToString(sum[:])
	const want = "8b950787612f9a1a446ca27312bc6f18e135c0870bbd838f0c395b308b1205b4"
	if got != want {
		t.Fatalf("hash mismatch: got %s want %s", got, want)
	}
}

func TestEncode_RegressionHash_CRNF(t *testing.T) {
	t.Parallel()

	const (
		w = 19
		h = 17
	)
	rgba := genRGBA(w, h, w*4, true)
	enc, err := Encode(nil, rgba, w, h, w*4, Options{
		Compressor:             CompressorCRNF,
		FastColorRefine:        true,
		Quality:                QualityFast,
		AlphaQuality:           AlphaQualityFast,
		UseBothAlphaBlockTypes: false,
	})
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}

	sum := sha256.Sum256(enc)
	got := hex.EncodeToString(sum[:])
	const want = "f4c0f2e8e9fe65a612049103d6438ae74edd94676b69974def238b5bb5041c1c"
	if got != want {
		t.Fatalf("hash mismatch: got %s want %s", got, want)
	}
}

func TestEncode_RegressionHash_CRN(t *testing.T) {
	t.Parallel()

	const (
		w = 19
		h = 17
	)
	rgba := genRGBA(w, h, w*4, true)
	enc, err := Encode(nil, rgba, w, h, w*4, Options{
		Compressor:             CompressorCRN,
		CRNQuality:             CRNQualityDefault,
		UseBothAlphaBlockTypes: true,
	})
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}

	sum := sha256.Sum256(enc)
	got := hex.EncodeToString(sum[:])
	const want = "af0452c3e578b89b6ee748be2486b26b13a93da61af1a880eb526e2bfbfe2165"
	if got != want {
		t.Fatalf("hash mismatch: got %s want %s", got, want)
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

func decodeBlock(src [16]byte) [64]byte {
	alpha0 := src[0]
	alpha1 := src[1]
	var alphaPalette [8]byte
	alphaPalette[0] = alpha0
	alphaPalette[1] = alpha1
	if alpha0 > alpha1 {
		alphaPalette[2] = byte((6*int(alpha0) + 1*int(alpha1)) / 7)
		alphaPalette[3] = byte((5*int(alpha0) + 2*int(alpha1)) / 7)
		alphaPalette[4] = byte((4*int(alpha0) + 3*int(alpha1)) / 7)
		alphaPalette[5] = byte((3*int(alpha0) + 4*int(alpha1)) / 7)
		alphaPalette[6] = byte((2*int(alpha0) + 5*int(alpha1)) / 7)
		alphaPalette[7] = byte((1*int(alpha0) + 6*int(alpha1)) / 7)
	} else {
		alphaPalette[2] = byte((4*int(alpha0) + 1*int(alpha1)) / 5)
		alphaPalette[3] = byte((3*int(alpha0) + 2*int(alpha1)) / 5)
		alphaPalette[4] = byte((2*int(alpha0) + 3*int(alpha1)) / 5)
		alphaPalette[5] = byte((1*int(alpha0) + 4*int(alpha1)) / 5)
		alphaPalette[6] = 0
		alphaPalette[7] = 255
	}

	var alphaBits uint64
	for i := 0; i < 6; i++ {
		alphaBits |= uint64(src[2+i]) << (8 * i)
	}

	color0 := uint16(src[8]) | uint16(src[9])<<8
	color1 := uint16(src[10]) | uint16(src[11])<<8

	c0 := rgbFrom565(color0)
	c1 := rgbFrom565(color1)
	c2 := rgb{
		r: (2*c0.r + c1.r) / 3,
		g: (2*c0.g + c1.g) / 3,
		b: (2*c0.b + c1.b) / 3,
	}
	c3 := rgb{
		r: (c0.r + 2*c1.r) / 3,
		g: (c0.g + 2*c1.g) / 3,
		b: (c0.b + 2*c1.b) / 3,
	}
	pal := [4]rgb{c0, c1, c2, c3}

	colorMask := uint32(src[12]) | uint32(src[13])<<8 | uint32(src[14])<<16 | uint32(src[15])<<24

	var out [64]byte
	for i := 0; i < 16; i++ {
		aIdx := (alphaBits >> (3 * i)) & 7
		cIdx := (colorMask >> (2 * i)) & 3
		c := pal[cIdx]

		j := i * 4
		out[j+0] = byte(c.r)
		out[j+1] = byte(c.g)
		out[j+2] = byte(c.b)
		out[j+3] = alphaPalette[aIdx]
	}
	return out
}
