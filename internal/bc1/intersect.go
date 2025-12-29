package bc1

type ray3 struct {
	origin vec3
	dir    vec3
}

type aabb3 struct {
	min vec3
	max vec3
}

type intersectResult int

const (
	intersectFailure intersectResult = iota
	intersectSuccess
	intersectInside
)

func rayAABB(coord *vec3, t *float32, ray ray3, box aabb3) intersectResult {
	const (
		cRight  = 0
		cLeft   = 1
		cMiddle = 2
	)

	inside := true
	var quadrant [3]int
	var candidatePlane [3]float32

	for i := 0; i < 3; i++ {
		if ray.origin[i] < box.min[i] {
			quadrant[i] = cLeft
			candidatePlane[i] = box.min[i]
			inside = false
		} else if ray.origin[i] > box.max[i] {
			quadrant[i] = cRight
			candidatePlane[i] = box.max[i]
			inside = false
		} else {
			quadrant[i] = cMiddle
		}
	}

	if inside {
		*coord = ray.origin
		*t = 0
		return intersectInside
	}

	var maxT [3]float32
	for i := 0; i < 3; i++ {
		if quadrant[i] != cMiddle && ray.dir[i] != 0 {
			maxT[i] = (candidatePlane[i] - ray.origin[i]) / ray.dir[i]
		} else {
			maxT[i] = -1
		}
	}

	whichPlane := 0
	for i := 1; i < 3; i++ {
		if maxT[whichPlane] < maxT[i] {
			whichPlane = i
		}
	}

	if maxT[whichPlane] < 0 {
		return intersectFailure
	}

	for i := 0; i < 3; i++ {
		if i != whichPlane {
			(*coord)[i] = ray.origin[i] + maxT[whichPlane]*ray.dir[i]
			if (*coord)[i] < box.min[i] || (*coord)[i] > box.max[i] {
				return intersectFailure
			}
		} else {
			(*coord)[i] = candidatePlane[i]
		}
	}

	*t = maxT[whichPlane]
	return intersectSuccess
}
