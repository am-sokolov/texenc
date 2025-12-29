package dxt5

import (
	"encoding/binary"

	"github.com/am-sokolov/texenc/internal/bc1"
)

type crnColorOptions struct {
	quality         bc1.Quality
	perceptual      bool
	grayscale       bool
	endpointCaching bool
	colorWeights    [3]int
}

func alphaQualityFromCRNQuality(q CRNQuality) AlphaQuality {
	switch q {
	case CRNQualityBetter:
		return AlphaQualityBetter
	case CRNQualityUber, CRNQualityDefault:
		return AlphaQualityUber
	default:
		return AlphaQualityNormal
	}
}

func bc1QualityFromCRNQuality(q CRNQuality) bc1.Quality {
	switch q {
	case CRNQualitySuperFast:
		return bc1.QualitySuperFast
	case CRNQualityFast:
		return bc1.QualityFast
	case CRNQualityNormal:
		return bc1.QualityNormal
	case CRNQualityBetter:
		return bc1.QualityBetter
	default:
		return bc1.QualityUber
	}
}

func crnColorOptionsFromOptions(opts Options) crnColorOptions {
	weights := opts.CRNColorWeights
	if weights == [3]int{} {
		weights = [3]int{1, 1, 1}
	}
	for i := 0; i < 3; i++ {
		if weights[i] == 0 {
			weights[i] = 1
		}
	}
	return crnColorOptions{
		quality:         bc1QualityFromCRNQuality(opts.CRNQuality),
		perceptual:      !opts.CRNDisablePerceptual,
		grayscale:       opts.CRNGrayscaleSampling,
		endpointCaching: !opts.CRNDisableEndpointCaching,
		colorWeights:    weights,
	}
}

func compressDXT5BlockCRN(dst []byte, block *[16]pixel, blockIndex uint32, alphaQuality AlphaQuality, useBothAlphaBlockTypes bool, crnOptimizer *bc1.Optimizer, crnColor crnColorOptions) {
	compressAlphaBlock(dst[:8], block, alphaQuality, useBothAlphaBlockTypes)
	compressColorBlockCRN(dst[8:16], block, blockIndex, crnOptimizer, crnColor)
}

func compressColorBlockCRN(dst []byte, block *[16]pixel, blockIndex uint32, crnOptimizer *bc1.Optimizer, crnColor crnColorOptions) {
	var pixels [16]bc1.ColorQuad
	for i := 0; i < 16; i++ {
		p := block[i]
		pixels[i] = bc1.ColorQuad{p.r, p.g, p.b, 0xFF}
	}

	res, ok := crnOptimizer.Compute(bc1.Params{
		BlockIndex:          blockIndex,
		Pixels:              pixels[:],
		DXT1AAlphaThreshold: 128,
		Quality:             crnColor.quality,
		PixelsHaveAlpha:     false,
		UseAlphaBlocks:      false,
		Perceptual:          crnColor.perceptual,
		GrayscaleSampling:   crnColor.grayscale,
		EndpointCaching:     crnColor.endpointCaching,
		ColorWeights:        crnColor.colorWeights,
	})
	if !ok {
		for i := 0; i < 8; i++ {
			dst[i] = 0
		}
		return
	}

	binary.LittleEndian.PutUint16(dst[0:2], res.LowColor)
	binary.LittleEndian.PutUint16(dst[2:4], res.HighColor)

	var mask uint32
	for i := 0; i < 16; i++ {
		mask |= uint32(res.Selectors[i]&3) << uint(i*2)
	}
	binary.LittleEndian.PutUint32(dst[4:8], mask)
}
