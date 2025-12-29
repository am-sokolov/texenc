//go:build !goexperiment.simd || !amd64

package dxt5

func matchColorsBlockNoDitherSIMD(block *[16]pixel, color *[4]rgb) uint32 {
	return matchColorsBlockNoDitherScalar(block, color)
}
