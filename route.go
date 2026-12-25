package mygoflow

import (
	"math"

	"github.com/egoist/mygo/ui"
)

// 邊的幾何一律用折線（poly）表示：貝茲先取樣成折線、正交路徑本來就是折線（圓角以小弧線取樣）。
// 這樣弧長參數化、中點、切線、子路徑、命中距離、箭頭/記號、虛線都只需要一份實作，且對所有路徑型態一致。

type pt struct{ x, y float32 }

type poly struct {
	p   []pt
	cum []float32 // cum[i] = 第 i 點的累積弧長
}

func newPoly(pts []pt) poly {
	out := make([]pt, 0, len(pts))
	for _, q := range pts {
		if n := len(out); n == 0 || math.Hypot(float64(q.x-out[n-1].x), float64(q.y-out[n-1].y)) > 1e-4 {
			out = append(out, q)
		}
	}
	cum := make([]float32, len(out))
	for i := 1; i < len(out); i++ {
		cum[i] = cum[i-1] + float32(math.Hypot(float64(out[i].x-out[i-1].x), float64(out[i].y-out[i-1].y)))
	}
	return poly{out, cum}
}

func (q poly) length() float32 {
	if len(q.cum) == 0 {
		return 0
	}
	return q.cum[len(q.cum)-1]
}

func (q poly) start() pt { return q.p[0] }
func (q poly) end() pt   { return q.p[len(q.p)-1] }

// pointAt 回傳弧長 s（夾在 0..長度）處的點與單位切線（行進方向）。
func (q poly) pointAt(s float32) (x, y, ux, uy float32) {
	n := len(q.p)
	if n == 0 {
		return
	}
	if n == 1 {
		return q.p[0].x, q.p[0].y, 1, 0
	}
	s = min(max(s, 0), q.length())
	i := 1
	for i < n-1 && q.cum[i] < s {
		i++
	}
	a, b := q.p[i-1], q.p[i]
	seg := q.cum[i] - q.cum[i-1]
	f := float32(0)
	if seg > 0 {
		f = (s - q.cum[i-1]) / seg
	}
	ux, uy = unit(b.x-a.x, b.y-a.y)
	return a.x + (b.x-a.x)*f, a.y + (b.y-a.y)*f, ux, uy
}

// sub 回傳弧長 [s0,s1] 的子路徑。
func (q poly) sub(s0, s1 float32) poly {
	l := q.length()
	s0, s1 = min(max(s0, 0), l), min(max(s1, 0), l)
	if s1 <= s0 || len(q.p) < 2 {
		x, y, _, _ := q.pointAt(s0)
		return newPoly([]pt{{x, y}})
	}
	x, y, _, _ := q.pointAt(s0)
	pts := []pt{{x, y}}
	for i, c := range q.cum {
		if c > s0 && c < s1 {
			pts = append(pts, q.p[i])
		}
	}
	x, y, _, _ = q.pointAt(s1)
	return newPoly(append(pts, pt{x, y}))
}

func (q poly) bounds() (x0, y0, x1, y1 float32) {
	x0, y0 = float32(math.MaxFloat32), float32(math.MaxFloat32)
	x1, y1 = -x0, -y0
	for _, p := range q.p {
		x0, y0, x1, y1 = min(x0, p.x), min(y0, p.y), max(x1, p.x), max(y1, p.y)
	}
	return
}

// dist 是點到折線的最小距離。
func (q poly) dist(px, py float32) float32 {
	best := float32(math.MaxFloat32)
	for i := 1; i < len(q.p); i++ {
		if d := segDist(px, py, q.p[i-1].x, q.p[i-1].y, q.p[i].x, q.p[i].y); d < best {
			best = d
		}
	}
	return best
}

// path 轉成 ui.Path，平移 (ox,oy)（Painter 座標是視窗 layout 座標，畫布不在視窗原點時要加上畫布左上角）。
func (q poly) path(ox, oy float32) *ui.Path {
	var p ui.Path
	for i, c := range q.p {
		if i == 0 {
			p.MoveTo(c.x+ox, c.y+oy)
		} else {
			p.LineTo(c.x+ox, c.y+oy)
		}
	}
	return &p
}

// ---- 路徑建構 ----

// routeParams 是建構路徑需要的設定。(da,day) 與 (db,dby) 是兩端埠向外的單位法向量：
// 右 = (1,0)、左 = (-1,0)、上 = (0,-1)、下 = (0,1)。
type routeParams struct {
	typ        EdgeType
	ax, ay, da float32
	bx, by, db float32
	day, dby   float32
	ar, br     [4]float32 // 兩端節點外框 {x0,y0,x1,y1}，供含上下緣埠的正交路徑繞開；零值 = 未知
	radius     float32
	zoom       float32
}

const stubLen = 20 // 正交路徑離開/進入埠時先垂直走出的最短距離（圖單位）

