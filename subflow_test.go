package mygoflow

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func mkGroup(id ID, x, y, w, h float32) *Node {
	return &Node{ID: id, Title: string(id), X: x, Y: y, W: w, H: h, Data: &nd{}}
}

func child(id, parent ID, x, y float32) *Node {
	n := mkNode(id, x, y)
	n.W, n.H, n.ParentID = 140, 110, parent
	return n
}

// subHarness：群組 g(100,100 600x400)，子節點 k1(20,50)、k2(300,200)。Graph.Nodes 刻意把子節點排在父節點之前。
func subHarness(t *testing.T, zoom float32) *harness {
	h := newHarness(t, child("k1", "g", 20, 50), child("k2", "g", 300, 200), mkGroup("g", 100, 100, 600, 400))
	h.g.Edges = nil // newHarness 對三個節點預設加一條邊
	h.ed.History = &History{}
	h.vp.Zoom, h.vp.PanX, h.vp.PanY = zoom, 20, 10
	h.tt.Frame()
	h.tt.Frame()
	return h
}

// hdr 回傳節點標題列內一點的視窗座標（絕對位置）。
func (h *harness) hdr(id ID) (float32, float32) {
	x, y := h.g.NodePosition(h.g.Node(id))
	return h.ed.GraphToScreen(x+60, y+10)
}

func (h *harness) dragBy(id ID, dx, dy float32) {
	x, y := h.hdr(id)
	h.drag(x, y, x+dx*h.vp.Zoom, y+dy*h.vp.Zoom)
}

func (h *harness) wantPos(id ID, x, y float32) {
	h.t.Helper()
	n := h.g.Node(id)
	if !near2(n.X, x) || !near2(n.Y, y) {
		h.t.Errorf("%s = (%v,%v)，應為 (%v,%v)", id, n.X, n.Y, x, y)
	}
}

func near2(a, b float32) bool { return a-b < 0.01 && b-a < 0.01 }

func TestSubflowNodePosition(t *testing.T) {
	g := &Graph{}
	a := &Node{ID: "a", X: 10, Y: 20}
	b := &Node{ID: "b", X: 1, Y: 2, ParentID: "a"}
	c := &Node{ID: "c", X: 100, Y: 200, ParentID: "b"}
	lost := &Node{ID: "l", X: 5, Y: 6, ParentID: "nope"}
	for _, n := range []*Node{c, b, a, lost} {
		g.AddNode(n)
	}
	if x, y := g.NodePosition(c); x != 111 || y != 222 {
		t.Errorf("巢狀: %v,%v", x, y)
	}
	if x, y := g.NodePosition(lost); x != 5 || y != 6 {
		t.Errorf("父節點不存在視為根: %v,%v", x, y)
	}
	a.ParentID = "b" // a <-> b 循環
	if x, y := g.NodePosition(a); x != 10 || y != 20 {
		t.Errorf("循環上的節點視為根: %v,%v", x, y)
	}
	if x, y := g.NodePosition(c); x != 101 || y != 202 {
		t.Errorf("掛在循環底下: %v,%v", x, y)
	}
}

// 循環／自指／懸空的 ParentID 不可讓畫面卡住。
func TestSubflowCycleDoesNotHang(t *testing.T) {
	a, b, c, d := child("a", "b", 40, 40), child("b", "a", 300, 40), child("c", "c", 40, 300), child("d", "zz", 300, 300)
	h := newHarness(t, a, b, c, d)
	h.ed.Minimap, h.ed.ElevateNodesOnSelect = true, true
	h.ed.SelectNode("a")
	h.tt.Frame()
	h.ed.FitView(20)
	h.tt.Frame()
	if h.ed.BuiltNodes() != 4 {
		t.Fatalf("built = %d", h.ed.BuiltNodes())
	}
	h.dragBy("c", 10, 10)
	h.wantPos("c", 50, 310)
}

func TestSubflowRenderAbsoluteAndBounds(t *testing.T) {
	h := subHarness(t, 1)
	if h.ed.BuiltNodes() != 3 {
		t.Fatalf("built = %d", h.ed.BuiltNodes())
	}
	x, y, w, hh, _ := h.ed.NodesBounds([]ID{"k2"})
	if x != 400 || y != 300 || w != 140 || hh != 110 {
		t.Errorf("bounds: %v %v %v %v", x, y, w, hh)
	}
	r, ok := h.tt.Find("Run k2")
	ox, _ := h.ed.GraphToScreen(400, 300)
	if !ok || r.X < ox || r.X > ox+140 {
		t.Errorf("子節點應畫在絕對位置: %+v vs %v", r, ox)
	}
	// 父節點在下：群組排在子節點之前，即使 Graph.Nodes 順序相反、且選取了群組
	for _, elevate := range []bool{false, true} {
		h.ed.ElevateNodesOnSelect = elevate
		h.ed.SelectNode("g")
		if o := h.ed.drawOrder(); o[0].ID != "g" {
			t.Errorf("elevate=%v 順序: %v %v %v", elevate, o[0].ID, o[1].ID, o[2].ID)
		}
	}
}

