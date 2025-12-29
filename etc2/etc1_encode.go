package etc2

const maxErr = ^uint32(0)

type etc1Result struct {
	diff       bool
	flip       bool
	r1, g1, b1 int
	r2, g2, b2 int
	cw1, cw2   int
	selectors  [16]uint8
	err        uint32
}

type halfTry struct {
	r, g, b   int
	cw        int
	selectors [8]uint8
	err       uint32
}

func encodeETC1(block *[16]rgba8, effort float32) uint64 {
	avgLeft, avgRight, avgTop, avgBottom := calcAverages(block)
	mostLikelyFlip := calcMostLikelyFlip(block, avgLeft, avgRight, avgTop, avgBottom)

	best := etc1Result{err: maxErr}

	tryDiff := func(flip bool, radius int) {
		res, ok := tryDifferential(block, avgLeft, avgRight, avgTop, avgBottom, flip, radius)
		if ok && res.err < best.err {
			best = res
		}
	}
	tryInd := func(flip bool, radius int) {
		res := tryIndividual(block, avgLeft, avgRight, avgTop, avgBottom, flip, radius)
		if res.err < best.err {
			best = res
		}
	}

	// PerformFirstIteration().
	tryDiff(mostLikelyFlip, 0)
	if best.err == 0 {
		return packETC1(best)
	}
	tryInd(mostLikelyFlip, 0)
	if best.err == 0 {
		return packETC1(best)
	}
	tryDiff(!mostLikelyFlip, 0)
	if best.err == 0 {
		return packETC1(best)
	}
	tryInd(!mostLikelyFlip, 0)
	if best.err == 0 {
		return packETC1(best)
	}

	// Iteration 1 always runs for ETC2 RGB8 in etc2comp.
	tryDiff(mostLikelyFlip, 1)
	if best.err == 0 {
		return packETC1(best)
	}

	// Iteration 2.
	tryInd(mostLikelyFlip, 1)

	// For ETC2 RGB8, etc2comp stops after planar/T/H iterations depending on effort,
	// but for the ETC1-compatible subset we mirror the ETC1 effort cutoff.
	_ = effort

	return packETC1(best)
}

type avgRGB struct{ r, g, b int }

func calcAverages(block *[16]rgba8) (avgLeft, avgRight, avgTop, avgBottom avgRGB) {
	sumLeftR, sumLeftG, sumLeftB := 0, 0, 0
	sumRightR, sumRightG, sumRightB := 0, 0, 0
	for i := 0; i < 8; i++ {
		p := block[i]
		sumLeftR += int(p.r)
		sumLeftG += int(p.g)
		sumLeftB += int(p.b)

		p = block[i+8]
		sumRightR += int(p.r)
		sumRightG += int(p.g)
		sumRightB += int(p.b)
	}
	avgLeft = avgRGB{r: (sumLeftR + 4) >> 3, g: (sumLeftG + 4) >> 3, b: (sumLeftB + 4) >> 3}
	avgRight = avgRGB{r: (sumRightR + 4) >> 3, g: (sumRightG + 4) >> 3, b: (sumRightB + 4) >> 3}

	sumTopR, sumTopG, sumTopB := 0, 0, 0
	sumBottomR, sumBottomG, sumBottomB := 0, 0, 0
	for i := 0; i < 8; i++ {
		p := block[topMapping[i]]
		sumTopR += int(p.r)
		sumTopG += int(p.g)
		sumTopB += int(p.b)

		p = block[bottomMapping[i]]
		sumBottomR += int(p.r)
		sumBottomG += int(p.g)
		sumBottomB += int(p.b)
	}
	avgTop = avgRGB{r: (sumTopR + 4) >> 3, g: (sumTopG + 4) >> 3, b: (sumTopB + 4) >> 3}
	avgBottom = avgRGB{r: (sumBottomR + 4) >> 3, g: (sumBottomG + 4) >> 3, b: (sumBottomB + 4) >> 3}

	return
}

func grayDistance2(p rgba8, target avgRGB) uint32 {
	dR := int(p.r) - target.r
	dG := int(p.g) - target.g
	dB := int(p.b) - target.b
	dGray := (dR + dG + dB) / 3
	eR := dR - dGray
	eG := dG - dGray
	eB := dB - dGray
	return uint32(eR*eR + eG*eG + eB*eB)
}

