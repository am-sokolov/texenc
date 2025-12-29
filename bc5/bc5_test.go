package bc5

import (
	"crypto/sha256"
	"encoding/hex"
	"testing"
)

func TestEncode_InvalidArgs(t *testing.T) {
	t.Parallel()

	_, err := Encode(nil, nil, 0, 1, 4, Options{Format: FormatXY})
	if err == nil {
		t.Fatalf("expected error")
	}

	rgba := make([]byte, 4*4)
	_, err = Encode(nil, rgba, 1, 1, 3, Options{Format: FormatXY})
	if err == nil {
		t.Fatalf("expected error")
	}

	_, err = Encode(nil, rgba[:0], 1, 1, 4, Options{Format: FormatXY})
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
		r, g byte
	}
	cases := []tc{
		{name: "black", r: 0, g: 0},
		{name: "white", r: 255, g: 255},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			var block [64]byte
			for i := 0; i < 16; i++ {
				j := i * 4
				block[j+0] = tt.r
				block[j+1] = tt.g
				block[j+2] = 0
				block[j+3] = 0xFF
			}

			var enc [16]byte
			if err := EncodeBlock(&enc, &block, Options{Format: FormatXY}); err != nil {
				t.Fatalf("EncodeBlock: %v", err)
			}

			var decR, decG [16]byte
			decodeBC4(&decR, (*[8]byte)(enc[0:8]))
			decodeBC4(&decG, (*[8]byte)(enc[8:16]))
			for i := 0; i < 16; i++ {
				if decR[i] != tt.r || decG[i] != tt.g {
					t.Fatalf("round-trip mismatch")
				}
			}
		})
	}
}

func TestEncode_RegressionHash_XY(t *testing.T) {
	t.Parallel()

	const (
		w = 19
		h = 17
	)
	rgba := genRGBA(w, h, w*4, true)
	enc, err := Encode(nil, rgba, w, h, w*4, Options{Format: FormatXY})
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}

	sum := sha256.Sum256(enc)
	got := hex.EncodeToString(sum[:])
	const want = "8767a56b92d7f951764e12c219f8af90b8a2c8ba7729762927b04d44e95d511d"
	if got != want {
		t.Fatalf("hash mismatch: got %s want %s", got, want)
	}
}

func TestEncode_RegressionHash_YX(t *testing.T) {
	t.Parallel()

	const (
		w = 19
		h = 17
	)
	rgba := genRGBA(w, h, w*4, true)
	enc, err := Encode(nil, rgba, w, h, w*4, Options{Format: FormatYX})
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}

	sum := sha256.Sum256(enc)
	got := hex.EncodeToString(sum[:])
	const want = "b388e07f6b11cdf47cb285f57362ceb69fad26ee3b918a4211b4aafdb5555fde"
	if got != want {
		t.Fatalf("hash mismatch: got %s want %s", got, want)
	}
}

func TestEncode_RegressionHash_Optimized_Normal_XY(t *testing.T) {
	t.Parallel()

	const (
		w = 19
		h = 17
	)
	rgba := genRGBA(w, h, w*4, true)
	enc, err := Encode(nil, rgba, w, h, w*4, Options{
		Format:            FormatXY,
		AlphaQuality:      AlphaQualityNormal,
		UseBothBlockTypes: true,
	})
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}

	sum := sha256.Sum256(enc)
	got := hex.EncodeToString(sum[:])
	const want = "1ac32006dcafe156ce78bbe1ad12eb888bd95ef9c2df10c8f428cf97097d83c8"
	if got != want {
		t.Fatalf("hash mismatch: got %s want %s", got, want)
	}
}

func TestEncode_RegressionHash_Optimized_Normal_YX(t *testing.T) {
	t.Parallel()

	const (
		w = 19
		h = 17
	)
	rgba := genRGBA(w, h, w*4, true)
	enc, err := Encode(nil, rgba, w, h, w*4, Options{
		Format:            FormatYX,
		AlphaQuality:      AlphaQualityNormal,
		UseBothBlockTypes: true,
	})
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}

	sum := sha256.Sum256(enc)
	got := hex.EncodeToString(sum[:])
	const want = "ad01fecc5c4c9f75e2e68aff0da45d3c90de94534a8f7620490565da16ed12e7"
	if got != want {
		t.Fatalf("hash mismatch: got %s want %s", got, want)
	}
}

func TestEncode_RegressionHash_Optimized_Uber_XY(t *testing.T) {
	t.Parallel()

	const (
		w = 19
		h = 17
	)
	rgba := genRGBA(w, h, w*4, true)
	enc, err := Encode(nil, rgba, w, h, w*4, Options{
		Format:            FormatXY,
		AlphaQuality:      AlphaQualityUber,
		UseBothBlockTypes: true,
	})
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}

	sum := sha256.Sum256(enc)
	got := hex.EncodeToString(sum[:])
	const want = "1b3993a6a1127004570f500c4d5dfe762c8fca2dca9f8eb0ed3e4e488122b8f1"
	if got != want {
		t.Fatalf("hash mismatch: got %s want %s", got, want)
	}
}

func TestEncode_RegressionHash_Optimized_Uber_YX(t *testing.T) {
	t.Parallel()

	const (
		w = 19
		h = 17
	)
	rgba := genRGBA(w, h, w*4, true)
	enc, err := Encode(nil, rgba, w, h, w*4, Options{
		Format:            FormatYX,
		AlphaQuality:      AlphaQualityUber,
		UseBothBlockTypes: true,
	})
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}

	sum := sha256.Sum256(enc)
	got := hex.EncodeToString(sum[:])
	const want = "65b85d76bacdf9b5aea737b1296fbf4973130c990975537178308ac1b738eada"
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
