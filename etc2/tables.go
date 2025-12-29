package etc2

func mul8bit(a, b int) int {
	t := a*b + 128
	return (t + (t >> 8)) >> 8
}

func clamp255(x int) int {
	if x < 0 {
		return 0
	}
	if x > 255 {
		return 255
	}
	return x
}

var (
	// CW table from etc2comp Block4x4Encoding_ETC1::s_aafCwTable, scaled to 8-bit domain.
	cwTable = [8][4]int{
		{2, 8, -2, -8},
		{5, 17, -5, -17},
		{9, 29, -9, -29},
		{13, 42, -13, -42},
		{18, 60, -18, -60},
		{24, 80, -24, -80},
		{33, 106, -33, -106},
		{47, 183, -47, -183},
	}

	leftMapping   = [8]uint8{0, 1, 2, 3, 4, 5, 6, 7}
	rightMapping  = [8]uint8{8, 9, 10, 11, 12, 13, 14, 15}
	topMapping    = [8]uint8{0, 1, 4, 5, 8, 9, 12, 13}
	bottomMapping = [8]uint8{2, 3, 6, 7, 10, 11, 14, 15}
)

func expand4(x int) int { return (x << 4) | x }

func expand5(x int) int { return (x << 3) | (x >> 2) }

func quant4(x int) int { return mul8bit(x, 15) }

func quant5(x int) int { return mul8bit(x, 31) }