func calcMostLikelyFlip(block *[16]rgba8, avgLeft, avgRight, avgTop, avgBottom avgRGB) bool {
	var leftSum, rightSum, topSum, bottomSum uint32
	for i := 0; i < 8; i++ {
		leftSum += grayDistance2(block[i], avgLeft)
		rightSum += grayDistance2(block[i+8], avgRight)
		topSum += grayDistance2(block[topMapping[i]], avgTop)
		bottomSum += grayDistance2(block[bottomMapping[i]], avgBottom)
	}
	return topSum+bottomSum < leftSum+rightSum
}

func tryDifferential(block *[16]rgba8, avgLeft, avgRight, avgTop, avgBottom avgRGB, flip bool, radius int) (etc1Result, bool) {
	var c1, c2 avgRGB
	var map1, map2 *[8]uint8
	if flip {
		c1, c2 = avgTop, avgBottom
		map1, map2 = &topMapping, &bottomMapping
	} else {
		c1, c2 = avgLeft, avgRight
		map1, map2 = &leftMapping, &rightMapping
	}

	half1R := moveAwayFromEdge(quant5(c1.r), radius)
	half1G := moveAwayFromEdge(quant5(c1.g), radius)
	half1B := moveAwayFromEdge(quant5(c1.b), radius)
	half2R := moveAwayFromEdge(quant5(c2.r), radius)
	half2G := moveAwayFromEdge(quant5(c2.g), radius)
	half2B := moveAwayFromEdge(quant5(c2.b), radius)

	// Bend colors into differential range if needed (etc2comp DifferentialTrys).
	half1R, half2R = bendDiff5(half1R, half2R)
	half1G, half2G = bendDiff5(half1G, half2G)
	half1B, half2B = bendDiff5(half1B, half2B)

	var half1Tries [125]halfTry
	var half2Tries [125]halfTry
	n1, best1 := tryDifferentialHalf(block, map1, radius, half1R, half1G, half1B, half1Tries[:])
	n2, best2 := tryDifferentialHalf(block, map2, radius, half2R, half2G, half2B, half2Tries[:])

	// Fast path: if best deltas are valid.
	dR := best2.r - best1.r
	dG := best2.g - best1.g
	dB := best2.b - best1.b
	var chosen1, chosen2 halfTry
	if validDiffDelta(dR) && validDiffDelta(dG) && validDiffDelta(dB) {
		chosen1, chosen2 = best1, best2
	} else {
		// Search the next best pair within delta constraints.
		bestErr := maxErr
		found := false
		for i := 0; i < n1; i++ {
			t1 := half1Tries[i]
			for j := 0; j < n2; j++ {
				t2 := half2Tries[j]
				dr := t2.r - t1.r
				dg := t2.g - t1.g
				db := t2.b - t1.b
				if !validDiffDelta(dr) || !validDiffDelta(dg) || !validDiffDelta(db) {
					continue
				}
				e := t1.err + t2.err
				if e < bestErr {
					bestErr = e
					chosen1, chosen2 = t1, t2
					found = true
				}
			}
		}
		if !found {
			return etc1Result{}, false
		}
	}

	var out etc1Result
	out.diff = true
	out.flip = flip
	out.r1, out.g1, out.b1 = chosen1.r, chosen1.g, chosen1.b
	out.r2, out.g2, out.b2 = chosen2.r, chosen2.g, chosen2.b
	out.cw1, out.cw2 = chosen1.cw, chosen2.cw
	out.err = chosen1.err + chosen2.err

	for i := 0; i < 8; i++ {
		out.selectors[map1[i]] = chosen1.selectors[i]
		out.selectors[map2[i]] = chosen2.selectors[i]
	}

	return out, true
}

func validDiffDelta(d int) bool { return d >= -4 && d <= 3 }

func bendDiff5(a, b int) (int, int) {
	d := b - a
	if d > 3 {
		a += (d - 3) / 2
		b = a + 3
		return a, b
	}
	if d < -4 {
		a += (d + 4) / 2
		b = a - 4
		return a, b
	}
	return a, b
}

func moveAwayFromEdge(v, radius int) int {
	if v < radius {
		return radius
	}
	if v > 31-radius {
		return 31 - radius
	}
	return v
}

