package mygoflow

import (
	"fmt"
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
)

var allTypes = []EdgeType{EdgeBezier, EdgeStraight, EdgeStep, EdgeSmoothStep}

func typeName(t EdgeType) string {
	return map[EdgeType]string{EdgeBezier: "bezier", EdgeStraight: "straight", EdgeStep: "step", EdgeSmoothStep: "smoothstep"}[t]
}

type routeCase struct {
	name       string
	ax, ay, da float32
	bx, by, db float32
}

// 各種相對位置：從上方/下方彎入、目標在後方（逆向）、同一列太近、水平遠距、兩端同側、自我參照。
var routeCases = []routeCase{
	{"目標在右下", 300, 75, 1, 330, 375, -1},
	{"目標在右上", 300, 475, 1, 380, 175, -1},
	{"目標在左後方", 600, 175, 1, 100, 375, -1},
	{"同一列且逆向", 600, 175, 1, 100, 175, -1},
	{"太近", 300, 100, 1, 310, 108, -1},
	{"水平遠距", 200, 175, 1, 700, 175, -1},
	{"同在右側", 300, 100, 1, 340, 300, 1},
	{"同在左側", 300, 100, -1, 260, 300, -1},
	{"自我參照", 300, 100, 1, 300, 160, 1},
}

func mkPoly(typ EdgeType, c routeCase, zoom float32) poly {
	return buildRoute(routeParams{typ: typ, ax: c.ax, ay: c.ay, da: c.da, bx: c.bx, by: c.by, db: c.db, radius: 8, zoom: zoom})
}

func angle(ax, ay, bx, by float32) float64 {
	d := float64(ax*bx + ay*by)
	return math.Acos(math.Max(-1, math.Min(1, d))) * 180 / math.Pi
}

// 各路徑型態：端點、離開/進入方向、正交線段、無零長度或折返重疊的線段。
func TestRouteGeometryAllTypes(t *testing.T) {
	for _, typ := range allTypes {
		for _, c := range routeCases {
			name := typeName(typ) + "/" + c.name
			q := mkPoly(typ, c, 1)
			if len(q.p) < 2 {
				t.Errorf("%s：路徑太短", name)
				continue
			}
			if q.start() != (pt{c.ax, c.ay}) || q.end() != (pt{c.bx, c.by}) {
				t.Errorf("%s：端點應為 a、b：%v %v", name, q.start(), q.end())
			}
			for i := 1; i < len(q.p); i++ {
				if q.cum[i] <= q.cum[i-1] {
					t.Errorf("%s：第 %d 段長度為 0", name, i)
				}
			}
			if typ == EdgeStraight {
				if len(q.p) != 2 {
					t.Errorf("%s：直線應只有 2 點", name)
				}
				continue
			}
			// 離開 a 時朝 da、進入 b 時朝 -db（垂直於埠所在的邊）
			_, _, ux, uy := q.pointAt(0.01)
			if ux*c.da < 0.9 || (typ != EdgeBezier && math.Abs(float64(uy)) > 0.05) {
				t.Errorf("%s：起點離開方向 (%.2f,%.2f) 應朝 %v 水平", name, ux, uy, c.da)
			}
			_, _, ex, ey := q.pointAt(q.length() - 0.01)
			if ex*(-c.db) < 0.9 || (typ != EdgeBezier && math.Abs(float64(ey)) > 0.05) {
				t.Errorf("%s：終點進入方向 (%.2f,%.2f) 應朝 %v", name, ex, ey, -c.db)
			}
			if typ == EdgeStep {
				for i := 1; i < len(q.p); i++ {
					if q.p[i].x != q.p[i-1].x && q.p[i].y != q.p[i-1].y {
						t.Errorf("%s：第 %d 段不是水平/垂直", name, i)
					}
				}
			}
			if typ == EdgeStep || typ == EdgeSmoothStep {
				for i := 2; i < len(q.p); i++ { // 沒有折返（相鄰兩段方向相反 = 重疊）
					ax, ay := unit(q.p[i-1].x-q.p[i-2].x, q.p[i-1].y-q.p[i-2].y)
					bx, by := unit(q.p[i].x-q.p[i-1].x, q.p[i].y-q.p[i-1].y)
					if ax*bx+ay*by < -0.99 {
						t.Errorf("%s：第 %d 段折返重疊", name, i)
					}
				}
			}
		}
	}
	// 圓角：SmoothStep 的轉角被圓角取代，半徑越大路徑越短
	c := routeCases[0]
	step, smooth := mkPoly(EdgeStep, c, 1), mkPoly(EdgeSmoothStep, c, 1)
	if len(smooth.p) <= len(step.p) || smooth.length() >= step.length() {
		t.Errorf("SmoothStep 應有圓角（點更多、路徑更短）：%d/%d %v/%v", len(smooth.p), len(step.p), smooth.length(), step.length())
	}
	big := buildRoute(routeParams{typ: EdgeSmoothStep, ax: c.ax, ay: c.ay, da: c.da, bx: c.bx, by: c.by, db: c.db, radius: 30, zoom: 1})
	if big.length() >= smooth.length() {
		t.Error("半徑越大路徑越短")
	}
}