// 按子節點命中子節點（非父節點）；拖曳父節點時子節點跟著走且只記父節點。
func TestSubflowDragAndUndo(t *testing.T) {
	for _, z := range []float32{1, 0.6, 1.4} {
		h := subHarness(t, z)
		h.dragBy("k1", 30, 20)
		h.wantPos("k1", 50, 70)
		h.wantPos("g", 100, 100)
		if s := h.nodeSel(); len(s) != 1 || s[0] != "k1" {
			t.Errorf("z=%v 應命中子節點: %v", z, s)
		}
		if m := h.chg[len(h.chg)-1].Moves; len(m) != 1 || m[0].From != [2]float32{20, 50} {
			t.Errorf("Move 應存相對座標: %+v", m)
		}
		h.dragBy("g", 50, 10)
		h.wantPos("g", 150, 110)
		h.wantPos("k1", 50, 70)
		h.ed.Undo()
		h.ed.Undo()
		h.wantPos("g", 100, 100)
		h.wantPos("k1", 20, 50)
		h.ed.Redo()
		h.wantPos("k1", 50, 70)
	}
}

// 父與子同時選取時拖曳（不論拖哪一個），子節點不可移動兩次。
func TestSubflowGroupDragNoDoubleMove(t *testing.T) {
	for _, primary := range []ID{"g", "k1"} {
		h := subHarness(t, 0.8)
		h.ed.SelectNodes("g", "k1", "k2")
		h.tt.Frame()
		h.dragBy(primary, 40, 30)
		h.wantPos("g", 140, 130)
		h.wantPos("k1", 20, 50)
		h.wantPos("k2", 300, 200)
		if m := h.chg[len(h.chg)-1].Moves; len(m) != 1 || m[0].ID != "g" {
			t.Errorf("%s: moves = %+v", primary, m)
		}
	}
}

func TestSubflowExtentParentAndSnap(t *testing.T) {
	h := subHarness(t, 0.75)
	h.g.Node("k1").Extent = ExtentParent
	h.g.Node("k2").Extent = ExtentParent
	h.dragBy("k1", -500, -500)
	h.wantPos("k1", 0, 0)
	h.dragBy("k1", 900, 900)
	h.wantPos("k1", 460, 290)
	// 群組拖曳也要各自限制
	h.ed.SelectNodes("k1", "k2")
	h.tt.Frame()
	h.dragBy("k2", -200, -100)
	h.wantPos("k2", 100, 100)
	h.wantPos("k1", 260, 190)
	h.dragBy("k2", -300, -300)
	h.wantPos("k2", 0, 0)
	h.wantPos("k1", 0, 0)
	// SnapGrid 對齊相對座標
	h.ed.ClearSelection()
	h.ed.SnapGrid = 50
	h.tt.Frame()
	h.g.Node("k2").X = 10
	h.tt.Frame()
	h.dragBy("k2", 100, 100)
	h.wantPos("k2", 100, 100)
}

func TestSubflowDeleteParentAndUndo(t *testing.T) {
	h := subHarness(t, 1)
	gg := child("k3", "k1", 5, 5)
	h.g.AddNode(gg)
	h.g.AddNode(mkNode("r", 750, 100))
	h.g.AddEdge(&Edge{From: PortRef{"k1", "out"}, To: PortRef{"k2", "in"}})
	h.g.AddEdge(&Edge{From: PortRef{"k3", "out"}, To: PortRef{"r", "in"}})
	order := func() (s string) {
		for _, n := range h.g.Nodes {
			s += string(n.ID) + ","
		}
		for _, e := range h.g.Edges {
			s += string(e.ID) + ","
		}
		return
	}
	before := order()
	h.ed.SelectNode("g")
	h.ed.DeleteSelection()
	if got := order(); got != "r," {
		t.Fatalf("刪除後: %s", got)
	}
	if h.count("nodeRemoved") != 4 || len(h.chg) != 1 {
		t.Errorf("events=%v chg=%d", h.events, len(h.chg))
	}
	h.ed.Undo()
	if got := order(); got != before {
		t.Errorf("undo: %s != %s", got, before)
	}
	h.ed.Redo()
	if got := order(); got != "r," {
		t.Errorf("redo: %s", got)
	}
}

