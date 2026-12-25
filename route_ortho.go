package mygoflow

import "math"

// ---- 含上下緣埠的正交路徑 ----
//
// 左右 × 左右的組合維持 orthogonal 原本的三種版型；只要有一端在上/下緣，就在少量候選折線中挑最好的：
// 候選一律以垂直於埠所在邊的短段（stubLen）離開/進入，中間最多三個轉折；排除自我折返者後，依序比較
// 「穿過兩端節點的長度」、「轉折數」、「總長」。

// inflate 是判斷「穿過節點」時節點外框往外擴的量（圖單位），避免路徑貼著外框走。
const inflate = stubLen / 2

func orthogonalFree(r routeParams) []pt {
	a, b := pt{r.ax, r.ay}, pt{r.bx, r.by}
	p := pt{a.x + r.da*stubLen, a.y + r.day*stubLen}
	q := pt{b.x + r.db*stubLen, b.y + r.dby*stubLen}

	// 中間線段可走的 x/y：中點優先（平手時保持對稱），再來是兩端、以及兩端點與節點外框的外側。
	xs := []float32{(p.x + q.x) / 2, p.x, q.x}
	ys := []float32{(p.y + q.y) / 2, p.y, q.y}
	const out = stubLen * 1.5
	lox, hix := min(p.x, q.x), max(p.x, q.x)
	loy, hiy := min(p.y, q.y), max(p.y, q.y)
	for _, rc := range [][4]float32{r.ar, r.br} {
		if rc == ([4]float32{}) {
			continue
		}
		xs = append(xs, rc[0]-stubLen, rc[2]+stubLen)
		ys = append(ys, rc[1]-stubLen, rc[3]+stubLen)
		lox, hix = min(lox, rc[0]), max(hix, rc[2])
		loy, hiy = min(loy, rc[1]), max(hiy, rc[3])
	}
	xs = append(xs, lox-out, hix+out)
	ys = append(ys, loy-out, hiy+out)

	var best, buf [7]pt // a、p、最多三個中間點、q、b；評分過程不配置記憶體
	var bestCross, bestLen float32
	bestN, bestBends := 0, 0
	try := func(mid ...pt) {
		path := append(append(append(buf[:0], a, p), mid...), q, b)
		if backtracks(path) {
			return
		}
		var cross, length, dx, dy float32 // (dx,dy) = 前一個非零線段
		bends := 0
		for i := 1; i < len(path); i++ {
			u, v := path[i-1], path[i]
			ex, ey := v.x-u.x, v.y-u.y
			if ex == 0 && ey == 0 {
				continue
			}
			length += float32(math.Abs(float64(ex)) + math.Abs(float64(ey)))
			if (dx != 0 || dy != 0) && ex*dy != ey*dx {
				bends++
			}
			dx, dy = ex, ey
			if i > 1 && i < len(path)-1 { // 端點短段本來就貼著節點，不計
				cross += insideLen(u, v, r.ar) + insideLen(u, v, r.br)
			}
		}
		better := bestN == 0 || cross < bestCross-0.01
		if !better && cross <= bestCross+0.01 {
			better = bends < bestBends || bends == bestBends && length < bestLen-0.01
		}
		if better {
			bestN = copy(best[:], path)
			bestCross, bestBends, bestLen = cross, bends, length
		}
	}
	for _, x := range xs {
		try(pt{x, p.y}, pt{x, q.y})
	}
	for _, y := range ys {
		try(pt{p.x, y}, pt{q.x, y})
	}
	try(pt{q.x, p.y})
	try(pt{p.x, q.y})
	for _, x := range xs {
		for _, y := range ys {
			try(pt{x, p.y}, pt{x, y}, pt{q.x, y})
			try(pt{p.x, y}, pt{x, y}, pt{x, q.y})
		}
	}
	if bestN == 0 { // 兩端點重合等退化情形
		return simplify([]pt{a, p, {q.x, p.y}, q, b})
	}
	return simplify(best[:bestN])
}

// backtracks 回報軸向折線是否有 180 度折返（忽略零長度線段）。
func backtracks(path []pt) bool {
	var px, py float32
	for i := 1; i < len(path); i++ {
		dx, dy := path[i].x-path[i-1].x, path[i].y-path[i-1].y
		if dx == 0 && dy == 0 {
			continue
		}
		if dx*py == dy*px && dx*px+dy*py < 0 {
			return true
		}
		px, py = dx, dy
	}
	return false
}

// insideLen 是軸向線段 ab 落在（外擴後的）矩形內的長度。零值矩形 = 未知。
func insideLen(a, b pt, rc [4]float32) float32 {
	if rc == ([4]float32{}) {
		return 0
	}
	x0, y0, x1, y1 := rc[0]-inflate, rc[1]-inflate, rc[2]+inflate, rc[3]+inflate
	if a.y == b.y {
		if a.y <= y0 || a.y >= y1 {
			return 0
		}
		return max(0, min(max(a.x, b.x), x1)-max(min(a.x, b.x), x0))
	}
	if a.x <= x0 || a.x >= x1 {
		return 0
	}
	return max(0, min(max(a.y, b.y), y1)-max(min(a.y, b.y), y0))
}
