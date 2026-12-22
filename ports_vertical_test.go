package mygoflow

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
)

var fourSides = []PortSide{SideLeft, SideRight, SideTop, SideBottom}

// 在兩個節點外框上各取一個邊中點，組出 routeParams。
func sideParams(typ EdgeType, a, b [4]float32, sa, sb PortSide) routeParams {
	anchor := func(r [4]float32, s PortSide) (float32, float32) {
		cx, cy := (r[0]+r[2])/2, (r[1]+r[3])/2
		switch s {
		case SideLeft:
			return r[0], cy
		case SideRight:
			return r[2], cy
		case SideTop:
			return cx, r[1]
		}
		return cx, r[3]
	}
	p := routeParams{typ: typ, radius: 8, zoom: 1, ar: a, br: b}
	p.ax, p.ay = anchor(a, sa)
	p.bx, p.by = anchor(b, sb)
	p.da, p.day = sideVec(sa)
	p.db, p.dby = sideVec(sb)
	return p
}

func checkOrtho(t *testing.T, name string, r routeParams, pts []pt) {
	t.Helper()
	n := len(pts)
	if n < 2 || pts[0] != (pt{r.ax, r.ay}) || pts[n-1] != (pt{r.bx, r.by}) {
		t.Errorf("%s：端點錯誤 %v", name, pts)
		return
	}
	for i := 1; i < n; i++ {
		dx, dy := pts[i].x-pts[i-1].x, pts[i].y-pts[i-1].y
		if (dx != 0) == (dy != 0) {
			t.Errorf("%s：第 %d 段不是非零長度的水平/垂直線段 %v", name, i, pts)
		}
	}
	if backtracks(pts) {
		t.Errorf("%s：有折返 %v", name, pts)
	}
	// 沿法向量離開 a、逆法向量進入 b（至少 stubLen）
	along := func(p, q pt, nx, ny float32) bool {
		dx, dy := q.x-p.x, q.y-p.y
		return dx*ny == dy*nx && dx*nx+dy*ny >= stubLen-0.01
	}
	if !along(pts[0], pts[1], r.da, r.day) {
		t.Errorf("%s：離開方向錯誤 %v", name, pts)
	}
	if !along(pts[n-1], pts[n-2], r.db, r.dby) {
		t.Errorf("%s：進入方向錯誤 %v", name, pts)
	}
}

// 16 種邊組合 × 各種相對位置：垂直離開/進入、無零長度、無折返。
func TestOrthogonalAllSidePairs(t *testing.T) {
	a := [4]float32{0, 0, 200, 100}
	others := map[string][4]float32{
		"右": {400, 0, 600, 100}, "左": {-400, 0, -200, 100}, "下": {0, 300, 200, 400}, "上": {0, -300, 200, -200},
		"右下": {400, 300, 600, 400}, "左上": {-400, -300, -200, -200}, "右上": {260, -130, 460, -30},
		"很近": {230, 110, 430, 210}, "自我": a,
	}
	for name, b := range others {
		for _, sa := range fourSides {
			for _, sb := range fourSides {
				r := sideParams(EdgeStep, a, b, sa, sb)
				label := name + " " + sideName(sa) + "→" + sideName(sb)
				vertical := verticalSide(sa) || verticalSide(sb)
				pts := orthogonal(r)
				// 左右 × 左右沿用原本版型（含可能小於 stubLen 的中段），只檢查含上下緣的組合。
				if !vertical {
					continue
				}
				checkOrtho(t, label, r, pts)
				// 兩節點分得夠開時，中間線段不穿過任一節點
				if name != "自我" && name != "很近" {
					for i := 2; i < len(pts)-1; i++ {
						if c := insideLen(pts[i-1], pts[i], a) + insideLen(pts[i-1], pts[i], b); c > 0.01 {
							t.Errorf("%s：穿過節點 %v %v", label, c, pts)
						}
					}
				}
				// 圓角版本也要能建
				r.typ = EdgeSmoothStep
				if q := buildRoute(r); len(q.p) < 2 {
					t.Errorf("%s：smoothstep 路徑太短", label)
				}
			}
		}
	}
}

func sideName(s PortSide) string {
	return map[PortSide]string{SideLeft: "左", SideRight: "右", SideTop: "上", SideBottom: "下"}[s]
}

