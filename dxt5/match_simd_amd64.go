//go:build goexperiment.simd && amd64

package dxt5

import (
	"simd/archsimd"
	"unsafe"
)

var (
	simdShuffleB = [16]int8{0, 4, 8, 12, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1}
	simdShuffleG = [16]int8{1, 5, 9, 13, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1}
	simdShuffleR = [16]int8{2, 6, 10, 14, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1, -1}
)

func init() {
	if archsimd.X86.AVX() {
		useSIMDNoDither = true
	}
}

func matchColorsBlockNoDitherSIMD(block *[16]pixel, color *[4]rgb) uint32 {
	dirr := int32(color[0].r - color[1].r)
	dirg := int32(color[0].g - color[1].g)
	dirb := int32(color[0].b - color[1].b)

	vdr := archsimd.BroadcastInt32x4(dirr)
	vdg := archsimd.BroadcastInt32x4(dirg)
	vdb := archsimd.BroadcastInt32x4(dirb)

	idxB := archsimd.LoadInt8x16(&simdShuffleB)
	idxG := archsimd.LoadInt8x16(&simdShuffleG)
	idxR := archsimd.LoadInt8x16(&simdShuffleR)

	var dots [16]int32
	for i := 0; i < 16; i += 4 {
		chunk := (*[16]uint8)(unsafe.Pointer(&block[i]))
		p := archsimd.LoadUint8x16(chunk)

		vb := p.PermuteOrZero(idxB).ExtendLo4ToUint32x4().AsInt32x4()
		vg := p.PermuteOrZero(idxG).ExtendLo4ToUint32x4().AsInt32x4()
		vr := p.PermuteOrZero(idxR).ExtendLo4ToUint32x4().AsInt32x4()

		vdot := vr.Mul(vdr).Add(vg.Mul(vdg)).Add(vb.Mul(vdb))
		vdot.Store((*[4]int32)(unsafe.Pointer(&dots[i])))
	}

	var stops [4]int32
	for i := 0; i < 4; i++ {
		stops[i] = int32(color[i].r)*dirr + int32(color[i].g)*dirg + int32(color[i].b)*dirb
	}

	c0Point := (stops[1] + stops[3]) >> 1
	halfPoint := (stops[3] + stops[2]) >> 1
	c3Point := (stops[2] + stops[0]) >> 1

	var mask uint32
	for i := 15; i >= 0; i-- {
		mask <<= 2
		dot := dots[i]

		if dot < halfPoint {
			if dot < c0Point {
				mask |= 1
			} else {
				mask |= 3
			}
		} else {
			if dot < c3Point {
				mask |= 2
			} else {
				mask |= 0
			}
		}
	}

	return mask
}
