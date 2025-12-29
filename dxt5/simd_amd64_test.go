//go:build goexperiment.simd && amd64

package dxt5

import (
	"bytes"
	"testing"

	"simd/archsimd"
)

func TestEncode_SIMDMatchesScalar(t *testing.T) {
	if !archsimd.X86.AVX() {
		t.Skip("AVX not available")
	}

	const (
		w = 19
		h = 17
	)
	rgba := genRGBA(w, h, w*4, true)

	oldUse := useSIMDNoDither
	defer func() { useSIMDNoDither = oldUse }()

	useSIMDNoDither = false
	encScalar, err := Encode(nil, rgba, w, h, w*4, Options{Quality: QualityFast})
	if err != nil {
		t.Fatalf("Encode(scalar): %v", err)
	}

	useSIMDNoDither = true
	encSIMD, err := Encode(nil, rgba, w, h, w*4, Options{Quality: QualityFast})
	if err != nil {
		t.Fatalf("Encode(simd): %v", err)
	}

	if !bytes.Equal(encScalar, encSIMD) {
		t.Fatalf("SIMD output differs from scalar output")
	}
}
