package bc1

import (
	"math"
)

// Quality controls the endpoint search effort.
type Quality uint8

const (
	// QualitySuperFast is the fastest/lowest-quality preset.
	QualitySuperFast Quality = iota
	// QualityFast is a fast preset.
	QualityFast
	// QualityNormal is a balanced preset.
	QualityNormal
	// QualityBetter spends more time searching endpoints.
	QualityBetter
	// QualityUber is the slowest/highest-quality preset.
	QualityUber
)

// Params describes a single BC1/DXT1 optimization problem.
//
// The Optimizer uses these parameters to select endpoints and per-texel
// selectors for a 4×4 block.
type Params struct {
	BlockIndex uint32
	Pixels     []ColorQuad

	DXT1AAlphaThreshold uint8

	Quality                 Quality
	PixelsHaveAlpha         bool
	UseAlphaBlocks          bool
	Perceptual              bool
	GrayscaleSampling       bool
	EndpointCaching         bool
	UseTransparentBlackHack bool
	ForceAlphaBlocks        bool
	ColorWeights            [3]int
}

// Results contains the chosen endpoints and selectors for a block.
type Results struct {
	Error     uint64
	LowColor  uint16
	HighColor uint16
	Selectors [16]uint8
	Alpha     bool
}

type uniqueColor struct {
	color  colorQuad
	weight uint8
}

type solutionCoords struct {
	low  uint16
	high uint16
}

func (c *solutionCoords) canonicalize() {
	if c.low < c.high {
		c.low, c.high = c.high, c.low
	}
}

type potentialSolution struct {
	coords        solutionCoords
	selectors     [16]uint8
	selectorCount int
	error         uint64
	alphaBlock    bool
	valid         bool
}

func (s *potentialSolution) clear() {
	s.coords = solutionCoords{}
	s.selectorCount = 0
	s.error = ^uint64(0)
	s.alphaBlock = false
	s.valid = false
}

func (s *potentialSolution) areSelectorsAllEqual() bool {
	if s.selectorCount == 0 {
		return false
	}
	first := s.selectors[0]
	for i := 1; i < s.selectorCount; i++ {
		if s.selectors[i] != first {
			return false
		}
	}
	return true
}

type Optimizer struct {
	params  *Params
	results *Results

	hasColorWeighting   bool
	perceptualMode      bool
	allPixelsGrayscale  bool
	hasTransparentPixel bool
	totalWeight         int

	uniqueColors [16]uniqueColor
	uniqueCount  int

	normColors        [16]vec3
	normColorsW       [16]vec3
	meanNormColor     vec3
	meanNormColorW    vec3
	principleAxis     vec3
	trialSolution     potentialSolution
	bestSolution      potentialSolution
	trialSelectors    [16]uint8
	uniquePacked      [64]uint16
	uniquePackedCount int
	tempUnique        [64]uniqueColor
	tempUniqueCount   int

	solutionsTried map[uint32]struct{}

	prevResults    [4]solutionCoords
	numPrevResults uint32
}

// Compute runs the optimization and returns the best found Results.
//
// The second return value is false if the inputs are invalid.
//
// Optimizer is stateful and not safe for concurrent use.
func (o *Optimizer) Compute(p Params) (Results, bool) {
	if len(p.Pixels) == 0 {
		return Results{}, false
	}

	var res Results
	o.params = &p
	o.results = &res

	o.clear()
	o.hasColorWeighting = (p.ColorWeights[0] != 1) || (p.ColorWeights[1] != 1) || (p.ColorWeights[2] != 1)
	o.perceptualMode = p.Perceptual && !o.hasColorWeighting && !p.GrayscaleSampling

	o.findUniqueColors()
	o.bestSolution.clear()

	switch {
	case o.uniqueCount == 0:
		o.handleAllTransparentBlock()
	case o.uniqueCount == 1 && !o.hasTransparentPixel:
		o.handleSolidBlock()
	default:
		if !o.handleMulticolorBlock() {
			return Results{}, false
		}
		if o.allPixelsGrayscale && o.bestSolution.error != 0 {
			// Upstream TODO.
		}
	}

	out := res
	o.params = nil
	o.results = nil
	return out, true
}

func (o *Optimizer) clear() {
	o.hasTransparentPixel = false
	o.totalWeight = 0
	o.uniqueCount = 0
	o.allPixelsGrayscale = true
	o.uniquePackedCount = 0
	o.tempUniqueCount = 0

	o.meanNormColor = vec3{}
	o.meanNormColorW = vec3{}
	o.principleAxis = vec3{}

	if o.solutionsTried == nil {
		o.solutionsTried = make(map[uint32]struct{}, 1024)
	} else {
		clear(o.solutionsTried)
	}
}

func packColorU32(c colorQuad) uint32 {
	return uint32(c[compR]) | uint32(c[compG])<<8 | uint32(c[compB])<<16 | uint32(c[compA])<<24
}

func (o *Optimizer) findUniqueColorIndex(c colorQuad) (int, bool) {
	for i := 0; i < o.uniqueCount; i++ {
		if o.uniqueColors[i].color == c {
			return i, true
		}
	}
	return 0, false
}

func (o *Optimizer) findUniqueColors() {
	o.uniqueCount = 0
	o.totalWeight = 0
	o.hasTransparentPixel = false
	o.allPixelsGrayscale = true

	alphaThresh := uint8(0)
	if o.params.PixelsHaveAlpha {
		alphaThresh = o.params.DXT1AAlphaThreshold
	}

	for i := 0; i < len(o.params.Pixels); i++ {
		c := o.params.Pixels[i]
		if alphaThresh != 0 && c[compA] < alphaThresh {
			o.hasTransparentPixel = true
			continue
		}

		if o.allPixelsGrayscale {
			r := c[compR]
			if r != c[compG] || r != c[compB] {
				o.allPixelsGrayscale = false
			}
		}

		c[compA] = 0xFF
		if idx, ok := o.findUniqueColorIndex(c); ok {
			o.uniqueColors[idx].weight++
		} else {
			if o.uniqueCount < len(o.uniqueColors) {
				o.uniqueColors[o.uniqueCount] = uniqueColor{color: c, weight: 1}
				o.uniqueCount++
			}
		}
		o.totalWeight++
	}
}

func (o *Optimizer) handleAllTransparentBlock() {
	o.results.LowColor = 0
	o.results.HighColor = 0
	o.results.Alpha = true
	o.results.Error = 0
	for i := range o.results.Selectors {
		o.results.Selectors[i] = 3
	}
}

func (o *Optimizer) handleSolidBlock() {
	r := o.uniqueColors[0].color[compR]
	g := o.uniqueColors[0].color[compG]
	b := o.uniqueColors[0].color[compB]

	lowColor := uint16(oMatch5[r][0])<<11 | uint16(oMatch6[g][0])<<5 | uint16(oMatch5[b][0])
	highColor := uint16(oMatch5[r][1])<<11 | uint16(oMatch6[g][1])<<5 | uint16(oMatch5[b][1])

	o.evaluateSolution(solutionCoords{low: lowColor, high: highColor}, false, &o.bestSolution, false)

	if o.params.UseAlphaBlocks && o.bestSolution.error != 0 {
		lowColor = uint16(oMatch5_3[r][0])<<11 | uint16(oMatch6_3[g][0])<<5 | uint16(oMatch5_3[b][0])
		highColor = uint16(oMatch5_3[r][1])<<11 | uint16(oMatch6_3[g][1])<<5 | uint16(oMatch5_3[b][1])
		o.evaluateSolution(solutionCoords{low: lowColor, high: highColor}, true, &o.bestSolution, false)
	}

	o.returnSolution(o.results, &o.bestSolution)
}

func mul8bit(a, b int) int {
	t := a*b + 128
	return (t + (t >> 8)) >> 8
}

