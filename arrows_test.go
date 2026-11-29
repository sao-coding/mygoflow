package mygoflow

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
)

func minDistToCurve(k curve, x, y float32) float32 {
	best := float32(math.MaxFloat32)
	px, py := k.at(0)
	for i := 1; i <= 400; i++ {
		qx, qy := k.at(float32(i) / 400)
		if d := segDist(x, y, px, py, qx, qy); d < best {
			best = d
		}
		px, py = qx, qy
	}
	return best
}

func angleBetween(ax, ay, bx, by float32) float64 {
	d := float64(ax*bx + ay*by)
	return math.Acos(math.Max(-1, math.Min(1, d))) * 180 / math.Pi
}

// 兩端都有 tangent 的單位向量（數值微分）。
func tangentAt(k curve, t float32) (float32, float32) {
	const e = 0.002
	x0, y0 := k.at(max(t-e, 0))
	x1, y1 := k.at(min(t+e, 1))
	return unit(x1-x0, y1-y0)
}

type arrowCase struct {
	name      string
	ax, ay    float32 // 輸出埠
	bx, by    float32 // 輸入埠
	wantSteep bool    // 終點附近的曲線明顯不是水平（舊 bug 的條件）
}

var arrowCases = []arrowCase{
	{"從上方彎入（小 dx，使用者回報的情形）", 300, 75, 330, 375, true},
	{"從下方彎入", 300, 475, 380, 175, true},
	{"目標在來源左側（繞回）", 600, 175, 100, 375, false},
	{"水平遠距", 200, 175, 700, 175, false},
}

// 純幾何：尖端在曲線上、距端點 = 埠半徑；底邊中心在曲線上；軸向沿曲線；筆劃在底邊結束。
func TestArrowGeometryAttachedToCurve(t *testing.T) {
	const r, L = 6, 10
	for _, c := range arrowCases {
		k := newCurve(c.ax, c.ay, c.bx, c.by)
		stroke, tris := k.withArrows(ArrowBoth, r, L)
		if len(tris) != 2 {
			t.Fatalf("%s：應有 2 個箭頭", c.name)
		}
		end, start := tris[0], tris[1] // 先 End 後 Start
		for i, a := range []arrowTri{end, start} {
			name := []string{"終點", "起點"}[i]
			if d := minDistToCurve(k, a.Tx, a.Ty); d > 0.2 {
				t.Errorf("%s/%s：尖端離曲線 %v", c.name, name, d)
			}
			if d := minDistToCurve(k, a.Bx, a.By); d > 0.2 {
				t.Errorf("%s/%s：底邊中心離曲線 %v", c.name, name, d)
			}
			ex, ey := c.bx, c.by
			if i == 1 {
				ex, ey = c.ax, c.ay
			}
			if dd := math.Hypot(float64(a.Tx-ex), float64(a.Ty-ey)); dd < 0.85*r || dd > r+0.05 {
				t.Errorf("%s/%s：尖端應在埠圓邊緣（距端點 ≈ %v），實際 %.2f", c.name, name, float32(r), dd)
			}
			if dd := math.Hypot(float64(a.Tx-a.Bx), float64(a.Ty-a.By)); dd < 0.9*L || dd > L+0.01 {
				t.Errorf("%s/%s：箭頭長度 %.2f", c.name, name, dd)
			}
			// 軸向 = 由底指向尖端（弦）。弦方向是箭頭範圍內切線的平均，所以與「箭頭中點處」的曲線切線幾乎一致（<6°），
			// 與尖端處瞬時切線的差距最多是曲率造成的一半（容許 <25°）。End：沿行進方向；Start：逆行進方向。
			tt, _ := k.arcT(i == 0, r)
			tm, _ := k.arcT(i == 0, r+L/2)
			sign := float32(1)
			if i == 1 {
				sign = -1
			}
			tx, ty := tangentAt(k, tt)
			mx, my := tangentAt(k, tm)
			if ang := angleBetween(a.Ux, a.Uy, sign*mx, sign*my); ang > 6 {
				t.Errorf("%s/%s：箭頭軸與中點切線夾角 %.1f° > 6°", c.name, name, ang)
			}
			if ang := angleBetween(a.Ux, a.Uy, sign*tx, sign*ty); ang > 25 {
				t.Errorf("%s/%s：箭頭軸與尖端切線夾角 %.1f° > 25°", c.name, name, ang)
			}
			if c.wantSteep && i == 0 {
				// 舊實作用端點瞬時切線（恆為水平 (1,0)），這些形狀下與曲線在尖端處的方向明顯不同
				if ang := angleBetween(1, 0, a.Ux, a.Uy); ang < 3 {
					t.Errorf("%s：此形狀的箭頭軸不該是水平（%.1f°）", c.name, ang)
				}
			}
		}
		// 筆劃：從起點箭頭底邊中心到終點箭頭底邊中心，兩端都接在箭頭底邊
		if math.Hypot(float64(stroke.bx-end.Bx), float64(stroke.by-end.By)) > 1e-3 {
			t.Errorf("%s：筆劃終點 (%v,%v) 應是終點箭頭底邊中心 (%v,%v)", c.name, stroke.bx, stroke.by, end.Bx, end.By)
		}
		if math.Hypot(float64(stroke.ax-start.Bx), float64(stroke.ay-start.By)) > 1e-3 {
			t.Errorf("%s：筆劃起點應是起點箭頭底邊中心", c.name)
		}
		// 筆劃子曲線上的點仍在原曲線上
		for _, tt := range []float32{0.1, 0.5, 0.9} {
			x, y := stroke.at(tt)
			if d := minDistToCurve(k, x, y); d > 0.2 {
				t.Errorf("%s：子曲線偏離原曲線 %v", c.name, d)
			}
		}
	}
	// 曲線太短：不畫箭頭、不截斷
	short := curve{0, 0, 2, 0, 4, 0, 6, 0}
	if s, tr := short.withArrows(ArrowEnd, r, L); len(tr) != 0 || s != short {
		t.Error("過短的曲線不應畫箭頭/截斷")
	}
}