func buildRoute(r routeParams) poly {
	switch r.typ {
	case EdgeStraight:
		return newPoly([]pt{{r.ax, r.ay}, {r.bx, r.by}})
	case EdgeStep:
		return newPoly(orthogonal(r))
	case EdgeSmoothStep:
		return newPoly(roundCorners(orthogonal(r), r.radius))
	}
	return bezierPoly(r)
}

// bezierPoly：三次貝茲，控制點沿各埠的出入方向伸出；取樣密度依螢幕上的長度（約每 5 螢幕 px 一點）。
func bezierPoly(r routeParams) poly {
	w, h := float32(math.Abs(float64(r.bx-r.ax))), float32(math.Abs(float64(r.by-r.ay)))
	same := r.da == r.db && r.day == r.dby
	reach := func(vertical bool) float32 { // 控制點沿法向量伸出的長度，依該端的軸向
		along, across := w, h
		if vertical {
			along, across = h, w
		}
		l := max(40, along/2)
		if same { // 兩端同側（含自我參照）：要繞出去再繞回來，伸出量隨側向距離加大
			l = max(l, 40+across*0.25)
		}
		return l
	}
	la, lb := reach(r.day != 0), reach(r.dby != 0)
	c1x, c1y, c2x, c2y := r.ax+r.da*la, r.ay+r.day*la, r.bx+r.db*lb, r.by+r.dby*lb
	approx := float32(math.Hypot(float64(r.bx-r.ax), float64(r.by-r.ay))) + la + lb
	n := int(min(max(approx*max(r.zoom, 0.05)/5, 24), 400))
	pts := make([]pt, 0, n+1)
	for i := 0; i <= n; i++ {
		t := float32(i) / float32(n)
		u := 1 - t
		pts = append(pts, pt{
			u*u*u*r.ax + 3*u*u*t*c1x + 3*u*t*t*c2x + t*t*t*r.bx,
			u*u*u*r.ay + 3*u*u*t*c1y + 3*u*t*t*c2y + t*t*t*r.by,
		})
	}
	return newPoly(pts)
}

// orthogonal 回傳正交折線的轉折點：離開 a 時沿 da 水平走出、進入 b 時沿 -db 水平走入（垂直於埠所在的邊），
// 中間以垂直線段連接。分三種情形，並避免零長度或自我重疊的線段：
//   - 相向且目標在前方：在中間 x 垂直轉一次（Z 形）；
//   - 相向但目標在後方（逆向/太近）：先走出 stub，繞到上下之間的水平線，再繞回（S 形）；
//   - 兩端同側（含自我參照）：向外走到共同的 x，垂直連接（C 形）。
func orthogonal(r routeParams) []pt {
	if r.day != 0 || r.dby != 0 {
		return orthogonalFree(r)
	}
	ts, te := r.da, -r.db // 起點行進方向、終點行進方向（水平）
	ex, nx := r.ax+ts*stubLen, r.bx-te*stubLen
	var pts []pt
	switch {
	case ts == te && (nx-ex)*ts >= 0: // Z
		mx := (ex + nx) / 2
		pts = []pt{{r.ax, r.ay}, {mx, r.ay}, {mx, r.by}, {r.bx, r.by}}
	case ts == te: // S：目標在後方或太近
		my := (r.ay + r.by) / 2
		if math.Abs(float64(r.ay-r.by)) < stubLen {
			my = max(r.ay, r.by) + stubLen*1.5 // 同列/幾乎同列：繞到下方，避免走回自己身上
		}
		pts = []pt{{r.ax, r.ay}, {ex, r.ay}, {ex, my}, {nx, my}, {nx, r.by}, {r.bx, r.by}}
	default: // C：兩端同側
		x := max(ex, nx)
		if ts < 0 {
			x = min(ex, nx)
		}
		pts = []pt{{r.ax, r.ay}, {x, r.ay}, {x, r.by}, {r.bx, r.by}}
	}
	return simplify(pts)
}

// simplify 去掉重複點與共線的中間點。
func simplify(pts []pt) []pt {
	out := make([]pt, 0, len(pts))
	for _, q := range pts {
		if n := len(out); n > 0 && out[n-1] == q {
			continue
		}
		out = append(out, q)
	}
	res := make([]pt, 0, len(out))
	for i, q := range out {
		if i > 0 && i < len(out)-1 {
			a, b := out[i-1], out[i+1]
			if (q.x-a.x)*(b.y-q.y)-(q.y-a.y)*(b.x-q.x) == 0 { // 共線
				continue
			}
		}
		res = append(res, q)
	}
	return res
}

