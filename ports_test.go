package mygoflow

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"
)

const rowH = 24

// 內容是 n 列固定高度的文字；埠以 Port.Y 固定在各列中央，左右交錯。
func rowsNode(id ID, x, y float32, n int) *Node {
	nd := &Node{ID: id, Title: string(id), X: x, Y: y, W: 220}
	for i := 0; i < n; i++ {
		yy := 28 + float32(i)*rowH + rowH/2 // HeaderHeight + i*列高 + 列高/2（BodyPadding=0）
		side := SideLeft
		if i%2 == 1 {
			side = SideRight
		}
		nd.Outputs = append(nd.Outputs, Port{ID: fmt.Sprintf("o%d", i), Y: yy, Side: side})
		nd.Inputs = append(nd.Inputs, Port{ID: fmt.Sprintf("i%d", i), Y: yy, Side: side})
	}
	return nd
}

func rowsContent(c *ui.Context, n *Node) {
	for i := range n.Outputs {
		ui.Row(c).FillWidth().Height(rowH).AlignItems(ui.Center).PaddingX(10).Children(func() {
			ui.Text(c, fmt.Sprintf("%s row %d", n.ID, i))
		})
	}
}

func rowsEditor(nodes ...*Node) (*Graph, *Viewport, *Editor, func(*ui.Context)) {
	g := &Graph{}
	for _, n := range nodes {
		g.AddNode(n)
	}
	vp := &Viewport{}
	ed := NewEditor(g, vp)
	ed.BodyPadding, ed.BodyGap = 0, 0
	ed.Content = rowsContent
	ed.DisableGrid = true
	view := func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() {
			ui.Box(c).FillWidth().Height(44).Children(func() {}) // 畫布不在視窗原點
			ui.Box(c).FillWidth().Grow(1).Children(func() { ed.View(c) })
		})
	}
	return g, vp, ed, view
}

// 埠對齊到內容中的列：各 zoom + 畫布偏移下，埠的螢幕 y = 該列文字中心 y；高度自動貼合（含列）。
func TestPortAnchoredToContentRow(t *testing.T) {
	n := rowsNode("t", 100, 80, 5)
	_, vp, ed, view := rowsEditor(n)
	tt := ui.NewTester(view, 960, 600)
	for i := 0; i < 3; i++ {
		tt.Frame()
	}
	_, oy := ed.Origin()
	if oy < 40 {
		t.Fatalf("畫布應下移: %v", oy)
	}
	// 自動高度 = 標題列 + 5 列
	if _, h := ed.NodeSize(n); h < 28+5*rowH-1 || h > 28+5*rowH+1 {
		t.Errorf("自動高度應含 5 列（≈%v），實際 %v", 28+5*rowH, h)
	}
	for _, z := range []float32{0.5, 1, 2} {
		vp.Zoom, vp.PanX, vp.PanY = z, 60, 20
		tt.Frame()
		tt.Frame()
		w, _ := ed.NodeSize(n)
		for i := 0; i < 5; i++ {
			r, ok := tt.Find(fmt.Sprintf("t row %d", i))
			if !ok {
				t.Fatalf("zoom %v：找不到第 %d 列", z, i)
			}
			rowCY := r.Y + r.H/2
			for _, out := range []bool{true, false} {
				px, py := ed.portPos(n, out, i)
				_, sy := ed.GraphToScreen(px, py)
				if d := oy + sy - rowCY; d > 2 || d < -2 {
					t.Errorf("zoom %v 列 %d out=%v：埠 y=%.1f 與列中心 %.1f 差 %.1f", z, i, out, oy+sy, rowCY, d)
				}
				wantX := n.X
				if i%2 == 1 {
					wantX = n.X + w
				}
				if !near(px, wantX) {
					t.Errorf("列 %d：埠 x=%v 應在%s緣 %v", i, px, map[bool]string{true: "右", false: "左"}[i%2 == 1], wantX)
				}
			}
		}
	}
}

