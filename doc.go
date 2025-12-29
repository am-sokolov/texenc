// Package texenc provides pure-Go texture compression encoders for common GPU
// block-compressed formats.
//
// The API is intentionally low-level: encoders return the raw block payload only
// (no DDS/KTX/KTX2 container). Input pixels are provided as RGBA8 in row-major
// order via a byte slice and an explicit stride.
//
// # Block layout
//
// Full-image encoders in subpackages return blocks in row-major order
// (left-to-right, top-to-bottom). Width and height do not need to be multiples
// of 4: the rightmost/bottommost pixels are repeated (clamped) to form complete
// 4×4 blocks.
//
// Subpackages
//   - bc5 implements BC5 (ATI2/3Dc/DXN) using the R and G channels.
//   - dxt5 implements BC3 / DXT5.
//   - etc1 implements ETC1.
//   - etc2 implements ETC2 RGB8 and ETC2 RGBA8 (EAC alpha + ETC2 RGB8).
//
// # Concurrency
//
// The encoders/decoders are safe for concurrent use as long as the caller does
// not share destination buffers across goroutines.
//
// # Upstream reference
//
// This repository is a standalone Go implementation inspired by Binomial LLC's
// "crunch" project (https://github.com/BinomialLLC/crunch). See README.md for
// the exact reference revision used when extracting this code.
package texenc