func (o *Optimizer) computeVectors(perceptualWeights vec3) {
	o.meanNormColor = vec3{}
	o.meanNormColorW = vec3{}

	for i := 0; i < o.uniqueCount; i++ {
		c := o.uniqueColors[i].color
		weight := float32(o.uniqueColors[i].weight)

		n := vec3{float32(c[compR]) * (1.0 / 255.0), float32(c[compG]) * (1.0 / 255.0), float32(c[compB]) * (1.0 / 255.0)}
		nw := mulVec3Components(perceptualWeights, n)

		o.normColors[i] = n
		o.normColorsW[i] = nw

		o.meanNormColor = o.meanNormColor.add(n.mulScalar(weight))
		o.meanNormColorW = o.meanNormColorW.add(nw.mulScalar(weight))
	}

	if o.totalWeight != 0 {
		inv := float32(1.0 / float32(o.totalWeight))
		o.meanNormColor = o.meanNormColor.mulScalar(inv)
		o.meanNormColorW = o.meanNormColorW.mulScalar(inv)
	}

	for i := 0; i < o.uniqueCount; i++ {
		o.normColors[i] = o.normColors[i].sub(o.meanNormColor)
		o.normColorsW[i] = o.normColorsW[i].sub(o.meanNormColorW)
	}
}

func (o *Optimizer) computePCA(normColorsW vec3) {
	def := vec3{0.2837149, 0.9540631, 0.09627745}

	var cov [6]float64
	for i := 0; i < o.uniqueCount; i++ {
		v := o.normColorsW[i]
		r := float64(v[0])
		g := float64(v[1])
		b := float64(v[2])
		w := o.uniqueColors[i].weight

		if w > 1 {
			weight := float64(w)
			cov[0] += r * r * weight
			cov[1] += r * g * weight
			cov[2] += r * b * weight
			cov[3] += g * g * weight
			cov[4] += g * b * weight
			cov[5] += b * b * weight
		} else {
			cov[0] += r * r
			cov[1] += r * g
			cov[2] += r * b
			cov[3] += g * g
			cov[4] += g * b
			cov[5] += b * b
		}
	}

	vfr := 0.9
	vfg := 1.0
	vfb := 0.7

	for iter := 0; iter < 8; iter++ {
		r := vfr*cov[0] + vfg*cov[1] + vfb*cov[2]
		g := vfr*cov[1] + vfg*cov[3] + vfb*cov[4]
		b := vfr*cov[2] + vfg*cov[4] + vfb*cov[5]

		m := math.Max(math.Max(math.Abs(r), math.Abs(g)), math.Abs(b))
		if m > 1e-10 {
			inv := 1.0 / m
			r *= inv
			g *= inv
			b *= inv
		}

		delta := (vfr-r)*(vfr-r) + (vfg-g)*(vfg-g) + (vfb-b)*(vfb-b)
		vfr, vfg, vfb = r, g, b

		if iter > 2 && delta < 1e-8 {
			break
		}
	}

	len2 := vfr*vfr + vfg*vfg + vfb*vfb
	if len2 < 1e-10 {
		o.principleAxis = def
		return
	}
	invLen := 1.0 / math.Sqrt(len2)
	o.principleAxis = vec3{float32(vfr * invLen), float32(vfg * invLen), float32(vfb * invLen)}
}

func (o *Optimizer) handleMulticolorBlock() bool {
	numPasses := 1
	perceptualWeights := vec3{1, 1, 1}

	if o.perceptualMode {
		aveRedness := float32(0)
		aveBlueness := float32(0)
		aveL := float32(0)

		for i := 0; i < o.uniqueCount; i++ {
			c := o.uniqueColors[i].color
			weight := float32(o.uniqueColors[i].weight)

			l := mul8bit(int(c[compR])+int(c[compG])+int(c[compB]), 0x55)
			aveL += float32(l)
			if l < 1 {
				l = 1
			}

			scale := weight / float32(l)
			aveRedness += scale * float32(c[compR])
			aveBlueness += scale * float32(c[compB])
		}

		aveRedness /= float32(o.totalWeight)
		aveBlueness /= float32(o.totalWeight)
		aveL /= float32(o.totalWeight)

		aveL = float32(math.Min(1.0, float64(aveL*16.0/255.0)))

		p := aveL * float32(math.Pow(float64(saturateFloat32(float32(math.Max(float64(aveRedness), float64(aveBlueness)))*(1.0/3.0))), 2.75))

		if p >= 1.0 {
			numPasses = 1
		} else {
			numPasses = 2
			perceptualWeights = lerpVec3(vec3{0.212, 0.72, 0.072}, perceptualWeights, p)
		}
	}

	for pass := 0; pass < numPasses; pass++ {
		o.computeVectors(perceptualWeights)
		o.computePCA(perceptualWeights)

		o.principleAxis[0] /= perceptualWeights[0]
		o.principleAxis[1] /= perceptualWeights[1]
		o.principleAxis[2] /= perceptualWeights[2]
		o.principleAxis = o.principleAxis.normalize(vec3{0.2837149, 0.9540631, 0.09627745})

		if numPasses > 1 {
			if math.Abs(float64(o.principleAxis[0])) >= 0.795 {
				perceptualWeights = vec3{0.424, 0.6, 0.072}
			} else if math.Abs(float64(o.principleAxis[2])) >= 0.795 {
				perceptualWeights = vec3{0.212, 0.6, 0.212}
			} else {
				break
			}
		}
	}

	l := float32(1e9)
	h := float32(-1e9)
	for i := 0; i < o.uniqueCount; i++ {
		d := o.normColors[i].dot(o.principleAxis)
		if d < l {
			l = d
		}
		if d > h {
			h = d
		}
	}

	lowColor := o.meanNormColor.add(o.principleAxis.mulScalar(l))
	highColor := o.meanNormColor.add(o.principleAxis.mulScalar(h))

	if !lowColor.isWithinBounds(0, 1) {
		bounds := aabb3{min: vec3{0, 0, 0}, max: vec3{1, 1, 1}}
		var coord vec3
		var t float32
		if rayAABB(&coord, &t, ray3{origin: lowColor, dir: o.principleAxis}, bounds) == intersectSuccess {
			lowColor = coord
		}
	}

	if !highColor.isWithinBounds(0, 1) {
		bounds := aabb3{min: vec3{0, 0, 0}, max: vec3{1, 1, 1}}
		var coord vec3
		var t float32
		negAxis := vec3{-o.principleAxis[0], -o.principleAxis[1], -o.principleAxis[2]}
		if rayAABB(&coord, &t, ray3{origin: highColor, dir: negAxis}, bounds) == intersectSuccess {
			highColor = coord
		}
	}

	return o.optimizeEndpoints(lowColor, highColor)
}

func (o *Optimizer) colorDistance(perceptual bool, e1, e2 colorQuad, alpha bool) uint32 {
	if perceptual {
		wa := int32(0)
		if alpha {
			wa = perceptualRWeight + perceptualGWeight + perceptualBWeight
		}
		return weightedElucidianDistance(e1, e2, perceptualRWeight, perceptualGWeight, perceptualBWeight, wa)
	}
	if o.params.GrayscaleSampling {
		y0 := rgbToY(e1)
		y1 := rgbToY(e2)
		yd := y0 - y1
		if alpha {
			da := int32(e1[compA]) - int32(e2[compA])
			return uint32(yd*yd + da*da)
		}
		return uint32(yd * yd)
	}
	if o.hasColorWeighting {
		dr := int32(e1[compR]) - int32(e2[compR])
		dg := int32(e1[compG]) - int32(e2[compG])
		db := int32(e1[compB]) - int32(e2[compB])

		wr := int32(o.params.ColorWeights[0])
		wg := int32(o.params.ColorWeights[1])
		wb := int32(o.params.ColorWeights[2])

		err := uint32((dr*dr)*wr + (dg*dg)*wg + (db*db)*wb)
		if alpha {
			da := int32(e1[compA]) - int32(e2[compA])
			wa := wr + wg + wb
			err += uint32((da * da) * wa)
		}
		return err
	}

	return elucidianDistance(e1, e2, alpha)
}

