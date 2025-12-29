package etc1

import (
	"errors"
)

// Quality controls the encoder's search effort.
type Quality uint8

const (
	// QualityLow is the fastest/lowest-quality preset.
	QualityLow Quality = iota
	// QualityMedium is a balanced preset.
	QualityMedium
	// QualityHigh is the slowest/highest-quality preset.
	QualityHigh
)

// Options controls ETC1 encoding.
type Options struct {
	Quality Quality
	// Dither enables Floyd–Steinberg dithering during 5:5:5 quantization.
	Dither bool
}

// EncodedSize returns the exact number of bytes produced by Encode for the
// given dimensions, or 0 if the inputs are invalid.
func EncodedSize(width, height int) int {
	if width <= 0 || height <= 0 {
		return 0
	}
	blocksX := (width + 3) / 4
	blocksY := (height + 3) / 4
	return blocksX * blocksY * 8
}

// Encode compresses an RGBA8 image into ETC1 blocks.
//
// The source pixels must be in RGBA order with 4 bytes per pixel and row-major
// layout. The returned slice contains 8-byte ETC1 blocks in row-major order.
//
// The alpha channel is ignored.
//
// If dst has enough capacity, it will be reused; otherwise a new slice is
// allocated. On error, the returned slice is nil.
func Encode(dst []byte, rgba []byte, width, height, stride int, opts Options) ([]byte, error) {
	if width <= 0 || height <= 0 {
		return nil, errors.New("etc1: width/height must be > 0")
	}
	if stride <= 0 {
		return nil, errors.New("etc1: stride must be > 0")
	}
	if stride < width*4 {
		return nil, errors.New("etc1: stride too small for width")
	}
	if len(rgba) < stride*height {
		return nil, errors.New("etc1: rgba slice too small for height/stride")
	}

	need := EncodedSize(width, height)
	if cap(dst) < need {
		dst = make([]byte, need)
	} else {
		dst = dst[:need]
	}

	var block [16]rgb8
	var dithered [16]rgb8

	outOfs := 0
	for by := 0; by < height; by += 4 {
		for bx := 0; bx < width; bx += 4 {
			loadBlockRGB(&block, rgba, width, height, stride, bx, by)
			src := &block
			if opts.Dither {
				ditherBlock555(&dithered, &block)
				src = &dithered
			}

			var out [8]byte
			encodeBlock(&out, src, opts.Quality)
			copy(dst[outOfs:outOfs+8], out[:])
			outOfs += 8
		}
	}

	return dst, nil
}

// EncodeBlock encodes a single 4x4 RGBA block in row-major order.
// The alpha channel is ignored.
func EncodeBlock(dst *[8]byte, blockRGBA *[64]byte, opts Options) {
	var block [16]rgb8
	for i := 0; i < 16; i++ {
		j := i * 4
		block[i] = rgb8{
			r: int(blockRGBA[j+0]),
			g: int(blockRGBA[j+1]),
			b: int(blockRGBA[j+2]),
		}
	}
	if opts.Dither {
		var dithered [16]rgb8
		ditherBlock555(&dithered, &block)
		encodeBlock(dst, &dithered, opts.Quality)
		return
	}
	encodeBlock(dst, &block, opts.Quality)
}

type rgb8 struct{ r, g, b int }

func loadBlockRGB(dst *[16]rgb8, rgba []byte, width, height, stride, x0, y0 int) {
	for y := 0; y < 4; y++ {
		yy := y0 + y
		if yy >= height {
			yy = height - 1
		}
		row := yy * stride
		for x := 0; x < 4; x++ {
			xx := x0 + x
			if xx >= width {
				xx = width - 1
			}
			i := y*4 + x
			p := row + xx*4
			dst[i] = rgb8{
				r: int(rgba[p+0]),
				g: int(rgba[p+1]),
				b: int(rgba[p+2]),
			}
		}
	}
}

func clampByte(v int) int {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return v
}

func mul8bit(a, b int) int {
	t := a*b + 128
	return (t + (t >> 8)) >> 8
}

var (
	quant5Tab [256 + 16]uint8
)

