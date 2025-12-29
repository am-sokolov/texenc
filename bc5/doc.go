// Package bc5 implements BC5 (ATI2/3Dc/DXN) texture compression.
//
// BC5 stores two independent BC4/“DXT5 alpha” blocks (16 bytes total per 4×4
// block). It is commonly used for 2-channel normal maps where the texture stores
// the X and Y components.
//
// # Input
//
// The encoder consumes RGBA8 pixels (4 bytes per pixel, row-major), but uses
// only the R and G channels. B and A are ignored.
//
// # Output
//
// Encode returns the raw BC5 payload: 16-byte blocks in row-major order
// (left-to-right, top-to-bottom). For images whose dimensions are not multiples
// of 4, edge pixels are repeated (clamped) to fill the final partial blocks.
//
// # Decode
//
// Decode is provided for tooling and benchmarks. It outputs RGBA8 where only R
// and G are populated; B is set to 0 and A is set to 255.
package bc5