func (o *Optimizer) evaluateSolution(coords solutionCoords, earlyOut bool, best *potentialSolution, alternateRounding bool) bool {
	if o.params.Quality >= QualityBetter {
		return o.evaluateSolutionUber(&o.trialSolution, coords, earlyOut, best, alternateRounding)
	}
	return o.evaluateSolutionFast(&o.trialSolution, coords, earlyOut, best, alternateRounding)
}

func (o *Optimizer) evaluateSolutionUber(solution *potentialSolution, coords solutionCoords, earlyOut bool, best *potentialSolution, alternateRounding bool) bool {
	solution.coords = coords
	solution.selectorCount = o.uniqueCount
	if best != nil && earlyOut {
		solution.error = best.error
	} else {
		solution.error = ^uint64(0)
	}
	solution.alphaBlock = false
	solution.valid = false

	firstBlockType := 0
	lastBlockType := 1
	if o.params.PixelsHaveAlpha || o.params.ForceAlphaBlocks {
		firstBlockType = 1
	} else if !o.params.UseAlphaBlocks {
		lastBlockType = 0
	}

	var colors [4]colorQuad
	colors[0] = unpackColor(coords.low, true, 255)
	colors[1] = unpackColor(coords.high, true, 255)

	for blockType := firstBlockType; blockType <= lastBlockType; blockType++ {
		trialError := uint64(0)

		if blockType == 0 {
			colors[2] = colorQuad{
				uint8((int(colors[0][compR])*2 + int(colors[1][compR]) + btoi(alternateRounding)) / 3),
				uint8((int(colors[0][compG])*2 + int(colors[1][compG]) + btoi(alternateRounding)) / 3),
				uint8((int(colors[0][compB])*2 + int(colors[1][compB]) + btoi(alternateRounding)) / 3),
				255,
			}
			colors[3] = colorQuad{
				uint8((int(colors[1][compR])*2 + int(colors[0][compR]) + btoi(alternateRounding)) / 3),
				uint8((int(colors[1][compG])*2 + int(colors[0][compG]) + btoi(alternateRounding)) / 3),
				uint8((int(colors[1][compB])*2 + int(colors[0][compB]) + btoi(alternateRounding)) / 3),
				255,
			}

			for idx := o.uniqueCount - 1; idx >= 0; idx-- {
				c := o.uniqueColors[idx].color
				bestErr := o.colorDistance(o.perceptualMode, c, colors[0], false)
				bestIndex := uint8(0)

				if err := o.colorDistance(o.perceptualMode, c, colors[1], false); err < bestErr {
					bestErr = err
					bestIndex = 1
				}
				if err := o.colorDistance(o.perceptualMode, c, colors[2], false); err < bestErr {
					bestErr = err
					bestIndex = 2
				}
				if err := o.colorDistance(o.perceptualMode, c, colors[3], false); err < bestErr {
					bestErr = err
					bestIndex = 3
				}

				trialError += uint64(bestErr) * uint64(o.uniqueColors[idx].weight)
				if trialError >= solution.error {
					break
				}
				o.trialSelectors[idx] = bestIndex
			}
		} else {
			colors[2] = colorQuad{
				uint8((int(colors[0][compR]) + int(colors[1][compR]) + btoi(alternateRounding)) >> 1),
				uint8((int(colors[0][compG]) + int(colors[1][compG]) + btoi(alternateRounding)) >> 1),
				uint8((int(colors[0][compB]) + int(colors[1][compB]) + btoi(alternateRounding)) >> 1),
				255,
			}

			for idx := o.uniqueCount - 1; idx >= 0; idx-- {
				c := o.uniqueColors[idx].color
				bestErr := o.colorDistance(o.perceptualMode, c, colors[0], false)
				bestIndex := uint8(0)

				if err := o.colorDistance(o.perceptualMode, c, colors[1], false); err < bestErr {
					bestErr = err
					bestIndex = 1
				}
				if err := o.colorDistance(o.perceptualMode, c, colors[2], false); err < bestErr {
					bestErr = err
					bestIndex = 2
				}

				trialError += uint64(bestErr) * uint64(o.uniqueColors[idx].weight)
				if trialError >= solution.error {
					break
				}
				o.trialSelectors[idx] = bestIndex
			}
		}

		if trialError < solution.error {
			solution.error = trialError
			solution.alphaBlock = blockType != 0
			solution.selectorCount = o.uniqueCount
			copy(solution.selectors[:], o.trialSelectors[:])
			solution.valid = true
		}
	}

	if !solution.alphaBlock && solution.coords.low == solution.coords.high {
		var s uint8
		if (solution.coords.low & 31) != 31 {
			solution.coords.low++
			s = 1
		} else {
			solution.coords.high--
			s = 0
		}
		for i := 0; i < o.uniqueCount; i++ {
			solution.selectors[i] = s
		}
	}

	if best != nil && solution.error < best.error {
		*best = *solution
		return true
	}
	return false
}

