// Package etc2 implements ETC2 texture compression for RGB8 and RGBA8.
//
// ETC2 is the successor to ETC1 and is widely supported on mobile and desktop
// GPUs. This package supports:
//   - ETC2 RGB8 (8 bytes per 4×4 block)
//   - ETC2 RGBA8 (EAC alpha + ETC2 RGB8, 16 bytes per 4×4 block)
//
// The RGB path currently only uses ETC1-compatible individual/differential
// modes (no ETC2 T/H/Planar modes), so the output is valid ETC2 but may be
// lower quality than a full ETC2 encoder.
//
// Input / output
//
// Encode consumes RGBA8 pixels (4 bytes per pixel, row-major) and returns blocks
// in row-major order (left-to-right, top-to-bottom). Width and height do not
// need to be multiples of 4: edge pixels are repeated (clamped) to fill the
// final partial blocks.
//
// # Effort
//
// Options.Effort uses roughly the same scale as upstream etc2comp ([0..100]).
// It currently affects only the EAC alpha search used by the RGBA8 encoder.
package etc2
