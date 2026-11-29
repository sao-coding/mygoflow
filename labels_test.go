package mygoflow

import (
	"image/color"
	"testing"

	"github.com/egoist/mygo/ui"
)

func midGraph(h *harness, ed *Edge) (float32, float32) {
	ax, ay, bx, by, _ := h.ed.edgeEnds(ed)
	return (ax + bx) / 2, (ay + by) / 2
}

// 邊標籤：在曲線中點、固定螢幕大小、低 zoom 隱藏、點擊選到邊、隨邊裁剪。
func TestEdgeLabel(t *testing.T) {
	h := newHarness(t)
	ed := h.g.Edges[0]
	ed.Label = "data"
	h.tt.Frame()
	rc, ok := h.ed.labelRects[ed.ID]
	if !ok {
		t.Fatal("應有標籤 pill")
	}
	var w0 float32
	for _, z := range []float32{0.5, 1, 2} {
		h.vp.Zoom, h.vp.PanX, h.vp.PanY = z, 0, 0
		h.tt.Frame()
		rc, ok = h.ed.labelRects[ed.ID]
		if !ok {
			t.Fatalf("zoom %v 應顯示標籤", z)
		}
		mx, my := midGraph(h, ed)
		sx, sy := h.ed.GraphToScreen(mx, my)
		if !near(rc.X+rc.W/2, sx) || !near(rc.Y+rc.H/2, sy) {
			t.Errorf("zoom %v：pill 中心 (%v,%v) 應在曲線中點 (%v,%v)", z, rc.X+rc.W/2, rc.Y+rc.H/2, sx, sy)
		}
		if w0 == 0 {
			w0 = rc.W
		} else if !near(rc.W, w0) {
			t.Errorf("zoom %v：標籤應為固定螢幕大小（寬 %v vs %v）", z, rc.W, w0)
		}
	}
	// 低於 EdgeLabelMinZoom → 隱藏
	h.vp.Zoom = 0.3
	h.tt.Frame()
	if len(h.ed.labelRects) != 0 {
		t.Error("zoom 0.3 應隱藏標籤")
	}
	// 點標籤 pill 選到邊（點在 pill 邊緣、離曲線超過容忍度的位置，證明走的是標籤命中）
	h.vp.Zoom = 1
	h.tt.Frame()
	rc = h.ed.labelRects[ed.ID]
	px, py := rc.X+rc.W-3, rc.Y+rc.H/2
	gx, gy := h.ed.ScreenToGraph(px, py)
	if h.ed.hitEdge(gx, gy) != nil {
		t.Skip("前置條件：該點應離曲線夠遠")
	}
	h.ed.ClearSelection()
	h.tt.ClickAt(px, py)
	if !h.ed.Selection().HasEdge(ed.ID) {
		t.Errorf("點標籤應選到邊: %+v", h.ed.Selection())
	}
	// 沒有標籤的邊在同處不會被選
	ed.Label = ""
	h.tt.Frame()
	h.ed.ClearSelection()
	h.tt.ClickAt(px, py)
	if !h.ed.Selection().Empty() {
		t.Error("無標籤時該處不應選到邊")
	}
	// 隨邊裁剪：邊移出視口 → 沒有標籤 pill
	ed.Label = "data"
	h.vp.PanX, h.vp.PanY = -3000, -3000
	h.tt.Frame()
	if len(h.ed.labelRects) != 0 {
		t.Error("邊被裁剪時標籤也不該繪製/命中")
	}
}

