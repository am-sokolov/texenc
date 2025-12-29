package etc2

import (
	"encoding/binary"
	"errors"
)

// Format selects which ETC2 block format to encode.
type Format uint8

const (
	// FormatRGB8 encodes ETC2 RGB8 blocks (8 bytes per 4×4 block).
	FormatRGB8 Format = iota
	// FormatRGBA8 encodes ETC2 RGBA8 blocks (EAC alpha + ETC2 RGB8, 16 bytes per 4×4 block).
	FormatRGBA8
)

// Options controls ETC2 encoding.
type Options struct {
	// Format selects which ETC2 format to encode.
	Format Format
	// Effort matches etc2comp's rough scale: [0..100].
	// Lower is faster; default is 40 (etc2comp default).
	Effort float32
}

const maxInt = int(^uint(0) >> 1)

// EncodedSize returns the exact number of bytes produced by Encode for the
// given dimensions and format, or 0 if the inputs are invalid or would overflow.
func EncodedSize(width, height int, format Format) int {
	if width <= 0 || height <= 0 {
		return 0
	}
	if format != FormatRGB8 && format != FormatRGBA8 {
		return 0
	}
	need, err := encodedSizeChecked(width, height, format)
	if err != nil {
		return 0
	}
	return need
}

// Encode compresses an RGBA8 image into ETC2 blocks.
//
// The source pixels must be in RGBA order with 4 bytes per pixel and row-major
// layout. The returned slice contains blocks in row-major order.
//
// If dst has enough capacity, it will be reused; otherwise a new slice is
// allocated. On error, the returned slice is nil.
func Encode(dst []byte, rgba []byte, width, height, stride int, opts Options) ([]byte, error) {
	if width <= 0 || height <= 0 {
		return nil, errors.New("etc2: width/height must be > 0")
	}
	if stride <= 0 {
		return nil, errors.New("etc2: stride must be > 0")
	}

	widthBytes, overflow := mulUint64(uint64(width), 4)
	if overflow || widthBytes > uint64(maxInt) {
		return nil, errors.New("etc2: width too large")
	}
	if stride < int(widthBytes) {
		return nil, errors.New("etc2: stride too small for width")
	}

	required, err := requiredRGBABytes(width, height, stride)
	if err != nil {
		return nil, err
	}
	if uint64(len(rgba)) < required {
		return nil, errors.New("etc2: rgba slice too small for height/stride")
	}
	if opts.Format != FormatRGB8 && opts.Format != FormatRGBA8 {
		return nil, errors.New("etc2: unknown format")
	}

	effort := normalizeEffort(opts.Effort)

	need, err := encodedSizeChecked(width, height, opts.Format)
	if err != nil {
		return nil, err
	}
	if cap(dst) < need {
		dst = make([]byte, need)
	} else {
		dst = dst[:need]
	}

	var block [16]rgba8
	outOfs := 0

	if (width&3) == 0 && (height&3) == 0 {
		for by := 0; by < height; by += 4 {
			rowBase := by * stride
			for bx := 0; bx < width; bx += 4 {
				loadBlockInBounds(&block, rgba, stride, rowBase+bx*4)
				if opts.Format == FormatRGBA8 {
					encodeBlockRGBA8(dst[outOfs:outOfs+16], &block, effort)
					outOfs += 16
				} else {
					encodeBlockRGB8(dst[outOfs:outOfs+8], &block, effort)
					outOfs += 8
				}
			}
		}
	} else {
		for by := 0; by < height; by += 4 {
			for bx := 0; bx < width; bx += 4 {
				if (bx+4 <= width) && (by+4 <= height) {
					loadBlockInBounds(&block, rgba, stride, by*stride+bx*4)
				} else {
					loadBlockClamp(&block, rgba, width, height, stride, bx, by)
				}
				if opts.Format == FormatRGBA8 {
					encodeBlockRGBA8(dst[outOfs:outOfs+16], &block, effort)
					outOfs += 16
				} else {
					encodeBlockRGB8(dst[outOfs:outOfs+8], &block, effort)
					outOfs += 8
				}
			}
		}
	}

	return dst, nil
}

// EncodeBlockRGB8 encodes a single 4x4 block to ETC2 RGB8.
// The input blockRGBA is in row-major order; alpha is ignored.
func EncodeBlockRGB8(dst *[8]byte, blockRGBA *[64]byte, opts Options) {
	effort := normalizeEffort(opts.Effort)

	var block [16]rgba8
	for y := 0; y < 4; y++ {
		for x := 0; x < 4; x++ {
			src := (y*4 + x) * 4
			i := x*4 + y // etc2comp internal ordering
			block[i] = rgba8{r: blockRGBA[src+0], g: blockRGBA[src+1], b: blockRGBA[src+2], a: blockRGBA[src+3]}
		}
	}
	encodeBlockRGB8(dst[:], &block, effort)
}