func TestSubflowSetParent(t *testing.T) {
	h := subHarness(t, 1)
	h.g.AddNode(mkNode("r", 750, 100))
	if h.ed.SetParent("g", "k1") || h.ed.SetParent("g", "g") || h.ed.SetParent("r", "nope") || h.ed.SetParent("k1", "g") {
		t.Fatal("應拒絕循環／自指／不存在／沒變")
	}
	if !h.ed.SetParent("r", "g") {
		t.Fatal("SetParent")
	}
	h.wantPos("r", 650, 0)
	h.ed.Undo()
	h.wantPos("r", 750, 100)
	if h.g.Node("r").ParentID != "" {
		t.Error("undo 應還原父節點")
	}
	h.ed.Redo()
	h.wantPos("r", 650, 0)
	if !h.ed.SetParent("r", "") {
		t.Fatal("脫離父節點")
	}
	h.wantPos("r", 750, 100)
}

// 群組裡子節點之間的邊：畫得出來（透過半透明群組底色）、點得到；點群組空白處仍選到群組。
func TestSubflowEdgeInsideGroupVisibleAndClickable(t *testing.T) {
	h := subHarness(t, 1)
	h.ed.DisableGrid = true
	h.ed.Style.Edge = ui.RGB(255, 0, 0)
	h.ed.EdgeType = EdgeStraight
	h.g.AddEdge(&Edge{ID: "e", From: PortRef{"k1", "out"}, To: PortRef{"k2", "in"}})
	h.tt.Frame()
	x, y := h.edgeMid(h.g.Edge("e"))
	if c := rgbAt(h.tt.Image(), int(x), int(y)); c.R < 120 || c.G > 90 {
		t.Errorf("群組內的邊看不見: %+v", c)
	}
	h.tt.ClickAt(x, y)
	if s := h.ed.Selection(); len(s.Edges) != 1 || len(s.Nodes) != 0 {
		t.Errorf("應選到邊: %+v", s)
	}
	bx, by := h.ed.GraphToScreen(150, 450)
	h.tt.ClickAt(bx, by)
	if s := h.ed.Selection(); len(s.Nodes) != 1 || s.Nodes[0] != "g" {
		t.Errorf("群組空白處應選到群組: %+v", s)
	}
}

// 框選、minimap、FitView 使用絕對座標；父節點在視口外時子節點仍照自己的位置裁剪。
func TestSubflowBoxSelectAndCull(t *testing.T) {
	h := subHarness(t, 1)
	x0, y0 := h.ed.GraphToScreen(380, 290)
	h.tt.HoldModifiers(ui.Shift)
	h.ed.handleCanvas(ui.InputEvent{Kind: ui.InputPointerDown, Mods: ui.Shift, X: 750, Y: 360})
	h.ed.handleCanvas(ui.InputEvent{Kind: ui.InputPointerMove, X: x0 + 40, Y: y0 + 30})
	h.ed.handleCanvas(ui.InputEvent{Kind: ui.InputPointerUp, X: x0, Y: y0})
	h.tt.HoldModifiers(0)
	if s := h.ed.Selection(); !s.HasNode("k2") || s.HasNode("k1") {
		t.Errorf("框選: %+v", s)
	}
	h.g.Node("k2").X = 3000
	h.tt.Frame()
	if h.ed.BuiltNodes() != 2 {
		t.Errorf("裁剪: built=%d", h.ed.BuiltNodes())
	}
	h.ed.Minimap = true
	h.ed.FitView(10)
	h.tt.Frame()
	sx, _ := h.ed.GraphToScreen(3100+140, 0)
	if w, _ := h.ed.CanvasSize(); sx > w {
		t.Errorf("FitView 應含子節點: %v > %v", sx, w)
	}
}

// 群組標題列下方剛好有邊時，按標題列仍是選取並拖曳群組。
func TestSubflowDragGroupHeaderOverEdge(t *testing.T) {
	g := mkGroup("g", 300, 100, 200, 300)
	h := newHarness(t, mkNode("l", 0, 21), mkNode("r", 600, 21), g, child("k", "g", 20, 100))
	h.ed.EdgeType = EdgeStraight
	h.g.AddEdge(&Edge{From: PortRef{"l", "out"}, To: PortRef{"r", "in"}})
	h.tt.Frame()
	h.tt.Frame()
	if h.ed.hitEdge(360, 110) == nil {
		t.Fatal("前提：邊應穿過群組標題列")
	}
	h.drag(360, 110, 390, 130)
	h.wantPos("g", 330, 120)
	if s := h.nodeSel(); len(s) != 1 || s[0] != "g" {
		t.Errorf("sel = %v", s)
	}
}
