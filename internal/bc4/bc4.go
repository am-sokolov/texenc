package bc4

// This package implements BC4/"DXT5 alpha block" compression helpers.
//
// It's placed under internal/ because external callers should use the public
// BC3/BC5 APIs.

// Quality controls the endpoint search effort for CompressOptimized.
type Quality uint8

const (
	// QualityNormal runs the initial endpoint search without the local probe.
	QualityNormal Quality = iota
	// QualityBetter enables the local probe around the best endpoints.
	QualityBetter
	// QualityUber uses a larger probe radius for the local probe.
	QualityUber
)

type OptimizeOptions struct {
	// Quality selects the search preset.
	Quality Quality
	// UseBothBlockTypes controls whether both BC4 alpha block layouts are
	// evaluated.
	UseBothBlockTypes bool
}

var (
	sixAlphaInvertTable   = [8]uint8{1, 0, 5, 4, 3, 2, 6, 7}
	eightAlphaInvertTable = [8]uint8{1, 0, 7, 6, 5, 4, 3, 2}
)

var alphaIndex [256][256]uint8

func init() {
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

// CompressFast writes a BC4 block using a fast min/max fit.
//
// dst must have length >= 8.
func CompressFast(dst []byte, block *[16]uint8) {
	minA := int(block[0])
	maxA := minA
	for i := 1; i < 16; i++ {
		a := int(block[i])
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
		ind := alphaIndex[dist][block[i]-minAu8]
		packed |= uint64(ind) << uint(i*3)
	}

	dst[2] = uint8(packed)
	dst[3] = uint8(packed >> 8)
	dst[4] = uint8(packed >> 16)
	dst[5] = uint8(packed >> 24)
	dst[6] = uint8(packed >> 32)
	dst[7] = uint8(packed >> 40)
}

// CompressOptimized writes a BC4 block using a higher-quality endpoint search.
//
// dst must have length >= 8.
func CompressOptimized(dst []byte, block *[16]uint8, opts OptimizeOptions) {
	var valueIndex [256]int8
	for i := range valueIndex {
		valueIndex[i] = -1
	}

	var state optimizerState
	state.bestErr = ^uint64(0)
	state.opts = opts

	for i := 0; i < 16; i++ {
		v := block[i]
		idx := valueIndex[v]
		if idx < 0 {
			idx = int8(state.uniqueCount)
			valueIndex[v] = idx
			state.uniqueValues[state.uniqueCount] = v
			state.uniqueWeights[state.uniqueCount] = 0
			state.uniqueCount++
		}
		state.uniqueWeights[idx]++
	}

	if state.uniqueCount == 1 {
		dst[0] = state.uniqueValues[0]
		dst[1] = state.uniqueValues[0]
		for i := 2; i < 8; i++ {
			dst[i] = 0
		}
		return
	}

	for i := 0; i < state.uniqueCount-1; i++ {
		first := state.uniqueValues[i]
		for j := i + 1; j < state.uniqueCount; j++ {
			second := state.uniqueValues[j]
			state.evaluateSolution(first, second)
		}
	}

	if state.opts.Quality >= QualityBetter && state.bestErr != 0 {
		probeAmount := 8
		if state.opts.Quality == QualityUber {
			probeAmount = 16
		}

		var visited endpointPairBitset
		for lDelta := -probeAmount; lDelta <= probeAmount; lDelta++ {
			l := int(state.bestFirst) + lDelta
			if l < 0 {
				continue
			}
			if l > 255 {
				break
			}
			bitIndex := l << 8

			for hDelta := -probeAmount; hDelta <= probeAmount; hDelta++ {
				h := int(state.bestSecond) + hDelta
				if h < 0 {
					continue
				}
				if h > 255 {
					break
				}

				idx1 := bitIndex + h
				idx2 := (h << 8) + l
				if visited.test(idx1) || visited.test(idx2) {
					continue
				}
				visited.set(idx1)

				state.evaluateSolution(uint8(l), uint8(h))
			}
		}
	}

	if state.bestFirst == state.bestSecond {
		for i := 0; i < state.uniqueCount; i++ {
			state.bestSelectors[i] = 0
		}
	} else if state.bestBlockType == 1 {
		if state.bestFirst > state.bestSecond {
			state.bestFirst, state.bestSecond = state.bestSecond, state.bestFirst
			for i := 0; i < state.uniqueCount; i++ {
				state.bestSelectors[i] = sixAlphaInvertTable[state.bestSelectors[i]]
			}
		}
	} else if state.bestFirst <= state.bestSecond {
		state.bestFirst, state.bestSecond = state.bestSecond, state.bestFirst
		for i := 0; i < state.uniqueCount; i++ {
			state.bestSelectors[i] = eightAlphaInvertTable[state.bestSelectors[i]]
		}
	}

	dst[0] = state.bestFirst
	dst[1] = state.bestSecond

	var packed uint64
	for i := 0; i < 16; i++ {
		idx := valueIndex[block[i]]
		packed |= uint64(state.bestSelectors[idx]) << uint(i*3)
	}

	dst[2] = uint8(packed)
	dst[3] = uint8(packed >> 8)
	dst[4] = uint8(packed >> 16)
	dst[5] = uint8(packed >> 24)
	dst[6] = uint8(packed >> 32)
	dst[7] = uint8(packed >> 40)
}

type optimizerState struct {
	uniqueValues  [16]uint8
	uniqueWeights [16]uint8
	uniqueCount   int

	trialSelectors [16]uint8
	bestSelectors  [16]uint8

	bestErr       uint64
	bestFirst     uint8
	bestSecond    uint8
	bestBlockType uint8 // 1 for 6-alpha, else 8-alpha

	opts OptimizeOptions
}

func (s *optimizerState) evaluateSolution(first, second uint8) {
	for blockType := uint8(0); blockType < 2; blockType++ {
		if blockType == 1 && !s.opts.UseBothBlockTypes {
			continue
		}

		var values [8]uint16
		if blockType == 0 {
			getBlockValues8(&values, first, second)
		} else {
			getBlockValues6(&values, first, second)
		}

		trialErr := uint64(0)
		for i := 0; i < s.uniqueCount; i++ {
			val := int(s.uniqueValues[i])
			weight := uint64(s.uniqueWeights[i])

			bestSelErr := uint64(^uint64(0))
			bestSel := uint8(0)
			for sel := 0; sel < 8; sel++ {
				d := val - int(values[sel])
				e := uint64(d*d) * weight
				if e < bestSelErr {
					bestSelErr = e
					bestSel = uint8(sel)
					if bestSelErr == 0 {
						break
					}
				}
			}

			s.trialSelectors[i] = bestSel
			trialErr += bestSelErr
			if trialErr > s.bestErr {
				break
			}
		}

		if trialErr < s.bestErr {
			s.bestErr = trialErr
			s.bestFirst = first
			s.bestSecond = second
			s.bestBlockType = blockType
			for i := 0; i < s.uniqueCount; i++ {
				s.bestSelectors[i] = s.trialSelectors[i]
			}
			if s.bestErr == 0 {
				break
			}
		}
	}
}

type endpointPairBitset [1024]uint64

func (b *endpointPairBitset) test(idx int) bool {
	return (b[idx>>6] & (uint64(1) << (idx & 63))) != 0
}

func (b *endpointPairBitset) set(idx int) {
	b[idx>>6] |= uint64(1) << (idx & 63)
}

func getBlockValues6(dst *[8]uint16, a0, a1 uint8) {
	l := uint16(a0)
	h := uint16(a1)
	dst[0] = l
	dst[1] = h
	dst[2] = (l*4 + h) / 5
	dst[3] = (l*3 + h*2) / 5
	dst[4] = (l*2 + h*3) / 5
	dst[5] = (l + h*4) / 5
	dst[6] = 0
	dst[7] = 255
}

func getBlockValues8(dst *[8]uint16, a0, a1 uint8) {
	l := uint16(a0)
	h := uint16(a1)
	dst[0] = l
	dst[1] = h
	dst[2] = (l*6 + h) / 7
	dst[3] = (l*5 + h*2) / 7
	dst[4] = (l*4 + h*3) / 7
	dst[5] = (l*3 + h*4) / 7
	dst[6] = (l*2 + h*5) / 7
	dst[7] = (l + h*6) / 7
}