// 箭頭與記號對齊路徑末段：尖端/底邊在路徑上、尖端距端點 = gap、軸向沿最後一段。
func TestArrowsAndMarkersAlignedAllTypes(t *testing.T) {
	const gap, L = 5, 10
	for _, typ := range allTypes {
		for _, c := range routeCases {
			name := typeName(typ) + "/" + c.name
			q := mkPoly(typ, c, 1)
			if q.length() < 2*gap+2*L+0.01 {
				continue // 路徑太短：不畫（由「太短」的案例單獨驗證）
			}
			stroke, tris := q.withArrows(true, true, gap, gap, L)
			if len(tris) != 2 {
				t.Errorf("%s：應有 2 個箭頭", name)
				continue
			}
			for i, a := range tris {
				if d := q.dist(a.Tx, a.Ty); d > 0.05 {
					t.Errorf("%s/%d：尖端離路徑 %v", name, i, d)
				}
				if d := q.dist(a.Bx, a.By); d > 0.05 {
					t.Errorf("%s/%d：底邊中心離路徑 %v", name, i, d)
				}
				end := q.end()
				if i == 1 {
					end = q.start()
				}
				if dd := math.Hypot(float64(a.Tx-end.x), float64(a.Ty-end.y)); dd > gap+0.05 || dd < 0.6*gap {
					t.Errorf("%s/%d：尖端距端點 %.2f，期望 ≈ %d", name, i, dd, gap)
				}
				_, _, tx, ty := q.pointAt(q.length() - gap) // 軸向 ≈ 尖端處路徑的行進方向（End）或其反向（Start）
				if i == 1 {
					_, _, tx, ty = q.pointAt(gap)
					tx, ty = -tx, -ty
				}
				if ang := angle(a.Ux, a.Uy, tx, ty); ang > 25 {
					t.Errorf("%s/%d：箭頭軸與路徑切線夾角 %.1f°", name, i, ang)
				}
				if typ == EdgeStep && i == 0 {
					if ang := angle(a.Ux, a.Uy, -c.db, 0); ang > 1 {
						t.Errorf("%s：Step 的箭頭應與最後一段（水平）平行，夾角 %.1f°", name, ang)
					}
				}
			}
			if math.Hypot(float64(stroke.end().x-tris[0].Bx), float64(stroke.end().y-tris[0].By)) > 1e-3 {
				t.Errorf("%s：筆劃應在箭頭底邊結束", name)
			}
			if q.length() < 2*(gap+2.4*L)+0.01 {
				continue
			}
			for _, atStart := range []bool{false, true} { // ER 記號：雞爪
				m, ok := q.marker(MarkerMany, atStart, gap, L)
				if !ok {
					t.Errorf("%s：路徑足夠長，雞爪應成立", name)
					continue
				}
				if len(m.lines) != 3 {
					t.Fatalf("%s：雞爪應有 3 條腳", name)
				}
				tipC := pt{m.lines[1][2], m.lines[1][3]} // 中心腳尖在路徑上；左右腳尖對稱且與中心共線
				if d := q.dist(tipC.x, tipC.y); d > 0.05 {
					t.Errorf("%s：中心腳尖離路徑 %v", name, d)
				}
				tipL, tipR := pt{m.lines[0][2], m.lines[0][3]}, pt{m.lines[2][2], m.lines[2][3]}
				if math.Abs(math.Hypot(float64(tipL.x-tipC.x), float64(tipL.y-tipC.y))-math.Hypot(float64(tipR.x-tipC.x), float64(tipR.y-tipC.y))) > 0.01 {
					t.Errorf("%s：左右腳不對稱", name)
				}
				if ang := angle(tipL.x-tipC.x, tipL.y-tipC.y, tipR.x-tipC.x, tipR.y-tipC.y); ang < 179 {
					t.Errorf("%s：腳尖應共線（夾角 %.1f°）", name, ang)
				}
				if d := q.dist(m.lines[0][0], m.lines[0][1]); d > 0.05 {
					t.Errorf("%s：雞爪頂點離路徑 %v", name, d)
				}
			}
			if m, ok := q.marker(MarkerZeroOrMany, false, gap, L); ok {
				if m.r <= 0 || q.dist(m.cx, m.cy) > 0.05 {
					t.Errorf("%s：空心圓應在路徑上: %+v", name, m)
				}
			}
			if m, ok := q.marker(MarkerOne, false, gap, L); !ok || len(m.lines) != 2 || m.r != 0 {
				t.Errorf("%s：MarkerOne 應是兩條橫槓: %+v", name, m)
			}
			if m, ok := q.marker(MarkerZeroOrOne, false, gap, L); !ok || len(m.lines) != 1 || m.r <= 0 {
				t.Errorf("%s：MarkerZeroOrOne 應是一條橫槓 + 圓: %+v", name, m)
			}
		}
	}
	short := newPoly([]pt{{0, 0}, {6, 0}}) // 太短：不畫
	if _, ok := short.marker(MarkerMany, false, gap, L); ok {
		t.Error("太短的路徑不畫記號")
	}
	if s, tr := short.withArrows(false, true, gap, gap, L); len(tr) != 0 || s.length() != short.length() {
		t.Error("太短的路徑不畫箭頭、不截斷")
	}
}