// 左右 × 左右的幾何與加入上下緣之前完全相同（固定值取自舊實作的三種版型）。
func TestHorizontalGeometryUnchanged(t *testing.T) {
	for _, c := range []struct {
		name       string
		ax, ay, da float32
		bx, by, db float32
		want       []pt
		c1, c2     pt
	}{
		{"Z", 0, 0, 1, 200, 100, -1, []pt{{0, 0}, {100, 0}, {100, 100}, {200, 100}}, pt{100, 0}, pt{100, 100}},
		{"S", 200, 0, 1, 0, 0, -1, []pt{{200, 0}, {220, 0}, {220, 30}, {-20, 30}, {-20, 0}, {0, 0}}, pt{300, 0}, pt{-100, 0}},
		{"C", 0, 0, 1, 100, 400, 1, []pt{{0, 0}, {120, 0}, {120, 400}, {100, 400}}, pt{140, 0}, pt{240, 400}},
	} {
		r := routeParams{typ: EdgeStep, ax: c.ax, ay: c.ay, da: c.da, bx: c.bx, by: c.by, db: c.db, zoom: 1}
		got := orthogonal(r)
		if len(got) != len(c.want) {
			t.Fatalf("%s：%v ≠ %v", c.name, got, c.want)
		}
		for i := range got {
			if got[i] != c.want[i] {
				t.Errorf("%s：%v ≠ %v", c.name, got, c.want)
				break
			}
		}
		r.typ = EdgeBezier
		q := buildRoute(r)
		u := float32(0.5)
		wx := u*u*u*c.ax + 3*u*u*u*c.c1.x + 3*u*u*u*c.c2.x + u*u*u*c.bx
		wy := u*u*u*c.ay + 3*u*u*u*c.c1.y + 3*u*u*u*c.c2.y + u*u*u*c.by
		if d := q.dist(wx, wy); d > 0.3 {
			t.Errorf("%s：貝茲控制點改變（中點偏離 %v）", c.name, d)
		}
	}
}

// 貝茲的兩端切線沿著埠的法向量。
func TestBezierTangentsFollowPortNormals(t *testing.T) {
	a, b := [4]float32{0, 0, 200, 100}, [4]float32{350, 250, 550, 350}
	for _, sa := range fourSides {
		for _, sb := range fourSides {
			r := sideParams(EdgeBezier, a, b, sa, sb)
			q := buildRoute(r)
			_, _, ux, uy := q.pointAt(0.01)
			_, _, vx, vy := q.pointAt(q.length() - 0.01)
			if ux*r.da+uy*r.day < 0.97 || -(vx*r.db+vy*r.dby) < 0.97 {
				t.Errorf("%s→%s：切線 (%v,%v) (%v,%v)", sideName(sa), sideName(sb), ux, uy, vx, vy)
			}
		}
	}
}

// 上下緣埠沿寬度等距（只計同一邊的埠）、Port.X 固定位置、Port.Y 忽略；左右緣的等距不把上下緣埠算進去。
func TestVerticalPortPositions(t *testing.T) {
	n := &Node{ID: "n", X: 10, Y: 20, W: 300, H: 100,
		Inputs:  []Port{{ID: "t1", Side: SideTop, Y: 40}, {ID: "l1"}, {ID: "t2", Side: SideTop}, {ID: "l2"}},
		Outputs: []Port{{ID: "b", Side: SideBottom}, {ID: "bx", Side: SideBottom, X: 30}, {ID: "r"}, {ID: "tout", Side: SideTop}},
	}
	g := &Graph{}
	g.AddNode(n)
	e := NewEditor(g, &Viewport{})
	at := func(out bool, i int, wx, wy float32) {
		t.Helper()
		x, y := e.portPos(n, out, i)
		if !near(x, wx) || !near(y, wy) {
			t.Errorf("%s: (%v,%v) 期望 (%v,%v)", portList(n, out)[i].ID, x, y, wx, wy)
		}
	}
	at(false, 0, 10+75, 20) // 上緣 3 個：t1、t2、tout
	at(false, 2, 10+150, 20)
	at(true, 3, 10+225, 20)
	at(true, 0, 10+100, 120) // 下緣 2 個
	at(true, 1, 40, 120)     // Port.X
	hh := float32(28)
	at(false, 1, 10, 20+hh+(100-hh)/3) // 左緣只算 l1、l2
	at(false, 3, 10, 20+hh+(100-hh)*2/3)
	at(true, 2, 310, 20+hh+(100-hh)/2)
}

