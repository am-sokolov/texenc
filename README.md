# texenc

`texenc` is a set of pure-Go texture compression encoders for common GPU
block-compressed formats.

- Encodes RGBA8 input into raw BC/ETC blocks.
- No container output (DDS/KTX/KTX2/etc) — you get the block payload only.
- Width/height do not need to be multiples of 4 (edge pixels are clamped).

Supported encoders:

- `bc5`: BC5 (ATI2/3Dc/DXN) using R+G channels
- `dxt5`: BC3 / DXT5
- `etc1`: ETC1
- `etc2`: ETC2 RGB8 and ETC2 RGBA8 (EAC alpha + ETC2 RGB8)

## Documentation

- Go API reference: https://pkg.go.dev/github.com/am-sokolov/texenc

## Install

```bash
go get github.com/am-sokolov/texenc@latest
```

## Input / output

All encoders take the same input layout:

- `rgba`: `[]byte` of pixels in RGBA order, row-major, 4 bytes per pixel.
- `stride`: number of bytes between the start of adjacent rows (usually `width*4` for tightly-packed).

All encoders produce the same output layout:

- The returned slice contains 4×4 blocks in row-major order (left-to-right, top-to-bottom).
- Let `blocksX = (width+3)/4` and `blocksY = (height+3)/4`.
- Block `(bx, by)` (in pixels, both multiples of 4) is at:
  - `blockIndex = (by/4)*blocksX + (bx/4)`
  - `byteOffset = blockIndex * bytesPerBlock`
- For images whose dimensions are not multiples of 4, the edge pixels are repeated (clamped) to fill the last partial blocks.

Format sizes:

| Package | Format | Bytes per 4×4 block |
| --- | --- | ---: |
| `etc1` | ETC1 | 8 |
| `etc2` | ETC2 RGB8 | 8 |
| `etc2` | ETC2 RGBA8 (EAC alpha + ETC2 RGB8) | 16 |
| `dxt5` | BC3 / DXT5 | 16 |
| `bc5` | BC5 | 16 |

## API overview

Each package exposes:

- `EncodedSize(...) int`: exact output size in bytes (returns `0` for invalid inputs).
- `Encode(dst, rgba, width, height, stride, opts) ([]byte, error)`: encodes the full image.
  - If `dst` has enough capacity, it is reused; pass `nil` to allocate.
- `EncodeBlock...`: encodes a single 4×4 block from a `[64]byte` RGBA block in row-major order.

`dxt5` and `bc5` also provide a decoder (`Decode` / `DecodeBlock`) for benchmarking and tooling.

### `etc1`

Import: `github.com/am-sokolov/texenc/etc1`

- `type Options struct { Quality Quality; Dither bool }`
- `type Quality uint8` with `QualityLow`, `QualityMedium`, `QualityHigh`
- `func EncodeBlock(dst *[8]byte, blockRGBA *[64]byte, opts Options)` (alpha is ignored)

### `etc2`

Import: `github.com/am-sokolov/texenc/etc2`

- `type Format uint8` with `FormatRGB8`, `FormatRGBA8`
- `type Options struct { Format Format; Effort float32 }`
  - `Effort` is roughly `[0..100]` (default `40`); currently it affects only the EAC alpha search for RGBA8.
- `func EncodeBlockRGB8(dst *[8]byte, blockRGBA *[64]byte, opts Options)` (alpha is ignored)
- `func EncodeBlockRGBA8(dst *[16]byte, blockRGBA *[64]byte, opts Options)`

Notes:

- The RGB path currently uses only ETC1-compatible modes (no ETC2 T/H/Planar modes), so output is valid ETC2 but may be lower quality than a full ETC2 encoder.

### `dxt5`

Import: `github.com/am-sokolov/texenc/dxt5`

- `type Quality uint8` with `QualityFast` (no dithering) and `QualityDither` (Floyd–Steinberg dithering during color endpoint selection)
- `type AlphaQuality uint8` with `AlphaQualityFast`, `AlphaQualityNormal`, `AlphaQualityBetter`, `AlphaQualityUber`
- `type Compressor uint8` with:
  - `CompressorRYG` (fast default)
  - `CompressorCRNF` (CRN fast path)
  - `CompressorCRN` (CRN high-quality path)
- `type Options struct { ... }`:
  - `UseBothAlphaBlockTypes` tries both DXT5 alpha block types (better quality, slower)
  - `FastColorRefine` enables an extra endpoint refinement step for the fast path
  - `CRN*` fields apply only when `Compressor == CompressorCRN`
- Decoder:
  - `func Decode(dst, src []byte, width, height, stride int) ([]byte, error)` (outputs RGBA8)
  - `func DecodeBlock(dst *[64]byte, src *[16]byte)`

SIMD (optional):

