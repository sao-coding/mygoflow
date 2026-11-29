package mygoflow

import (
	"math"

	"github.com/egoist/mygo/ui"
)

// curve 是邊的三次貝茲：繪製與命中共用同一組控制點。
type curve struct{ ax, ay, c1x, c1y, c2x, c2y, bx, by float32 }

func newCurve(ax, ay, bx, by float32) curve {
	dx := max(40, float32(math.Abs(float64(bx-ax)))/2)
	return curve{ax, ay, ax + dx, ay, bx - dx, by, bx, by}
}

// path 回傳曲線路徑，平移 (ox,oy)：Painter 的座標是視窗 layout 座標，畫布不在視窗原點時要加上畫布左上角。
func (k curve) path(ox, oy float32) *ui.Path {
	var p ui.Path
	p.MoveTo(k.ax+ox, k.ay+oy).CubeTo(k.c1x+ox, k.c1y+oy, k.c2x+ox, k.c2y+oy, k.bx+ox, k.by+oy)
	return &p
}

func (k curve) at(t float32) (float32, float32) {
	u := 1 - t
	return u*u*u*k.ax + 3*u*u*t*k.c1x + 3*u*t*t*k.c2x + t*t*t*k.bx,
		u*u*u*k.ay + 3*u*u*t*k.c1y + 3*u*t*t*k.c2y + t*t*t*k.by
}

// bounds 是控制點外框（曲線必在其內）。
func (k curve) bounds() (x0, y0, x1, y1 float32) {
	x0 = min(k.ax, k.c1x, k.c2x, k.bx)
	x1 = max(k.ax, k.c1x, k.c2x, k.bx)
	y0 = min(k.ay, k.c1y, k.c2y, k.by)
	y1 = max(k.ay, k.c1y, k.c2y, k.by)
	return
}

// dist 以取樣折線算點到曲線的最小距離。Path.Contains 是填色語意
// （子路徑自動封閉），不能用於開放曲線的點選。
// 取樣段數依曲線外框大小調整（約每 ~12 圖單位一段，介於 16..128）。
func (k curve) dist(px, py float32) float32 {
	x0, y0, x1, y1 := k.bounds()
	steps := int(min(max((x1-x0+y1-y0)/12, 16), 128))
	best := float32(math.MaxFloat32)
	lx, ly := k.at(0)
	for i := 1; i <= steps; i++ {
		x, y := k.at(float32(i) / float32(steps))
		if d := segDist(px, py, lx, ly, x, y); d < best {
			best = d
		}
		lx, ly = x, y
	}
	return best
}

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

// sub 回傳 t∈[t0,t1] 的子曲線（de Casteljau 切分，精確）。
func (k curve) sub(t0, t1 float32) curve {
	split := func(c curve, t float32) (l, r curve) { // 在 t 切成左右兩段
		lerp := func(a, b float32) float32 { return a + (b-a)*t }
		x01, y01 := lerp(c.ax, c.c1x), lerp(c.ay, c.c1y)
		x12, y12 := lerp(c.c1x, c.c2x), lerp(c.c1y, c.c2y)
		x23, y23 := lerp(c.c2x, c.bx), lerp(c.c2y, c.by)
		xa, ya := lerp(x01, x12), lerp(y01, y12)
		xb, yb := lerp(x12, x23), lerp(y12, y23)
		xm, ym := lerp(xa, xb), lerp(ya, yb)
		return curve{c.ax, c.ay, x01, y01, xa, ya, xm, ym}, curve{xm, ym, xb, yb, x23, y23, c.bx, c.by}
	}
	c := k
	if t1 < 1 {
		c, _ = split(c, t1)
	}
	if t0 > 0 {
		_, c = split(c, t0/max(t1, 1e-6))
	}
	return c
}

// arcT 回傳距離曲線「終點」（fromEnd）或「起點」弧長 d 處的參數 t，以及曲線總弧長。
func (k curve) arcT(fromEnd bool, d float32) (t, total float32) {
	const n = 256
	var cum [n + 1]float32
	px, py := k.at(0)
	for i := 1; i <= n; i++ {
		x, y := k.at(float32(i) / n)
		cum[i] = cum[i-1] + float32(math.Hypot(float64(x-px), float64(y-py)))
		px, py = x, y
	}
	total = cum[n]
	s := d
	if fromEnd {
		s = total - d
	}
	s = min(max(s, 0), total)
	for i := 1; i <= n; i++ {
		if cum[i] >= s {
			seg := cum[i] - cum[i-1]
			f := float32(0)
			if seg > 0 {
				f = (s - cum[i-1]) / seg
			}
			return (float32(i-1) + f) / n, total
		}
	}
	return 1, total
}

// arrowTri 是一個箭頭：尖端 (Tx,Ty)、底邊中心 (Bx,By)，軸向單位向量 (Ux,Uy) 由底指向尖端。
type arrowTri struct{ Tx, Ty, Bx, By, Ux, Uy float32 }

// withArrows 依箭頭種類回傳「筆劃要畫的子曲線」與箭頭：
//   - 尖端在曲線上、距該端點弧長 gap 處（gap = 埠半徑，剛好碰到埠圓邊緣）；
//   - 底邊中心在曲線上、再往內 L 處；軸向 = 由底指向尖端（沿著曲線，不是端點的瞬時切線，
//     否則曲線靠近端點才轉成水平時箭頭會與曲線脫離）；
//   - 筆劃在箭頭底邊中心結束，因此曲線與箭頭相接，沒有縫隙也沒有重疊。
//
// 曲線太短（總弧長 < 2*(gap+L)）時不畫箭頭、也不截斷。
func (k curve) withArrows(kind ArrowKind, gap, L float32) (stroke curve, tris []arrowTri) {
	if kind == ArrowNone {
		return k, nil
	}
	if _, total := k.arcT(false, 0); total < 2*(gap+L) {
		return k, nil
	}
	t0, t1 := float32(0), float32(1)
	mk := func(fromEnd bool) (float32, arrowTri) {
		tt, _ := k.arcT(fromEnd, gap)
		tb, _ := k.arcT(fromEnd, gap+L)
		tx, ty := k.at(tt)
		bx, by := k.at(tb)
		ux, uy := unit(tx-bx, ty-by)
		return tb, arrowTri{tx, ty, bx, by, ux, uy}
	}
	if kind == ArrowEnd || kind == ArrowBoth {
		tb, tri := mk(true)
		t1 = tb
		tris = append(tris, tri)
	}
	if kind == ArrowStart || kind == ArrowBoth {
		tb, tri := mk(false)
		t0 = tb
		tris = append(tris, tri)
	}
	return k.sub(t0, t1), tris
}

func unit(x, y float32) (float32, float32) {
	l := float32(math.Hypot(float64(x), float64(y)))
	if l == 0 {
		return 1, 0
	}
	return x / l, y / l
}
