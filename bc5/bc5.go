package bc5

import (
	"errors"

	"github.com/am-sokolov/texenc/internal/bc4"
)

// Format selects the BC5 channel order.
//
// FormatXY stores R (X) first, then G (Y) - commonly referred to as "DXN_XY" (A2XY).
// FormatYX stores G (Y) first, then R (X) - commonly referred to as "DXN_YX" / "ATI2" / "3Dc".
type Format uint8

const (
	// FormatXY encodes R then G (BC5 RG order).
	FormatXY Format = iota
	// FormatYX encodes G then R (ATI2/3Dc order used by some DDS writers).
	FormatYX
)

// AlphaQuality controls the endpoint search strategy used for each BC4 channel
// inside a BC5 block.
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

// Options controls BC5 encoding.
//
// UseBothBlockTypes controls whether the encoder tries both BC4 alpha block
// layouts per channel (slower, potentially better quality).
type Options struct {
	Format            Format
	AlphaQuality      AlphaQuality
	UseBothBlockTypes bool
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

// Encode compresses an RGBA8 image into BC5 blocks.
//
// The source pixels must be in RGBA order with 4 bytes per pixel and row-major
// layout. The returned slice contains 16-byte BC5 blocks in row-major order.
//
// Only the R and G channels are encoded. B and A are ignored.
//
// If dst has enough capacity, it will be reused; otherwise a new slice is
// allocated. On error, the returned slice is nil.
func Encode(dst []byte, rgba []byte, width, height, stride int, opts Options) ([]byte, error) {
	if width <= 0 || height <= 0 {
		return nil, errors.New("bc5: width/height must be > 0")
	}
	if stride <= 0 {
		return nil, errors.New("bc5: stride must be > 0")
	}
	if opts.Format != FormatXY && opts.Format != FormatYX {
		return nil, errors.New("bc5: unknown format")
	}
	if opts.AlphaQuality != AlphaQualityFast &&
		opts.AlphaQuality != AlphaQualityNormal &&
		opts.AlphaQuality != AlphaQualityBetter &&
		opts.AlphaQuality != AlphaQualityUber {
		return nil, errors.New("bc5: unknown alpha quality")
	}

	widthBytes, overflow := mulUint64(uint64(width), 4)
	if overflow || widthBytes > uint64(maxInt) {
		return nil, errors.New("bc5: width too large")
	}
	if stride < int(widthBytes) {
		return nil, errors.New("bc5: stride too small for width")
	}

	required, err := requiredRGBABytes(width, height, stride)
	if err != nil {
		return nil, err
	}
	if uint64(len(rgba)) < required {
		return nil, errors.New("bc5: rgba slice too small for height/stride")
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

	var blockR [16]uint8
	var blockG [16]uint8
	outOfs := 0

	if (width&3) == 0 && (height&3) == 0 {
		for by := 0; by < height; by += 4 {
			rowBase := by * stride
			for bx := 0; bx < width; bx += 4 {
				loadBlockInBounds(&blockR, &blockG, rgba, stride, rowBase+bx*4)
				encodeBlock(dst[outOfs:outOfs+16], &blockR, &blockG, opts)
				outOfs += 16
			}
		}
	} else {
		for by := 0; by < height; by += 4 {
			for bx := 0; bx < width; bx += 4 {
				if (bx+4 <= width) && (by+4 <= height) {
					loadBlockInBounds(&blockR, &blockG, rgba, stride, by*stride+bx*4)
				} else {
					loadBlockClamp(&blockR, &blockG, rgba, width, height, stride, bx, by)
				}
				encodeBlock(dst[outOfs:outOfs+16], &blockR, &blockG, opts)
				outOfs += 16
			}
		}
	}

	return dst, nil
}

// EncodeBlock encodes a single 4x4 RGBA block in row-major order.
// It uses only the R and G channels.
func EncodeBlock(dst *[16]byte, blockRGBA *[64]byte, opts Options) error {
	if opts.Format != FormatXY && opts.Format != FormatYX {
		return errors.New("bc5: unknown format")
	}
	if opts.AlphaQuality != AlphaQualityFast &&
		opts.AlphaQuality != AlphaQualityNormal &&
		opts.AlphaQuality != AlphaQualityBetter &&
		opts.AlphaQuality != AlphaQualityUber {
		return errors.New("bc5: unknown alpha quality")
	}

	var blockR [16]uint8
	var blockG [16]uint8
	for i := 0; i < 16; i++ {
		j := i * 4
		blockR[i] = blockRGBA[j+0]
		blockG[i] = blockRGBA[j+1]
	}

	encodeBlock(dst[:], &blockR, &blockG, opts)
	return nil
}

func encodeBlock(dst []byte, blockR, blockG *[16]uint8, opts Options) {
	if opts.Format == FormatXY {
		compressBC4(dst[0:8], blockR, opts)
		compressBC4(dst[8:16], blockG, opts)
		return
	}
	compressBC4(dst[0:8], blockG, opts)
	compressBC4(dst[8:16], blockR, opts)
}

func loadBlockClamp(dstR, dstG *[16]uint8, rgba []byte, width, height, stride, x0, y0 int) {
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
			dstR[i] = rgba[p+0]
			dstG[i] = rgba[p+1]
		}
	}
}

