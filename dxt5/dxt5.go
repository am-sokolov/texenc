package dxt5

import (
	"encoding/binary"
	"errors"

	"github.com/am-sokolov/texenc/internal/bc1"
	"github.com/am-sokolov/texenc/internal/bc4"
)

// Quality controls the color encoding path.
type Quality uint8

const (
	// QualityFast disables dithering.
	QualityFast Quality = iota
	// QualityDither enables Floyd–Steinberg dithering during color endpoint selection.
	QualityDither
)

// AlphaQuality controls the endpoint search strategy used for the alpha block.
type AlphaQuality uint8

const (
	// AlphaQualityFast uses a min/max endpoint fit (fastest).
	AlphaQualityFast AlphaQuality = iota
	// AlphaQualityNormal searches endpoints among the block's unique values.
	AlphaQualityNormal
	// AlphaQualityBetter adds a local probe around the best endpoints.
	AlphaQualityBetter
	// AlphaQualityUber uses a larger local probe radius.
	AlphaQualityUber
)

// Compressor selects the color compressor backend.
type Compressor uint8

const (
	// CompressorRYG uses the RYG DXT compressor (fast; current default).
	CompressorRYG Compressor = iota
	// CompressorCRNF uses crnlib's fast compressor (dxt_fast).
	CompressorCRNF
	// CompressorCRN uses crnlib's high-quality compressor.
	CompressorCRN
)

// CRNQuality selects the quality preset used by the CRN compressor backend
// (Options.Compressor == CompressorCRN).
type CRNQuality uint8

const (
	// CRNQualityDefault uses the upstream default (Uber).
	CRNQualityDefault CRNQuality = iota
	CRNQualitySuperFast
	CRNQualityFast
	CRNQualityNormal
	CRNQualityBetter
	CRNQualityUber
)

// Options controls BC3/DXT5 encoding.
type Options struct {
	// Compressor selects the color encoder backend.
	Compressor Compressor
	// Quality controls the color endpoint selection (and optionally dithering).
	Quality Quality
	// AlphaQuality controls the alpha block endpoint search strategy.
	AlphaQuality AlphaQuality
	// UseBothAlphaBlockTypes tries both DXT5 alpha block types per block (slower,
	// potentially better quality).
	UseBothAlphaBlockTypes bool

	// FastColorRefine enables the dxt_fast endpoint refiner.
	// It matches crnlib's CRNF path when using quality >= Normal.
	FastColorRefine bool

	// CRN* options are used only when Compressor is CompressorCRN.
	CRNQuality CRNQuality

	// CRNDisablePerceptual disables CRN's perceptual metric (enabled by default in crnlib).
	CRNDisablePerceptual bool
	CRNGrayscaleSampling bool
	// CRNDisableEndpointCaching disables endpoint caching (enabled by default in crnlib).
	CRNDisableEndpointCaching bool
	// CRNColorWeights overrides per-channel weights (0 uses the default of 1).
	CRNColorWeights [3]int
}

func (o Options) qualityFlag() int {
	if o.Quality == QualityDither {
		return 1
	}
	return 0
}

const maxInt = int(^uint(0) >> 1)

// EncodedSize returns the exact number of bytes produced by Encode for the
// given dimensions, or 0 if the inputs are invalid or would overflow.
func EncodedSize(width, height int) int {
	if width <= 0 || height <= 0 {
		return 0
	}
	need, err := encodedSizeChecked(width, height)
	if err != nil {
		return 0
	}
	return need
}