// 列式排版：上下緣埠不佔列、也不畫標籤；只有上下緣埠有標籤時不啟用列式。
func TestVerticalPortsAndRowLayout(t *testing.T) {
	n := &Node{ID: "n", X: 40, Y: 40, W: 200,
		Inputs:  []Port{{ID: "top", Label: "頂部", Side: SideTop}, {ID: "a", Label: "alpha"}},
		Outputs: []Port{{ID: "o", Label: "beta"}, {ID: "bot", Label: "底部", Side: SideBottom}},
	}
	m := &Node{ID: "m", X: 400, Y: 40, W: 200, Inputs: []Port{{ID: "top", Label: "只有頂部", Side: SideTop}}}
	if hasPortLabels(m) {
		t.Error("只有上下緣埠有標籤時不應啟用列式")
	}
	g := &Graph{}
	g.AddNode(n)
	g.AddNode(m)
	e := NewEditor(g, &Viewport{})
	tt := ui.NewTester(e.View, 960, 600)
	tt.Frame()
	tt.Frame()
	if tt.HasText("頂部") || tt.HasText("底部") || tt.HasText("只有頂部") {
		t.Error("上下緣埠的標籤不應繪製")
	}
	ra, ok1 := tt.Find("alpha")
	rb, ok2 := tt.Find("beta")
	if !ok1 || !ok2 || math.Abs(float64(ra.Y-rb.Y)) > 1 {
		t.Fatalf("alpha/beta 應同在第一列: %v %v", ra, rb)
	}
	_, y := e.portPos(n, false, 1)
	_, oy := e.GraphToScreen(0, y)
	if math.Abs(float64(oy-(ra.Y+ra.H/2))) > 2 {
		t.Errorf("左緣埠應在第一列中央: %v vs %v", oy, ra.Y+ra.H/2)
	}
}

func vNode(id ID, x, y float32) *Node {
	return &Node{ID: id, Title: string(id), X: x, Y: y, W: 200, H: 100,
		Inputs: []Port{{ID: "in", Side: SideTop}}, Outputs: []Port{{ID: "out", Side: SideBottom}}}
}

type vHarness struct {
	g  *Graph
	vp *Viewport
	e  *Editor
	tt *ui.Tester
}

func newV(nodes ...*Node) vHarness {
	g := &Graph{}
	for _, n := range nodes {
		g.AddNode(n)
	}
	vp := &Viewport{}
	e := NewEditor(g, vp)
	tt := ui.NewTester(e.View, 960, 600)
	tt.Frame()
	tt.Frame()
	return vHarness{g, vp, e, tt}
}

func (h vHarness) at(id ID, out bool, i int, side PortSide) (float32, float32) {
	x, y := h.e.portPosSide(h.g.Node(id), out, i, side)
	return h.e.GraphToScreen(x, y)
}

func (h vHarness) drag(x0, y0, x1, y1 float32) {
	h.tt.Press(x0, y0)
	h.tt.Move((x0+x1)/2, (y0+y1)/2)
	h.tt.Move(x1, y1)
	h.tt.Release(x1, y1)
	h.tt.Frame()
}

// 實際拖曳：下緣 → 上緣連線、點邊選取、拖曳改接把手到別的上緣埠。
func TestVerticalConnectSelectReconnect(t *testing.T) {
	h := newV(vNode("a", 100, 40), vNode("b", 100, 260), vNode("c", 500, 260))
	ax, ay := h.at("a", true, 0, SideBottom)
	bx, by := h.at("b", false, 0, SideTop)
	h.drag(ax, ay, bx, by)
	if len(h.g.Edges) != 1 || h.g.Edges[0].From != (PortRef{"a", "out"}) || h.g.Edges[0].To != (PortRef{"b", "in"}) {
		t.Fatalf("應連上 a → b: %+v", h.g.Edges)
	}
	if h.vp.PanX != 0 || h.vp.PanY != 0 {
		t.Errorf("從埠拖曳不應平移: %+v", *h.vp)
	}
	ed := h.g.Edges[0]
	rt := mustRoute(t, h.e, ed)
	mx, my, _, _ := rt.q.pointAt(rt.q.length() / 2)
	sx, sy := h.e.GraphToScreen(mx, my)
	h.tt.ClickAt(sx, sy)
	h.tt.Frame()
	if !h.e.Selection().HasEdge(ed.ID) {
		t.Fatal("應可點選垂直的邊")
	}
	cx, cy := h.at("c", false, 0, SideTop)
	h.drag(bx, by, cx, cy)
	if got := h.g.Edges[0].To; got != (PortRef{"c", "in"}) {
		t.Fatalf("應改接到 c: %+v", got)
	}
}

// 按在突出節點上緣的埠圓點（節點外的那一半）要開始連線，不是平移或框選。
func TestPressOutsideHalfOfVerticalPort(t *testing.T) {
	h := newV(vNode("a", 100, 100))
	x, y := h.at("a", false, 0, SideTop)
	h.tt.Press(x, y-3)
	h.tt.Move(x+40, y-60)
	if !h.e.conn.on || h.e.panning {
		t.Errorf("應開始連線: conn=%v pan=%v", h.e.conn.on, h.e.panning)
	}
	h.tt.Release(x+40, y-60)
	if !h.e.overNode(x, y-3) || h.e.overNode(x, y-h.e.PortRadius-2) {
		t.Error("overNode 的上下餘裕應為 PortRadius")
	}
}