// 埠在左緣/右緣時，曲線朝該側伸出；預設埠方向不變；兩端同側的曲線兩端都朝外。
func TestEdgeCurveFollowsPortSides(t *testing.T) {
	a, b := rowsNode("a", 0, 0, 3), rowsNode("b", 400, 0, 3)
	g, _, ed, view := rowsEditor(a, b)
	tt := ui.NewTester(view, 960, 600)
	tt.Frame()
	tt.Frame()
	check := func(from, to string, wantDa, wantDb float32) {
		e := &Edge{ID: ID(from + to), From: PortRef{"a", from}, To: PortRef{"b", to}}
		g.AddEdge(e)
		rt, ok := ed.edgeRoute(e)
		if !ok {
			t.Fatalf("%s→%s 應解析", from, to)
		}
		_, _, ux, _ := rt.q.pointAt(0.01) // 離開方向 = da
		_, _, ex, _ := rt.q.pointAt(rt.q.length() - 0.01)
		da, db := float32(1), float32(1) // 進入時的行進方向 = -db
		if ux < 0 {
			da = -1
		}
		if ex > 0 {
			db = -1
		}
		if da != wantDa || db != wantDb {
			t.Errorf("%s→%s：出入方向 (%v,%v)，期望 (%v,%v)", from, to, da, db, wantDa, wantDb)
		}
	}
	check("o0", "i0", -1, -1) // 兩端都在左緣：向左伸出
	check("o1", "i1", 1, 1)   // 兩端都在右緣
	check("o1", "i0", 1, -1)  // 右緣 → 左緣：一般的由左至右
	check("o0", "i1", -1, 1)  // 左緣 → 右緣
	// 預設（SideAuto）沿用舊行為
	d1, d2 := mkNode("d1", 0, 300), mkNode("d2", 400, 300)
	g.AddNode(d1)
	g.AddNode(d2)
	e := &Edge{ID: "def", From: PortRef{"d1", "out"}, To: PortRef{"d2", "in"}}
	g.AddEdge(e)
	rt := mustRoute(t, ed, e)
	_, _, ux, _ := rt.q.pointAt(0.01)
	_, _, ex, _ := rt.q.pointAt(rt.q.length() - 0.01)
	if !(ux > 0 && ex > 0) { // 向右離開、向右進入左側埠
		t.Error("預設埠的曲線方向應為 (+1,-1)")
	}
	// 邊可被點選（曲線用同一組控制點命中）
	tt.Frame()
	ox, oy := ed.Origin()
	mx, my, _, _ := mustRoute(t, ed, g.Edge("o0i1")).q.pointAt(mustRoute(t, ed, g.Edge("o0i1")).q.length() / 2)
	sx, sy := ed.GraphToScreen(mx, my)
	tt.ClickAt(ox+sx, oy+sy)
	if !ed.Selection().HasEdge("o0i1") {
		t.Errorf("向左伸出的邊應可點選: %+v", ed.Selection())
	}
}