// Encode compresses an RGBA8 image into BC3/DXT5 blocks.
//
// The source pixels must be in RGBA order with 4 bytes per pixel and row-major
// layout. The returned slice contains 16-byte BC3 blocks in row-major order.
//
// If dst has enough capacity, it will be reused; otherwise a new slice is
// allocated. On error, the returned slice is nil.
func Encode(dst []byte, rgba []byte, width, height, stride int, opts Options) ([]byte, error) {
	if width <= 0 || height <= 0 {
		return nil, errors.New("dxt5: width/height must be > 0")
	}
	if stride <= 0 {
		return nil, errors.New("dxt5: stride must be > 0")
	}

	widthBytes, overflow := mulUint64(uint64(width), 4)
	if overflow || widthBytes > uint64(maxInt) {
		return nil, errors.New("dxt5: width too large")
	}
	if stride < int(widthBytes) {
		return nil, errors.New("dxt5: stride too small for width")
	}

	required, err := requiredRGBABytes(width, height, stride)
	if err != nil {
		return nil, err
	}
	if uint64(len(rgba)) < required {
		return nil, errors.New("dxt5: rgba slice too small for height/stride")
	}

	need, err := encodedSizeChecked(width, height)
	if err != nil {
		return nil, err
	}
	if cap(dst) < need {
		dst = make([]byte, need)
	} else {
		dst = dst[:need]
	}

	quality := opts.qualityFlag()
	alphaQuality := opts.AlphaQuality
	useBothAlphaBlockTypes := opts.UseBothAlphaBlockTypes
	compressor := opts.Compressor
	fastRefine := opts.FastColorRefine
	var blockPixels [16]pixel
	outOfs := 0

	var crnOptimizer bc1.Optimizer
	var crnColor crnColorOptions
	if compressor == CompressorCRN {
		alphaQuality = alphaQualityFromCRNQuality(opts.CRNQuality)
		crnColor = crnColorOptionsFromOptions(opts)
	}

	if (width&3) == 0 && (height&3) == 0 {
		for by := 0; by < height; by += 4 {
			rowBase := by * stride
			for bx := 0; bx < width; bx += 4 {
				loadBlockRGBAInBounds(&blockPixels, rgba, stride, rowBase+bx*4)
				if compressor == CompressorCRN {
					compressDXT5BlockCRN(dst[outOfs:outOfs+16], &blockPixels, uint32(outOfs/16), alphaQuality, useBothAlphaBlockTypes, &crnOptimizer, crnColor)
				} else {
					compressDXT5Block(dst[outOfs:outOfs+16], &blockPixels, quality, alphaQuality, useBothAlphaBlockTypes, compressor, fastRefine)
				}
				outOfs += 16
			}
		}
	} else {
		for by := 0; by < height; by += 4 {
			for bx := 0; bx < width; bx += 4 {
				if (bx+4 <= width) && (by+4 <= height) {
					loadBlockRGBAInBounds(&blockPixels, rgba, stride, by*stride+bx*4)
				} else {
					loadBlockRGBA(&blockPixels, rgba, width, height, stride, bx, by)
				}
				if compressor == CompressorCRN {
					compressDXT5BlockCRN(dst[outOfs:outOfs+16], &blockPixels, uint32(outOfs/16), alphaQuality, useBothAlphaBlockTypes, &crnOptimizer, crnColor)
				} else {
					compressDXT5Block(dst[outOfs:outOfs+16], &blockPixels, quality, alphaQuality, useBothAlphaBlockTypes, compressor, fastRefine)
				}
				outOfs += 16
			}
		}
	}

	return dst, nil
}

// EncodeBlock encodes a single 4x4 RGBA block in row-major order.
func EncodeBlock(dst *[16]byte, blockRGBA *[64]byte, opts Options) {
	var blockPixels [16]pixel
	for i := 0; i < 16; i++ {
		j := i * 4
		r := blockRGBA[j+0]
		g := blockRGBA[j+1]
		b := blockRGBA[j+2]
		a := blockRGBA[j+3]
		blockPixels[i] = newPixel(b, g, r, a)
	}
	if opts.Compressor == CompressorCRN {
		var crnOptimizer bc1.Optimizer
		compressDXT5BlockCRN(dst[:], &blockPixels, 0, alphaQualityFromCRNQuality(opts.CRNQuality), opts.UseBothAlphaBlockTypes, &crnOptimizer, crnColorOptionsFromOptions(opts))
		return
	}
	compressDXT5Block(dst[:], &blockPixels, opts.qualityFlag(), opts.AlphaQuality, opts.UseBothAlphaBlockTypes, opts.Compressor, opts.FastColorRefine)
}