// 兩個節點、一條邊（紅色），畫布下移 44px。
func offsetPair(typ EdgeType, mutate func(*Edge)) (*Graph, *Viewport, *Editor, *ui.Tester) {
	g := &Graph{}
	g.AddNode(mkNode("a", 0, 60))
	g.AddNode(mkNode("b", 400, 260))
	ed := &Edge{From: PortRef{"a", "out"}, To: PortRef{"b", "in"}, Path: typ}
	if mutate != nil {
		mutate(ed)
	}
	g.AddEdge(ed)
	vp := &Viewport{}
	e := NewEditor(g, vp)
	e.Content = func(*ui.Context, *Node) {}
	e.DisableGrid = true
	e.Style.Edge = ui.RGB(255, 0, 0)
	view := func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() {
			ui.Box(c).FillWidth().Height(44).Children(func() {})
			ui.Box(c).FillWidth().Grow(1).Children(func() { e.View(c) })
		})
	}
	tt := ui.NewTester(view, 960, 600)
	tt.Frame()
	tt.Frame()
	return g, vp, e, tt
}

func redAt(tt *ui.Tester, x, y float32) bool { // 3x3 鄰域內有「偏紅」像素（zoom 0.5 時 1px 抗鋸齒線只有約一半強度）
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			r, g, b, _ := tt.Image().At(int(x+0.5)+dx, int(y+0.5)+dy).RGBA()
			if r>>8 > 110 && int(r>>8) > int(g>>8)+70 && int(r>>8) > int(b>>8)+70 {
				return true
			}
		}
	}
	return false
}