func loadBlockInBounds(dstR, dstG *[16]uint8, rgba []byte, stride, base int) {
	for y := 0; y < 4; y++ {
		row := base + y*stride
		i := y * 4

		dstR[i+0] = rgba[row+0]
		dstG[i+0] = rgba[row+1]
		dstR[i+1] = rgba[row+4]
		dstG[i+1] = rgba[row+5]
		dstR[i+2] = rgba[row+8]
		dstG[i+2] = rgba[row+9]
		dstR[i+3] = rgba[row+12]
		dstG[i+3] = rgba[row+13]
	}
}

func compressBC4(dst []byte, block *[16]uint8, opts Options) {
	switch opts.AlphaQuality {
	case AlphaQualityFast:
		bc4.CompressFast(dst, block)
	case AlphaQualityNormal:
		bc4.CompressOptimized(dst, block, bc4.OptimizeOptions{
			Quality:           bc4.QualityNormal,
			UseBothBlockTypes: opts.UseBothBlockTypes,
		})
	case AlphaQualityBetter:
		bc4.CompressOptimized(dst, block, bc4.OptimizeOptions{
			Quality:           bc4.QualityBetter,
			UseBothBlockTypes: opts.UseBothBlockTypes,
		})
	case AlphaQualityUber:
		bc4.CompressOptimized(dst, block, bc4.OptimizeOptions{
			Quality:           bc4.QualityUber,
			UseBothBlockTypes: opts.UseBothBlockTypes,
		})
	default:
		bc4.CompressFast(dst, block)
	}
}

func encodedSizeChecked(width, height int) (int, error) {
	blocksX := (uint64(width) + 3) / 4
	blocksY := (uint64(height) + 3) / 4
	blocks, overflow := mulUint64(blocksX, blocksY)
	if overflow {
		return 0, errors.New("bc5: dimensions too large")
	}
	need, overflow := mulUint64(blocks, 16)
	if overflow || need > uint64(maxInt) {
		return 0, errors.New("bc5: dimensions too large")
	}
	return int(need), nil
}

func requiredRGBABytes(width, height, stride int) (uint64, error) {
	widthBytes, overflow := mulUint64(uint64(width), 4)
	if overflow || widthBytes > uint64(maxInt) {
		return 0, errors.New("bc5: width too large")
	}
	base, overflow := mulUint64(uint64(stride), uint64(height-1))
	if overflow {
		return 0, errors.New("bc5: dimensions too large")
	}
	total, overflow := addUint64(base, widthBytes)
	if overflow || total > uint64(maxInt) {
		return 0, errors.New("bc5: dimensions too large")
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
