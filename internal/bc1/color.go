package bc1

const (
	perceptualRWeight = 8
	perceptualGWeight = 25
	perceptualBWeight = 1

	// RGB->YCbCr constants (scaled by 2^16).
	yR = 19595
	yG = 38470
	yB = 7471
)

func elucidianDistance(c0, c1 colorQuad, alpha bool) uint32 {
	dr := int32(c0[compR]) - int32(c1[compR])
	dg := int32(c0[compG]) - int32(c1[compG])
	db := int32(c0[compB]) - int32(c1[compB])
	if alpha {
		da := int32(c0[compA]) - int32(c1[compA])
		return uint32(dr*dr + dg*dg + db*db + da*da)
	}
	return uint32(dr*dr + dg*dg + db*db)
}

func weightedElucidianDistance(c0, c1 colorQuad, wr, wg, wb, wa int32) uint32 {
	dr := int32(c0[compR]) - int32(c1[compR])
	dg := int32(c0[compG]) - int32(c1[compG])
	db := int32(c0[compB]) - int32(c1[compB])
	da := int32(c0[compA]) - int32(c1[compA])
	return uint32(wr*dr*dr + wg*dg*dg + wb*db*db + wa*da*da)
}

func rgbToY(c colorQuad) int32 {
	r := int32(c[compR])
	g := int32(c[compG])
	b := int32(c[compB])
	return (r*yR + g*yG + b*yB + 32768) >> 16
}
