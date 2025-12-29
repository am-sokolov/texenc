package etc2

var alphaModifierTable = [16][8]int8{
	{-3, -6, -9, -15, 2, 5, 8, 14},
	{-3, -7, -10, -13, 2, 6, 9, 12},
	{-2, -5, -8, -13, 1, 4, 7, 12},
	{-2, -4, -6, -13, 1, 3, 5, 12},
	{-3, -6, -8, -12, 2, 5, 7, 11},
	{-3, -7, -9, -11, 2, 6, 8, 10},
	{-4, -7, -8, -11, 3, 6, 7, 10},
	{-3, -5, -8, -11, 2, 4, 7, 10},
	{-2, -6, -8, -10, 1, 5, 7, 9},
	{-2, -5, -8, -10, 1, 4, 7, 9},
	{-2, -4, -8, -10, 1, 3, 7, 9},
	{-2, -5, -7, -10, 1, 4, 6, 9},
	{-3, -4, -7, -10, 2, 3, 6, 9},
	{-1, -2, -3, -10, 0, 1, 2, 9},
	{-4, -6, -8, -9, 3, 5, 7, 8},
	{-3, -5, -7, -9, 2, 4, 6, 8},
}

func encodeAlphaEAC(dst []byte, block *[16]rgba8, effort float32) {
	// Pick radius similar to etc2comp.
	radius := 2
	if effort < 24.9 {
		radius = 0
	} else if effort < 49.9 {
		radius = 1
	}

	minA := int(block[0].a)
	maxA := minA
	for i := 1; i < 16; i++ {
		a := int(block[i].a)
		if a < minA {
			minA = a
		}
		if a > maxA {
			maxA = a
		}
	}

	alphaRange := maxA - minA

	bestErr := maxErr
	bestBase := 0
	bestMult := 1
	bestTable := 0
	var bestSelectors [16]uint8

	for table := 0; table < 16; table++ {
		minMod := int(alphaModifierTable[table][3]) // most negative in the table
		maxMod := int(alphaModifierTable[table][7]) // most positive
		tableRange := maxMod - minMod
		if tableRange <= 0 {
			continue
		}

		// Integer center approximation of etc2comp's fCenter (rounded to 1/255).
		tableCenter := -minMod
		center := minA + int((float32(alphaRange)*float32(tableCenter))/float32(tableRange)+0.5)

		minBase := center - radius
		if minBase < 0 {
			minBase = 0
		}
		maxBase := center + radius
		if maxBase > 255 {
			maxBase = 255
		}

		rangeMult := int(float32(alphaRange)/float32(tableRange) + 0.5)
		minMult := rangeMult - radius
		if minMult < 1 {
			minMult = 1
		} else if minMult > 15 {
			minMult = 15
		}
		maxMult := rangeMult + radius
		if maxMult < 1 {
			maxMult = 1
		} else if maxMult > 15 {
			maxMult = 15
		}

		for base := minBase; base <= maxBase; base++ {
			for mult := minMult; mult <= maxMult; mult++ {
				var selectors [16]uint8
				var total uint32

				for i := 0; i < 16; i++ {
					a := int(block[i].a)

					bestSel := uint8(0)
					bestPix := uint32(0xFFFFFFFF)

					for s := 0; s < 8; s++ {
						decoded := base + mult*int(alphaModifierTable[table][s])
						if decoded < 0 {
							decoded = 0
						} else if decoded > 255 {
							decoded = 255
						}
						d := a - decoded
						e := uint32(d * d)
						if e < bestPix {
							bestPix = e
							bestSel = uint8(s)
						}
					}

					selectors[i] = bestSel
					total += bestPix
				}

				if total < bestErr {
					bestErr = total
					bestBase = base
					bestMult = mult
					bestTable = table
					bestSelectors = selectors
				}
			}
		}
	}

	// Pack encoding bits to match etc2comp Block4x4EncodingBits_A8.
	dst[0] = uint8(bestBase)
	dst[1] = uint8(bestTable) | uint8(bestMult<<4)

	var selBits uint64
	for i := 0; i < 16; i++ {
		shift := uint(45 - 3*i)
		selBits |= uint64(bestSelectors[i]&7) << shift
	}

	// selectors0..5 are the big-endian bytes of the 48-bit selector field.
	dst[2] = uint8(selBits >> 40)
	dst[3] = uint8(selBits >> 32)
	dst[4] = uint8(selBits >> 24)
	dst[5] = uint8(selBits >> 16)
	dst[6] = uint8(selBits >> 8)
	dst[7] = uint8(selBits)
}
