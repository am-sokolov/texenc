// Package dxt5 implements BC3 / DXT5 texture compression.
//
// BC3 stores 16 bytes per 4×4 block: an 8-byte BC4 “alpha block” followed by an
// 8-byte BC1 color block. It is widely supported by GPUs and texture container
// formats (DDS/KTX/KTX2).
//
// Input / output
//
// Encode consumes RGBA8 pixels (4 bytes per pixel, row-major) and returns raw
// BC3 blocks in row-major order (left-to-right, top-to-bottom). Width and height
// do not need to be multiples of 4: edge pixels are repeated (clamped) to fill
// the final partial blocks.
//
// Quality / speed
//
// Several compressor backends are available via Options.Compressor:
//   - CompressorRYG: a fast compressor based on RYG's DXT encoder (default).
//   - CompressorCRNF: crnlib's fast encoder (dxt_fast).
//   - CompressorCRN: crnlib's higher-quality encoder.
//
// The decoder (Decode / DecodeBlock) is included for tooling and benchmarks.
//
// # SIMD
//
// There is an experimental SIMD path for amd64 guarded by the goexperiment.simd
// build tag. Enable it by building with GOEXPERIMENT=simd on amd64.
package dxt5