func (o *Optimizer) evaluateSolutionFast(solution *potentialSolution, coords solutionCoords, earlyOut bool, best *potentialSolution, alternateRounding bool) bool {
	solution.coords = coords
	solution.selectorCount = o.uniqueCount
	if best != nil && earlyOut {
		solution.error = best.error
	} else {
		solution.error = ^uint64(0)
	}
	solution.alphaBlock = false
	solution.valid = false

	firstBlockType := 0
	lastBlockType := 1
	if o.params.PixelsHaveAlpha || o.params.ForceAlphaBlocks {
		firstBlockType = 1
	} else if !o.params.UseAlphaBlocks {
		lastBlockType = 0
	}

	var colors [4]colorQuad
	colors[0] = unpackColor(coords.low, true, 255)
	colors[1] = unpackColor(coords.high, true, 255)

	vr := int(colors[1][compR]) - int(colors[0][compR])
	vg := int(colors[1][compG]) - int(colors[0][compG])
	vb := int(colors[1][compB]) - int(colors[0][compB])
	if o.perceptualMode {
		vr *= 8
		vg *= 24
	}

	var stops [4]int
	stops[0] = int(colors[0][compR])*vr + int(colors[0][compG])*vg + int(colors[0][compB])*vb
	stops[1] = int(colors[1][compR])*vr + int(colors[1][compG])*vg + int(colors[1][compB])*vb

	dirr := vr * 2
	dirg := vg * 2
	dirb := vb * 2

	for blockType := firstBlockType; blockType <= lastBlockType; blockType++ {
		trialError := uint64(0)

		if blockType == 0 {
			colors[2] = colorQuad{
				uint8((int(colors[0][compR])*2 + int(colors[1][compR]) + btoi(alternateRounding)) / 3),
				uint8((int(colors[0][compG])*2 + int(colors[1][compG]) + btoi(alternateRounding)) / 3),
				uint8((int(colors[0][compB])*2 + int(colors[1][compB]) + btoi(alternateRounding)) / 3),
				255,
			}
			colors[3] = colorQuad{
				uint8((int(colors[1][compR])*2 + int(colors[0][compR]) + btoi(alternateRounding)) / 3),
				uint8((int(colors[1][compG])*2 + int(colors[0][compG]) + btoi(alternateRounding)) / 3),
				uint8((int(colors[1][compB])*2 + int(colors[0][compB]) + btoi(alternateRounding)) / 3),
				255,
			}

			stops[2] = int(colors[2][compR])*vr + int(colors[2][compG])*vg + int(colors[2][compB])*vb
			stops[3] = int(colors[3][compR])*vr + int(colors[3][compG])*vg + int(colors[3][compB])*vb

			c0Point := stops[1] + stops[3]
			halfPoint := stops[3] + stops[2]
			c3Point := stops[2] + stops[0]

			for idx := o.uniqueCount - 1; idx >= 0; idx-- {
				c := o.uniqueColors[idx].color
				dot := int(c[compR])*dirr + int(c[compG])*dirg + int(c[compB])*dirb

				var bestIndex uint8
				if dot < halfPoint {
					if dot < c3Point {
						bestIndex = 0
					} else {
						bestIndex = 2
					}
				} else {
					if dot < c0Point {
						bestIndex = 3
					} else {
						bestIndex = 1
					}
				}

				bestErr := o.colorDistance(o.perceptualMode, c, colors[bestIndex], false)
				trialError += uint64(bestErr) * uint64(o.uniqueColors[idx].weight)
				if trialError >= solution.error {
					break
				}
				o.trialSelectors[idx] = bestIndex
			}
		} else {
			colors[2] = colorQuad{
				uint8((int(colors[0][compR]) + int(colors[1][compR]) + btoi(alternateRounding)) >> 1),
				uint8((int(colors[0][compG]) + int(colors[1][compG]) + btoi(alternateRounding)) >> 1),
				uint8((int(colors[0][compB]) + int(colors[1][compB]) + btoi(alternateRounding)) >> 1),
				255,
			}
			stops[2] = int(colors[2][compR])*vr + int(colors[2][compG])*vg + int(colors[2][compB])*vb

			c02Point := stops[0] + stops[2]
			c21Point := stops[2] + stops[1]

			for idx := o.uniqueCount - 1; idx >= 0; idx-- {
				c := o.uniqueColors[idx].color
				dot := int(c[compR])*dirr + int(c[compG])*dirg + int(c[compB])*dirb

				var bestIndex uint8
				if dot < c02Point {
					bestIndex = 0
				} else if dot < c21Point {
					bestIndex = 2
				} else {
					bestIndex = 1
				}

				bestErr := o.colorDistance(o.perceptualMode, c, colors[bestIndex], false)
				trialError += uint64(bestErr) * uint64(o.uniqueColors[idx].weight)
				if trialError >= solution.error {
					break
				}
				o.trialSelectors[idx] = bestIndex
			}
		}

		if trialError < solution.error {
			solution.error = trialError
			solution.alphaBlock = blockType != 0
			solution.selectorCount = o.uniqueCount
			copy(solution.selectors[:], o.trialSelectors[:])
			solution.valid = true
		}
	}

	if !solution.alphaBlock && solution.coords.low == solution.coords.high {
		var s uint8
		if (solution.coords.low & 31) != 31 {
			solution.coords.low++
			s = 1
		} else {
			solution.coords.high--
			s = 0
		}
		for i := 0; i < o.uniqueCount; i++ {
			solution.selectors[i] = s
		}
	}

	if best != nil && solution.error < best.error {
		*best = *solution
		return true
	}
	return false
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

var (
	invTableNull  = [4]uint8{0, 1, 2, 3}
	invTableAlpha = [4]uint8{1, 0, 2, 3}
	invTableColor = [4]uint8{1, 0, 3, 2}
)

func (o *Optimizer) returnSolution(dst *Results, sol *potentialSolution) {
	invertSelectors := false
	if sol.alphaBlock {
		invertSelectors = sol.coords.low > sol.coords.high
	} else {
		invertSelectors = sol.coords.low < sol.coords.high
	}

	if invertSelectors {
		dst.LowColor = sol.coords.high
		dst.HighColor = sol.coords.low
	} else {
		dst.LowColor = sol.coords.low
		dst.HighColor = sol.coords.high
	}

	inv := invTableNull
	if invertSelectors {
		if sol.alphaBlock {
			inv = invTableAlpha
		} else {
			inv = invTableColor
		}
	}

	alphaThresh := uint8(0)
	if o.params.PixelsHaveAlpha {
		alphaThresh = o.params.DXT1AAlphaThreshold
	}

	if o.uniqueCount == 1 && !o.params.PixelsHaveAlpha {
		selector := inv[sol.selectors[0]]
		for i := 0; i < len(dst.Selectors); i++ {
			dst.Selectors[i] = selector
		}
		dst.Alpha = sol.alphaBlock
		dst.Error = sol.error
		return
	}

	var prevColor uint32
	var prevSelector uint8
	prevValid := false

	for i := 0; i < len(o.params.Pixels) && i < len(dst.Selectors); i++ {
		c := o.params.Pixels[i]
		selector := uint8(3)

		if alphaThresh == 0 || c[compA] >= alphaThresh {
			c[compA] = 0xFF
			pc := packColorU32(c)
			if prevValid && pc == prevColor {
				selector = prevSelector
			} else if idx, ok := o.findUniqueColorIndex(c); ok {
				selector = inv[sol.selectors[idx]]
				prevColor = pc
				prevSelector = selector
				prevValid = true
			}
		}

		dst.Selectors[i] = selector
	}

	dst.Alpha = sol.alphaBlock
	dst.Error = sol.error
}

var (
	probeFast   = [...]int16{0, 1, 2, 3}
	probeNormal = [...]int16{0, 1, 3, 5, 7}
	probeBetter = [...]int16{0, 1, 2, 3, 5, 9, 15, 19, 27, 43}
	probeUber   = [...]int16{0, 1, 2, 3, 5, 7, 9, 10, 13, 15, 19, 27, 43, 59, 91}
)

type adjacentCoords struct{ x, y, z int8 }

var adjacency = [...]adjacentCoords{
	{-1, -1, -1},
	{0, -1, -1},
	{1, -1, -1},
	{-1, 0, -1},
	{0, 0, -1},
	{1, 0, -1},
	{-1, 1, -1},
	{0, 1, -1},
	{1, 1, -1},
	{-1, -1, 0},
	{0, -1, 0},
	{1, -1, 0},
	{-1, 0, 0},
	{1, 0, 0},
	{-1, 1, 0},
	{0, 1, 0},
	{1, 1, 0},
	{-1, -1, 1},
	{0, -1, 1},
	{1, -1, 1},
	{-1, 0, 1},
	{0, 0, 1},
	{1, 0, 1},
	{-1, 1, 1},
	{0, 1, 1},
	{1, 1, 1},
}

func (o *Optimizer) optimizeEndpoints(lowColor, highColor vec3) bool {
	origLow := lowColor
	origHigh := highColor

	o.trialSolution.clear()

	var (
		numPasses    int
		probeTable   []int16
		probeRange   int
		distPerTrial float32 = 0.015625
	)

	switch o.params.Quality {
	case QualitySuperFast:
		probeTable = probeFast[:]
		probeRange = len(probeFast)
		distPerTrial = 0.027063293
		numPasses = 1
	case QualityFast:
		probeTable = probeFast[:]
		probeRange = len(probeFast)
		distPerTrial = 0.027063293
		numPasses = 2
	case QualityNormal:
		probeTable = probeNormal[:]
		probeRange = len(probeNormal)
		distPerTrial = 0.027063293
		numPasses = 2
	case QualityBetter:
		probeTable = probeBetter[:]
		probeRange = len(probeBetter)
		numPasses = 2
	default:
		probeTable = probeUber[:]
		probeRange = len(probeUber)
		numPasses = 4
	}

	clear(o.solutionsTried)

	if o.params.EndpointCaching {
		numPrev := int(o.numPrevResults)
		if numPrev > len(o.prevResults) {
			numPrev = len(o.prevResults)
		}

		for i := 0; i < numPrev; i++ {
			coords := o.prevResults[i]
			key := uint32(coords.low) | (uint32(coords.high) << 16)
			if _, ok := o.solutionsTried[key]; ok {
				continue
			}
			o.solutionsTried[key] = struct{}{}
			o.evaluateSolution(coords, true, &o.bestSolution, false)
		}

		if o.bestSolution.error == 0 {
			o.returnSolution(o.results, &o.bestSolution)
			return true
		}
	}

	if o.params.Quality >= QualityBetter {
		o.tryMedian4(origLow, origHigh)
	}

	scaledAxis := o.principleAxis.mulScalar(distPerTrial)
	scaledAxis[0] *= 31.0
	scaledAxis[1] *= 63.0
	scaledAxis[2] *= 31.0
	scaledAxisNeg := vec3{-scaledAxis[0], -scaledAxis[1], -scaledAxis[2]}

	lowColor[0] = clampFloat32(lowColor[0]*31.0, 0, 31)
	lowColor[1] = clampFloat32(lowColor[1]*63.0, 0, 63)
	lowColor[2] = clampFloat32(lowColor[2]*31.0, 0, 31)
	highColor[0] = clampFloat32(highColor[0]*31.0, 0, 31)
	highColor[1] = clampFloat32(highColor[1]*63.0, 0, 63)
	highColor[2] = clampFloat32(highColor[2]*31.0, 0, 31)

	var probeLow [len(probeUber)*2 + 1]uint16
	var probeHigh [len(probeUber)*2 + 1]uint16

	for pass := 0; pass < numPasses; pass++ {
		if pass != 0 {
			lowColor = unpackToVec3Raw(o.bestSolution.coords.low)
			highColor = unpackToVec3Raw(o.bestSolution.coords.high)
		}

		prevBestErr := o.bestSolution.error
		if prevBestErr == 0 {
			break
		}

		var prevPacked [2]int
		prevPacked[0], prevPacked[1] = -1, -1

		numLowTrials := 0
		initialLow := lowColor.add(vec3{0.5, 0.5, 0.5})
		for i := 0; i < probeRange; i++ {
			ls := 0
			if i == 0 {
				ls = 1
			}
			x := int(probeTable[i])
			for s := ls; s < 2; s++ {
				axis := scaledAxis
				if s == 0 {
					axis = scaledAxisNeg
				}
				probe := initialLow.add(axis.mulScalar(float32(x)))

				r := clampInt(int(math.Floor(float64(probe[0]))), 0, 31)
				g := clampInt(int(math.Floor(float64(probe[1]))), 0, 63)
				b := clampInt(int(math.Floor(float64(probe[2]))), 0, 31)

				packed := b | (g << 5) | (r << 11)
				if packed != prevPacked[s] {
					probeLow[numLowTrials] = uint16(packed)
					numLowTrials++
					prevPacked[s] = packed
				}
			}
		}

		prevPacked[0], prevPacked[1] = -1, -1

		numHighTrials := 0
		initialHigh := highColor.add(vec3{0.5, 0.5, 0.5})
		for i := 0; i < probeRange; i++ {
			ls := 0
			if i == 0 {
				ls = 1
			}
			x := int(probeTable[i])
			for s := ls; s < 2; s++ {
				axis := scaledAxis
				if s == 0 {
					axis = scaledAxisNeg
				}
				probe := initialHigh.add(axis.mulScalar(float32(x)))

				r := clampInt(int(math.Floor(float64(probe[0]))), 0, 31)
				g := clampInt(int(math.Floor(float64(probe[1]))), 0, 63)
				b := clampInt(int(math.Floor(float64(probe[2]))), 0, 31)

				packed := b | (g << 5) | (r << 11)
				if packed != prevPacked[s] {
					probeHigh[numHighTrials] = uint16(packed)
					numHighTrials++
					prevPacked[s] = packed
				}
			}
		}

		for i := 0; i < numLowTrials; i++ {
			for j := 0; j < numHighTrials; j++ {
				coords := solutionCoords{low: probeLow[i], high: probeHigh[j]}
				coords.canonicalize()

				key := uint32(coords.low) | (uint32(coords.high) << 16)
				if _, ok := o.solutionsTried[key]; ok {
					continue
				}
				o.solutionsTried[key] = struct{}{}

				o.evaluateSolution(coords, true, &o.bestSolution, false)
			}
		}

		if o.params.Quality >= QualityNormal {
			lc := unpackColor(o.bestSolution.coords.low, false, 0)
			for i := 0; i < len(adjacency); i++ {
				r := int(lc[compR]) + int(adjacency[i].x)
				if r < 0 || r > 31 {
					continue
				}
				g := int(lc[compG]) + int(adjacency[i].y)
				if g < 0 || g > 63 {
					continue
				}
				b := int(lc[compB]) + int(adjacency[i].z)
				if b < 0 || b > 31 {
					continue
				}

				coords := solutionCoords{low: packColorRGB(uint32(r), uint32(g), uint32(b), false, 127), high: o.bestSolution.coords.high}
				coords.canonicalize()
				key := uint32(coords.low) | (uint32(coords.high) << 16)
				if _, ok := o.solutionsTried[key]; ok {
					continue
				}
				o.solutionsTried[key] = struct{}{}
				o.evaluateSolution(coords, true, &o.bestSolution, false)
			}

			if o.params.Quality == QualityUber {
				lc = unpackColor(o.bestSolution.coords.low, false, 0)
				for a := 0; a < 3; a++ {
					limit := 31
					if a == 1 {
						limit = 63
					}
					for s := -2; s <= 2; s += 4 {
						c := lc
						q := int(c[a]) + s
						if q < 0 || q > limit {
							continue
						}
						c[a] = uint8(q)
						coords := solutionCoords{low: packColor(c, false, 127), high: o.bestSolution.coords.high}
						coords.canonicalize()
						key := uint32(coords.low) | (uint32(coords.high) << 16)
						if _, ok := o.solutionsTried[key]; ok {
							continue
						}
						o.solutionsTried[key] = struct{}{}
						o.evaluateSolution(coords, true, &o.bestSolution, false)
					}
				}
			}

			hc := unpackColor(o.bestSolution.coords.high, false, 0)
			for i := 0; i < len(adjacency); i++ {
				r := int(hc[compR]) + int(adjacency[i].x)
				if r < 0 || r > 31 {
					continue
				}
				g := int(hc[compG]) + int(adjacency[i].y)
				if g < 0 || g > 63 {
					continue
				}
				b := int(hc[compB]) + int(adjacency[i].z)
				if b < 0 || b > 31 {
					continue
				}

				coords := solutionCoords{low: o.bestSolution.coords.low, high: packColorRGB(uint32(r), uint32(g), uint32(b), false, 127)}
				coords.canonicalize()
				key := uint32(coords.low) | (uint32(coords.high) << 16)
				if _, ok := o.solutionsTried[key]; ok {
					continue
				}
				o.solutionsTried[key] = struct{}{}
				o.evaluateSolution(coords, true, &o.bestSolution, false)
			}

			if o.params.Quality == QualityUber {
				hc = unpackColor(o.bestSolution.coords.high, false, 0)
				for a := 0; a < 3; a++ {
					limit := 31
					if a == 1 {
						limit = 63
					}
					for s := -2; s <= 2; s += 4 {
						c := hc
						q := int(c[a]) + s
						if q < 0 || q > limit {
							continue
						}
						c[a] = uint8(q)
						coords := solutionCoords{low: o.bestSolution.coords.low, high: packColor(c, false, 127)}
						coords.canonicalize()
						key := uint32(coords.low) | (uint32(coords.high) << 16)
						if _, ok := o.solutionsTried[key]; ok {
							continue
						}
						o.solutionsTried[key] = struct{}{}
						o.evaluateSolution(coords, true, &o.bestSolution, false)
					}
				}
			}
		}

		if o.bestSolution.error == 0 || (pass != 0 && o.bestSolution.error == prevBestErr) {
			break
		}

		if o.params.Quality >= QualityUber {
			o.refineSolution(1)
		}
	}

	if o.params.Quality >= QualityNormal {
		if o.bestSolution.error != 0 && !o.params.PixelsHaveAlpha {
			chooseSolid := false
			if o.bestSolution.areSelectorsAllEqual() {
				chooseSolid = o.tryAverageBlockAsSolid()
			}
			if !chooseSolid && o.params.Quality == QualityUber {
				o.optimizeEndpointComps()
			}
		}

		if o.params.Quality == QualityUber && o.bestSolution.error != 0 {
			o.tryCombinatorialEncoding()
		}
	}

	o.returnSolution(o.results, &o.bestSolution)

	if o.params.EndpointCaching {
		o.prevResults[o.numPrevResults&3] = o.bestSolution.coords
		o.numPrevResults++
	}

	return true
}

func clampToU8(x int) uint8 {
	if x < 0 {
		return 0
	}
	if x > 255 {
		return 255
	}
	return uint8(x)
}

func (o *Optimizer) tryMedian4(lowColor, highColor vec3) bool {
	var means [4]vec3

	if o.uniqueCount <= 4 {
		for i := 0; i < 4; i++ {
			idx := i
			if idx >= o.uniqueCount {
				idx = o.uniqueCount - 1
			}
			means[i] = o.normColors[idx]
		}
	} else {
		means[0] = lowColor.sub(o.meanNormColor)
		means[3] = highColor.sub(o.meanNormColor)
		means[1] = lerpVec3(means[0], means[3], 1.0/3.0)
		means[2] = lerpVec3(means[0], means[3], 2.0/3.0)

		rm := newFastRandom()

		const maxIters = 8
		reassignRover := uint(0)
		prevTotalDist := float32(1.0e+37)
		for iter := 0; iter < maxIters; iter++ {
			var newMeans [4]vec3
			var newWeights [4]float32
			totalDist := float32(0)

			for i := 0; i < o.uniqueCount; i++ {
				v := o.normColors[i]
				bestDist := means[0].squaredDistance(v)
				bestIndex := 0
				for j := 1; j < 4; j++ {
					dist := means[j].squaredDistance(v)
					if dist < bestDist {
						bestDist = dist
						bestIndex = j
					}
				}

				totalDist += bestDist

				w := float32(o.uniqueColors[i].weight)
				newMeans[bestIndex] = newMeans[bestIndex].add(v.mulScalar(w))
				newWeights[bestIndex] += w
			}

			highestIndex := uint(0)
			highestWeight := float32(0)
			emptyCell := false
			for j := 0; j < 4; j++ {
				if newWeights[j] > 0 {
					means[j] = newMeans[j].divScalar(newWeights[j])
					if newWeights[j] > highestWeight {
						highestWeight = newWeights[j]
						highestIndex = uint(j)
					}
				} else {
					emptyCell = true
				}
			}

			if !emptyCell {
				if float32(math.Abs(float64(totalDist-prevTotalDist))) < 0.00001 {
					break
				}
				prevTotalDist = totalDist
			} else {
				prevTotalDist = 1.0e+37
			}

			if emptyCell && iter != maxIters-1 {
				ri := (highestIndex + reassignRover) & 3
				reassignRover++
				for j := 0; j < 4; j++ {
					if newWeights[j] == 0 {
						means[j] = means[ri]
						means[j] = means[j].add(vec3{
							rm.frand(-0.00196, 0.00196),
							rm.frand(-0.00196, 0.00196),
							rm.frand(-0.00196, 0.00196),
						})
					}
				}
			}
		}
	}

	improved := false
	for i := 0; i < 3; i++ {
		for j := i + 1; j < 4; j++ {
			v0 := means[i].add(o.meanNormColor)
			v1 := means[j].add(o.meanNormColor)

			c0 := colorQuad{
				clampToU8(int(math.Floor(float64(0.5 + v0[0]*31.0)))),
				clampToU8(int(math.Floor(float64(0.5 + v0[1]*63.0)))),
				clampToU8(int(math.Floor(float64(0.5 + v0[2]*31.0)))),
				255,
			}
			c1 := colorQuad{
				clampToU8(int(math.Floor(float64(0.5 + v1[0]*31.0)))),
				clampToU8(int(math.Floor(float64(0.5 + v1[1]*63.0)))),
				clampToU8(int(math.Floor(float64(0.5 + v1[2]*31.0)))),
				255,
			}

			coords := solutionCoords{low: packColor(c0, false, 127), high: packColor(c1, false, 127)}
			coords.canonicalize()

			if o.evaluateSolution(coords, true, &o.bestSolution, false) {
				improved = true
			}
		}
	}

	refLevel := 0
	if o.params.Quality == QualityUber {
		refLevel = 1
	}
	if o.bestSolution.valid {
		if o.refineSolution(refLevel) {
			improved = true
		}
	}

	return improved
}

func (o *Optimizer) refineSolution(refinementLevel int) bool {
	if !o.bestSolution.valid {
		return false
	}

	w1Tab := [4]int{3, 0, 2, 1}
	prods0 := [4]int{0x00, 0x00, 0x02, 0x02}
	prods1 := [4]int{0x00, 0x09, 0x01, 0x04}
	prods2 := [4]int{0x09, 0x00, 0x04, 0x01}

	akku0 := float64(0)
	akku1 := float64(0)
	akku2 := float64(0)
	at1r, at1g, at1b := float64(0), float64(0), float64(0)
	at2r, at2g, at2b := float64(0), float64(0), float64(0)

	for i := 0; i < o.uniqueCount; i++ {
		c := o.uniqueColors[i].color
		weight := float64(o.uniqueColors[i].weight)

		r := float64(c[compR]) * weight
		g := float64(c[compG]) * weight
		b := float64(c[compB]) * weight

		step := int(o.bestSolution.selectors[i] ^ 1)
		w1 := w1Tab[step]

		akku0 += float64(prods0[step]) * weight
		akku1 += float64(prods1[step]) * weight
		akku2 += float64(prods2[step]) * weight
		at1r += float64(w1) * r
		at1g += float64(w1) * g
		at1b += float64(w1) * b
		at2r += r
		at2g += g
		at2b += b
	}

	at2r = 3*at2r - at1r
	at2g = 3*at2g - at1g
	at2b = 3*at2b - at1b

	xx := akku2
	yy := akku1
	xy := akku0

	t := xx*yy - xy*xy
	if yy == 0 || xx == 0 || math.Abs(t) < 0.0000125 {
		return false
	}

	frb := (3.0 * 31.0 / 255.0) / t
	fg := frb * (63.0 / 31.0)

	improved := false

	if refinementLevel == 0 {
		max16 := uint16(clampInt(int((at1r*yy-at2r*xy)*frb+0.5), 0, 31))<<11 |
			uint16(clampInt(int((at1g*yy-at2g*xy)*fg+0.5), 0, 63))<<5 |
			uint16(clampInt(int((at1b*yy-at2b*xy)*frb+0.5), 0, 31))

		min16 := uint16(clampInt(int((at2r*xx-at1r*xy)*frb+0.5), 0, 31))<<11 |
			uint16(clampInt(int((at2g*xx-at1g*xy)*fg+0.5), 0, 63))<<5 |
			uint16(clampInt(int((at2b*xx-at1b*xy)*frb+0.5), 0, 31))

		coords := solutionCoords{low: min16, high: max16}
		coords.canonicalize()
		return o.evaluateSolution(coords, true, &o.bestSolution, false)
	}

	e0 := colorQuad{
		uint8(clampInt(int((at1r*yy-at2r*xy)*frb+0.5), 0, 31)),
		uint8(clampInt(int((at1g*yy-at2g*xy)*fg+0.5), 0, 63)),
		uint8(clampInt(int((at1b*yy-at2b*xy)*frb+0.5), 0, 31)),
		0,
	}
	e1 := colorQuad{
		uint8(clampInt(int((at2r*xx-at1r*xy)*frb+0.5), 0, 31)),
		uint8(clampInt(int((at2g*xx-at1g*xy)*fg+0.5), 0, 63)),
		uint8(clampInt(int((at2b*xx-at1b*xy)*frb+0.5), 0, 31)),
		0,
	}

	if refinementLevel == 1 {
		for i := 0; i < 2; i++ {
			for rr := -1; rr <= 1; rr++ {
				for gr := -1; gr <= 1; gr++ {
					for br := -1; br <= 1; br++ {
						c0 := e0
						c1 := e1
						if i == 0 {
							c0[compR] = uint8(clampInt(int(c0[compR])+rr, 0, 31))
							c0[compG] = uint8(clampInt(int(c0[compG])+gr, 0, 63))
							c0[compB] = uint8(clampInt(int(c0[compB])+br, 0, 31))
						} else {
							c1[compR] = uint8(clampInt(int(c1[compR])+rr, 0, 31))
							c1[compG] = uint8(clampInt(int(c1[compG])+gr, 0, 63))
							c1[compB] = uint8(clampInt(int(c1[compB])+br, 0, 31))
						}

						coords := solutionCoords{low: packColor(c0, false, 127), high: packColor(c1, false, 127)}
						coords.canonicalize()
						if coords.low != o.bestSolution.coords.low || coords.high != o.bestSolution.coords.high {
							if o.evaluateSolution(coords, true, &o.bestSolution, false) {
								improved = true
							}
						}
					}
				}
			}
		}
		return improved
	}

	for orr := -1; orr <= 1; orr++ {
		for ogr := -1; ogr <= 1; ogr++ {
			for obr := -1; obr <= 1; obr++ {
				c0 := e0
				c0[compR] = uint8(clampInt(int(c0[compR])+orr, 0, 31))
				c0[compG] = uint8(clampInt(int(c0[compG])+ogr, 0, 63))
				c0[compB] = uint8(clampInt(int(c0[compB])+obr, 0, 31))

				for rr := -1; rr <= 1; rr++ {
					for gr := -1; gr <= 1; gr++ {
						for br := -1; br <= 1; br++ {
							c1 := e1
							c1[compR] = uint8(clampInt(int(c1[compR])+rr, 0, 31))
							c1[compG] = uint8(clampInt(int(c1[compG])+gr, 0, 63))
							c1[compB] = uint8(clampInt(int(c1[compB])+br, 0, 31))

							coords := solutionCoords{low: packColor(c0, false, 127), high: packColor(c1, false, 127)}
							coords.canonicalize()
							if o.evaluateSolution(coords, true, &o.bestSolution, false) {
								improved = true
							}
						}
					}
				}
			}
		}
	}

	return improved
}

func (o *Optimizer) tryAverageBlockAsSolid() bool {
	var totR, totG, totB uint64
	totalWeight := uint32(0)
	for i := 0; i < o.uniqueCount; i++ {
		w := uint32(o.uniqueColors[i].weight)
		totalWeight += w
		totR += uint64(o.uniqueColors[i].color[compR]) * uint64(w)
		totG += uint64(o.uniqueColors[i].color[compG]) * uint64(w)
		totB += uint64(o.uniqueColors[i].color[compB]) * uint64(w)
	}
	half := totalWeight >> 1
	aveR := uint8((totR + uint64(half)) / uint64(totalWeight))
	aveG := uint8((totG + uint64(half)) / uint64(totalWeight))
	aveB := uint8((totB + uint64(half)) / uint64(totalWeight))

	lowColor := uint16(oMatch5[aveR][0])<<11 | uint16(oMatch6[aveG][0])<<5 | uint16(oMatch5[aveB][0])
	highColor := uint16(oMatch5[aveR][1])<<11 | uint16(oMatch6[aveG][1])<<5 | uint16(oMatch5[aveB][1])
	improved := o.evaluateSolution(solutionCoords{low: lowColor, high: highColor}, true, &o.bestSolution, false)

	if o.params.UseAlphaBlocks && o.bestSolution.error != 0 {
		lowColor = uint16(oMatch5_3[aveR][0])<<11 | uint16(oMatch6_3[aveG][0])<<5 | uint16(oMatch5_3[aveB][0])
		highColor = uint16(oMatch5_3[aveR][1])<<11 | uint16(oMatch6_3[aveG][1])<<5 | uint16(oMatch5_3[aveB][1])
		improved = o.evaluateSolution(solutionCoords{low: lowColor, high: highColor}, true, &o.bestSolution, false) || improved
	}

	if o.params.Quality == QualityUber {
		for i := 0; i < o.uniqueCount; i++ {
			r := o.uniqueColors[i].color[compR]
			g := o.uniqueColors[i].color[compG]
			b := o.uniqueColors[i].color[compB]
			if r == aveR && g == aveG && b == aveB {
				continue
			}

			lowColor = uint16(oMatch5[r][0])<<11 | uint16(oMatch6[g][0])<<5 | uint16(oMatch5[b][0])
			highColor = uint16(oMatch5[r][1])<<11 | uint16(oMatch6[g][1])<<5 | uint16(oMatch5[b][1])
			improved = o.evaluateSolution(solutionCoords{low: lowColor, high: highColor}, true, &o.bestSolution, false) || improved

			if o.params.UseAlphaBlocks && o.bestSolution.error != 0 {
				lowColor = uint16(oMatch5_3[r][0])<<11 | uint16(oMatch6_3[g][0])<<5 | uint16(oMatch5_3[b][0])
				highColor = uint16(oMatch5_3[r][1])<<11 | uint16(oMatch6_3[g][1])<<5 | uint16(oMatch5_3[b][1])
				improved = o.evaluateSolution(solutionCoords{low: lowColor, high: highColor}, true, &o.bestSolution, false) || improved
			}
		}
	}

	return improved
}

func (o *Optimizer) optimizeEndpointComps() {
	if o.bestSolution.alphaBlock || o.bestSolution.error == 0 {
		return
	}

	origL := unpackColor(o.bestSolution.coords.low, true, 0)
	origH := unpackColor(o.bestSolution.coords.high, true, 0)

	minColor := colorQuad{0xFF, 0xFF, 0xFF, 0xFF}
	maxColor := colorQuad{0, 0, 0, 0}
	for i := 0; i < o.uniqueCount; i++ {
		minColor = componentMin(minColor, o.uniqueColors[i].color)
		maxColor = componentMax(maxColor, o.uniqueColors[i].color)
	}

	for compIndex := 0; compIndex < 3; compIndex++ {
		var ll [4]uint32
		ll[0] = uint32(origL[compIndex])
		ll[1] = uint32(origH[compIndex])
		ll[2] = (ll[0]*2 + ll[1]) / 3
		ll[3] = (ll[0] + ll[1]*2) / 3

		errorToBeat := uint64(0)
		minWeight := uint32(0)
		maxWeight := uint32(0)
		for i := 0; i < o.uniqueCount; i++ {
			c := uint32(o.uniqueColors[i].color[compIndex])
			w := uint64(o.uniqueColors[i].weight)

			delta := int64(ll[o.bestSolution.selectors[i]]) - int64(c)
			errorToBeat += uint64(w) * uint64(delta*delta)

			if c == uint32(minColor[compIndex]) {
				minWeight += uint32(o.uniqueColors[i].weight)
			}
			if c == uint32(maxColor[compIndex]) {
				maxWeight += uint32(o.uniqueColors[i].weight)
			}
		}

		if errorToBeat == 0 {
			continue
		}

		divMin := uint64(0)
		divMax := uint64(0)
		if minWeight != 0 {
			divMin = (errorToBeat + uint64(minWeight) - 1) / uint64(minWeight)
		}
		if maxWeight != 0 {
			divMax = (errorToBeat + uint64(maxWeight) - 1) / uint64(maxWeight)
		}

		m := uint32(31)
		mShift := uint32(2)
		if compIndex == 1 {
			m = 63
			mShift = 3
		}

		for oVal := uint32(0); oVal <= m; oVal++ {
			var tl [4]uint32
			if compIndex == 1 {
				tl[0] = uint32((oVal << 2) | (oVal >> 4))
			} else {
				tl[0] = uint32((oVal << 3) | (oVal >> 2))
			}

			for h := uint32(0); h < 8; h++ {
				pl := h << mShift
				ph := ((h + 1) << mShift) - 1

				var tlL, tlH uint32
				if compIndex == 1 {
					tlL = uint32((pl << 2) | (pl >> 4))
					tlH = uint32((ph << 2) | (ph >> 4))
				} else {
					tlL = uint32((pl << 3) | (pl >> 2))
					tlH = uint32((ph << 3) | (ph >> 2))
				}

				if tlL > tl[0] {
					tlL = tl[0]
				}
				if tlH < tl[0] {
					tlH = tl[0]
				}

				cL := uint32(minColor[compIndex])
				cH := uint32(maxColor[compIndex])

				if cH < tlL {
					minPossible := uint64(int64(tlL-cL) * int64(tlL-cL))
					if minPossible > divMin {
						continue
					}
				} else if cL > tlH {
					minPossible := uint64(int64(cH-tlH) * int64(cH-tlH))
					if minPossible > divMax {
						continue
					}
				}

				for pVal := pl; pVal <= ph; pVal++ {
					if compIndex == 1 {
						tl[1] = uint32((pVal << 2) | (pVal >> 4))
					} else {
						tl[1] = uint32((pVal << 3) | (pVal >> 2))
					}

					tl[2] = (tl[0]*2 + tl[1]) / 3
					tl[3] = (tl[0] + tl[1]*2) / 3

					trialError := uint64(0)
					for i := 0; i < o.uniqueCount; i++ {
						delta := int64(tl[o.bestSolution.selectors[i]]) - int64(o.uniqueColors[i].color[compIndex])
						trialError += uint64(o.uniqueColors[i].weight) * uint64(delta*delta)
						if trialError >= errorToBeat {
							break
						}
					}

					if trialError < errorToBeat {
						lc := unpackColor(o.bestSolution.coords.low, false, 0)
						hc := unpackColor(o.bestSolution.coords.high, false, 0)
						lc[compIndex] = uint8(oVal)
						hc[compIndex] = uint8(pVal)

						better := o.evaluateSolution(solutionCoords{low: packColor(lc, false, 127), high: packColor(hc, false, 127)}, true, &o.bestSolution, false)
						if better {
							if o.bestSolution.error == 0 {
								return
							}

							errorToBeat = 0
							for i := 0; i < o.uniqueCount; i++ {
								delta := int64(tl[o.bestSolution.selectors[i]]) - int64(o.uniqueColors[i].color[compIndex])
								errorToBeat += uint64(o.uniqueColors[i].weight) * uint64(delta*delta)
							}
						}
					}
				}
			}
		}
	}
}

func (o *Optimizer) lerpColor(a, b colorQuad, f float32, rounding int) uniqueColor {
	rBias := float32(0)
	if rounding != 0 {
		rBias = 1.0
	}
	res := colorQuad{
		clampToU8(int(rBias + float32(a[compR]) + (float32(b[compR])-float32(a[compR]))*f)),
		clampToU8(int(rBias + float32(a[compG]) + (float32(b[compG])-float32(a[compG]))*f)),
		clampToU8(int(rBias + float32(a[compB]) + (float32(b[compB])-float32(a[compB]))*f)),
		255,
	}
	return uniqueColor{color: res, weight: 1}
}

func (o *Optimizer) tryCombinatorialEncoding() {
	if o.uniqueCount < 2 || o.uniqueCount > 4 {
		return
	}

	o.tempUniqueCount = o.uniqueCount
	for i := 0; i < o.uniqueCount; i++ {
		o.tempUnique[i] = o.uniqueColors[i]
	}

	if o.tempUniqueCount == 2 {
		for k := 0; k < 2; k++ {
			for q := 0; q < 2; q++ {
				r := q ^ 1

				o.tempUnique[o.tempUniqueCount] = o.lerpColor(o.tempUnique[q].color, o.tempUnique[r].color, 2.0, k)
				o.tempUniqueCount++
				o.tempUnique[o.tempUniqueCount] = o.lerpColor(o.tempUnique[q].color, o.tempUnique[r].color, 3.0, k)
				o.tempUniqueCount++

				o.tempUnique[o.tempUniqueCount] = o.lerpColor(o.tempUnique[q].color, o.tempUnique[r].color, 0.5, k)
				o.tempUniqueCount++
				o.tempUnique[o.tempUniqueCount] = o.lerpColor(o.tempUnique[q].color, o.tempUnique[r].color, 1.5, k)
				o.tempUniqueCount++

				o.tempUnique[o.tempUniqueCount] = o.lerpColor(o.tempUnique[q].color, o.tempUnique[r].color, -1.0, k)
				o.tempUniqueCount++
				o.tempUnique[o.tempUniqueCount] = o.lerpColor(o.tempUnique[q].color, o.tempUnique[r].color, 2.0, k)
				o.tempUniqueCount++

				o.tempUnique[o.tempUniqueCount] = o.lerpColor(o.tempUnique[q].color, o.tempUnique[r].color, -0.5, k)
				o.tempUniqueCount++
				o.tempUnique[o.tempUniqueCount] = o.lerpColor(o.tempUnique[q].color, o.tempUnique[r].color, 0.5, k)
				o.tempUniqueCount++

				o.tempUnique[o.tempUniqueCount] = o.lerpColor(o.tempUnique[q].color, o.tempUnique[r].color, -2.0, k)
				o.tempUniqueCount++
				o.tempUnique[o.tempUniqueCount] = o.lerpColor(o.tempUnique[q].color, o.tempUnique[r].color, -1.0, k)
				o.tempUniqueCount++
			}
		}
	} else if o.tempUniqueCount == 3 {
		for i := 0; i <= 2; i++ {
			for j := 0; j <= 2; j++ {
				if i == j {
					continue
				}
				o.tempUnique[o.tempUniqueCount] = o.lerpColor(o.tempUnique[i].color, o.tempUnique[j].color, 1.5, 1)
				o.tempUniqueCount++
				o.tempUnique[o.tempUniqueCount] = o.lerpColor(o.tempUnique[i].color, o.tempUnique[j].color, 2.0/3.0, 1)
				o.tempUniqueCount++
				o.tempUnique[o.tempUniqueCount] = o.lerpColor(o.tempUnique[i].color, o.tempUnique[j].color, 1.0/3.0, 1)
				o.tempUniqueCount++
				o.tempUnique[o.tempUniqueCount] = o.lerpColor(o.tempUnique[i].color, o.tempUnique[j].color, -0.5, 1)
				o.tempUniqueCount++
			}
		}
	}

	o.uniquePackedCount = 0
	for i := 0; i < o.tempUniqueCount; i++ {
		packed := packColor(o.tempUnique[i].color, true, 127)
		dup := false
		for j := 0; j < o.uniquePackedCount; j++ {
			if o.uniquePacked[j] == packed {
				dup = true
				break
			}
		}
		if dup {
			continue
		}
		o.uniquePacked[o.uniquePackedCount] = packed
		o.uniquePackedCount++
	}

	if o.uniquePackedCount < 2 {
		return
	}

	for alt := 0; alt < 2; alt++ {
		for i := 0; i < o.uniquePackedCount-1; i++ {
			for j := i + 1; j < o.uniquePackedCount; j++ {
				var best *potentialSolution
				if alt == 0 {
					best = &o.bestSolution
				}
				o.evaluateSolution(solutionCoords{low: o.uniquePacked[i], high: o.uniquePacked[j]}, true, best, alt != 0)

				if o.trialSolution.error == 0 {
					if alt != 0 {
						o.bestSolution = o.trialSolution
					}
					return
				}
			}
		}
	}
}
