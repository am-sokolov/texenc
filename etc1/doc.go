// Package etc1 implements ETC1 texture compression.
//
// ETC1 stores 8 bytes per 4×4 block and is commonly used for opaque (RGB)
// textures on mobile GPUs. The encoder consumes RGBA8 input but ignores alpha.
//
// # Output
//
// Encode returns the raw ETC1 payload: 8-byte blocks in row-major order
// (left-to-right, top-to-bottom). Width and height do not need to be multiples
// of 4: edge pixels are repeated (clamped) to fill the final partial blocks.
//
// # Quality
//
// Options lets you trade speed/quality and optionally enable
// Floyd–Steinberg dithering during 5:5:5 quantization.
package etc1
