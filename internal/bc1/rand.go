package bc1

type fastRandom struct {
	jsr   uint32
	jcong uint32
}

func newFastRandom() fastRandom {
	return fastRandom{
		jsr:   0xABCD917A,
		jcong: 0x17F3DEAD,
	}
}

func (r *fastRandom) urand32() uint32 {
	r.jsr ^= r.jsr << 17
	r.jsr ^= r.jsr >> 13
	r.jsr ^= r.jsr << 5

	r.jcong = 69069*r.jcong + 1234567

	return r.jsr ^ r.jcong
}

func (r *fastRandom) frand(lo, hi float32) float32 {
	if lo >= hi {
		return lo
	}
	const norm = 1.0 / float64(0x100000000)
	v := float32(float64(lo) + float64(hi-lo)*float64(r.urand32())*norm)
	return clampFloat32(v, lo, hi)
}