func loadBlockRGBA(dst *[16]pixel, rgba []byte, width, height, stride, x0, y0 int) {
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
			r := rgba[p+0]
			g := rgba[p+1]
			b := rgba[p+2]
			a := rgba[p+3]
			dst[i] = newPixel(b, g, r, a)
		}
	}
}

func loadBlockRGBAInBounds(dst *[16]pixel, rgba []byte, stride, base int) {
	r0 := rgba[base : base+16]
	r1 := rgba[base+stride : base+stride+16]
	r2 := rgba[base+2*stride : base+2*stride+16]
	r3 := rgba[base+3*stride : base+3*stride+16]

	dst[0] = pixel{b: r0[2], g: r0[1], r: r0[0], a: r0[3]}
	dst[1] = pixel{b: r0[6], g: r0[5], r: r0[4], a: r0[7]}
	dst[2] = pixel{b: r0[10], g: r0[9], r: r0[8], a: r0[11]}
	dst[3] = pixel{b: r0[14], g: r0[13], r: r0[12], a: r0[15]}

	dst[4] = pixel{b: r1[2], g: r1[1], r: r1[0], a: r1[3]}
	dst[5] = pixel{b: r1[6], g: r1[5], r: r1[4], a: r1[7]}
	dst[6] = pixel{b: r1[10], g: r1[9], r: r1[8], a: r1[11]}
	dst[7] = pixel{b: r1[14], g: r1[13], r: r1[12], a: r1[15]}

	dst[8] = pixel{b: r2[2], g: r2[1], r: r2[0], a: r2[3]}
	dst[9] = pixel{b: r2[6], g: r2[5], r: r2[4], a: r2[7]}
	dst[10] = pixel{b: r2[10], g: r2[9], r: r2[8], a: r2[11]}
	dst[11] = pixel{b: r2[14], g: r2[13], r: r2[12], a: r2[15]}

	dst[12] = pixel{b: r3[2], g: r3[1], r: r3[0], a: r3[3]}
	dst[13] = pixel{b: r3[6], g: r3[5], r: r3[4], a: r3[7]}
	dst[14] = pixel{b: r3[10], g: r3[9], r: r3[8], a: r3[11]}
	dst[15] = pixel{b: r3[14], g: r3[13], r: r3[12], a: r3[15]}
}

type pixel struct {
	b, g, r, a uint8
}

func newPixel(b, g, r, a uint8) pixel {
	return pixel{
		b: b,
		g: g,
		r: r,
		a: a,
	}
}

