// Package etc2 implements ETC2 texture compression for RGB8 and RGBA8.
//
// The RGB path currently only uses ETC1-compatible individual/differential modes
// (no ETC2 T/H/Planar modes), so the output is valid ETC2 but may be lower
// quality than a full ETC2 encoder.
//
// Options.Effort currently affects only the EAC alpha search (RGBA8).
package etc2