// EncodeBlockRGBA8 encodes a single 4x4 block to ETC2 RGBA8 (EAC alpha + ETC2 RGB8).
// The input blockRGBA is in row-major order.
func EncodeBlockRGBA8(dst *[16]byte, blockRGBA *[64]byte, opts Options) {
	effort := normalizeEffort(opts.Effort)

	var block [16]rgba8
	for y := 0; y < 4; y++ {
		for x := 0; x < 4; x++ {
			src := (y*4 + x) * 4
			i := x*4 + y // etc2comp internal ordering
			block[i] = rgba8{r: blockRGBA[src+0], g: blockRGBA[src+1], b: blockRGBA[src+2], a: blockRGBA[src+3]}
		}
	}
	encodeBlockRGBA8(dst[:], &block, effort)
}

type rgba8 struct {
	r, g, b, a uint8
}

func loadBlockClamp(dst *[16]rgba8, rgba []byte, width, height, stride, x0, y0 int) {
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
			src := row + xx*4
			i := x*4 + y // etc2comp internal ordering
			dst[i] = rgba8{r: rgba[src+0], g: rgba[src+1], b: rgba[src+2], a: rgba[src+3]}
		}
	}
}

func loadBlockInBounds(dst *[16]rgba8, rgba []byte, stride, base int) {
	r0 := rgba[base : base+16]
	r1 := rgba[base+stride : base+stride+16]
	r2 := rgba[base+2*stride : base+2*stride+16]
	r3 := rgba[base+3*stride : base+3*stride+16]

	dst[0] = rgba8{r: r0[0], g: r0[1], b: r0[2], a: r0[3]}
	dst[1] = rgba8{r: r1[0], g: r1[1], b: r1[2], a: r1[3]}
	dst[2] = rgba8{r: r2[0], g: r2[1], b: r2[2], a: r2[3]}
	dst[3] = rgba8{r: r3[0], g: r3[1], b: r3[2], a: r3[3]}

	dst[4] = rgba8{r: r0[4], g: r0[5], b: r0[6], a: r0[7]}
	dst[5] = rgba8{r: r1[4], g: r1[5], b: r1[6], a: r1[7]}
	dst[6] = rgba8{r: r2[4], g: r2[5], b: r2[6], a: r2[7]}
	dst[7] = rgba8{r: r3[4], g: r3[5], b: r3[6], a: r3[7]}

	dst[8] = rgba8{r: r0[8], g: r0[9], b: r0[10], a: r0[11]}
	dst[9] = rgba8{r: r1[8], g: r1[9], b: r1[10], a: r1[11]}
	dst[10] = rgba8{r: r2[8], g: r2[9], b: r2[10], a: r2[11]}
	dst[11] = rgba8{r: r3[8], g: r3[9], b: r3[10], a: r3[11]}

	dst[12] = rgba8{r: r0[12], g: r0[13], b: r0[14], a: r0[15]}
	dst[13] = rgba8{r: r1[12], g: r1[13], b: r1[14], a: r1[15]}
	dst[14] = rgba8{r: r2[12], g: r2[13], b: r2[14], a: r2[15]}
	dst[15] = rgba8{r: r3[12], g: r3[13], b: r3[14], a: r3[15]}
}

func encodeBlockRGBA8(dst []byte, block *[16]rgba8, effort float32) {
	encodeAlphaEAC(dst[:8], block, effort)
	encodeBlockRGB8(dst[8:16], block, effort)
}

// encodeBlockRGB8 encodes the ETC2 RGB8 block using only the ETC1-compatible modes (individual/differential).
// This produces valid ETC2 blocks but does not use the ETC2 T/H/Planar modes.
func encodeBlockRGB8(dst []byte, block *[16]rgba8, effort float32) {
	best := encodeETC1(block, effort)
	binary.LittleEndian.PutUint64(dst, best)
}

func normalizeEffort(effort float32) float32 {
	if effort == 0 || effort != effort { // treat 0 and NaN as default
		effort = 40
	}
	if effort < 0 {
		return 0
	}
	if effort > 100 {
		return 100
	}
	return effort
}

func encodedSizeChecked(width, height int, format Format) (int, error) {
	bytesPerBlock := uint64(8)
	if format == FormatRGBA8 {
		bytesPerBlock = 16
	}
	blocksX := (uint64(width) + 3) / 4
	blocksY := (uint64(height) + 3) / 4
	blocks, overflow := mulUint64(blocksX, blocksY)
	if overflow {
		return 0, errors.New("etc2: dimensions too large")
	}
	need, overflow := mulUint64(blocks, bytesPerBlock)
	if overflow || need > uint64(maxInt) {
		return 0, errors.New("etc2: dimensions too large")
	}
	return int(need), nil
}

func requiredRGBABytes(width, height, stride int) (uint64, error) {
	widthBytes, overflow := mulUint64(uint64(width), 4)
	if overflow || widthBytes > uint64(maxInt) {
		return 0, errors.New("etc2: width too large")
	}
	base, overflow := mulUint64(uint64(stride), uint64(height-1))
	if overflow {
		return 0, errors.New("etc2: dimensions too large")
	}
	total, overflow := addUint64(base, widthBytes)
	if overflow || total > uint64(maxInt) {
		return 0, errors.New("etc2: dimensions too large")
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
