package dxt5

import (
	"encoding/binary"
	"math"
)

type fastColor struct {
	r, g, b uint8
}

func packFastColor(c fastColor) uint16 {
	return uint16(mul8bit(int(c.r), 31))<<11 | uint16(mul8bit(int(c.g), 63))<<5 | uint16(mul8bit(int(c.b), 31))
}

func unpackFastColor(c565 uint16) fastColor {
	r5 := (c565 & 0xF800) >> 11
	g6 := (c565 & 0x07E0) >> 5
	b5 := (c565 & 0x001F) >> 0

	return fastColor{
		r: expand5[r5],
		g: expand6[g6],
		b: expand5[b5],
	}
}

func unpackFastColorUnscaled(c565 uint16) fastColor {
	return fastColor{
		r: uint8((c565 & 0xF800) >> 11),
		g: uint8((c565 & 0x07E0) >> 5),
		b: uint8((c565 & 0x001F) >> 0),
	}
}

func packFastColorUnscaled(c fastColor) uint16 {
	return uint16(c.b) | uint16(c.g)<<5 | uint16(c.r)<<11
}

func evalFastColors(dst *[4]fastColor, c0, c1 uint16) {
	dst[0] = unpackFastColor(c0)
	dst[1] = unpackFastColor(c1)

	dst[2] = fastColor{
		r: uint8((int(dst[0].r)*2 + int(dst[1].r)) / 3),
		g: uint8((int(dst[0].g)*2 + int(dst[1].g)) / 3),
		b: uint8((int(dst[0].b)*2 + int(dst[1].b)) / 3),
	}
	dst[3] = fastColor{
		r: uint8((int(dst[1].r)*2 + int(dst[0].r)) / 3),
		g: uint8((int(dst[1].g)*2 + int(dst[0].g)) / 3),
		b: uint8((int(dst[1].b)*2 + int(dst[0].b)) / 3),
	}
}

func matchFastBlockColors(block *[16]pixel, colors *[4]fastColor, selectors *[16]uint8) bool {
	dirr := int(colors[0].r) - int(colors[1].r)
	dirg := int(colors[0].g) - int(colors[1].g)
	dirb := int(colors[0].b) - int(colors[1].b)

	var stops [4]int
	for i := 0; i < 4; i++ {
		stops[i] = int(colors[i].r)*dirr + int(colors[i].g)*dirg + int(colors[i].b)*dirb
	}

	c0Point := (stops[1] + stops[3]) >> 1
	halfPoint := (stops[3] + stops[2]) >> 1
	c3Point := (stops[2] + stops[0]) >> 1

	status := false
	var first uint8
	for i := 0; i < 16; i++ {
		p := block[i]
		dot := int(p.r)*dirr + int(p.g)*dirg + int(p.b)*dirb

		var s uint8
		if dot < halfPoint {
			if dot < c0Point {
				s = 1
			} else {
				s = 3
			}
		} else {
			if dot < c3Point {
				s = 2
			} else {
				s = 0
			}
		}

		selectors[i] = s
		if i == 0 {
			first = s
		} else if s != first {
			status = true
		}
	}

	return status
}