// 像素：各路徑型態、zoom 0.5/1/2、畫布偏移下，路徑上的點是邊色、箭頭內部是邊色、雞爪腳中點是邊色。
func TestEdgeTypesPixelsAcrossZoomAndOffset(t *testing.T) {
	for _, typ := range allTypes {
		for _, mk := range []struct {
			name string
			f    func(*Edge)
		}{
			{"箭頭", func(e *Edge) { e.Arrow = ArrowEnd }},
			{"雞爪", func(e *Edge) { e.StartMarker, e.EndMarker = MarkerMany, MarkerOne }},
		} {
			_, vp, e, tt := offsetPair(typ, mk.f)
			ox, oy := e.Origin()
			for _, z := range []float32{0.5, 1, 2} {
				vp.Zoom = z
				vp.PanX, vp.PanY = 480-300*z, 230-200*z // 讓路徑中段落在畫布中央（各 zoom 都不出視窗）
				tt.Frame()
				tt.Frame()
				rt, ok := e.edgeRoute(e.Graph.Edges[0])
				if !ok {
					t.Fatal("route")
				}
				name := fmt.Sprintf("%s/%s/zoom %v", typeName(typ), mk.name, z)
				for _, f := range []float32{0.3, 0.5, 0.7} { // 路徑上 30%、50%、70% 的點
					x, y, _, _ := rt.q.pointAt(rt.q.length() * f)
					sx, sy := e.GraphToScreen(x, y)
					if !redAt(tt, ox+sx, oy+sy) {
						t.Errorf("%s：路徑 %.0f%% 處 (%.1f,%.1f) 應為邊色", name, f*100, ox+sx, oy+sy)
					}
				}
				if mk.name == "箭頭" {
					_, tris := rt.q.withArrows(false, true, rt.gs, rt.ge, e.ArrowSize)
					a := tris[0]
					cx, cy := (a.Tx+2*a.Bx)/3, (a.Ty+2*a.By)/3
					for _, s := range []float32{-1.2, 1.2} {
						sx, sy := e.GraphToScreen(cx-a.Uy*s, cy+a.Ux*s)
						if !redAt(tt, ox+sx, oy+sy) {
							t.Errorf("%s：箭頭內部 (%.1f,%.1f) 應為邊色", name, ox+sx, oy+sy)
						}
					}
				} else {
					m, ok := rt.q.marker(MarkerMany, true, rt.gs, e.ArrowSize) // 起點是雞爪，終點是兩條橫槓
					if !ok {
						t.Fatalf("%s：雞爪應成立", name)
					}
					for _, l := range m.lines {
						sx, sy := e.GraphToScreen((l[0]+l[2])/2, (l[1]+l[3])/2)
						if !redAt(tt, ox+sx, oy+sy) {
							t.Errorf("%s：雞爪腳中點 (%.1f,%.1f) 應為邊色", name, ox+sx, oy+sy)
						}
					}
					if m2, ok := rt.q.marker(MarkerOne, false, rt.ge, e.ArrowSize); ok {
						for _, l := range m2.lines {
							sx, sy := e.GraphToScreen((l[0]+l[2])/2, (l[1]+l[3])/2)
							if !redAt(tt, ox+sx, oy+sy) {
								t.Errorf("%s：MarkerOne 橫槓中點 (%.1f,%.1f) 應為邊色", name, ox+sx, oy+sy)
							}
						}
					}
				}
			}
		}
	}
}