func tryDifferentialHalf(block *[16]rgba8, mapping *[8]uint8, radius int, centerR, centerG, centerB int, out []halfTry) (int, halfTry) {
	var srcR, srcG, srcB [8]int
	for i := 0; i < 8; i++ {
		p := block[mapping[i]]
		srcR[i] = int(p.r)
		srcG[i] = int(p.g)
		srcB[i] = int(p.b)
	}

	best := halfTry{err: maxErr}
	n := 0
	for r := centerR - radius; r <= centerR+radius; r++ {
		if r < 0 || r > 31 {
			continue
		}
		for g := centerG - radius; g <= centerG+radius; g++ {
			if g < 0 || g > 31 {
				continue
			}
			for b := centerB - radius; b <= centerB+radius; b++ {
				if b < 0 || b > 31 {
					continue
				}

				t := halfTry{r: r, g: g, b: b, err: maxErr}
				baseR := expand5(r)
				baseG := expand5(g)
				baseB := expand5(b)

				for cw := 0; cw < 8; cw++ {
					var selectors [8]uint8
					var cwErr uint32

					d0 := cwTable[cw][0]
					d1 := cwTable[cw][1]
					d2 := cwTable[cw][2]
					d3 := cwTable[cw][3]

					r0 := clamp255(baseR + d0)
					g0 := clamp255(baseG + d0)
					b0 := clamp255(baseB + d0)

					r1 := clamp255(baseR + d1)
					g1 := clamp255(baseG + d1)
					b1 := clamp255(baseB + d1)

					r2 := clamp255(baseR + d2)
					g2 := clamp255(baseG + d2)
					b2 := clamp255(baseB + d2)

					r3 := clamp255(baseR + d3)
					g3 := clamp255(baseG + d3)
					b3 := clamp255(baseB + d3)

					for i := 0; i < 8; i++ {
						sr := srcR[i]
						sg := srcG[i]
						sb := srcB[i]

						dr0 := sr - r0
						dg0 := sg - g0
						db0 := sb - b0
						e0 := uint32(dr0*dr0 + dg0*dg0 + db0*db0)

						dr1 := sr - r1
						dg1 := sg - g1
						db1 := sb - b1
						e1 := uint32(dr1*dr1 + dg1*dg1 + db1*db1)

						dr2 := sr - r2
						dg2 := sg - g2
						db2 := sb - b2
						e2 := uint32(dr2*dr2 + dg2*dg2 + db2*db2)

						dr3 := sr - r3
						dg3 := sg - g3
						db3 := sb - b3
						e3 := uint32(dr3*dr3 + dg3*dg3 + db3*db3)

						// Selectors are ordered as in etc2comp CW table: [0]=+a, [1]=+b, [2]=-a, [3]=-b.
						sel := uint8(0)
						bestE := e0
						if e1 < bestE {
							bestE = e1
							sel = 1
						}
						if e2 < bestE {
							bestE = e2
							sel = 2
						}
						if e3 < bestE {
							bestE = e3
							sel = 3
						}
						selectors[i] = sel
						cwErr += bestE
					}

					if cwErr < t.err {
						t.err = cwErr
						t.cw = cw
						t.selectors = selectors
					}
				}

				out[n] = t
				n++
				if t.err < best.err {
					best = t
				}
			}
		}
	}
	return n, best
}

func tryIndividual(block *[16]rgba8, avgLeft, avgRight, avgTop, avgBottom avgRGB, flip bool, radius int) etc1Result {
	var c1, c2 avgRGB
	var map1, map2 *[8]uint8
	if flip {
		c1, c2 = avgTop, avgBottom
		map1, map2 = &topMapping, &bottomMapping
	} else {
		c1, c2 = avgLeft, avgRight
		map1, map2 = &leftMapping, &rightMapping
	}

	half1R := moveAwayFromEdge4(quant4(c1.r), radius)
	half1G := moveAwayFromEdge4(quant4(c1.g), radius)
	half1B := moveAwayFromEdge4(quant4(c1.b), radius)
	half2R := moveAwayFromEdge4(quant4(c2.r), radius)
	half2G := moveAwayFromEdge4(quant4(c2.g), radius)
	half2B := moveAwayFromEdge4(quant4(c2.b), radius)

	var half1Tries [125]halfTry
	var half2Tries [125]halfTry
	_, best1 := tryIndividualHalf(block, map1, radius, half1R, half1G, half1B, half1Tries[:])
	_, best2 := tryIndividualHalf(block, map2, radius, half2R, half2G, half2B, half2Tries[:])

	var out etc1Result
	out.diff = false
	out.flip = flip
	out.r1, out.g1, out.b1 = best1.r, best1.g, best1.b
	out.r2, out.g2, out.b2 = best2.r, best2.g, best2.b
	out.cw1, out.cw2 = best1.cw, best2.cw
	out.err = best1.err + best2.err

	for i := 0; i < 8; i++ {
		out.selectors[map1[i]] = best1.selectors[i]
		out.selectors[map2[i]] = best2.selectors[i]
	}

	return out
}

func moveAwayFromEdge4(v, radius int) int {
	if v < radius {
		return radius
	}
	if v > 15-radius {
		return 15 - radius
	}
	return v
}