- There is an experimental SIMD path for amd64 + AVX guarded by the `goexperiment.simd` build tag.
- Enable it by building with `GOEXPERIMENT=simd` on amd64; otherwise the scalar path is used.

### `bc5`

Import: `github.com/am-sokolov/texenc/bc5`

- Encodes BC5 using only the R and G channels (B/A are ignored) — typical for 2-channel normal maps.
- `type Format uint8` with `FormatXY` (R then G) and `FormatYX` (G then R)
- `type AlphaQuality uint8` with `AlphaQualityFast`, `AlphaQualityNormal`, `AlphaQualityBetter`, `AlphaQualityUber`
- `type Options struct { Format Format; AlphaQuality AlphaQuality; UseBothBlockTypes bool }`
  - `UseBothBlockTypes` tries both BC4 alpha block types per channel (better quality, slower)
- Decoder:
  - `func Decode(dst, src []byte, width, height, stride int, format Format) ([]byte, error)` (outputs RGBA8; B=0, A=255)
  - `func DecodeBlock(dst *[64]byte, src *[16]byte, format Format) error`

## Examples

### Encode an `image.Image` to ETC2 RGBA8

```go
package main

import (
	"image"
	"image/draw"

	"github.com/am-sokolov/texenc/etc2"
)

func toNRGBA(img image.Image) *image.NRGBA {
	if n, ok := img.(*image.NRGBA); ok {
		return n
	}
	b := img.Bounds()
	n := image.NewNRGBA(b)
	draw.Draw(n, b, img, b.Min, draw.Src)
	return n
}

func encodeETC2RGBA8(img image.Image) ([]byte, error) {
	n := toNRGBA(img)
	w, h := n.Bounds().Dx(), n.Bounds().Dy()
	return etc2.Encode(nil, n.Pix, w, h, n.Stride, etc2.Options{
		Format:  etc2.FormatRGBA8,
		Effort: 40, // default
	})
}
```

### Encode a normal map to BC5 (R+G only)

```go
enc, err := bc5.Encode(nil, nrgba.Pix, w, h, nrgba.Stride, bc5.Options{
	Format:       bc5.FormatXY,
	AlphaQuality: bc5.AlphaQualityUber,
})
```

### Encode a single 4×4 block (ETC1)

```go
var block [64]byte // 16 RGBA pixels, row-major
var out [8]byte
etc1.EncodeBlock(&out, &block, etc1.Options{Quality: etc1.QualityHigh, Dither: true})
```

## Upstream references

This codebase is heavily inspired by the texture compression tooling in:

- `crunch` (Binomial LLC): https://github.com/BinomialLLC/crunch
  - Reference version when this repo was extracted: `36479bc697be19168daafbf15f47f3c60ccec004`
  - `crnlib` (DXT/BC encoder terminology and options): https://github.com/BinomialLLC/crunch/tree/36479bc697be19168daafbf15f47f3c60ccec004/crnlib
  - `etc2comp` (ETC2/EAC heuristics and “effort” scale): https://github.com/BinomialLLC/crunch/tree/36479bc697be19168daafbf15f47f3c60ccec004/etc2comp

This repository is a standalone Go implementation and is not affiliated with the upstream project.

## Benchmarks

For a small Go vs upstream C++ benchmark harness (BC3/BC5 encode + decode), see `bench/README.md`.

Example results (Apple M3 Max, macOS 15.4.1, Go 1.25.0, Apple clang 17; upstream `crunch` @ `36479bc697be19168daafbf15f47f3c60ccec004`):

```text
$ bash bench/run.sh --codec all --w 1024 --h 1024 --iters 25
== C++ (upstream) ==
c++ bc3 enc w=1024 h=1024 iters=25 time=0.347475s blocks/s=4715154 MPix/s=75.4 checksum=332620800
c++ bc3 dec w=1024 h=1024 iters=25 time=0.025910s blocks/s=63234783 MPix/s=1011.8 checksum=228431200
c++ bc5 enc w=1024 h=1024 iters=25 time=0.073842s blocks/s=22187852 MPix/s=355.0 checksum=292915200
c++ bc5 dec w=1024 h=1024 iters=25 time=0.019222s blocks/s=85237144 MPix/s=1363.8 checksum=207360000
== Go ==
go bc3 enc w=1024 h=1024 iters=25 time=0.369468s blocks/s=4434490 MPix/s=71.0 checksum=332620800
go bc3 dec w=1024 h=1024 iters=25 time=0.054268s blocks/s=30190742 MPix/s=483.1 checksum=228431200
go bc5 enc w=1024 h=1024 iters=25 time=0.102618s blocks/s=15966068 MPix/s=255.5 checksum=292915200
go bc5 dec w=1024 h=1024 iters=25 time=0.059152s blocks/s=27698192 MPix/s=443.2 checksum=207360000
```

## License

Public domain. See `LICENSE.txt`.
