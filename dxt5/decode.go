package dxt5

import (
	"encoding/binary"
	"errors"
)

// Decode decompresses BC3/DXT5 blocks into RGBA8 pixels.
//
// The src slice must contain raw BC3 blocks in the same layout as produced by
// Encode: 16-byte blocks in row-major order.
//
// The output pixels are RGBA8 in row-major order, with the given stride in
// bytes.
//
// If dst has enough capacity, it will be reused; otherwise a new slice is
// allocated. On error, the returned slice is nil.
func Decode(dst []byte, src []byte, width, height, stride int) ([]byte, error) {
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

	needSrc, err := encodedSizeChecked(width, height)
	if err != nil {
		return nil, err
	}
	if len(src) < needSrc {
		return nil, errors.New("dxt5: src slice too small for width/height")
	}

	if cap(dst) < int(required) {
		dst = make([]byte, required)
	} else {
		dst = dst[:required]
	}

	src = src[:needSrc]

	srcOfs := 0
	if (width&3) == 0 && (height&3) == 0 {
		for by := 0; by < height; by += 4 {
			rowBase := by * stride
			for bx := 0; bx < width; bx += 4 {
				decodeBlockRGBA(dst[rowBase+bx*4:], stride, src[srcOfs:srcOfs+16])
				srcOfs += 16
			}
		}
		return dst, nil
	}

	var block [64]byte
	for by := 0; by < height; by += 4 {
		for bx := 0; bx < width; bx += 4 {
			decodeBlockRGBA(block[:], 16, src[srcOfs:srcOfs+16])
			srcOfs += 16

			for y := 0; y < 4; y++ {
				yy := by + y
				if yy >= height {
					break
				}
				row := dst[yy*stride+bx*4:]
				for x := 0; x < 4; x++ {
					xx := bx + x
					if xx >= width {
						break
					}
					i := (y*4 + x) * 4
					j := x * 4
					copy(row[j:j+4], block[i:i+4])
				}
			}
		}
	}

	return dst, nil
}

// DecodeBlock decodes a single 4x4 DXT5/BC3 block into RGBA pixels in row-major order.
func DecodeBlock(dst *[64]byte, src *[16]byte) {
	decodeBlockRGBA(dst[:], 16, src[:])
}

func decodeBlockRGBA(dst []byte, dstStride int, src []byte) {
	alpha0 := src[0]
	alpha1 := src[1]

	var alphaPalette [8]byte
	alphaPalette[0] = alpha0
	alphaPalette[1] = alpha1
	if alpha0 > alpha1 {
		alphaPalette[2] = byte((6*int(alpha0) + 1*int(alpha1)) / 7)
		alphaPalette[3] = byte((5*int(alpha0) + 2*int(alpha1)) / 7)
		alphaPalette[4] = byte((4*int(alpha0) + 3*int(alpha1)) / 7)
		alphaPalette[5] = byte((3*int(alpha0) + 4*int(alpha1)) / 7)
		alphaPalette[6] = byte((2*int(alpha0) + 5*int(alpha1)) / 7)
		alphaPalette[7] = byte((1*int(alpha0) + 6*int(alpha1)) / 7)
	} else {
		alphaPalette[2] = byte((4*int(alpha0) + 1*int(alpha1)) / 5)
		alphaPalette[3] = byte((3*int(alpha0) + 2*int(alpha1)) / 5)
		alphaPalette[4] = byte((2*int(alpha0) + 3*int(alpha1)) / 5)
		alphaPalette[5] = byte((1*int(alpha0) + 4*int(alpha1)) / 5)
		alphaPalette[6] = 0
		alphaPalette[7] = 255
	}

	var alphaBits uint64
	for i := 0; i < 6; i++ {
		alphaBits |= uint64(src[2+i]) << (8 * i)
	}

	c0 := binary.LittleEndian.Uint16(src[8:10])
	c1 := binary.LittleEndian.Uint16(src[10:12])
	colorBits := binary.LittleEndian.Uint32(src[12:16])

	var colors [4][3]byte
	colors[0] = unpack565(c0)
	colors[1] = unpack565(c1)

	if c0 > c1 {
		colors[2][0] = byte((2*int(colors[0][0]) + int(colors[1][0])) / 3)
		colors[2][1] = byte((2*int(colors[0][1]) + int(colors[1][1])) / 3)
		colors[2][2] = byte((2*int(colors[0][2]) + int(colors[1][2])) / 3)
		colors[3][0] = byte((int(colors[0][0]) + 2*int(colors[1][0])) / 3)
		colors[3][1] = byte((int(colors[0][1]) + 2*int(colors[1][1])) / 3)
		colors[3][2] = byte((int(colors[0][2]) + 2*int(colors[1][2])) / 3)
	} else {
		colors[2][0] = byte((int(colors[0][0]) + int(colors[1][0])) / 2)
		colors[2][1] = byte((int(colors[0][1]) + int(colors[1][1])) / 2)
		colors[2][2] = byte((int(colors[0][2]) + int(colors[1][2])) / 2)
		colors[3] = [3]byte{0, 0, 0}
	}

	for y := 0; y < 4; y++ {
		row := dst[y*dstStride:]
		for x := 0; x < 4; x++ {
			i := y*4 + x
			cidx := (colorBits >> (2 * i)) & 3
			aidx := (alphaBits >> (3 * i)) & 7
			p := x * 4
			row[p+0] = colors[cidx][0]
			row[p+1] = colors[cidx][1]
			row[p+2] = colors[cidx][2]
			row[p+3] = alphaPalette[aidx]
		}
	}
}

func unpack565(c uint16) [3]byte {
	r := uint8((c >> 11) & 31)
	g := uint8((c >> 5) & 63)
	b := uint8(c & 31)
	r = (r << 3) | (r >> 2)
	g = (g << 2) | (g >> 4)
	b = (b << 3) | (b >> 2)
	return [3]byte{r, g, b}
}
