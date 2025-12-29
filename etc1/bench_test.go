package etc1

import "testing"

var benchSinkBytes []byte
var benchSinkBlock8 [8]byte

func BenchmarkEncodeBlock_ETC1_High(b *testing.B) {
	var block [16]rgb8
	for i := 0; i < 16; i++ {
		block[i] = rgb8{
			r: (i*17 + 3) & 0xFF,
			g: (i*5 + 29) & 0xFF,
			b: (i*11 + 7) & 0xFF,
		}
	}

	var dst [8]byte

	b.ReportAllocs()
	b.SetBytes(64)
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		encodeBlock(&dst, &block, QualityHigh)
	}

	benchSinkBlock8 = dst
}

func BenchmarkEncodeImage_ETC1_High(b *testing.B) {
	const (
		w = 256
		h = 256
	)
	rgba := genRGBA(w, h, w*4)
	dst := make([]byte, EncodedSize(w, h))

	b.ReportAllocs()
	b.SetBytes(int64(w * h * 4))
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		out, err := Encode(dst[:0], rgba, w, h, w*4, Options{Quality: QualityHigh})
		if err != nil {
			b.Fatal(err)
		}
		benchSinkBytes = out
	}
}