// 像素：真的畫在視窗上，各 zoom 與畫布偏移下，箭頭內部是紅色、且筆劃在底邊之前是連續的紅線。
func TestArrowPixelsAcrossZoomAndOffset(t *testing.T) {
	for _, c := range arrowCases {
		g := &Graph{}
		a, b := mkNode("a", c.ax-200, c.ay-75), mkNode("b", c.bx, c.by-75)
		g.AddNode(a)
		g.AddNode(b)
		g.AddEdge(&Edge{From: PortRef{"a", "out"}, To: PortRef{"b", "in"}, Arrow: ArrowEnd})
		vp := &Viewport{}
		ed := NewEditor(g, vp)
		ed.Content = func(*ui.Context, *Node) {}
		ed.DisableGrid = true
		ed.Style.Edge = ui.RGB(255, 0, 0)
		view := func(cx *ui.Context) {
			ui.Column(cx).Fill().Children(func() {
				ui.Box(cx).FillWidth().Height(44).Children(func() {})
				ui.Box(cx).FillWidth().Grow(1).Children(func() { ed.View(cx) })
			})
		}
		tt := ui.NewTester(view, 960, 600)
		tt.Frame()
		tt.Frame()
		ox, oy := ed.Origin()
		isRed := func(x, y float32) bool { // 3x3 鄰域內有「偏紅」像素（zoom 0.5 時 1px 抗鋸齒線只有約一半強度）
			for dy := -1; dy <= 1; dy++ {
				for dx := -1; dx <= 1; dx++ {
					r, gg, b, _ := tt.Image().At(int(ox+x+0.5)+dx, int(oy+y+0.5)+dy).RGBA()
					if r>>8 > 110 && int(r>>8) > int(gg>>8)+70 && int(r>>8) > int(b>>8)+70 {
						return true
					}
				}
			}
			return false
		}
		for _, z := range []float32{0.5, 1, 2} {
			vp.Zoom = z
			vp.PanX, vp.PanY = 480-c.bx*z, 300-c.by*z // 讓終點在畫布中央
			tt.Frame()
			k := newCurve(c.ax, c.ay, c.bx, c.by)
			stroke, tris := k.withArrows(ArrowEnd, ed.PortRadius, ed.ArrowSize)
			tr := tris[0]
			// 箭頭重心 ± 垂直偏移（<半寬）
			cx, cy := (tr.Tx+2*tr.Bx)/3, (tr.Ty+2*tr.By)/3
			off := float32(1.2) // 圖單位；zoom 0.5 時仍 > 0.5px
			for _, s := range []float32{-off, off} {
				sx, sy := ed.GraphToScreen(cx-tr.Uy*s, cy+tr.Ux*s)
				if !isRed(sx, sy) {
					t.Errorf("%s zoom %v：箭頭內部 (%.1f,%.1f) 應為紅", c.name, z, sx, sy)
				}
			}
			// 筆劃在底邊前連續：沿筆劃子曲線每隔一段取樣都是紅
			for _, f := range []float32{0.9, 0.97, 1} {
				x, y := stroke.at(f)
				sx, sy := ed.GraphToScreen(x, y)
				if !isRed(sx, sy) {
					t.Errorf("%s zoom %v：筆劃 t=%v 處 (%.1f,%.1f) 應為紅（筆劃要連到箭頭底邊）", c.name, z, f, sx, sy)
				}
			}
		}
	}
}