// roundCorners 把折線的每個轉角換成圓角（二次貝茲取樣），半徑被限制在相鄰線段長度的一半以內。
func roundCorners(pts []pt, radius float32) []pt {
	if radius <= 0 || len(pts) < 3 {
		return pts
	}
	out := []pt{pts[0]}
	for i := 1; i < len(pts)-1; i++ {
		a, b, c := pts[i-1], pts[i], pts[i+1]
		d1 := float32(math.Hypot(float64(a.x-b.x), float64(a.y-b.y)))
		d2 := float32(math.Hypot(float64(c.x-b.x), float64(c.y-b.y)))
		rr := min(radius, d1/2, d2/2)
		if rr <= 0 {
			out = append(out, b)
			continue
		}
		t1 := pt{b.x + (a.x-b.x)/d1*rr, b.y + (a.y-b.y)/d1*rr}
		t2 := pt{b.x + (c.x-b.x)/d2*rr, b.y + (c.y-b.y)/d2*rr}
		const steps = 8
		for k := 0; k <= steps; k++ {
			t := float32(k) / steps
			u := 1 - t
			out = append(out, pt{u*u*t1.x + 2*u*t*b.x + t*t*t2.x, u*u*t1.y + 2*u*t*b.y + t*t*t2.y})
		}
	}
	return append(out, pts[len(pts)-1])
}

// ---- 箭頭與端點記號 ----

// arrowTri 是一個箭頭：尖端 (Tx,Ty)、底邊中心 (Bx,By)，軸向單位向量 (Ux,Uy) 由底指向尖端。
type arrowTri struct{ Tx, Ty, Bx, By, Ux, Uy float32 }

// withArrows 回傳「筆劃要畫的子路徑」與箭頭：
//   - 尖端在路徑上、距該端點弧長 gap 處（可見的埠 = 埠半徑，剛好碰到埠圓邊緣；隱藏的埠 = 0）；
//   - 底邊中心在路徑上、再往內 L 處；軸向 = 由底指向尖端（沿著路徑最後一段，不是端點的瞬時切線）；
//   - 筆劃在箭頭底邊中心結束，因此路徑與箭頭相接，沒有縫隙也沒有重疊。
//
// 路徑太短（總長 < gs+ge+2L）時不畫箭頭、也不截斷。
func (q poly) withArrows(start, end bool, gs, ge, L float32) (stroke poly, tris []arrowTri) {
	total := q.length()
	if (!start && !end) || total < gs+ge+2*L {
		return q, nil
	}
	s0, s1 := float32(0), total
	mk := func(fromEnd bool, gap float32) (float32, arrowTri) {
		var tipS, baseS float32
		if fromEnd {
			tipS, baseS = total-gap, total-gap-L
		} else {
			tipS, baseS = gap, gap+L
		}
		tx, ty, _, _ := q.pointAt(tipS)
		bx, by, _, _ := q.pointAt(baseS)
		ux, uy := unit(tx-bx, ty-by)
		return baseS, arrowTri{tx, ty, bx, by, ux, uy}
	}
	if end {
		b, t := mk(true, ge)
		s1 = b
		tris = append(tris, t)
	}
	if start {
		b, t := mk(false, gs)
		s0 = b
		tris = append(tris, t)
	}
	return q.sub(s0, s1), tris
}

// markerShape 是一個端點記號的幾何：若干線段與一個選用的空心圓。
type markerShape struct {
	lines     [][4]float32
	cx, cy, r float32 // r > 0 表示有圓
}

// marker 計算 ER 記號（一/多/零或一/零或多）。size = 記號大小（圖單位）；gap = 距端點的弧長。
// 座標系：沿路徑由端點往內走 s；u = 朝向端點（節點）的單位向量，v = 垂直於 u。
func (q poly) marker(kind MarkerKind, atStart bool, gap, size float32) (m markerShape, ok bool) {
	total := q.length()
	span := gap + size*2.4
	if total < 2*span || kind < MarkerOne {
		return m, false
	}
	at := func(s float32) (x, y float32) { // 距端點弧長 s 的點
		if atStart {
			x, y, _, _ = q.pointAt(s)
		} else {
			x, y, _, _ = q.pointAt(total - s)
		}
		return
	}
	_, _, tx, ty := func() (a, b, c, d float32) { // 端點處的行進切線
		if atStart {
			return q.pointAt(gap + size)
		}
		return q.pointAt(total - gap - size)
	}()
	ux, uy := tx, ty // 結尾端：行進方向就是朝向節點
	if atStart {
		ux, uy = -tx, -ty
	}
	vx, vy := -uy, ux
	h := size * 0.55
	bar := func(s float32) {
		x, y := at(s)
		m.lines = append(m.lines, [4]float32{x - vx*h, y - vy*h, x + vx*h, y + vy*h})
	}
	foot := func(apexS float32) {
		ax, ay := at(apexS)
		tipx, tipy := at(gap)
		for _, k := range []float32{-h, 0, h} {
			m.lines = append(m.lines, [4]float32{ax, ay, tipx + vx*k, tipy + vy*k})
		}
	}
	circle := func(s float32) {
		m.cx, m.cy = at(s)
		m.r = size * 0.36
	}
	switch kind {
	case MarkerOne:
		bar(gap + size*0.35)
		bar(gap + size*0.75)
	case MarkerMany:
		foot(gap + size*1.2)
	case MarkerZeroOrOne:
		bar(gap + size*0.35)
		circle(gap + size*0.35 + size*0.36 + size*0.45)
	case MarkerZeroOrMany:
		foot(gap + size*1.2)
		circle(gap + size*1.2 + size*0.36 + size*0.35)
	}
	return m, true
}
