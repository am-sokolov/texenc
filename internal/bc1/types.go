package bc1

import "math"

// ColorQuad is an RGBA color stored as 4 uint8 components.
type ColorQuad [4]uint8

type colorQuad = ColorQuad

const (
	compR = 0
	compG = 1
	compB = 2
	compA = 3
)

func componentMin(a, b colorQuad) colorQuad {
	var out colorQuad
	for i := 0; i < 4; i++ {
		if a[i] < b[i] {
			out[i] = a[i]
		} else {
			out[i] = b[i]
		}
	}
	return out
}

func componentMax(a, b colorQuad) colorQuad {
	var out colorQuad
	for i := 0; i < 4; i++ {
		if a[i] > b[i] {
			out[i] = a[i]
		} else {
			out[i] = b[i]
		}
	}
	return out
}

func clampInt(x, lo, hi int) int {
	if x < lo {
		return lo
	}
	if x > hi {
		return hi
	}
	return x
}

func clampFloat32(x, lo, hi float32) float32 {
	if x < lo {
		return lo
	}
	if x > hi {
		return hi
	}
	return x
}

func saturateFloat32(x float32) float32 {
	return clampFloat32(x, 0, 1)
}

type vec3 [3]float32

func (v vec3) add(o vec3) vec3 {
	return vec3{v[0] + o[0], v[1] + o[1], v[2] + o[2]}
}

func (v vec3) sub(o vec3) vec3 {
	return vec3{v[0] - o[0], v[1] - o[1], v[2] - o[2]}
}

func (v vec3) mulScalar(s float32) vec3 {
	return vec3{v[0] * s, v[1] * s, v[2] * s}
}

func (v vec3) divScalar(s float32) vec3 {
	return vec3{v[0] / s, v[1] / s, v[2] / s}
}

func (v vec3) dot(o vec3) float32 {
	return v[0]*o[0] + v[1]*o[1] + v[2]*o[2]
}

func (v vec3) squaredDistance(o vec3) float32 {
	d0 := v[0] - o[0]
	d1 := v[1] - o[1]
	d2 := v[2] - o[2]
	return d0*d0 + d1*d1 + d2*d2
}

func (v vec3) isWithinBounds(lo, hi float32) bool {
	return (v[0] >= lo) && (v[0] <= hi) &&
		(v[1] >= lo) && (v[1] <= hi) &&
		(v[2] >= lo) && (v[2] <= hi)
}

func (v vec3) normalize(def vec3) vec3 {
	len2 := float64(v[0])*float64(v[0]) + float64(v[1])*float64(v[1]) + float64(v[2])*float64(v[2])
	if len2 < 1e-10 {
		return def
	}
	invLen := float32(1.0 / math.Sqrt(len2))
	return v.mulScalar(invLen)
}

func lerpVec3(a, b vec3, t float32) vec3 {
	return vec3{
		a[0] + (b[0]-a[0])*t,
		a[1] + (b[1]-a[1])*t,
		a[2] + (b[2]-a[2])*t,
	}
}

func mulVec3Components(a, b vec3) vec3 {
	return vec3{a[0] * b[0], a[1] * b[1], a[2] * b[2]}
}
