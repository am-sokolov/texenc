package dxt5

import "testing"

var benchSinkBytes []byte
var benchSinkBlock16 [16]byte

func BenchmarkCompressBlock_DXT5_Scalar(b *testing.B) {
	var block [16]pixel
	for i := 0; i < 16; i++ {
		r := uint8((i*17 + 3) & 0xFF)
		g := uint8((i*5 + 29) & 0xFF)
		bl := uint8((i*11 + 7) & 0xFF)
		a := uint8((i*13 + 19) & 0xFF)
		block[i] = newPixel(bl, g, r, a)
	}

	var dst [16]byte

	old := useSIMDNoDither
	useSIMDNoDither = false
	b.Cleanup(func() { useSIMDNoDither = old })

	b.ReportAllocs()
	b.SetBytes(64)
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		compressDXT5Block(dst[:], &block, 0, AlphaQualityFast, false, CompressorRYG, false)
	}

	benchSinkBlock16 = dst
}

func BenchmarkEncodeImage_DXT5_Fast(b *testing.B) {
	const (
		w = 1024
		h = 1024
	)
	rgba := genRGBA(w, h, w*4, true)
	dst := make([]byte, EncodedSize(w, h))

	b.ReportAllocs()
	b.SetBytes(int64(w * h * 4))
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		out, err := Encode(dst[:0], rgba, w, h, w*4, Options{Quality: QualityFast})
		if err != nil {
			b.Fatal(err)
		}
		benchSinkBytes = out
	}
}

func BenchmarkEncodeImage_DXT5_Dither(b *testing.B) {
	const (
		w = 1024
		h = 1024
	)
	rgba := genRGBA(w, h, w*4, true)
	dst := make([]byte, EncodedSize(w, h))

	b.ReportAllocs()
	b.SetBytes(int64(w * h * 4))
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		out, err := Encode(dst[:0], rgba, w, h, w*4, Options{Quality: QualityDither})
		if err != nil {
			b.Fatal(err)
		}
		benchSinkBytes = out
	}
}