func optimizeFastBlockColors(block *[16]pixel, ep0, ep1 *uint16, aveColor *[3]uint32, axis *[3]float32) bool {
	var minv [3]int
	var maxv [3]int

	{
		sum := uint32(block[0].r)
		minR := int(block[0].r)
		maxR := minR
		for i := 1; i < 16; i++ {
			v := int(block[i].r)
			sum += uint32(v)
			if v < minR {
				minR = v
			}
			if v > maxR {
				maxR = v
			}
		}
		aveColor[0] = (sum + 8) / 16
		minv[0], maxv[0] = minR, maxR
	}
	{
		sum := uint32(block[0].g)
		minG := int(block[0].g)
		maxG := minG
		for i := 1; i < 16; i++ {
			v := int(block[i].g)
			sum += uint32(v)
			if v < minG {
				minG = v
			}
			if v > maxG {
				maxG = v
			}
		}
		aveColor[1] = (sum + 8) / 16
		minv[1], maxv[1] = minG, maxG
	}
	{
		sum := uint32(block[0].b)
		minB := int(block[0].b)
		maxB := minB
		for i := 1; i < 16; i++ {
			v := int(block[i].b)
			sum += uint32(v)
			if v < minB {
				minB = v
			}
			if v > maxB {
				maxB = v
			}
		}
		aveColor[2] = (sum + 8) / 16
		minv[2], maxv[2] = minB, maxB
	}

	if (minv[0] == maxv[0]) && (minv[1] == maxv[1]) && (minv[2] == maxv[2]) {
		return false
	}

	var cov [6]float64
	for i := 0; i < 16; i++ {
		r := float64(int(block[i].r) - int(aveColor[0]))
		g := float64(int(block[i].g) - int(aveColor[1]))
		b := float64(int(block[i].b) - int(aveColor[2]))

		cov[0] += r * r
		cov[1] += r * g
		cov[2] += r * b
		cov[3] += g * g
		cov[4] += g * b
		cov[5] += b * b
	}

	var covf [6]float64
	for i := 0; i < 6; i++ {
		covf[i] = cov[i] * (1.0 / 255.0)
	}

	vfr := float64(maxv[0] - minv[0])
	vfg := float64(maxv[1] - minv[1])
	vfb := float64(maxv[2] - minv[2])

	for iter := 0; iter < 4; iter++ {
		r := vfr*covf[0] + vfg*covf[1] + vfb*covf[2]
		g := vfr*covf[1] + vfg*covf[3] + vfb*covf[4]
		b := vfr*covf[2] + vfg*covf[4] + vfb*covf[5]

		vfr = r
		vfg = g
		vfb = b
	}

	magn := math.Max(math.Max(math.Abs(vfr), math.Abs(vfg)), math.Abs(vfb))
	var vr, vg, vb int

	if magn < 4.0 {
		vr, vg, vb = 148, 300, 58
		axis[0] = float32(vr)
		axis[1] = float32(vg)
		axis[2] = float32(vb)
	} else {
		magn = 512.0 / magn
		vfr *= magn
		vfg *= magn
		vfb *= magn

		vr = int(vfr)
		vg = int(vfg)
		vb = int(vfb)

		axis[0] = float32(vfr)
		axis[1] = float32(vfg)
		axis[2] = float32(vfb)
	}

	mind := int(block[0].r)*vr + int(block[0].g)*vg + int(block[0].b)*vb
	maxd := mind
	minp := block[0]
	maxp := block[0]

	for i := 1; i < 16; i++ {
		p := block[i]
		dot := int(p.r)*vr + int(p.g)*vg + int(p.b)*vb
		if dot < mind {
			mind = dot
			minp = p
		}
		if dot > maxd {
			maxd = dot
			maxp = p
		}
	}

	*ep0 = packFastColor(fastColor{r: maxp.r, g: maxp.g, b: maxp.b})
	*ep1 = packFastColor(fastColor{r: minp.r, g: minp.g, b: minp.b})

	return true
}

func refineFastBlock(block *[16]pixel, ep0, ep1 *uint16, selectors *[16]uint8) bool {
	var (
		w1Tab  = [4]int{3, 0, 2, 1}
		prods0 = [4]int{0x00, 0x00, 0x02, 0x02}
		prods1 = [4]int{0x00, 0x09, 0x01, 0x04}
		prods2 = [4]int{0x09, 0x00, 0x04, 0x01}
		akku0  float64
		akku1  float64
		akku2  float64
		at1R   float64
		at1G   float64
		at1B   float64
		at2R   float64
		at2G   float64
		at2B   float64
	)

	for i := 0; i < 16; i++ {
		step := selectors[i]
		w1 := w1Tab[step]

		akku0 += float64(prods0[step])
		akku1 += float64(prods1[step])
		akku2 += float64(prods2[step])

		p := block[i]
		r := float64(p.r)
		g := float64(p.g)
		b := float64(p.b)

		at1R += float64(w1) * r
		at1G += float64(w1) * g
		at1B += float64(w1) * b
		at2R += r
		at2G += g
		at2B += b
	}

	at2R = 3*at2R - at1R
	at2G = 3*at2G - at1G
	at2B = 3*at2B - at1B

	xx := akku2
	yy := akku1
	xy := akku0

	t := xx*yy - xy*xy
	if yy == 0 || xx == 0 || math.Abs(t) < .0000125 {
		return false
	}

	frb := (3.0 * 31.0 / 255.0) / t
	fg := frb * (63.0 / 31.0)

	oldEp0 := *ep0
	oldEp1 := *ep1

	max16 := uint16(clampInt(int((at1R*yy-at2R*xy)*frb+0.5), 0, 31))<<11 |
		uint16(clampInt(int((at1G*yy-at2G*xy)*fg+0.5), 0, 63))<<5 |
		uint16(clampInt(int((at1B*yy-at2B*xy)*frb+0.5), 0, 31))<<0

	min16 := uint16(clampInt(int((at2R*xx-at1R*xy)*frb+0.5), 0, 31))<<11 |
		uint16(clampInt(int((at2G*xx-at1G*xy)*fg+0.5), 0, 63))<<5 |
		uint16(clampInt(int((at2B*xx-at1B*xy)*frb+0.5), 0, 31))<<0

	*ep0 = max16
	*ep1 = min16

	return oldEp0 != *ep0 || oldEp1 != *ep1
}