// 預覽線沿固定端的法向量伸出（下緣埠：先向下）。
func TestVerticalDragPreview(t *testing.T) {
	h := newV(vNode("a", 100, 40))
	h.e.DisableGrid = true
	x, y := h.at("a", true, 0, SideBottom)
	painted := func() bool {
		r, g, b, _ := h.tt.Image().At(int(x), int(y)+14).RGBA()
		c := ui.RGB(uint8(r>>8), uint8(g>>8), uint8(b>>8))
		return colorNear(c, h.e.Style.EdgeSelected, 60)
	}
	h.tt.Frame()
	if painted() {
		t.Fatal("拖曳前不應有預覽")
	}
	h.tt.Press(x, y)
	h.tt.Move(x+150, y+200)
	h.tt.Frame()
	if !painted() {
		t.Error("預覽應由下緣埠向下伸出")
	}
	h.tt.Release(x+150, y+200)
}

// SideAll：依相對位置在四邊中選側，帶遲滯；唯讀時只有用到的側。
func TestSideAllPicksSideWithHysteresis(t *testing.T) {
	mk := func(id ID, x, y float32) *Node {
		n := vNode(id, x, y)
		n.Inputs[0].Side, n.Outputs[0].Side = SideAll, SideAll
		return n
	}
	a, b := mk("a", 300, 200), mk("b", 600, 200)
	h := newV(a, b)
	h.g.AddEdge(&Edge{ID: "e", From: PortRef{"a", "out"}, To: PortRef{"b", "in"}})
	ed := h.g.Edges[0]
	want := func(x, y float32, f, to PortSide) {
		t.Helper()
		b.X, b.Y = x, y
		h.tt.Frame()
		if g, k := sideOf(t, h.e, ed); g != f || k != to {
			t.Errorf("b=(%v,%v)：(%v,%v) 期望 (%v,%v)", x, y, g, k, f, to)
		}
	}
	want(600, 200, SideRight, SideLeft)
	want(300, 450, SideBottom, SideTop)
	want(0, 200, SideLeft, SideRight)
	want(300, 0, SideTop, SideBottom)
	// 遲滯：水平間隙 = dx-200、垂直間隙 = dy-100。垂直狀態下水平間隙只多出一點不換軸。
	want(300+310, 200-200, SideTop, SideBottom) // gx=110 gy=100
	want(300+340, 200-200, SideRight, SideLeft) // gx=140 > gy+24
	want(300+295, 200-200, SideRight, SideLeft) // gx=95 < gy：仍在遲滯內
	h.e.ReadOnly = true
	h.tt.Frame()
	if s := h.e.portSides(a, true, 0); len(s) != 1 || s[0] != SideRight {
		t.Errorf("唯讀只留用到的側: %v", s)
	}
	h.e.ReadOnly = false
	if s := h.e.portSides(a, true, 0); len(s) != 4 {
		t.Errorf("可編輯四側都有: %v", s)
	}
}

// 自我參照與所有路徑型態：上下緣可解析、可點選、有記號與標籤。
func TestVerticalSelfLoops(t *testing.T) {
	for _, pair := range [][2]PortSide{{SideTop, SideTop}, {SideBottom, SideBottom}, {SideBottom, SideTop}, {SideRight, SideTop}, {SideAll, SideAll}} {
		for _, typ := range []EdgeType{EdgeBezier, EdgeStep, EdgeSmoothStep} {
			n := vNode("n", 300, 200)
			n.Outputs[0].Side, n.Inputs[0].Side = pair[0], pair[1]
			n.Outputs[0].X, n.Inputs[0].X = 150, 50
			h := newV(n)
			h.g.AddEdge(&Edge{ID: "s", From: PortRef{"n", "out"}, To: PortRef{"n", "in"}, Path: typ, EndMarker: MarkerArrow, Label: "loop"})
			h.tt.Frame()
			rt := mustRoute(t, h.e, h.g.Edges[0])
			x0, y0, x1, y1 := rt.q.bounds()
			name := typeName(typ) + " " + sideName(rt.fromSide) + "→" + sideName(rt.toSide)
			if x0 >= n.X && x1 <= n.X+200 && y0 >= n.Y && y1 <= n.Y+100 {
				t.Errorf("%s：路徑整條藏在節點裡", name)
			}
			// 找一個在節點外、遠離埠的點點擊
			for i := 1; i < 100; i++ {
				px, py, _, _ := rt.q.pointAt(rt.q.length() * float32(i) / 100)
				sx, sy := h.e.GraphToScreen(px, py)
				if !h.e.overNode(px, py) {
					h.tt.ClickAt(sx, sy)
					break
				}
			}
			if !h.e.Selection().HasEdge("s") {
				t.Errorf("%s：應可點選", name)
			}
		}
	}
}
