package bc1

func packColor(color colorQuad, scaled bool, bias uint32) uint16 {
	r := uint32(color[compR])
	g := uint32(color[compG])
	b := uint32(color[compB])

	if scaled {
		r = (r*31 + bias) / 255
		g = (g*63 + bias) / 255
		b = (b*31 + bias) / 255
	}

	if r > 31 {
		r = 31
	}
	if g > 63 {
		g = 63
	}
	if b > 31 {
		b = 31
	}

	return uint16(b | (g << 5) | (r << 11))
}

func packColorRGB(r, g, b uint32, scaled bool, bias uint32) uint16 {
	return packColor(colorQuad{uint8(r), uint8(g), uint8(b), 0}, scaled, bias)
}

func unpackColor(packed uint16, scaled bool, alpha uint8) colorQuad {
	b := uint8(packed & 31)
	g := uint8((packed >> 5) & 63)
	r := uint8((packed >> 11) & 31)

	if scaled {
		b = (b << 3) | (b >> 2)
		g = (g << 2) | (g >> 4)
		r = (r << 3) | (r >> 2)
	}

	return colorQuad{r, g, b, alpha}
}

func unpackToVec3(packed uint16) vec3 {
	c := unpackColor(packed, false, 0)
	return vec3{
		float32(c[compR]) * (1.0 / 31.0),
		float32(c[compG]) * (1.0 / 63.0),
		float32(c[compB]) * (1.0 / 31.0),
	}
}

func unpackToVec3Raw(packed uint16) vec3 {
	c := unpackColor(packed, false, 0)
	return vec3{float32(c[compR]), float32(c[compG]), float32(c[compB])}
}