func determineFastSelectors(block *[16]pixel, ep0, ep1 uint16, selectors *[16]uint8) bool {
	if ep0 == ep1 {
		for i := 0; i < 16; i++ {
			selectors[i] = 0
		}
		return false
	}

	var colors [4]fastColor
	evalFastColors(&colors, ep0, ep1)
	return matchFastBlockColors(block, &colors, selectors)
}

func determineFastError(block *[16]pixel, ep0, ep1 uint16, earlyOut uint64) uint64 {
	var colors [4]fastColor
	evalFastColors(&colors, ep0, ep1)

	dirr := int(colors[0].r) - int(colors[1].r)
	dirg := int(colors[0].g) - int(colors[1].g)
	dirb := int(colors[0].b) - int(colors[1].b)

	var stops [4]int
	for i := 0; i < 4; i++ {
		stops[i] = int(colors[i].r)*dirr + int(colors[i].g)*dirg + int(colors[i].b)*dirb
	}

	c0Point := (stops[1] + stops[3]) >> 1
	halfPoint := (stops[3] + stops[2]) >> 1
	c3Point := (stops[2] + stops[0]) >> 1

	var total uint64
	for i := 0; i < 16; i++ {
		p := block[i]
		sel := 0
		if ep0 != ep1 {
			dot := int(p.r)*dirr + int(p.g)*dirg + int(p.b)*dirb
			if dot < halfPoint {
				if dot < c0Point {
					sel = 1
				} else {
					sel = 3
				}
			} else {
				if dot < c3Point {
					sel = 2
				} else {
					sel = 0
				}
			}
		}

		c := colors[sel]
		dr := int(p.r) - int(c.r)
		total += uint64(dr * dr)
		dg := int(p.g) - int(c.g)
		total += uint64(dg * dg)
		db := int(p.b) - int(c.b)
		total += uint64(db * db)

		if total >= earlyOut {
			break
		}
	}

	return total
}