// 畫布偏移（上方有工具列）下以像素驗證：標籤 pill、箭頭尖端位置。
func TestLabelAndArrowPixelsWithOffset(t *testing.T) {
	g := &Graph{}
	g.AddNode(mkNode("a", 40, 60))
	g.AddNode(mkNode("b", 360, 160))
	g.AddEdge(&Edge{From: PortRef{"a", "out"}, To: PortRef{"b", "in"}, Label: "lbl", Arrow: ArrowBoth})
	vp := &Viewport{}
	ed := NewEditor(g, vp)
	ed.Content = content
	ed.Style.Edge = ui.RGB(255, 0, 0)
	ed.Style.EdgeLabelBackground = ui.RGB(0, 255, 0)
	view := func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() {
			ui.Box(c).FillWidth().Height(44).Children(func() {})
			ui.Box(c).FillWidth().Grow(1).Children(func() { ed.View(c) })
		})
	}
	tt := ui.NewTester(view, 960, 600)
	tt.Frame()
	tt.Frame()
	ox, oy := ed.Origin()
	isCol := func(x, y float32, want color.RGBA) bool {
		r, gg, b, _ := tt.Image().At(int(ox+x), int(oy+y)).RGBA()
		d := func(a uint32, b uint8) int {
			v := int(a>>8) - int(b)
			if v < 0 {
				v = -v
			}
			return v
		}
		return d(r, want.R) < 40 && d(gg, want.G) < 40 && d(b, want.B) < 40
	}
	red, green := color.RGBA{255, 0, 0, 255}, color.RGBA{0, 255, 0, 255}
	for _, z := range []float32{1, 2} {
		vp.Zoom, vp.PanX, vp.PanY = z, 0, 0
		tt.Frame()
		// 標籤 pill 的左側 padding 處（文字之外）是背景綠色
		rc := ed.labelRects["e1"]
		if !isCol(rc.X+2, rc.Y+rc.H/2, green) {
			t.Errorf("zoom %v：pill 內側 (%v,%v) 應為背景色", z, rc.X+2, rc.Y+rc.H/2)
		}
		ax, ay, bx, by, _ := ed.edgeEnds(g.Edges[0])
		_, tris := newCurve(ax, ay, bx, by).withArrows(ArrowBoth, ed.PortRadius, ed.ArrowSize)
		if len(tris) != 2 {
			t.Fatalf("應有 2 個箭頭: %d", len(tris))
		}
		for i, a := range tris { // 箭頭內部：重心 ± 垂直 2 單位（在筆劃之外、三角形之內）應為紅
			cx, cy := (a.Tx+2*a.Bx)/3, (a.Ty+2*a.By)/3
			for _, s := range []float32{-2, 2} {
				sx, sy := ed.GraphToScreen(cx-a.Uy*s, cy+a.Ux*s)
				if !isCol(sx, sy, red) {
					t.Errorf("zoom %v：箭頭 %d 內部像素 (%v,%v) 應為紅色", z, i, sx, sy)
				}
			}
		}
	}
	// 沒有箭頭時，同處（筆劃之外）不是紅色
	g.Edges[0].Arrow = ArrowNone
	vp.Zoom = 1
	tt.Frame()
	ax, ay, bx, by, _ := ed.edgeEnds(g.Edges[0])
	_, tris := newCurve(ax, ay, bx, by).withArrows(ArrowEnd, ed.PortRadius, ed.ArrowSize)
	a := tris[0]
	if sx, sy := ed.GraphToScreen((a.Tx+2*a.Bx)/3-a.Uy*2, (a.Ty+2*a.By)/3+a.Ux*2); isCol(sx, sy, red) {
		t.Error("ArrowNone 不應有箭頭")
	}
}

// 箭頭只影響繪製：命中結果與無箭頭時完全相同。
func TestArrowDoesNotAffectHit(t *testing.T) {
	h := newHarness(t)
	ed := h.g.Edges[0]
	ax, ay, bx, by, _ := h.ed.edgeEnds(ed)
	var pts [][2]float32
	for dx := float32(-20); dx <= 20; dx += 4 {
		for dy := float32(-20); dy <= 20; dy += 4 {
			pts = append(pts, [2]float32{bx - 12 + dx, by + dy}, [2]float32{ax + 12 + dx, ay + dy})
		}
	}
	hit := func() (r []bool) {
		for _, p := range pts {
			r = append(r, h.ed.hitEdge(p[0], p[1]) != nil)
		}
		return
	}
	ed.Arrow = ArrowNone
	a := hit()
	ed.Arrow = ArrowBoth
	b := hit()
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("點 %v 的命中受箭頭影響", pts[i])
		}
	}
}

