package mygoflow

import "math"

// segDist 是點到線段的距離。
func segDist(px, py, x0, y0, x1, y1 float32) float32 {
	vx, vy := x1-x0, y1-y0
	l2 := vx*vx + vy*vy
	var t float32
	if l2 > 0 {
		t = min(max(((px-x0)*vx+(py-y0)*vy)/l2, 0), 1)
	}
	dx, dy := px-(x0+t*vx), py-(y0+t*vy)
	return float32(math.Sqrt(float64(dx*dx + dy*dy)))
}

func unit(x, y float32) (float32, float32) {
	l := float32(math.Hypot(float64(x), float64(y)))
	if l == 0 {
		return 1, 0
	}
	return x / l, y / l
}