func init() {
	for i := 0; i < 256+16; i++ {
		v := i - 8
		if v < 0 {
			v = 0
		} else if v > 255 {
			v = 255
		}
		c5 := mul8bit(v, 31)
		quant5Tab[i] = uint8((c5 << 3) | (c5 >> 2))
	}
}

func ditherBlock555(dst *[16]rgb8, block *[16]rgb8) {
	var err [8]int
	ep1 := err[:4]
	ep2 := err[4:]

	for ch := 0; ch < 3; ch++ {
		for i := range err {
			err[i] = 0
		}

		for y := 0; y < 4; y++ {
			base := y * 4

			p0 := channel(block[base+0], ch)
			setChannel(dst, base+0, ch, ditherQuant(p0, (3*ep2[1]+5*ep2[0])>>4))
			ep1[0] = p0 - channel(dst[base+0], ch)

			p1 := channel(block[base+1], ch)
			setChannel(dst, base+1, ch, ditherQuant(p1, (7*ep1[0]+3*ep2[2]+5*ep2[1]+ep2[0])>>4))
			ep1[1] = p1 - channel(dst[base+1], ch)

			p2 := channel(block[base+2], ch)
			setChannel(dst, base+2, ch, ditherQuant(p2, (7*ep1[1]+3*ep2[3]+5*ep2[2]+ep2[1])>>4))
			ep1[2] = p2 - channel(dst[base+2], ch)

			p3 := channel(block[base+3], ch)
			setChannel(dst, base+3, ch, ditherQuant(p3, (7*ep1[2]+5*ep2[3]+ep2[2])>>4))
			ep1[3] = p3 - channel(dst[base+3], ch)

			ep1, ep2 = ep2, ep1
		}
	}
}

func ditherQuant(p, delta int) int {
	idx := p + delta + 8
	if idx < 0 {
		idx = 0
	} else if idx >= len(quant5Tab) {
		idx = len(quant5Tab) - 1
	}
	return int(quant5Tab[idx])
}

func channel(p rgb8, ch int) int {
	switch ch {
	case 0:
		return p.r
	case 1:
		return p.g
	default:
		return p.b
	}
}

func setChannel(dst *[16]rgb8, i, ch int, v int) {
	p := dst[i]
	switch ch {
	case 0:
		p.r = v
	case 1:
		p.g = v
	default:
		p.b = v
	}
	dst[i] = p
}

var intenTables = [8][4]int{
	{-8, -2, 2, 8},
	{-17, -5, 5, 17},
	{-29, -9, 9, 29},
	{-42, -13, 13, 42},
	{-60, -18, 18, 60},
	{-80, -24, 24, 80},
	{-106, -33, 33, 106},
	{-183, -47, 47, 183},
}

var selectorIndexToETC1 = [4]uint8{3, 2, 0, 1}

type subResult struct {
	err        uint64
	unscaledR  int
	unscaledG  int
	unscaledB  int
	intenTable int
	selectors  [8]uint8
}

func encodeBlock(dst *[8]byte, block *[16]rgb8, quality Quality) {
	bestErr := uint64(^uint64(0))
	var bestFlip bool
	var bestUseColor4 bool
	var best0, best1 subResult

	var sub0, sub1 [8]rgb8
	for flip := 0; flip < 2; flip++ {
		if flip == 1 {
			copy(sub0[:], (*block)[0:8])
			copy(sub1[:], (*block)[8:16])
		} else {
			sub0 = [8]rgb8{(*block)[0], (*block)[4], (*block)[8], (*block)[12], (*block)[1], (*block)[5], (*block)[9], (*block)[13]}
			sub1 = [8]rgb8{(*block)[2], (*block)[6], (*block)[10], (*block)[14], (*block)[3], (*block)[7], (*block)[11], (*block)[15]}
		}

		for useColor4 := 0; useColor4 < 2; useColor4++ {
			r0 := optimizeSubblock(&sub0, quality, useColor4 != 0, nil)
			var constraint *subResult
			if useColor4 == 0 {
				constraint = &r0
			}
			r1 := optimizeSubblock(&sub1, quality, useColor4 != 0, constraint)

			trial := r0.err + r1.err
			if trial < bestErr {
				bestErr = trial
				bestFlip = flip == 1
				bestUseColor4 = useColor4 != 0
				best0, best1 = r0, r1
			}
		}
	}

	packBlock(dst, bestFlip, bestUseColor4, &best0, &best1)
}