// 埠標籤：列式排版、計入自動尺寸、埠位置在列中央、位置與標籤對齊、仍可連線。
func TestPortLabels(t *testing.T) {
	plain := mkAuto("p", 40, 60)
	plain.Outputs = []Port{{ID: "out"}, {ID: "out2"}}
	lab := mkAuto("l", 400, 60)
	lab.Inputs = []Port{{ID: "in", Label: "input"}}
	lab.Outputs = []Port{{ID: "out", Label: "a very very long output label for the width test"}, {ID: "out2", Label: "o2"}}
	c := mkNode("c", 400, 360)
	h := newHarness(t, plain, lab, c)
	h.g.Edges = nil // newHarness 對 3 節點會加一條 a→b，這裡沒有那兩個節點
	h.tt.Frame()
	h.tt.Frame()
	h.tt.Frame()
	wp, hp := h.ed.NodeSize(plain)
	wl, hl := h.ed.NodeSize(lab)
	t.Logf("無標籤 %.1fx%.1f，有標籤 %.1fx%.1f", wp, hp, wl, hl)
	if wl < wp+10 {
		t.Errorf("長標籤應使自動寬度變寬：%v vs %v", wl, wp)
	}
	if hl < hp+40 {
		t.Errorf("兩列標籤應使高度增加約 2*%v：%v vs %v", h.ed.PortRowHeight, hl, hp)
	}
	// 埠位置：列中央
	_, y0 := h.ed.portPos(lab, true, 0)
	_, y1 := h.ed.portPos(lab, true, 1)
	if !near(y0, lab.Y+h.ed.HeaderHeight+11) || !near(y1, lab.Y+h.ed.HeaderHeight+33) {
		t.Errorf("埠 y 應在列中央: %v %v", y0, y1)
	}
	// 標籤文字位於節點內、在對應埠的同一列、輸入在左輸出在右
	ri, ok1 := h.tt.Find("input")
	ro, ok2 := h.tt.Find("a very very long output label for the width test")
	r2, ok3 := h.tt.Find("o2")
	if !ok1 || !ok2 || !ok3 {
		t.Fatalf("找不到標籤文字: %v %v %v", ok1, ok2, ok3)
	}
	cy := func(r ui.Rect) float32 { return r.Y + r.H/2 }
	if ri.X < lab.X+8 || ri.X > lab.X+wl/2 {
		t.Errorf("輸入標籤應在節點左側內部: x=%v node.x=%v", ri.X, lab.X)
	}
	if ro.X+ro.W > lab.X+wl-8 || ro.X < ri.X+ri.W {
		t.Errorf("輸出標籤應在節點右側內部: %+v node=[%v,%v]", ro, lab.X, lab.X+wl)
	}
	if abs32(cy(ri)-y0) > 4 || abs32(cy(ro)-y0) > 4 || abs32(cy(r2)-y1) > 4 {
		t.Errorf("標籤應與其埠同列: in/out0 y=%v/%v(埠 %v)，out1 y=%v(埠 %v)", cy(ri), cy(ro), y0, cy(r2), y1)
	}
	// 從第二個標籤埠拖到 c 的輸入埠：埠元素位置與 portPos 一致，連線成立
	ox, oy := h.outPort("l")
	_ = ox
	_ = oy
	px, py := h.ed.GraphToScreen(lab.X+wl, y1)
	ix, iy := h.inPort("c")
	h.drag(px, py, ix, iy)
	if len(h.g.Edges) != 1 || h.g.Edges[0].From != (PortRef{"l", "out2"}) {
		t.Errorf("應從 out2 連到 c: %+v", h.g.Edges)
	}
	// 邊端點使用列中央
	ax, ay, _, _, ok := h.ed.edgeEnds(h.g.Edges[0])
	if !ok || !near(ax, lab.X+wl) || !near(ay, y1) {
		t.Errorf("邊起點 (%v,%v) 應為 (%v,%v)", ax, ay, lab.X+wl, y1)
	}
	// 固定尺寸 + 標籤：埠仍為列式
	fx := mkNode("f", 40, 360)
	fx.Inputs = []Port{{ID: "in", Label: "x"}}
	h.g.AddNode(fx)
	h.tt.Frame()
	if _, fy := h.ed.portPos(fx, false, 0); !near(fy, fx.Y+h.ed.HeaderHeight+11) {
		t.Errorf("固定尺寸節點的列式埠 y=%v", fy)
	}
	// 縮放下標籤與埠仍同列（標籤隨節點縮放）
	h.vp.Zoom = 1.7
	h.tt.Frame()
	ri, _ = h.tt.Find("input")
	_, sy := h.ed.GraphToScreen(0, y0)
	if abs32(cy(ri)-sy) > 6 {
		t.Errorf("zoom 1.7：標籤 y=%v 應接近埠 y=%v", cy(ri), sy)
	}
}

