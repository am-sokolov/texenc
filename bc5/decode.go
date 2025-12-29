package bc5

import "errors"

// Decode decompresses BC5 blocks into RGBA8 pixels.
//
// The src slice must contain raw BC5 blocks in the same layout as produced by
// Encode: 16-byte blocks in row-major order.
//
// The output pixels are RGBA8 in row-major order, with the given stride in
// bytes. Only R and G are populated; B is set to 0 and A is set to 255.
//
// If dst has enough capacity, it will be reused; otherwise a new slice is
// allocated. On error, the returned slice is nil.
func Decode(dst []byte, src []byte, width, height, stride int, format Format) ([]byte, error) {
	if width <= 0 || height <= 0 {
		return nil, errors.New("bc5: width/height must be > 0")
	}
	if stride <= 0 {
		return nil, errors.New("bc5: stride must be > 0")
	}
	if format != FormatXY && format != FormatYX {
		return nil, errors.New("bc5: unknown format")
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

	needSrc, err := encodedSizeChecked(width, height)
	if err != nil {
		return nil, err
	}
	if len(src) < needSrc {
		return nil, errors.New("bc5: src slice too small for width/height")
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
				decodeBlockRGBA(dst[rowBase+bx*4:], stride, (*[16]byte)(src[srcOfs:]), format)
				srcOfs += 16
			}
		}
		return dst, nil
	}

	var block [64]byte
	for by := 0; by < height; by += 4 {
		for bx := 0; bx < width; bx += 4 {
			decodeBlockRGBA(block[:], 16, (*[16]byte)(src[srcOfs:]), format)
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

// DecodeBlock decodes a single 4x4 BC5 block into RGBA pixels in row-major order.
//
// Only the R and G channels are populated. B is set to 0 and A is set to 255.
func DecodeBlock(dst *[64]byte, src *[16]byte, format Format) error {
	if format != FormatXY && format != FormatYX {
		return errors.New("bc5: unknown format")
	}
	decodeBlockRGBA(dst[:], 16, src, format)
	return nil
}

func decodeBlockRGBA(dst []byte, dstStride int, src *[16]byte, format Format) {
	var v0 [16]byte
	var v1 [16]byte
	decodeBC4(&v0, (*[8]byte)(src[:8]))
	decodeBC4(&v1, (*[8]byte)(src[8:]))

	r := &v0
	g := &v1
	if format == FormatYX {
		r, g = g, r
	}

	for y := 0; y < 4; y++ {
		row := dst[y*dstStride:]
		i := y * 4
		row[0] = r[i+0]
		row[1] = g[i+0]
		row[2] = 0
		row[3] = 255
		row[4] = r[i+1]
		row[5] = g[i+1]
		row[6] = 0
		row[7] = 255
		row[8] = r[i+2]
		row[9] = g[i+2]
		row[10] = 0
		row[11] = 255
		row[12] = r[i+3]
		row[13] = g[i+3]
		row[14] = 0
		row[15] = 255
	}
}

func decodeBC4(dst *[16]byte, src *[8]byte) {
	alpha0 := src[0]
	alpha1 := src[1]

	p0 := alpha0
	p1 := alpha1
	var p2, p3, p4, p5, p6, p7 byte
	if alpha0 > alpha1 {
		p2 = byte((6*int(alpha0) + 1*int(alpha1)) / 7)
		p3 = byte((5*int(alpha0) + 2*int(alpha1)) / 7)
		p4 = byte((4*int(alpha0) + 3*int(alpha1)) / 7)
		p5 = byte((3*int(alpha0) + 4*int(alpha1)) / 7)
		p6 = byte((2*int(alpha0) + 5*int(alpha1)) / 7)
		p7 = byte((1*int(alpha0) + 6*int(alpha1)) / 7)
	} else {
		p2 = byte((4*int(alpha0) + 1*int(alpha1)) / 5)
		p3 = byte((3*int(alpha0) + 2*int(alpha1)) / 5)
		p4 = byte((2*int(alpha0) + 3*int(alpha1)) / 5)
		p5 = byte((1*int(alpha0) + 4*int(alpha1)) / 5)
		p6 = 0
		p7 = 255
	}

	palette := uint64(p0) |
		(uint64(p1) << 8) |
		(uint64(p2) << 16) |
		(uint64(p3) << 24) |
		(uint64(p4) << 32) |
		(uint64(p5) << 40) |
		(uint64(p6) << 48) |
		(uint64(p7) << 56)

	bits := uint64(src[2]) |
		(uint64(src[3]) << 8) |
		(uint64(src[4]) << 16) |
		(uint64(src[5]) << 24) |
		(uint64(src[6]) << 32) |
		(uint64(src[7]) << 40)

	for i := 0; i < 16; i++ {
		dst[i] = byte(palette >> ((bits & 7) * 8))
		bits >>= 3
	}
}