func optimizeSubblock(pixels *[8]rgb8, quality Quality, useColor4 bool, constrainAgainst *subResult) subResult {
	limit := 31
	if useColor4 {
		limit = 15
	}

	var deltas []int
	switch quality {
	case QualityHigh:
		deltas = []int{-4, -3, -2, -1, 0, 1, 2, 3, 4}
	case QualityMedium:
		deltas = []int{-1, 0, 1}
	default:
		deltas = []int{0}
	}

	sumR, sumG, sumB := 0, 0, 0
	for i := 0; i < 8; i++ {
		sumR += pixels[i].r
		sumG += pixels[i].g
		sumB += pixels[i].b
	}
	avgR := (sumR + 4) >> 3
	avgG := (sumG + 4) >> 3
	avgB := (sumB + 4) >> 3

	centerR := mul8bit(avgR, limit)
	centerG := mul8bit(avgG, limit)
	centerB := mul8bit(avgB, limit)

	best := subResult{err: uint64(^uint64(0))}
	for _, db := range deltas {
		bb := centerB + db
		if bb < 0 || bb > limit {
			continue
		}
		for _, dg := range deltas {
			gg := centerG + dg
			if gg < 0 || gg > limit {
				continue
			}
			for _, dr := range deltas {
				rr := centerR + dr
				if rr < 0 || rr > limit {
					continue
				}

				if !useColor4 && constrainAgainst != nil {
					if deltaOutOfRange(rr, constrainAgainst.unscaledR) ||
						deltaOutOfRange(gg, constrainAgainst.unscaledG) ||
						deltaOutOfRange(bb, constrainAgainst.unscaledB) {
						continue
					}
				}

				trial := evaluateBase(pixels, rr, gg, bb, useColor4, best.err)
				if trial.err < best.err {
					best = trial
					if best.err == 0 {
						return best
					}

					// Try to refine the base color using the current best selectors/table.
					refined := refineBase(pixels, &best, useColor4, limit, constrainAgainst)
					if refined.err < best.err {
						best = refined
						if best.err == 0 {
							return best
						}
					}
				}
			}
		}
	}

	return best
}

func deltaOutOfRange(x, base int) bool {
	d := x - base
	return d < -4 || d > 3
}

func scaleUnscaled(v int, useColor4 bool) int {
	if useColor4 {
		return (v << 4) | v
	}
	return (v << 3) | (v >> 2)
}

func evaluateBase(pixels *[8]rgb8, ur, ug, ub int, useColor4 bool, curBest uint64) subResult {
	baseR := scaleUnscaled(ur, useColor4)
	baseG := scaleUnscaled(ug, useColor4)
	baseB := scaleUnscaled(ub, useColor4)

	best := subResult{
		err:        curBest,
		unscaledR:  ur,
		unscaledG:  ug,
		unscaledB:  ub,
		intenTable: 0,
	}

	var selectors [8]uint8
	for table := 0; table < 8; table++ {
		var colors [4]rgb8
		for s := 0; s < 4; s++ {
			d := intenTables[table][s]
			colors[s] = rgb8{
				r: clampByte(baseR + d),
				g: clampByte(baseG + d),
				b: clampByte(baseB + d),
			}
		}

		var total uint64
		for i := 0; i < 8; i++ {
			p := pixels[i]

			bestSel := uint8(0)
			bestErr := sq(p.r-colors[0].r) + sq(p.g-colors[0].g) + sq(p.b-colors[0].b)

			for s := 1; s < 4; s++ {
				e := sq(p.r-colors[s].r) + sq(p.g-colors[s].g) + sq(p.b-colors[s].b)
				if e < bestErr {
					bestErr = e
					bestSel = uint8(s)
				}
			}

			selectors[i] = bestSel
			total += uint64(bestErr)
			if total >= best.err {
				break
			}
		}

		if total < best.err {
			best.err = total
			best.intenTable = table
			best.selectors = selectors
			if best.err == 0 {
				return best
			}
		}
	}

	return best
}