func abs32(f float32) float32 {
	if f < 0 {
		return -f
	}
	return f
}

// 標籤/箭頭與 Change、History：編輯可 undo/redo；刪除還原、改接、新連線都保留欄位。
func TestLabelArrowChangeHistory(t *testing.T) {
	h := newHarness(t)
	h.ed.History = &History{}
	ed := h.g.Edges[0]
	if !h.ed.SetEdgeLabel(ed.ID, "hello") || ed.Label != "hello" {
		t.Fatal("SetEdgeLabel")
	}
	if h.ed.SetEdgeLabel(ed.ID, "hello") {
		t.Error("沒有變化不應提交")
	}
	h.ed.SetEdgeArrow(ed.ID, ArrowEnd)
	if len(h.chg) != 2 || h.chg[0].Kind != ChangeEditEdge {
		t.Fatalf("應提交 2 筆 ChangeEditEdge: %+v", h.chg)
	}
	h.ed.Undo()
	if ed.Arrow != ArrowNone || ed.Label != "hello" {
		t.Errorf("undo 箭頭: %+v", *ed)
	}
	h.ed.Undo()
	if ed.Label != "" {
		t.Errorf("undo 標籤: %+v", *ed)
	}
	h.ed.Redo()
	h.ed.Redo()
	if ed.Label != "hello" || ed.Arrow != ArrowEnd {
		t.Errorf("redo: %+v", *ed)
	}
	// 刪除邊 → undo 還原後標籤/箭頭仍在
	h.ed.SelectEdge(ed.ID)
	h.ed.DeleteSelection()
	h.ed.Undo()
	if r := h.g.Edge(ed.ID); r == nil || r.Label != "hello" || r.Arrow != ArrowEnd {
		t.Errorf("刪除後 undo 應保留標籤/箭頭: %+v", r)
	}
	// 改接保留標籤/箭頭（且 Change.Edge 也帶著）
	h.tt.Frame()
	h.ed.SelectEdge(ed.ID)
	h.tt.Frame()
	bx, by := h.inPort("b")
	cx, cy := h.inPort("c")
	h.drag(bx, by, cx, cy)
	r := h.g.Edge(ed.ID)
	if r == nil || r.To.Node != "c" || r.Label != "hello" || r.Arrow != ArrowEnd {
		t.Fatalf("改接應保留欄位: %+v", r)
	}
	if last := h.chg[len(h.chg)-1]; last.Kind != ChangeReconnect || last.Edge.Label != "hello" {
		t.Errorf("Change.Edge 應帶標籤: %+v", last)
	}
	// InitEdge：新連線的預設
	h.ed.InitEdge = func(e *Edge) { e.Label, e.Arrow = "new", ArrowEnd }
	ox, oy := h.outPort("b")
	ix, iy := h.inPort("a")
	h.drag(ox, oy, ix, iy)
	if n := len(h.g.Edges); n != 2 || h.g.Edges[1].Label != "new" || h.g.Edges[1].Arrow != ArrowEnd {
		t.Errorf("InitEdge: %+v", h.g.Edges)
	}
	// ChangeEditEdge 純資料往返
	g := &Graph{}
	g.AddNode(mkNode("a", 0, 0))
	g.AddNode(mkNode("b", 0, 0))
	g.AddEdge(&Edge{From: PortRef{"a", "out"}, To: PortRef{"b", "in"}})
	c := Change{Kind: ChangeEditEdge, Edge: Edge{ID: "e1", From: g.Edges[0].From, To: g.Edges[0].To, Label: "x", Arrow: ArrowBoth}, Old: *g.Edges[0]}
	g.Apply(c)
	if g.Edges[0].Label != "x" || g.Edges[0].Arrow != ArrowBoth {
		t.Error("apply")
	}
	g.Apply(c.Inverse())
	if g.Edges[0].Label != "" || g.Edges[0].Arrow != ArrowNone {
		t.Error("inverse")
	}
}