// Hidden 的埠：不畫圓點、不能拖曳連線，但邊仍連到它；箭頭尖端貼著節點邊緣（gap=0）。
func TestHiddenPorts(t *testing.T) {
	a, b := rowsNode("a", 0, 40, 3), rowsNode("b", 400, 40, 3)
	a.Outputs[1].Hidden, a.Inputs[1].Hidden = true, true // 同一列的輸入/輸出埠位置重疊，一起隱藏
	b.Inputs[1].Hidden, b.Outputs[1].Hidden = true, true
	g, _, ed, view := rowsEditor(a, b)
	g.AddEdge(&Edge{ID: "e", From: PortRef{"a", "o1"}, To: PortRef{"b", "i1"}, Arrow: ArrowEnd})
	g.AddEdge(&Edge{ID: "v", From: PortRef{"a", "o2"}, To: PortRef{"b", "i2"}})
	tt := ui.NewTester(view, 960, 600)
	tt.Frame()
	tt.Frame()
	ox, oy := ed.Origin()
	rt0 := mustRoute(t, ed, g.Edge("e"))
	gs, ge, ok := rt0.gs, rt0.ge, true
	if !ok || gs != 0 || ge != 0 {
		t.Errorf("兩端都隱藏：gap 應為 0: %v %v", gs, ge)
	}
	if rt1 := mustRoute(t, ed, g.Edge("v")); rt1.gs != ed.PortRadius || rt1.ge != ed.PortRadius {
		t.Error("可見埠 gap = 埠半徑")
	}
	// 像素：隱藏埠的位置沒有埠色圓點（節點底色），可見埠有
	px, py := ed.portPos(a, true, 1)
	sx, sy := ed.GraphToScreen(px, py)
	pc := func(x, y float32) ui.Color {
		r, g2, b2, _ := tt.Image().At(int(ox+x), int(oy+y)).RGBA()
		return ui.RGB(uint8(r>>8), uint8(g2>>8), uint8(b2>>8))
	}
	if c := pc(sx-4, sy); colorNear(c, ed.Style.Port, 30) { // 隱藏埠（右側 o1，圓點會畫在節點外緣左右）
		t.Errorf("隱藏的埠不應畫圓點: %+v", c)
	}
	px, py = ed.portPos(a, true, 2)
	sx, sy = ed.GraphToScreen(px, py)
	if c := pc(sx, sy); !colorNear(c, ed.Style.Port, 30) {
		t.Errorf("可見的埠應有圓點: %+v", c)
	}
	// 不能從隱藏埠拖曳連線，也不會被吸附為連線目標
	hx, hy := ed.portPos(a, true, 1)
	ssx, ssy := ed.GraphToScreen(hx, hy)
	tt.Press(ox+ssx, oy+ssy)
	if ed.conn.on {
		t.Error("不應從隱藏的埠開始連線")
	}
	tt.Release(ox+ssx, oy+ssy)
	if _, found := ed.portAt(b.X, b.Y+28+rowH*1.5, false); found {
		t.Error("隱藏的輸入埠不應成為吸附目標")
	}
}

// ReadOnly：不可連線/刪除；仍可移動節點與選取。
func TestReadOnly(t *testing.T) {
	a, b := rowsNode("a", 0, 40, 3), rowsNode("b", 400, 40, 3)
	g, _, ed, view := rowsEditor(a, b)
	g.AddEdge(&Edge{ID: "e", From: PortRef{"a", "o2"}, To: PortRef{"b", "i2"}})
	ed.ReadOnly = true
	tt := ui.NewTester(view, 960, 600)
	tt.Frame()
	tt.Frame()
	ox, oy := ed.Origin()
	ed.SelectEdge("e")
	if ed.DeleteSelection() || len(g.Edges) != 1 {
		t.Error("ReadOnly 不應刪除")
	}
	px, py := ed.portPos(a, true, 0)
	sx, sy := ed.GraphToScreen(px, py)
	tt.Press(ox+sx, oy+sy)
	if ed.conn.on {
		t.Error("ReadOnly 不應開始連線")
	}
	tt.Release(ox+sx, oy+sy)
	x0 := a.X
	hx, hy := ed.GraphToScreen(a.X+100, a.Y+10)
	tt.Press(ox+hx, oy+hy)
	tt.Move(ox+hx+40, oy+hy)
	tt.Release(ox+hx+40, oy+hy)
	if a.X <= x0 {
		t.Errorf("ReadOnly 仍可移動節點: %v", a.X)
	}
}

func colorNear(a, b ui.Color, tol int) bool {
	d := func(x, y uint8) int {
		v := int(x) - int(y)
		if v < 0 {
			v = -v
		}
		return v
	}
	return d(a.R, b.R) <= tol && d(a.G, b.G) <= tol && d(a.B, b.B) <= tol
}