func refineFastEndpoints(block *[16]pixel, ep0, ep1 *uint16, selectors *[16]uint8) bool {
	optimized := false
	limits := [3]int{31, 63, 31}

	for trial := 0; trial < 2; trial++ {
		var colors [4]fastColor
		evalFastColors(&colors, *ep0, *ep1)

		var totalError [3]uint64
		for i := 0; i < 16; i++ {
			p := block[i]
			s := selectors[i]
			c := colors[s]

			e := int(p.r) - int(c.r)
			totalError[0] += uint64(e * e)

			e = int(p.g) - int(c.g)
			totalError[1] += uint64(e * e)

			e = int(p.b) - int(c.b)
			totalError[2] += uint64(e * e)
		}

		endpoints := [2]fastColor{
			unpackFastColorUnscaled(*ep0),
			unpackFastColorUnscaled(*ep1),
		}
		expandedEndpoints := [2]fastColor{
			unpackFastColor(*ep0),
			unpackFastColor(*ep1),
		}

		trialOptimized := false

		for axis := 0; axis < 3; axis++ {
			if totalError[axis] == 0 {
				continue
			}

			var expand []uint8
			if axis == 1 {
				expand = expand6[:]
			} else {
				expand = expand5[:]
			}

			for e := 0; e < 2; e++ {
				var v [4]int
				switch axis {
				case 0:
					v[e^1] = int(expandedEndpoints[e^1].r)
				case 1:
					v[e^1] = int(expandedEndpoints[e^1].g)
				default:
					v[e^1] = int(expandedEndpoints[e^1].b)
				}

				for t := -1; t <= 1; t += 2 {
					var cur int
					switch axis {
					case 0:
						cur = int(endpoints[e].r)
					case 1:
						cur = int(endpoints[e].g)
					default:
						cur = int(endpoints[e].b)
					}

					a := cur + t
					if a < 0 || a > limits[axis] {
						continue
					}

					v[e] = int(expand[a])
					v[2] = (v[0]*2 + v[1]) / 3
					v[3] = (v[0] + v[1]*2) / 3

					var axisError uint64
					for i := 0; i < 16; i++ {
						var pv int
						p := block[i]
						switch axis {
						case 0:
							pv = int(p.r)
						case 1:
							pv = int(p.g)
						default:
							pv = int(p.b)
						}

						d := v[selectors[i]] - pv
						axisError += uint64(d * d)
						if axisError >= totalError[axis] {
							break
						}
					}

					if axisError < totalError[axis] {
						switch axis {
						case 0:
							endpoints[e].r = uint8(a)
							expandedEndpoints[e].r = uint8(v[e])
						case 1:
							endpoints[e].g = uint8(a)
							expandedEndpoints[e].g = uint8(v[e])
						default:
							endpoints[e].b = uint8(a)
							expandedEndpoints[e].b = uint8(v[e])
						}

						if e == 1 {
							*ep1 = packFastColorUnscaled(endpoints[1])
						} else {
							*ep0 = packFastColorUnscaled(endpoints[0])
						}

						determineFastSelectors(block, *ep0, *ep1, selectors)
						evalFastColors(&colors, *ep0, *ep1)

						totalError[0], totalError[1], totalError[2] = 0, 0, 0
						for i := 0; i < 16; i++ {
							p := block[i]
							s := selectors[i]
							c := colors[s]

							e := int(p.r) - int(c.r)
							totalError[0] += uint64(e * e)

							e = int(p.g) - int(c.g)
							totalError[1] += uint64(e * e)

							e = int(p.b) - int(c.b)
							totalError[2] += uint64(e * e)
						}

						trialOptimized = true
					}
				}
			}
		}

		if !trialOptimized {
			break
		}
		optimized = true
	}

	return optimized
}

func fastHash32Uint32(x uint32) uint32 {
	var buf [4]byte
	binary.LittleEndian.PutUint32(buf[:], x)

	data := buf[:]
	hash := uint32(len(data))

	hash += uint32(uint16(data[0]) | uint16(data[1])<<8)
	tmp := (uint32(uint16(data[2])|uint16(data[3])<<8) << 11) ^ hash
	hash = (hash << 16) ^ tmp
	hash += hash >> 11

	hash ^= hash << 3
	hash += hash >> 5
	hash ^= hash << 4
	hash += hash >> 17
	hash ^= hash << 25
	hash += hash >> 6

	return hash
}

