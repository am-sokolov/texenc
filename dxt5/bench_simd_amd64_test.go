//go:build goexperiment.simd && amd64

package dxt5

import (
	"testing"

	"simd/archsimd"
)

func BenchmarkCompressBlock_DXT5_SIMD(b *testing.B) {
	if !archsimd.X86.AVX() {
		b.Skip("AVX not available")
	}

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
	useSIMDNoDither = true
	b.Cleanup(func() { useSIMDNoDither = old })

	b.ReportAllocs()
	b.SetBytes(64)
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		compressDXT5Block(dst[:], &block, 0, AlphaQualityFast, false, CompressorRYG, false)
	}

	benchSinkBlock16 = dst
}