func tryIndividualHalf(block *[16]rgba8, mapping *[8]uint8, radius int, centerR, centerG, centerB int, out []halfTry) (int, halfTry) {
	var srcR, srcG, srcB [8]int
	for i := 0; i < 8; i++ {
		p := block[mapping[i]]
		srcR[i] = int(p.r)
		srcG[i] = int(p.g)
		srcB[i] = int(p.b)
	}

	best := halfTry{err: maxErr}
	n := 0
	for r := centerR - radius; r <= centerR+radius; r++ {
		if r < 0 || r > 15 {
			continue
		}
		for g := centerG - radius; g <= centerG+radius; g++ {
			if g < 0 || g > 15 {
				continue
			}
			for b := centerB - radius; b <= centerB+radius; b++ {
				if b < 0 || b > 15 {
					continue
				}

				t := halfTry{r: r, g: g, b: b, err: maxErr}
				baseR := expand4(r)
				baseG := expand4(g)
				baseB := expand4(b)

				for cw := 0; cw < 8; cw++ {
					var selectors [8]uint8
					var cwErr uint32

					d0 := cwTable[cw][0]
					d1 := cwTable[cw][1]
					d2 := cwTable[cw][2]
					d3 := cwTable[cw][3]

					r0 := clamp255(baseR + d0)
					g0 := clamp255(baseG + d0)
					b0 := clamp255(baseB + d0)

					r1 := clamp255(baseR + d1)
					g1 := clamp255(baseG + d1)
					b1 := clamp255(baseB + d1)

					r2 := clamp255(baseR + d2)
					g2 := clamp255(baseG + d2)
					b2 := clamp255(baseB + d2)

					r3 := clamp255(baseR + d3)
					g3 := clamp255(baseG + d3)
					b3 := clamp255(baseB + d3)

					for i := 0; i < 8; i++ {
						sr := srcR[i]
						sg := srcG[i]
						sb := srcB[i]

						dr0 := sr - r0
						dg0 := sg - g0
						db0 := sb - b0
						e0 := uint32(dr0*dr0 + dg0*dg0 + db0*db0)

						dr1 := sr - r1
						dg1 := sg - g1
						db1 := sb - b1
						e1 := uint32(dr1*dr1 + dg1*dg1 + db1*db1)

						dr2 := sr - r2
						dg2 := sg - g2
						db2 := sb - b2
						e2 := uint32(dr2*dr2 + dg2*dg2 + db2*db2)

						dr3 := sr - r3
						dg3 := sg - g3
						db3 := sb - b3
						e3 := uint32(dr3*dr3 + dg3*dg3 + db3*db3)

						sel := uint8(0)
						bestE := e0
						if e1 < bestE {
							bestE = e1
							sel = 1
						}
						if e2 < bestE {
							bestE = e2
							sel = 2
						}
						if e3 < bestE {
							bestE = e3
							sel = 3
						}
						selectors[i] = sel
						cwErr += bestE
					}

					if cwErr < t.err {
						t.err = cwErr
						t.cw = cw
						t.selectors = selectors
					}
				}

				out[n] = t
				n++
				if t.err < best.err {
					best = t
				}
			}
		}
	}
	return n, best
}

func packETC1(res etc1Result) uint64 {
	var lo uint32
	if res.diff {
		dr := res.r2 - res.r1
		dg := res.g2 - res.g1
		db := res.b2 - res.b1

		lo |= uint32(dr&7) << 0
		lo |= uint32(res.r1&31) << 3
		lo |= uint32(dg&7) << 8
		lo |= uint32(res.g1&31) << 11
		lo |= uint32(db&7) << 16
		lo |= uint32(res.b1&31) << 19
		if res.flip {
			lo |= 1 << 24
		}
		lo |= 1 << 25 // diff
		lo |= uint32(res.cw2&7) << 26
		lo |= uint32(res.cw1&7) << 29
	} else {
		lo |= uint32(res.r2&15) << 0
		lo |= uint32(res.r1&15) << 4
		lo |= uint32(res.g2&15) << 8
		lo |= uint32(res.g1&15) << 12
		lo |= uint32(res.b2&15) << 16
		lo |= uint32(res.b1&15) << 20
		if res.flip {
			lo |= 1 << 24
		}
		// diff=0
		lo |= uint32(res.cw2&7) << 26
		lo |= uint32(res.cw1&7) << 29
	}

	var selectors uint32
	for i := 0; i < 16; i++ {
		sel := res.selectors[i]
		selectors |= uint32(sel>>1) << uint32(i^8)
		selectors |= uint32(sel&1) << uint32((16+i)^8)
	}

	return uint64(lo) | (uint64(selectors) << 32)
}