func refineFastEndpoints2(block *[16]pixel, ep0, ep1 *uint16, selectors *[16]uint8, axis *[3]float32) {
	origErr := determineFastError(block, *ep0, *ep1, ^uint64(0))
	if origErr == 0 {
		return
	}

	ax0 := float64(axis[0])
	ax1 := float64(axis[1])
	ax2 := float64(axis[2])
	l := 1.0 / math.Sqrt(ax0*ax0+ax1*ax1+ax2*ax2)
	p0 := float32(ax0 * l)
	p1 := float32(ax1 * l)
	p2 := float32(ax2 * l)

	const distPerTrial = float32(0.027063293)
	const probeRange = 8
	const numIters = 4
	const numTrials = probeRange*2 + 1

	sp0 := p0 * distPerTrial * 31
	sp1 := p1 * distPerTrial * 63
	sp2 := p2 * distPerTrial * 31

	io0 := -sp0*probeRange + 0.5
	io1 := -sp1*probeRange + 0.5
	io2 := -sp2*probeRange + 0.5

	curErr := origErr

	var probeLow [numTrials]uint16
	var probeHigh [numTrials]uint16

	for iter := 0; iter < numIters; iter++ {
		loUnscaled := unpackFastColorUnscaled(*ep0)
		hiUnscaled := unpackFastColorUnscaled(*ep1)

		lo0 := float32(loUnscaled.r)
		lo1 := float32(loUnscaled.g)
		lo2 := float32(loUnscaled.b)
		hi0 := float32(hiUnscaled.r)
		hi1 := float32(hiUnscaled.g)
		hi2 := float32(hiUnscaled.b)

		pl0 := lo0 + io0
		pl1 := lo1 + io1
		pl2 := lo2 + io2
		for i := 0; i < numTrials; i++ {
			r := clampInt(int(math.Floor(float64(pl0))), 0, 31)
			g := clampInt(int(math.Floor(float64(pl1))), 0, 63)
			b := clampInt(int(math.Floor(float64(pl2))), 0, 31)
			probeLow[i] = uint16(b | (g << 5) | (r << 11))

			pl0 += sp0
			pl1 += sp1
			pl2 += sp2
		}

		ph0 := hi0 + io0
		ph1 := hi1 + io1
		ph2 := hi2 + io2
		for i := 0; i < numTrials; i++ {
			r := clampInt(int(math.Floor(float64(ph0))), 0, 31)
			g := clampInt(int(math.Floor(float64(ph1))), 0, 63)
			b := clampInt(int(math.Floor(float64(ph2))), 0, 31)
			probeHigh[i] = uint16(b | (g << 5) | (r << 11))

			ph0 += sp0
			ph1 += sp1
			ph2 += sp2
		}

		best0 := *ep0
		best1 := *ep1

		var hash [4]uint64
		c := uint32(best0) | uint32(best1)<<16
		c = fastHash32Uint32(c)
		hash[(c>>6)&3] = 1 << (c & 63)

		for i := 0; i < numTrials; i++ {
			for j := 0; j < numTrials; j++ {
				l := probeLow[i]
				h := probeHigh[j]
				if l < h {
					l, h = h, l
				}

				c := uint32(l) | uint32(h)<<16
				c = fastHash32Uint32(c)

				mask := uint64(1) << (c & 63)
				ofs := (c >> 6) & 3
				if hash[ofs]&mask != 0 {
					continue
				}
				hash[ofs] |= mask

				newErr := determineFastError(block, l, h, curErr)
				if newErr < curErr {
					best0 = l
					best1 = h
					curErr = newErr
				}
			}
		}

		improved := false
		if best0 != *ep0 || best1 != *ep1 {
			*ep0 = best0
			*ep1 = best1
			determineFastSelectors(block, *ep0, *ep1, selectors)
			improved = true
		}

		if refineFastEndpoints(block, ep0, ep1, selectors) {
			improved = true
			cur := determineFastError(block, *ep0, *ep1, ^uint64(0))
			if cur == 0 {
				return
			}
		}

		if !improved {
			break
		}
	}
}

func compressColorBlockFast(dst []byte, block *[16]pixel, refine bool) {
	var aveColor [3]uint32
	var axis [3]float32

	var ep0, ep1 uint16
	var selectors [16]uint8

	if !optimizeFastBlockColors(block, &ep0, &ep1, &aveColor, &axis) {
		r := aveColor[0]
		g := aveColor[1]
		b := aveColor[2]
		for i := 0; i < 16; i++ {
			selectors[i] = 2
		}
		ep0 = uint16(oMatch5[r][0])<<11 | uint16(oMatch6[g][0])<<5 | uint16(oMatch5[b][0])
		ep1 = uint16(oMatch5[r][1])<<11 | uint16(oMatch6[g][1])<<5 | uint16(oMatch5[b][1])
	} else {
		if !determineFastSelectors(block, ep0, ep1, &selectors) {
			r := aveColor[0]
			g := aveColor[1]
			b := aveColor[2]
			for i := 0; i < 16; i++ {
				selectors[i] = 2
			}
			ep0 = uint16(oMatch5[r][0])<<11 | uint16(oMatch6[g][0])<<5 | uint16(oMatch5[b][0])
			ep1 = uint16(oMatch5[r][1])<<11 | uint16(oMatch6[g][1])<<5 | uint16(oMatch5[b][1])
		} else {
			if refineFastBlock(block, &ep0, &ep1, &selectors) {
				determineFastSelectors(block, ep0, ep1, &selectors)
			}
			if refine {
				refineFastEndpoints2(block, &ep0, &ep1, &selectors, &axis)
			}
		}
	}

	if ep0 < ep1 {
		ep0, ep1 = ep1, ep0
		for i := 0; i < 16; i++ {
			selectors[i] ^= 1
		}
	}

	var mask uint32
	for i := 15; i >= 0; i-- {
		mask <<= 2
		mask |= uint32(selectors[i])
	}

	binary.LittleEndian.PutUint16(dst[0:2], ep0)
	binary.LittleEndian.PutUint16(dst[2:4], ep1)
	binary.LittleEndian.PutUint32(dst[4:8], mask)
}