// 命中：各路徑型態、各 zoom：點在路徑上選到；記號/箭頭不影響命中。
func TestEdgeHitAllTypesAndMarkersDoNotAffect(t *testing.T) {
	for _, typ := range allTypes {
		for _, z := range []float32{0.5, 1, 2} {
			name := fmt.Sprintf("%s/zoom %v", typeName(typ), z)
			g, vp, e, tt := offsetPair(typ, nil)
			vp.Zoom, vp.PanX, vp.PanY = z, 40, 10
			tt.Frame()
			ed := g.Edges[0]
			rt, _ := e.edgeRoute(ed)
			x, y, _, _ := rt.q.pointAt(rt.q.length() * 0.5)
			if e.hitEdge(x, y) != ed {
				t.Errorf("%s：路徑中點應命中", name)
			}
			var pts [][2]float32
			for i := 0; i <= 40; i++ {
				px, py, _, _ := rt.q.pointAt(rt.q.length() * float32(i) / 40)
				pts = append(pts, [2]float32{px + 4/z, py - 5/z}, [2]float32{px, py}, [2]float32{px + 12/z, py + 12/z})
			}
			hits := func() (r []bool) {
				for _, p := range pts {
					r = append(r, e.hitEdge(p[0], p[1]) != nil)
				}
				return
			}
			ed.StartMarker, ed.EndMarker, ed.Arrow = MarkerNone, MarkerNone, ArrowNone
			a := hits()
			ed.StartMarker, ed.EndMarker, ed.Arrow = MarkerZeroOrMany, MarkerOne, ArrowBoth
			b := hits()
			for i := range a {
				if a[i] != b[i] {
					t.Fatalf("%s：點 %v 的命中受記號影響", name, pts[i])
				}
			}
			ox, oy := e.Origin() // 點擊選取（視窗座標 = origin + 畫布局部）
			sx, sy := e.GraphToScreen(x, y)
			tt.ClickAt(ox+sx, oy+sy)
			if !e.Selection().HasEdge(ed.ID) {
				t.Errorf("%s：點路徑應選到邊: %+v", name, e.Selection())
			}
		}
	}
}

func mustRoute(t *testing.T, e *Editor, ed *Edge) route {
	r, ok := e.edgeRoute(ed)
	if !ok {
		t.Fatal("route")
	}
	return r
}

// 標籤在路徑弧長中點；Editor.EdgeType 預設與 Edge.Path 覆寫；連線預覽使用預設型態。
func TestEdgeTypeDefaultsLabelAndPreview(t *testing.T) {
	g, _, e, tt := offsetPair(EdgeDefault, func(ed *Edge) { ed.Label = "mid" })
	if e.EdgeType != EdgeBezier {
		t.Fatal("預設應為貝茲")
	}
	ed := g.Edges[0]
	e.EdgeType = EdgeStraight
	if n := len(mustRoute(t, e, ed).q.p); n != 2 {
		t.Errorf("Editor.EdgeType=Straight 時應為 2 點: %d", n)
	}
	ed.Path = EdgeSmoothStep
	if len(mustRoute(t, e, ed).q.p) <= 2 {
		t.Error("Edge.Path 應覆寫 Editor.EdgeType")
	}
	ed.Path = EdgeDefault
	e.EdgeType = EdgeBezier
	for _, typ := range allTypes {
		ed.Path = typ
		tt.Frame()
		tt.Frame()
		rt := mustRoute(t, e, ed)
		mx, my, _, _ := rt.q.pointAt(rt.q.length() / 2)
		sx, sy := e.GraphToScreen(mx, my)
		rc, ok := e.labelRects[ed.ID]
		if !ok {
			t.Fatalf("%s：應有標籤", typeName(typ))
		}
		if math.Abs(float64(rc.X+rc.W/2-sx)) > 1 || math.Abs(float64(rc.Y+rc.H/2-sy)) > 1 {
			t.Errorf("%s：標籤中心 (%v,%v) 應在路徑中點 (%v,%v)", typeName(typ), rc.X+rc.W/2, rc.Y+rc.H/2, sx, sy)
		}
	}
	e.EdgeType = EdgeSmoothStep
	ox, oy := e.Origin()
	px, py := e.portPos(g.Node("a"), true, 0)
	sx, sy := e.GraphToScreen(px, py)
	tt.Press(ox+sx, oy+sy)
	tt.Move(ox+sx+120, oy+sy+90)
	if !e.conn.on {
		t.Error("預覽中")
	}
	tt.Release(ox+sx+120, oy+sy+90)
}
