package bc1

var (
	expand5   [32]uint8
	expand6   [64]uint8
	oMatch5   [256][2]uint8
	oMatch6   [256][2]uint8
	oMatch5_3 [256][2]uint8
	oMatch6_3 [256][2]uint8
)

func init() {
	initTables()
}

func initTables() {
	for i := range expand5 {
		expand5[i] = uint8((i << 3) | (i >> 2))
	}
	for i := range expand6 {
		expand6[i] = uint8((i << 2) | (i >> 4))
	}

	prepareOptTable4(&oMatch5, expand5[:], 32)
	prepareOptTable4(&oMatch6, expand6[:], 64)
	prepareOptTable3(&oMatch5_3, expand5[:], 32)
	prepareOptTable3(&oMatch6_3, expand6[:], 64)
}

func prepareOptTable4(dst *[256][2]uint8, expand []uint8, size int) {
	for i := 0; i < 256; i++ {
		bestErr := 256
		bestMax, bestMin := 0, 0
		for min := 0; min < size; min++ {
			mine := int(expand[min])
			for max := 0; max < size; max++ {
				maxe := int(expand[max])
				err := abs(((maxe*2 + mine) / 3) - i)
				err += (abs(maxe-mine) * 8) >> 8
				if err < bestErr {
					bestErr = err
					bestMax = max
					bestMin = min
				}
			}
		}
		dst[i][0] = uint8(bestMax)
		dst[i][1] = uint8(bestMin)
	}
}

func prepareOptTable3(dst *[256][2]uint8, expand []uint8, size int) {
	for i := 0; i < 256; i++ {
		bestErr := 256
		bestMax, bestMin := 0, 0
		for min := 0; min < size; min++ {
			mine := int(expand[min])
			for max := 0; max < size; max++ {
				maxe := int(expand[max])
				err := abs(((mine + maxe) >> 1) - i)
				err += (abs(maxe-mine) * 8) >> 8
				if err < bestErr {
					bestErr = err
					bestMax = max
					bestMin = min
				}
			}
		}
		dst[i][0] = uint8(bestMax)
		dst[i][1] = uint8(bestMin)
	}
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