func refineBase(pixels *[8]rgb8, cur *subResult, useColor4 bool, limit int, constrainAgainst *subResult) subResult {
	table := cur.intenTable
	var sumR, sumG, sumB int
	for i := 0; i < 8; i++ {
		mod := intenTables[table][cur.selectors[i]]
		sumR += pixels[i].r - mod
		sumG += pixels[i].g - mod
		sumB += pixels[i].b - mod
	}
	avgR := clampByte((sumR + 4) >> 3)
	avgG := clampByte((sumG + 4) >> 3)
	avgB := clampByte((sumB + 4) >> 3)

	ur := mul8bit(avgR, limit)
	ug := mul8bit(avgG, limit)
	ub := mul8bit(avgB, limit)

	if !useColor4 && constrainAgainst != nil {
		if deltaOutOfRange(ur, constrainAgainst.unscaledR) ||
			deltaOutOfRange(ug, constrainAgainst.unscaledG) ||
			deltaOutOfRange(ub, constrainAgainst.unscaledB) {
			return *cur
		}
	}

	return evaluateBase(pixels, ur, ug, ub, useColor4, cur.err)
}

func sq(x int) uint32 {
	if x < 0 {
		x = -x
	}
	return uint32(x * x)
}

func packBlock(dst *[8]byte, flip, useColor4 bool, r0, r1 *subResult) {
	if useColor4 {
		dst[0] = uint8((r0.unscaledR << 4) | r1.unscaledR)
		dst[1] = uint8((r0.unscaledG << 4) | r1.unscaledG)
		dst[2] = uint8((r0.unscaledB << 4) | r1.unscaledB)
	} else {
		dr := r1.unscaledR - r0.unscaledR
		dg := r1.unscaledG - r0.unscaledG
		db := r1.unscaledB - r0.unscaledB
		if dr < 0 {
			dr += 8
		}
		if dg < 0 {
			dg += 8
		}
		if db < 0 {
			db += 8
		}
		dst[0] = uint8((r0.unscaledR << 3) | dr)
		dst[1] = uint8((r0.unscaledG << 3) | dg)
		dst[2] = uint8((r0.unscaledB << 3) | db)
	}

	diffBit := uint8(0)
	if !useColor4 {
		diffBit = 1
	}
	dst[3] = (uint8(r1.intenTable) << 2) | (uint8(r0.intenTable) << 5) | (diffBit << 1)
	if flip {
		dst[3] |= 1
	}

	selector0, selector1 := packSelectors(flip, &r0.selectors, &r1.selectors)
	dst[4] = uint8(selector1 >> 8)
	dst[5] = uint8(selector1)
	dst[6] = uint8(selector0 >> 8)
	dst[7] = uint8(selector0)
}

func packSelectors(flip bool, sel0, sel1 *[8]uint8) (selector0, selector1 uint16) {
	var s0, s1 uint32
	if flip {
		for x := 3; x >= 0; x-- {
			b := selectorIndexToETC1[sel1[4+x]]
			s0 = (s0 << 1) | uint32(b&1)
			s1 = (s1 << 1) | uint32(b>>1)

			b = selectorIndexToETC1[sel1[x]]
			s0 = (s0 << 1) | uint32(b&1)
			s1 = (s1 << 1) | uint32(b>>1)

			b = selectorIndexToETC1[sel0[4+x]]
			s0 = (s0 << 1) | uint32(b&1)
			s1 = (s1 << 1) | uint32(b>>1)

			b = selectorIndexToETC1[sel0[x]]
			s0 = (s0 << 1) | uint32(b&1)
			s1 = (s1 << 1) | uint32(b>>1)
		}
		return uint16(s0), uint16(s1)
	}

	for subblock := 1; subblock >= 0; subblock-- {
		var p *[8]uint8
		if subblock == 0 {
			p = sel0
		} else {
			p = sel1
		}

		idx := 4
		for i := 0; i < 2; i++ {
			for j := 3; j >= 0; j-- {
				b := selectorIndexToETC1[p[idx+j]]
				s0 = (s0 << 1) | uint32(b&1)
				s1 = (s1 << 1) | uint32(b>>1)
			}
			idx -= 4
		}
	}

	return uint16(s0), uint16(s1)
}
