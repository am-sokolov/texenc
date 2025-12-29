package etc2

import "testing"

var benchSinkBytes []byte
var benchSinkBlock8 [8]byte
var benchSinkBlock16 [16]byte

func BenchmarkEncodeBlock_ETC2_RGB8(b *testing.B) {
	var block [16]rgba8
	for i := 0; i < 16; i++ {
		block[i] = rgba8{
			r: uint8((i*17 + 3) & 0xFF),
			g: uint8((i*5 + 29) & 0xFF),
			b: uint8((i*11 + 7) & 0xFF),
			a: uint8((i*13 + 19) & 0xFF),
		}
	}

	var dst [8]byte

	b.ReportAllocs()
	b.SetBytes(64)
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		encodeBlockRGB8(dst[:], &block, 40)
	}

	benchSinkBlock8 = dst
}

func BenchmarkEncodeBlock_ETC2_RGBA8(b *testing.B) {
	var block [16]rgba8
	for i := 0; i < 16; i++ {
		block[i] = rgba8{
			r: uint8((i*17 + 3) & 0xFF),
			g: uint8((i*5 + 29) & 0xFF),
			b: uint8((i*11 + 7) & 0xFF),
			a: uint8((i*13 + 19) & 0xFF),
		}
	}

	var dst [16]byte

	b.ReportAllocs()
	b.SetBytes(64)
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		encodeBlockRGBA8(dst[:], &block, 40)
	}

	benchSinkBlock16 = dst
}

func BenchmarkEncodeImage_ETC2_RGB8(b *testing.B) {
	const (
		w = 256
		h = 256
	)
	rgba := genRGBA(w, h, w*4, false)
	dst := make([]byte, EncodedSize(w, h, FormatRGB8))

	b.ReportAllocs()
	b.SetBytes(int64(w * h * 4))
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		out, err := Encode(dst[:0], rgba, w, h, w*4, Options{Format: FormatRGB8, Effort: 40})
		if err != nil {
			b.Fatal(err)
		}
		benchSinkBytes = out
	}
}

func BenchmarkEncodeImage_ETC2_RGBA8(b *testing.B) {
	const (
		w = 256
		h = 256
	)
	rgba := genRGBA(w, h, w*4, true)
	dst := make([]byte, EncodedSize(w, h, FormatRGBA8))

	b.ReportAllocs()
	b.SetBytes(int64(w * h * 4))
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		out, err := Encode(dst[:0], rgba, w, h, w*4, Options{Format: FormatRGBA8, Effort: 40})
		if err != nil {
			b.Fatal(err)
		}
		benchSinkBytes = out
	}
}