func mul8bit(a, b int) int {
	t := a*b + 128
	return (t + (t >> 8)) >> 8
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func clampInt(x, lo, hi int) int {
	if x < lo {
		return lo
	}
	if x > hi {
		return hi
	}
	return x
}

var (
	expand5    [32]uint8
	expand6    [64]uint8
	oMatch5    [256][2]uint8
	oMatch6    [256][2]uint8
	oMatch5_3  [256][2]uint8
	oMatch6_3  [256][2]uint8
	quantRBTab [256 + 16]uint8
	quantGTab  [256 + 16]uint8
	alphaIndex [256][256]uint8
)

func init() {
	initTables()
}

func initTables() {
	for i := range expand5 {
		expand5[i] = uint8((i << 3) | (i >> 2))
	}
	for i := range expand6 {
		expand6[i] = uint8((i << 2) | (i >> 4))
	}

	for i := 0; i < 256+16; i++ {
		v := clampInt(i-8, 0, 255)
		quantRBTab[i] = expand5[mul8bit(v, 31)]
		quantGTab[i] = expand6[mul8bit(v, 63)]
	}

	prepareOptTable4(&oMatch5, expand5[:], 32)
	prepareOptTable4(&oMatch6, expand6[:], 64)
	prepareOptTable3(&oMatch5_3, expand5[:], 32)
	prepareOptTable3(&oMatch6_3, expand6[:], 64)

	for dist := 0; dist < 256; dist++ {
		dist4 := dist * 4
		dist2 := dist * 2
		half := dist >> 1

		for delta := 0; delta < 256; delta++ {
			a := delta*7 + half
			ind := 0

			t := (dist4 - a) >> 31
			ind = t & 4
			a -= dist4 & t

			t = (dist2 - a) >> 31
			ind += t & 2
			a -= dist2 & t

			t = (dist - a) >> 31
			ind += t & 1

			ind = -ind & 7
			if ind < 2 {
				ind ^= 1
			}

			alphaIndex[dist][delta] = uint8(ind)
		}
	}
}

func prepareOptTable4(dst *[256][2]uint8, expand []uint8, size int) {
	for i := 0; i < 256; i++ {
		bestErr := 256
		bestMax, bestMin := 0, 0
		for min := 0; min < size; min++ {
			mine := int(expand[min])
			for max := 0; max < size; max++ {
				maxe := int(expand[max])
				err := abs(((maxe*2 + mine) / 3) - i)
				err += (abs(maxe-mine) * 8) >> 8
				if err < bestErr {
					bestErr = err
					bestMax = max
					bestMin = min
				}
			}
		}
		dst[i][0] = uint8(bestMax)
		dst[i][1] = uint8(bestMin)
	}
}

func prepareOptTable3(dst *[256][2]uint8, expand []uint8, size int) {
	for i := 0; i < 256; i++ {
		bestErr := 256
		bestMax, bestMin := 0, 0
		for min := 0; min < size; min++ {
			mine := int(expand[min])
			for max := 0; max < size; max++ {
				maxe := int(expand[max])
				err := abs(((mine + maxe) >> 1) - i)
				err += (abs(maxe-mine) * 8) >> 8
				if err < bestErr {
					bestErr = err
					bestMax = max
					bestMin = min
				}
			}
		}
		dst[i][0] = uint8(bestMax)
		dst[i][1] = uint8(bestMin)
	}
}

type rgb struct{ r, g, b int }

func rgbFrom565(v uint16) rgb {
	r5 := (v & 0xF800) >> 11
	g6 := (v & 0x07E0) >> 5
	b5 := (v & 0x001F) >> 0

	return rgb{
		r: int(expand5[r5]),
		g: int(expand6[g6]),
		b: int(expand5[b5]),
	}
}

func (p rgb) as565() uint16 {
	return uint16(mul8bit(p.r, 31))<<11 | uint16(mul8bit(p.g, 63))<<5 | uint16(mul8bit(p.b, 31))
}

func lerpRGB(p1, p2 rgb, f int) rgb {
	return rgb{
		r: p1.r + mul8bit(p2.r-p1.r, f),
		g: p1.g + mul8bit(p2.g-p1.g, f),
		b: p1.b + mul8bit(p2.b-p1.b, f),
	}
}

func evalColors(dst *[4]rgb, c0, c1 uint16) {
	dst[0] = rgbFrom565(c0)
	dst[1] = rgbFrom565(c1)
	dst[2] = lerpRGB(dst[0], dst[1], 0x55)
	dst[3] = lerpRGB(dst[0], dst[1], 0xAA)
}

func ditherBlock(dst *[16]pixel, block *[16]pixel) {
	var err [8]int
	ep1 := err[:4]
	ep2 := err[4:]

	for ch := 0; ch < 3; ch++ {
		var quant []uint8
		if ch == 1 {
			quant = quantGTab[:]
		} else {
			quant = quantRBTab[:]
		}

		for i := range err {
			err[i] = 0
		}

		for y := 0; y < 4; y++ {
			base := y * 4

			p0 := component(block[base+0], ch)
			dstComp(dst, base+0, ch, quantIndex(quant, p0, (3*ep2[1]+5*ep2[0])>>4))
			ep1[0] = p0 - component(dst[base+0], ch)

			p1 := component(block[base+1], ch)
			dstComp(dst, base+1, ch, quantIndex(quant, p1, (7*ep1[0]+3*ep2[2]+5*ep2[1]+ep2[0])>>4))
			ep1[1] = p1 - component(dst[base+1], ch)

			p2 := component(block[base+2], ch)
			dstComp(dst, base+2, ch, quantIndex(quant, p2, (7*ep1[1]+3*ep2[3]+5*ep2[2]+ep2[1])>>4))
			ep1[2] = p2 - component(dst[base+2], ch)

			p3 := component(block[base+3], ch)
			dstComp(dst, base+3, ch, quantIndex(quant, p3, (7*ep1[2]+5*ep2[3]+ep2[2])>>4))
			ep1[3] = p3 - component(dst[base+3], ch)

			ep1, ep2 = ep2, ep1
		}
	}
}

func quantIndex(quant []uint8, p, delta int) uint8 {
	idx := p + delta + 8
	if idx < 0 {
		idx = 0
	} else if idx >= len(quant) {
		idx = len(quant) - 1
	}
	return quant[idx]
}

func component(p pixel, ch int) int {
	switch ch {
	case 0:
		return int(p.b)
	case 1:
		return int(p.g)
	default:
		return int(p.r)
	}
}

func dstComp(dst *[16]pixel, i, ch int, v uint8) {
	switch ch {
	case 0:
		dst[i].b = v
	case 1:
		dst[i].g = v
	default:
		dst[i].r = v
	}
}

var useSIMDNoDither bool

var (
	refineW1Tab = [4]int{3, 0, 2, 1}
	refineProds = [4]int{0x090000, 0x000900, 0x040102, 0x010402}
)

func matchColorsBlock(block *[16]pixel, color *[4]rgb, dither bool) uint32 {
	if !dither {
		if useSIMDNoDither {
			return matchColorsBlockNoDitherSIMD(block, color)
		}
		return matchColorsBlockNoDitherScalar(block, color)
	}

	return matchColorsBlockDitherScalar(block, color)
}

func matchColorsBlockNoDitherScalar(block *[16]pixel, color *[4]rgb) uint32 {
	dirr := int32(color[0].r - color[1].r)
	dirg := int32(color[0].g - color[1].g)
	dirb := int32(color[0].b - color[1].b)

	s0 := int32(color[0].r)*dirr + int32(color[0].g)*dirg + int32(color[0].b)*dirb
	s1 := int32(color[1].r)*dirr + int32(color[1].g)*dirg + int32(color[1].b)*dirb
	s2 := int32(color[2].r)*dirr + int32(color[2].g)*dirg + int32(color[2].b)*dirb
	s3 := int32(color[3].r)*dirr + int32(color[3].g)*dirg + int32(color[3].b)*dirb

	c0Point := (s1 + s3) >> 1
	halfPoint := (s3 + s2) >> 1
	c3Point := (s2 + s0) >> 1

	var mask uint32
	for i := 15; i >= 0; i-- {
		mask <<= 2
		p := block[i]
		dot := int32(p.r)*dirr + int32(p.g)*dirg + int32(p.b)*dirb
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

func matchColorsBlockDitherScalar(block *[16]pixel, color *[4]rgb) uint32 {
	dirr := color[0].r - color[1].r
	dirg := color[0].g - color[1].g
	dirb := color[0].b - color[1].b

	var dots [16]int
	for i := 0; i < 16; i++ {
		dots[i] = int(block[i].r)*dirr + int(block[i].g)*dirg + int(block[i].b)*dirb
	}

	var stops [4]int
	for i := 0; i < 4; i++ {
		stops[i] = color[i].r*dirr + color[i].g*dirg + color[i].b*dirb
	}

	c0Point := (stops[1] + stops[3]) >> 1
	halfPoint := (stops[3] + stops[2]) >> 1
	c3Point := (stops[2] + stops[0]) >> 1

	var err [8]int
	ep1 := err[:4]
	ep2 := err[4:]
	for i := range err {
		err[i] = 0
	}

	c0Point <<= 4
	halfPoint <<= 4
	c3Point <<= 4

	var mask uint32
	dp := dots[:]

	for y := 0; y < 4; y++ {
		var lmask uint32

		dot := (dp[0] << 4) + (3*ep2[1] + 5*ep2[0])
		step := chooseStep(dot, c0Point, halfPoint, c3Point)
		ep1[0] = dp[0] - stops[step]
		lmask = uint32(step)

		dot = (dp[1] << 4) + (7*ep1[0] + 3*ep2[2] + 5*ep2[1] + ep2[0])
		step = chooseStep(dot, c0Point, halfPoint, c3Point)
		ep1[1] = dp[1] - stops[step]
		lmask |= uint32(step) << 2

		dot = (dp[2] << 4) + (7*ep1[1] + 3*ep2[3] + 5*ep2[2] + ep2[1])
		step = chooseStep(dot, c0Point, halfPoint, c3Point)
		ep1[2] = dp[2] - stops[step]
		lmask |= uint32(step) << 4

		dot = (dp[3] << 4) + (7*ep1[2] + 5*ep2[3] + ep2[2])
		step = chooseStep(dot, c0Point, halfPoint, c3Point)
		ep1[3] = dp[3] - stops[step]
		lmask |= uint32(step) << 6

		ep1, ep2 = ep2, ep1
		dp = dp[4:]
		mask |= lmask << (y * 8)
	}

	return mask
}

func chooseStep(dot, c0Point, halfPoint, c3Point int) int {
	if dot < halfPoint {
		if dot < c0Point {
			return 1
		}
		return 3
	}
	if dot < c3Point {
		return 2
	}
	return 0
}

func optimizeColorsBlock(block *[16]pixel) (max16, min16 uint16) {
	const nIterPower = 4

	sumR := int(block[0].r)
	sumG := int(block[0].g)
	sumB := int(block[0].b)

	minR, maxR := sumR, sumR
	minG, maxG := sumG, sumG
	minB, maxB := sumB, sumB

	for i := 1; i < 16; i++ {
		r := int(block[i].r)
		g := int(block[i].g)
		b := int(block[i].b)

		sumR += r
		sumG += g
		sumB += b

		if r < minR {
			minR = r
		} else if r > maxR {
			maxR = r
		}

		if g < minG {
			minG = g
		} else if g > maxG {
			maxG = g
		}

		if b < minB {
			minB = b
		} else if b > maxB {
			maxB = b
		}
	}

	muR := (sumR + 8) >> 4
	muG := (sumG + 8) >> 4
	muB := (sumB + 8) >> 4

	cov00 := 0
	cov01 := 0
	cov02 := 0
	cov11 := 0
	cov12 := 0
	cov22 := 0
	for i := 0; i < 16; i++ {
		r := int(block[i].r) - muR
		g := int(block[i].g) - muG
		b := int(block[i].b) - muB

		cov00 += r * r
		cov01 += r * g
		cov02 += r * b
		cov11 += g * g
		cov12 += g * b
		cov22 += b * b
	}

	inv255 := float32(1.0 / 255.0)
	covf00 := float32(cov00) * inv255
	covf01 := float32(cov01) * inv255
	covf02 := float32(cov02) * inv255
	covf11 := float32(cov11) * inv255
	covf12 := float32(cov12) * inv255
	covf22 := float32(cov22) * inv255

	vfr := float32(maxR - minR)
	vfg := float32(maxG - minG)
	vfb := float32(maxB - minB)

	for iter := 0; iter < nIterPower; iter++ {
		r := vfr*covf00 + vfg*covf01 + vfb*covf02
		g := vfr*covf01 + vfg*covf11 + vfb*covf12
		b := vfr*covf02 + vfg*covf12 + vfb*covf22
		vfr, vfg, vfb = r, g, b
	}

	magn := vfr
	if magn < 0 {
		magn = -magn
	}
	if x := vfg; x < 0 {
		x = -x
		if x > magn {
			magn = x
		}
	} else if x > magn {
		magn = x
	}
	if x := vfb; x < 0 {
		x = -x
		if x > magn {
			magn = x
		}
	} else if x > magn {
		magn = x
	}

	var vR, vG, vB int
	if magn < 4.0 {
		vR = 148
		vG = 300
		vB = 58
	} else {
		scale := 512.0 / magn
		vR = int(vfr * scale)
		vG = int(vfg * scale)
		vB = int(vfb * scale)
	}

	minp := block[0]
	maxp := block[0]
	mind := int(minp.r)*vR + int(minp.g)*vG + int(minp.b)*vB
	maxd := mind
	for i := 1; i < 16; i++ {
		dot := int(block[i].r)*vR + int(block[i].g)*vG + int(block[i].b)*vB
		if dot < mind {
			mind = dot
			minp = block[i]
		}
		if dot > maxd {
			maxd = dot
			maxp = block[i]
		}
	}

	max16 = rgb{r: int(maxp.r), g: int(maxp.g), b: int(maxp.b)}.as565()
	min16 = rgb{r: int(minp.r), g: int(minp.g), b: int(minp.b)}.as565()
	return max16, min16
}

func refineBlock(block *[16]pixel, max16, min16 *uint16, mask uint32) bool {
	akku := 0
	at1r, at1g, at1b := 0, 0, 0
	at2r, at2g, at2b := 0, 0, 0

	cm := mask
	for i := 0; i < 16; i++ {
		step := int(cm & 3)
		cm >>= 2

		w1 := refineW1Tab[step]
		r := int(block[i].r)
		g := int(block[i].g)
		b := int(block[i].b)

		akku += refineProds[step]
		at1r += w1 * r
		at1g += w1 * g
		at1b += w1 * b
		at2r += r
		at2g += g
		at2b += b
	}

	at2r = 3*at2r - at1r
	at2g = 3*at2g - at1g
	at2b = 3*at2b - at1b

	xx := akku >> 16
	yy := (akku >> 8) & 0xFF
	xy := akku & 0xFF

	if yy == 0 || xx == 0 || xx*yy == xy*xy {
		return false
	}

	den := float32(xx*yy - xy*xy)
	frb := float32(3.0*31.0) / 255.0 / den
	fg := frb * float32(63.0/31.0)

	oldMin := *min16
	oldMax := *max16

	mx := uint16(clampInt(int(float32(at1r*yy-at2r*xy)*frb+0.5), 0, 31))<<11 |
		uint16(clampInt(int(float32(at1g*yy-at2g*xy)*fg+0.5), 0, 63))<<5 |
		uint16(clampInt(int(float32(at1b*yy-at2b*xy)*frb+0.5), 0, 31))<<0

	mn := uint16(clampInt(int(float32(at2r*xx-at1r*xy)*frb+0.5), 0, 31))<<11 |
		uint16(clampInt(int(float32(at2g*xx-at1g*xy)*fg+0.5), 0, 63))<<5 |
		uint16(clampInt(int(float32(at2b*xx-at1b*xy)*frb+0.5), 0, 31))<<0

	*max16 = mx
	*min16 = mn
	return oldMin != mn || oldMax != mx
}

func compressColorBlock(dst []byte, block *[16]pixel, quality int) {
	constant := true
	first := block[0]
	for i := 1; i < 16; i++ {
		if block[i] != first {
			constant = false
			break
		}
	}

	var min16, max16 uint16
	var mask uint32
	var colors [4]rgb
	var dblock [16]pixel

	if !constant {
		var srcForPCA *[16]pixel = block
		if quality != 0 {
			for i := range dblock {
				dblock[i].a = 0
			}
			ditherBlock(&dblock, block)
			srcForPCA = &dblock
		}

		max16, min16 = optimizeColorsBlock(srcForPCA)
		if max16 != min16 {
			evalColors(&colors, max16, min16)
			mask = matchColorsBlock(block, &colors, quality != 0)
		} else {
			mask = 0
		}

		if refineBlock(srcForPCA, &max16, &min16, mask) {
			if max16 != min16 {
				evalColors(&colors, max16, min16)
				mask = matchColorsBlock(block, &colors, quality != 0)
			} else {
				mask = 0
			}
		}
	} else {
		r := block[0].r
		g := block[0].g
		b := block[0].b

		mask = 0xAAAAAAAA
		max16 = uint16(oMatch5[r][0])<<11 | uint16(oMatch6[g][0])<<5 | uint16(oMatch5[b][0])
		min16 = uint16(oMatch5[r][1])<<11 | uint16(oMatch6[g][1])<<5 | uint16(oMatch5[b][1])
	}

	if max16 < min16 {
		max16, min16 = min16, max16
		mask ^= 0x55555555
	}

	binary.LittleEndian.PutUint16(dst[0:2], max16)
	binary.LittleEndian.PutUint16(dst[2:4], min16)
	binary.LittleEndian.PutUint32(dst[4:8], mask)
}

func compressAlphaBlockFast(dst []byte, block *[16]pixel) {
	minA := int(block[0].a)
	maxA := minA
	for i := 1; i < 16; i++ {
		a := int(block[i].a)
		if a < minA {
			minA = a
		}
		if a > maxA {
			maxA = a
		}
	}

	dst[0] = uint8(maxA)
	dst[1] = uint8(minA)

	dist := maxA - minA

	minAu8 := uint8(minA)
	var packed uint64
	for i := 0; i < 16; i++ {
		ind := alphaIndex[dist][block[i].a-minAu8]
		packed |= uint64(ind) << uint(i*3)
	}

	dst[2] = uint8(packed)
	dst[3] = uint8(packed >> 8)
	dst[4] = uint8(packed >> 16)
	dst[5] = uint8(packed >> 24)
	dst[6] = uint8(packed >> 32)
	dst[7] = uint8(packed >> 40)
}

func compressAlphaBlock(dst []byte, block *[16]pixel, quality AlphaQuality, useBothBlockTypes bool) {
	switch quality {
	case AlphaQualityNormal, AlphaQualityBetter, AlphaQualityUber:
		var alphaBlock [16]uint8
		for i := 0; i < 16; i++ {
			alphaBlock[i] = block[i].a
		}

		bc4Quality := bc4.QualityNormal
		if quality == AlphaQualityBetter {
			bc4Quality = bc4.QualityBetter
		} else if quality == AlphaQualityUber {
			bc4Quality = bc4.QualityUber
		}

		bc4.CompressOptimized(dst, &alphaBlock, bc4.OptimizeOptions{
			Quality:           bc4Quality,
			UseBothBlockTypes: useBothBlockTypes,
		})
	default:
		compressAlphaBlockFast(dst, block)
	}
}

func compressDXT5Block(dst []byte, block *[16]pixel, quality int, alphaQuality AlphaQuality, useBothAlphaBlockTypes bool, compressor Compressor, fastRefine bool) {
	compressAlphaBlock(dst[:8], block, alphaQuality, useBothAlphaBlockTypes)
	switch compressor {
	case CompressorCRNF:
		compressColorBlockFast(dst[8:16], block, fastRefine)
	default:
		compressColorBlock(dst[8:16], block, quality)
	}
}

func encodedSizeChecked(width, height int) (int, error) {
	blocksX := (uint64(width) + 3) / 4
	blocksY := (uint64(height) + 3) / 4
	blocks, overflow := mulUint64(blocksX, blocksY)
	if overflow {
		return 0, errors.New("dxt5: dimensions too large")
	}
	need, overflow := mulUint64(blocks, 16)
	if overflow || need > uint64(maxInt) {
		return 0, errors.New("dxt5: dimensions too large")
	}
	return int(need), nil
}

func requiredRGBABytes(width, height, stride int) (uint64, error) {
	widthBytes, overflow := mulUint64(uint64(width), 4)
	if overflow || widthBytes > uint64(maxInt) {
		return 0, errors.New("dxt5: width too large")
	}
	base, overflow := mulUint64(uint64(stride), uint64(height-1))
	if overflow {
		return 0, errors.New("dxt5: dimensions too large")
	}
	total, overflow := addUint64(base, widthBytes)
	if overflow || total > uint64(maxInt) {
		return 0, errors.New("dxt5: dimensions too large")
	}
	return total, nil
}

func mulUint64(a, b uint64) (uint64, bool) {
	if a == 0 || b == 0 {
		return 0, false
	}
	const max = ^uint64(0)
	if a > max/b {
		return 0, true
	}
	return a * b, false
}

func addUint64(a, b uint64) (uint64, bool) {
	const max = ^uint64(0)
	if a > max-b {
		return 0, true
	}
	return a + b, false
}
