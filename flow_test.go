package mygoflow

import (
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

type nd struct {
	clicks int
	text   string
	extra  bool // 顯示額外內容（用來測自動尺寸）
}

type harness struct {
	t      *testing.T
	g      *Graph
	vp     *Viewport
	ed     *Editor
	tt     *ui.Tester
	events []string
	chg    []Change
}

func (h *harness) logf(f string, a ...any) { h.events = append(h.events, fmt.Sprintf(f, a...)) }
func (h *harness) count(prefix string) (n int) {
	for _, e := range h.events {
		if len(e) >= len(prefix) && e[:len(prefix)] == prefix {
			n++
		}
	}
	return
}

// mkNode 固定尺寸 200x150；mkAuto 兩軸都自動。
func mkNode(id ID, x, y float32) *Node {
	return &Node{ID: id, Title: string(id), X: x, Y: y, W: 200, H: 150,
		Inputs: []Port{{ID: "in"}}, Outputs: []Port{{ID: "out"}}, Data: &nd{}}
}

func mkAuto(id ID, x, y float32) *Node {
	n := mkNode(id, x, y)
	n.W, n.H = 0, 0
	return n
}

func content(c *ui.Context, n *Node) {
	d := n.Data.(*nd)
	if ui.Button(c, "Run "+string(n.ID)).Clicked() {
		d.clicks++
	}
	ui.Textf(c, "%s clicks=%d", n.ID, d.clicks).TextColor(ui.RGB(225, 228, 235))
	if d.extra {
		ui.Text(c, "extra line").TextColor(ui.RGB(225, 228, 235))
		ui.Text(c, "extra line 2").TextColor(ui.RGB(225, 228, 235))
	}
	ui.TextInput(c, &d.text).Placeholder("type " + string(n.ID))
}

// newHarness：預設 A(40,60) → B(360,120)，另有未連線的 C(360,340)，皆固定尺寸。
func newHarness(t *testing.T, nodes ...*Node) *harness {
	g := &Graph{}
	if len(nodes) == 0 {
		nodes = []*Node{mkNode("a", 40, 60), mkNode("b", 360, 120), mkNode("c", 360, 340)}
	}
	for _, n := range nodes {
		g.AddNode(n)
	}
	if len(nodes) == 3 {
		g.AddEdge(&Edge{From: PortRef{"a", "out"}, To: PortRef{"b", "in"}})
	}
	vp := &Viewport{}
	h := &harness{t: t, g: g, vp: vp}
	h.ed = NewEditor(g, vp)
	h.ed.Content = content
	h.ed.OnNodeMoved = func(n *Node) { h.logf("moved %s", n.ID) }
	h.ed.OnConnect = func(e *Edge) { h.logf("connect %s->%s", e.From.Node, e.To.Node) }
	h.ed.OnEdgeRemoved = func(e *Edge) { h.logf("edgeRemoved %s", e.ID) }
	h.ed.OnEdgeReconnected = func(e *Edge, old Edge) { h.logf("reconnect %s %s->%s", e.ID, old.To.Node, e.To.Node) }
	h.ed.OnNodeRemoved = func(n *Node) { h.logf("nodeRemoved %s", n.ID) }
	h.ed.OnSelectionChange = func(s Selection) { h.logf("select %v/%v", s.Nodes, s.Edges) }
	h.ed.OnViewportChange = func(Viewport) { h.logf("viewport") }
	h.ed.OnChange = func(c Change) { h.chg = append(h.chg, c) }
	h.tt = ui.NewTester(h.ed.View, 960, 600)
	return h
}

func near(a, b float32) bool { return math.Abs(float64(a-b)) < 1e-3 }

func (h *harness) nodeSel() []ID { return h.ed.Selection().Nodes }

// 螢幕上節點標題列內的一點 / 埠中心（以有效尺寸計）。
func (h *harness) header(id ID) (float32, float32) {
	n := h.g.Node(id)
	return h.ed.GraphToScreen(n.X+80, n.Y+10)
}

func (h *harness) port(id ID, out bool) (float32, float32) {
	n := h.g.Node(id)
	x, y := h.ed.portPos(n, out, 0)
	return h.ed.GraphToScreen(x, y)
}
func (h *harness) outPort(id ID) (float32, float32) { return h.port(id, true) }
func (h *harness) inPort(id ID) (float32, float32)  { return h.port(id, false) }

func (h *harness) edgeMid(ed *Edge) (float32, float32) {
	ax, ay, bx, by, _ := h.ed.edgeEnds(ed)
	return h.ed.GraphToScreen((ax+bx)/2, (ay+by)/2)
}

func (h *harness) drag(x0, y0, x1, y1 float32) {
	h.tt.Press(x0, y0)
	h.tt.Move((x0+x1)/2, (y0+y1)/2)
	h.tt.Move(x1, y1)
	h.tt.Release(x1, y1)
	h.tt.Frame()
}

// ======== Phase 1（沿用並適配） ========

func TestPan(t *testing.T) {
	h := newHarness(t)
	h.tt.Press(600, 500)
	h.tt.Move(650, 530)
	h.tt.Release(650, 530)
	if h.vp.PanX != 50 || h.vp.PanY != 30 {
		t.Errorf("drag pan: %+v", *h.vp)
	}
	h.tt.Scroll(600, 500, 10, 20)
	if h.vp.PanX != 40 || h.vp.PanY != 10 {
		t.Errorf("scroll pan: %+v", *h.vp)
	}
	if h.count("viewport") == 0 {
		t.Error("OnViewportChange 未觸發")
	}
	if r, ok := h.tt.Find("Run a"); !ok || r.X < 40 {
		t.Errorf("Find after pan: %+v ok=%v", r, ok)
	}
}

func TestZoomAnchoredAndClamp(t *testing.T) {
	h := newHarness(t)
	gx0, gy0 := h.ed.ScreenToGraph(400, 300)
	h.tt.Pinch(400, 300, 2)
	gx1, gy1 := h.ed.ScreenToGraph(400, 300)
	if h.vp.Zoom != 2 || !near(gx0, gx1) || !near(gy0, gy1) {
		t.Errorf("pinch: zoom=%v anchor (%v,%v)->(%v,%v)", h.vp.Zoom, gx0, gy0, gx1, gy1)
	}
	z := h.vp.Zoom
	gx0, gy0 = h.ed.ScreenToGraph(123, 77)
	h.ed.handleCanvas(ui.InputEvent{Kind: ui.InputScroll, Mods: ui.Ctrl, X: 123, Y: 77, DY: 50})
	gx1, gy1 = h.ed.ScreenToGraph(123, 77)
	if h.vp.Zoom >= z || !near(gx0, gx1) || !near(gy0, gy1) {
		t.Errorf("ctrl+wheel out: zoom %v->%v", z, h.vp.Zoom)
	}
	py := h.vp.PanY
	h.tt.Wheel(400, 300, 0, 40)
	if h.vp.PanY >= py {
		t.Errorf("plain wheel should pan: %v -> %v", py, h.vp.PanY)
	}
	for i := 0; i < 20; i++ {
		h.tt.Pinch(400, 300, 2)
	}
	if h.vp.Zoom != h.ed.MaxZoom {
		t.Errorf("max clamp: %v", h.vp.Zoom)
	}
	for i := 0; i < 20; i++ {
		h.tt.Pinch(400, 300, 0.5)
	}
	if h.vp.Zoom != h.ed.MinZoom {
		t.Errorf("min clamp: %v", h.vp.Zoom)
	}
}

// A5：Tester 是否能帶 Mods 的 Ctrl+滾輪？HoldModifiers 後 Wheel 仍會被事件自帶的 Mods(=0) 覆蓋。
// 這個測試「記錄」現況而不是斷言：若未來 mygo 修正，Logf 會顯示縮放發生，可改成真實路徑測試。
func TestCtrlWheelThroughTesterIsNotPossible(t *testing.T) {
	h := newHarness(t)
	z := h.vp.Zoom
	h.tt.HoldModifiers(ui.Ctrl)
	h.tt.Wheel(400, 300, 0, -80)
	h.tt.HoldModifiers(0)
	t.Logf("HoldModifiers(Ctrl)+Wheel：zoom %v -> %v（未變 = Tester 無法注入 Ctrl+滾輪；PanY=%v）", z, h.vp.Zoom, h.vp.PanY)
	// 事件層級：同樣事件帶 Mods 直接餵 handler 則縮放成立（TestZoomAnchoredAndClamp 已驗證錨點）。
	h.ed.handleCanvas(ui.InputEvent{Kind: ui.InputScroll, Mods: ui.Ctrl, X: 400, Y: 300, DY: -80})
	if h.vp.Zoom <= z {
		t.Error("事件層級的 Ctrl+滾輪應放大")
	}
}

func TestScrollZoomOverNodes(t *testing.T) {
	h := newHarness(t)
	hx, hy := h.header("a")
	h.tt.Pinch(hx, hy, 1.5)
	if !near(h.vp.Zoom, 1.5) {
		t.Errorf("pinch over header: zoom=%v", h.vp.Zoom)
	}
	// 節點本體（Button 上）pinch：節點 box 的 handler 也要轉交
	r, _ := h.tt.Find("Run b")
	h.tt.Pinch(r.X+5, r.Y+5, 1.2)
	if !near(h.vp.Zoom, 1.8) {
		t.Errorf("pinch over node body: zoom=%v", h.vp.Zoom)
	}
	r, _ = h.tt.Find("Run b")
	px := h.vp.PanY
	h.tt.Scroll(r.X+5, r.Y+5, 0, 10)
	if h.vp.PanY >= px {
		t.Errorf("scroll over node body should pan")
	}
	hx, hy = h.header("b")
	px = h.vp.PanY
	h.tt.Scroll(hx, hy, 0, 10)
	if h.vp.PanY >= px {
		t.Errorf("scroll over header should pan")
	}
}

func TestNodeDragZoomed(t *testing.T) {
	h := newHarness(t)
	h.vp.Zoom, h.vp.PanX, h.vp.PanY = 2, 30, 20
	h.tt.Frame()
	n := h.g.Node("a")
	x0, y0 := n.X, n.Y
	hx, hy := h.header("a")
	h.tt.Press(hx, hy)
	h.tt.Move(hx+40, hy+20)
	h.tt.Move(hx+80, hy+40)
	h.tt.Release(hx+80, hy+40)
	if !near(n.X-x0, 40) || !near(n.Y-y0, 20) {
		t.Errorf("zoom=2 下螢幕 (80,40) 應為圖 (40,20)，實際 (%v,%v)", n.X-x0, n.Y-y0)
	}
	if h.count("moved a") == 0 {
		t.Error("OnNodeMoved 未觸發")
	}
	if len(h.chg) != 1 || h.chg[0].Kind != ChangeMove || len(h.chg[0].Moves) != 1 {
		t.Errorf("拖曳結束應提交一筆 ChangeMove：%+v", h.chg)
	}
	if h.vp.PanX != 30 {
		t.Error("拖節點不應 pan")
	}
}

func TestConnect(t *testing.T) {
	h := newHarness(t)
	h.vp.Zoom = 0.8
	h.tt.Frame()
	ox, oy := h.outPort("a")
	h.tt.Press(ox, oy)
	h.tt.Move(ox+40, oy+80)
	if !h.ed.conn.on {
		t.Fatal("拖曳中應處於連線預覽")
	}
	wx, wy := h.ed.ScreenToGraph(ox+40, oy+80)
	if !near(h.ed.conn.x, wx) || !near(h.ed.conn.y, wy) {
		t.Errorf("預覽終點 (%v,%v) 應為 (%v,%v)", h.ed.conn.x, h.ed.conn.y, wx, wy)
	}
	ix, iy := h.inPort("c")
	h.tt.Move(ix+3, iy+2)
	h.tt.Release(ix+3, iy+2)
	if len(h.g.Edges) != 2 || h.g.Edges[1].To != (PortRef{"c", "in"}) || h.count("connect a->c") != 1 {
		t.Errorf("edges=%v events=%v", len(h.g.Edges), h.events)
	}
	if h.ed.conn.on {
		t.Error("放開後應結束連線")
	}
	if h.g.Edges[1].ID == "" || h.g.Edges[1].ID == h.g.Edges[0].ID {
		t.Error("自動 ID 應唯一")
	}
	if len(h.chg) != 1 || h.chg[0].Kind != ChangeAddEdge {
		t.Errorf("應提交 ChangeAddEdge: %+v", h.chg)
	}
	h.drag(ox, oy, ix, iy) // 重複
	if len(h.g.Edges) != 2 {
		t.Error("重複邊不應建立")
	}
	ax, ay := h.inPort("a") // 自連
	h.tt.Press(ox, oy)
	h.tt.Release(ax, ay)
	if len(h.g.Edges) != 2 {
		t.Error("自連不應建立")
	}
	h.tt.Press(ox, oy) // 空白處
	h.tt.Release(ox+30, oy+200)
	if len(h.g.Edges) != 2 {
		t.Error("空白放開不應建立")
	}
	h.ed.CanConnect = func(from, to PortRef) bool { return false }
	bx, by := h.outPort("b")
	h.tt.Press(bx, by)
	h.tt.Release(ix, iy)
	if len(h.g.Edges) != 2 {
		t.Error("CanConnect=false 應拒絕")
	}
}

func TestEdgeSelectAndTolerance(t *testing.T) {
	h := newHarness(t)
	ax, ay, bx, by, _ := h.ed.edgeEnds(h.g.Edges[0])
	mx, my := (ax+bx)/2, (ay+by)/2
	sx, sy := h.ed.GraphToScreen(mx, my)
	h.tt.ClickAt(sx, sy+3)
	if !h.ed.Selection().HasEdge(h.g.Edges[0].ID) || h.count("select") == 0 {
		t.Fatalf("click on edge: sel=%+v events=%v", h.ed.Selection(), h.events)
	}
	h.tt.ClickAt(sx, sy+60)
	if !h.ed.Selection().Empty() {
		t.Errorf("click empty should clear: %+v", h.ed.Selection())
	}
	for _, z := range []float32{0.5, 1, 2} {
		h.vp.Zoom, h.vp.PanX, h.vp.PanY = z, 0, 0
		h.tt.Frame()
		sx, sy = h.ed.GraphToScreen(mx, my)
		h.ed.ClearSelection()
		h.tt.ClickAt(sx, sy+8)
		hit8 := !h.ed.Selection().Empty()
		h.ed.ClearSelection()
		h.tt.ClickAt(sx, sy+16)
		hit16 := !h.ed.Selection().Empty()
		if !hit8 || hit16 {
			t.Errorf("zoom %v: hit(8px)=%v hit(16px)=%v，期望 true/false", z, hit8, hit16)
		}
	}
}

func TestDeleteKey(t *testing.T) {
	h := newHarness(t)
	sx, sy := h.edgeMid(h.g.Edges[0])
	h.tt.ClickAt(sx, sy)
	h.tt.Key(0, ui.KeyDelete)
	if len(h.g.Edges) != 0 || h.count("edgeRemoved") != 1 {
		t.Fatalf("Delete 應移除選取的邊: edges=%d events=%v", len(h.g.Edges), h.events)
	}
	if !h.ed.Selection().Empty() {
		t.Error("刪除後應清除選取")
	}
	h.g.AddEdge(&Edge{From: PortRef{"a", "out"}, To: PortRef{"b", "in"}})
	hx, hy := h.header("b")
	h.tt.Press(hx, hy)
	h.tt.Release(hx, hy)
	h.tt.Frame()
	if n := h.nodeSel(); len(n) != 1 || n[0] != "b" {
		t.Fatalf("標題列點擊應選取節點: %+v", h.ed.Selection())
	}
	h.tt.Key(0, ui.KeyDelete)
	if h.g.Node("b") != nil || len(h.g.Edges) != 0 || h.count("nodeRemoved b") != 1 {
		t.Errorf("Delete 應移除節點與其邊: nodes=%d edges=%d events=%v", len(h.g.Nodes), len(h.g.Edges), h.events)
	}
}

func TestWidgetsAfterTransform(t *testing.T) {
	h := newHarness(t)
	h.tt.Pinch(60, 80, 1.5)
	h.tt.Scroll(60, 80, -20, -10)
	r, ok := h.tt.Find("Run a")
	if !ok || r.W < 30 {
		t.Fatalf("Find: %+v %v", r, ok)
	}
	h.tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
	if err := h.tt.Click("Run a"); err != nil {
		t.Fatal(err)
	}
	if got := h.g.Node("a").Data.(*nd).clicks; got != 2 {
		t.Errorf("Button click after zoom+pan: %d", got)
	}
	if h.g.Node("b").Data.(*nd).clicks != 0 {
		t.Error("click 誤中其他節點")
	}
	rc, _ := h.tt.Find("a clicks=2")
	h.tt.ClickAt(rc.X+20, rc.Y+rc.H+(8+12)*h.vp.Zoom)
	h.tt.Type("Hi")
	h.tt.Compose("ㄋㄧ", 1)
	h.tt.Compose("", 0)
	h.tt.Type("你")
	if got := h.g.Node("a").Data.(*nd).text; got != "Hi你" {
		t.Errorf("text=%q", got)
	}
}

func TestCulling(t *testing.T) {
	var nodes []*Node
	for i := 0; i < 400; i++ {
		nodes = append(nodes, mkNode(ID(fmt.Sprintf("n%d", i)), float32(i%20)*260, float32(i/20)*200))
	}
	h := newHarness(t, nodes...)
	h.tt.Frame()
	if b := h.ed.BuiltNodes(); b == 0 || b >= 40 {
		t.Errorf("裁剪後應只 build 少數節點，實際 %d / 400", b)
	}
	h.tt.Scroll(500, 300, 2000, 1500)
	h.tt.Frame()
	if b := h.ed.BuiltNodes(); b == 0 || b >= 40 {
		t.Errorf("pan 後 built=%d", b)
	}
	if _, ok := h.tt.Find("Run n0"); ok {
		t.Error("n0 已離開視口，不應被 build")
	}
	h.ed.DisableCull = true
	h.tt.Frame()
	if h.ed.BuiltNodes() != 400 {
		t.Errorf("DisableCull 應 build 全部 400，實際 %d", h.ed.BuiltNodes())
	}
}

func TestCullingKeepsInputIdentity(t *testing.T) {
	var nodes []*Node
	for i := 0; i < 6; i++ {
		nodes = append(nodes, mkNode(ID(fmt.Sprintf("n%d", i)), float32(i)*250, 100))
	}
	h := newHarness(t, nodes...)
	h.tt.Frame()
	rc, ok := h.tt.Find("n3 clicks=0")
	if !ok {
		t.Fatal("n3 should be visible")
	}
	h.tt.ClickAt(rc.X+10, rc.Y+rc.H+20)
	h.tt.Type("ab")
	before := h.ed.BuiltNodes()
	h.tt.Scroll(500, 400, 700, 0)
	h.tt.Frame()
	if after := h.ed.BuiltNodes(); after >= before {
		t.Fatalf("expected fewer nodes after pan: %d -> %d", before, after)
	}
	h.tt.Type("cd")
	if got := h.g.Node("n3").Data.(*nd).text; got != "abcd" {
		t.Errorf("n3 text=%q（期望 abcd）", got)
	}
}

func TestFitView(t *testing.T) {
	h := newHarness(t)
	h.tt.Frame()
	h.ed.FitView(20)
	h.tt.Frame()
	for _, n := range h.g.Nodes {
		w, hh := h.ed.NodeSize(n)
		x0, y0 := h.ed.GraphToScreen(n.X, n.Y)
		x1, y1 := h.ed.GraphToScreen(n.X+w, n.Y+hh)
		if x0 < 19 || y0 < 19 || x1 > 941 || y1 > 581 {
			t.Errorf("node %s out of view: (%v,%v)-(%v,%v)", n.ID, x0, y0, x1, y1)
		}
	}
}

// ======== Part A：缺口修補 ========

// A1：點節點本體（非 widget 處）後，焦點留在節點，Delete 可刪；點 TextInput 則焦點屬於輸入框。
func TestBodyClickFocusAndDelete(t *testing.T) {
	h := newHarness(t)
	n := h.g.Node("c")
	bx, by := h.ed.GraphToScreen(n.X+n.W-3, n.Y+45) // 右側 padding 空白處（避開 y+75 的輸出埠）
	h.tt.ClickAt(bx, by)
	h.tt.Frame()
	if s := h.nodeSel(); len(s) != 1 || s[0] != "c" {
		t.Fatalf("點節點本體應選取: %+v", h.ed.Selection())
	}
	h.tt.Key(0, ui.KeyDelete)
	if h.g.Node("c") != nil {
		t.Fatal("點節點本體後按 Delete 應刪除節點（不需先點標題列）")
	}

	// 點 TextInput：焦點屬於輸入框。空字串按 Backspace 不可刪節點；輸入的字進輸入框。
	h = newHarness(t)
	rc, _ := h.tt.Find("a clicks=0")
	h.tt.ClickAt(rc.X+10, rc.Y+rc.H+20)
	h.tt.Frame()
	if len(h.nodeSel()) != 1 {
		t.Fatalf("點輸入框也算點到節點，應選取: %+v", h.ed.Selection())
	}
	h.tt.Key(0, ui.KeyBackspace) // 輸入框空的
	if h.g.Node("a") == nil {
		t.Fatal("空輸入框按 Backspace 不應刪節點")
	}
	h.tt.Type("x")
	h.tt.Key(0, ui.KeyBackspace)
	h.tt.Type("yz")
	if got := h.g.Node("a").Data.(*nd).text; got != "yz" {
		t.Errorf("輸入框應保有焦點: text=%q", got)
	}
}

// A2：自動尺寸。
func TestAutoSize(t *testing.T) {
	a, b := mkAuto("a", 40, 60), mkAuto("b", 400, 60)
	b.W = 300 // 只固定寬度
	h := newHarness(t, a, b)
	h.tt.Frame()
	h.tt.Frame()
	wa, ha := h.ed.NodeSize(a)
	wb, hb := h.ed.NodeSize(b)
	t.Logf("auto a=%.1fx%.1f，b(W=300)=%.1fx%.1f，Default=%vx%v", wa, ha, wb, hb, h.ed.DefaultWidth, h.ed.DefaultHeight)
	m, ok := h.ed.meas["a"]
	if !ok || m[0] <= 0 || m[1] <= 0 {
		t.Fatalf("應已量測: %+v", h.ed.meas)
	}
	if ha < 80 || ha > 250 || wa < h.ed.MinNodeWidth {
		t.Errorf("自動尺寸不合理: %vx%v", wa, ha)
	}
	if wb != 300 || hb <= 0 {
		t.Errorf("固定寬度覆寫失敗: %vx%v", wb, hb)
	}
	ox, oy := h.ed.portPos(a, true, 0)
	wantY := a.Y + h.ed.HeaderHeight + (ha-h.ed.HeaderHeight)/2 // 預設埠均分「標題列以下」的高度
	if !near(ox, a.X+wa) || !near(oy, wantY) {
		t.Errorf("輸出埠位置 (%v,%v) 應為 (%v,%v)", ox, oy, a.X+wa, wantY)
	}
	h.vp.Zoom = 2
	h.tt.Frame()
	h.tt.Frame()
	if w2, h2 := h.ed.NodeSize(a); !near(w2, wa) || !near(h2, ha) {
		t.Errorf("zoom=2 下量測值應不變: %vx%v vs %vx%v", w2, h2, wa, ha)
	}
	h.vp.Zoom = 1
	h.tt.Frame()
	a.Data.(*nd).extra = true
	h.tt.Frame()
	h.tt.Frame()
	if _, h3 := h.ed.NodeSize(a); h3 < ha+25 {
		t.Errorf("內容增加後高度應增加: %v -> %v", ha, h3)
	}
	h.g.AddEdge(&Edge{From: PortRef{"a", "out"}, To: PortRef{"b", "in"}})
	ax, ay, _, _, ok2 := h.ed.edgeEnds(h.g.Edges[0])
	w3, h3 := h.ed.NodeSize(a)
	if !ok2 || !near(ax, a.X+w3) || !near(ay, a.Y+h.ed.HeaderHeight+(h3-h.ed.HeaderHeight)/2) {
		t.Errorf("邊端點未用量測尺寸: (%v,%v)", ax, ay)
	}
	hx, hy := h.header("a")
	h.tt.ClickAt(hx, hy)
	if err := h.tt.Click("Run a"); err != nil {
		t.Fatal(err)
	}
	if a.Data.(*nd).clicks != 1 {
		t.Error("自動尺寸節點內的 Button 應可點")
	}
}

// A3：從輸入埠反向拖到輸出埠。
func TestReverseConnect(t *testing.T) {
	h := newHarness(t)
	ix, iy := h.inPort("c")
	ox, oy := h.outPort("a")
	h.tt.Press(ix, iy)
	h.tt.Move(ix-60, iy-40)
	if !h.ed.conn.on || h.ed.conn.fixedOut {
		t.Fatal("應為從輸入埠開始的連線")
	}
	h.tt.Frame()
	h.tt.Move(ox+2, oy+1)
	h.tt.Release(ox+2, oy+1)
	last := h.g.Edges[len(h.g.Edges)-1]
	if len(h.g.Edges) != 2 || last.From != (PortRef{"a", "out"}) || last.To != (PortRef{"c", "in"}) {
		t.Errorf("反向連線應得 a.out→c.in: %+v", h.g.Edges)
	}
	n0 := len(h.g.Edges)
	jx, jy := h.inPort("b")
	h.tt.Press(ix, iy)
	h.tt.Release(jx, jy)
	if len(h.g.Edges) != n0 {
		t.Error("輸入拖到輸入不應連線")
	}
}

// A4：邊改接。
func TestReconnectEdge(t *testing.T) {
	h := newHarness(t)
	h.ed.History = &History{}
	ed := h.g.Edges[0]
	sx, sy := h.edgeMid(ed)
	h.tt.ClickAt(sx, sy)
	if !h.ed.Selection().HasEdge(ed.ID) {
		t.Fatal("先選取邊")
	}
	bx, by := h.inPort("b")
	cx, cy := h.inPort("c")
	h.drag(bx, by, cx, cy)
	if ed.To != (PortRef{"c", "in"}) || ed.From != (PortRef{"a", "out"}) || h.count("reconnect e1 b->c") != 1 {
		t.Fatalf("To 端應改接到 c: %+v events=%v", *ed, h.events)
	}
	if len(h.g.Edges) != 1 || h.chg[len(h.chg)-1].Kind != ChangeReconnect {
		t.Errorf("應只改接不新增: edges=%d chg=%+v", len(h.g.Edges), h.chg)
	}
	ox, oy := h.outPort("a")
	b2x, b2y := h.outPort("b")
	h.drag(ox, oy, b2x, b2y)
	if ed.From != (PortRef{"b", "out"}) {
		t.Errorf("From 端應改接到 b: %+v", *ed)
	}
	h.tt.Key(ui.Cmd, ui.KeyZ)
	h.tt.Key(ui.Cmd, ui.KeyZ)
	if e0 := h.g.Edge("e1"); e0 == nil || e0.From != (PortRef{"a", "out"}) || e0.To != (PortRef{"b", "in"}) {
		t.Errorf("undo 後應回到 a→b: %+v", h.g.Edges)
	}
	h.ed.SelectEdge("e1")
	h.tt.Frame()
	bx, by = h.inPort("b")
	h.drag(bx, by, 700, 520)
	if len(h.g.Edges) != 0 || h.count("edgeRemoved e1") != 1 {
		t.Errorf("放在空白處應刪除: edges=%d events=%v", len(h.g.Edges), h.events)
	}
	h.tt.Key(ui.Cmd, ui.KeyZ)
	if len(h.g.Edges) != 1 {
		t.Error("undo 應還原被刪的邊")
	}
	h.ed.OnEdgeDropped = func(e *Edge) bool { return false }
	h.ed.SelectEdge("e1")
	h.tt.Frame()
	h.drag(bx, by, 700, 520)
	if len(h.g.Edges) != 1 || h.g.Edges[0].To != (PortRef{"b", "in"}) {
		t.Errorf("OnEdgeDropped=false 應保留原邊: %+v", h.g.Edges)
	}
}

// ======== Part B ========

func TestMultiSelectAndGroupDrag(t *testing.T) {
	h := newHarness(t)
	hx, hy := h.header("a")
	h.tt.ClickAtWith(ui.Shift, hx, hy)
	bx, by := h.header("b")
	h.tt.ClickAtWith(ui.Shift, bx, by)
	h.tt.Frame()
	if s := h.nodeSel(); len(s) != 2 || !h.ed.Selection().HasNode("a") || !h.ed.Selection().HasNode("b") {
		t.Fatalf("Shift 點擊應加選: %+v", h.ed.Selection())
	}
	h.tt.ClickAtWith(ui.Ctrl, bx, by)
	if h.ed.Selection().HasNode("b") || !h.ed.Selection().HasNode("a") {
		t.Fatalf("Ctrl 點擊應切換取消: %+v", h.ed.Selection())
	}
	h.tt.ClickAtWith(ui.Shift, bx, by)
	ax0, ay0, bx0, by0 := h.g.Node("a").X, h.g.Node("a").Y, h.g.Node("b").X, h.g.Node("b").Y
	h.chg = nil
	h.drag(hx, hy, hx+50, hy+30)
	if !near(h.g.Node("a").X-ax0, 50) || !near(h.g.Node("b").X-bx0, 50) || !near(h.g.Node("b").Y-by0, 30) || !near(h.g.Node("a").Y-ay0, 30) {
		t.Errorf("群組拖曳應同位移 (50,30): a(%v,%v) b(%v,%v)", h.g.Node("a").X-ax0, h.g.Node("a").Y-ay0, h.g.Node("b").X-bx0, h.g.Node("b").Y-by0)
	}
	if len(h.chg) != 1 || len(h.chg[0].Moves) != 2 {
		t.Errorf("群組拖曳應提交一筆含 2 個 Move 的 Change: %+v", h.chg)
	}
	if h.g.Node("c").X != 360 {
		t.Error("未選取的節點不應移動")
	}
	hx, hy = h.header("a")
	h.tt.ClickAt(hx, hy)
	h.tt.Frame()
	if s := h.nodeSel(); len(s) != 1 || s[0] != "a" {
		t.Errorf("一般點擊應收斂為單選 a: %+v", h.ed.Selection())
	}
	h.tt.ClickAt(800, 560)
	if !h.ed.Selection().Empty() {
		t.Error("點空白處應清除選取")
	}
}

func TestMultiDelete(t *testing.T) {
	h := newHarness(t)
	h.ed.History = &History{}
	h.ed.SelectNodes("a", "b")
	h.tt.Frame()
	h.chg = nil
	if !h.ed.DeleteSelection() {
		t.Fatal("DeleteSelection")
	}
	if len(h.g.Nodes) != 1 || len(h.g.Edges) != 0 {
		t.Fatalf("a、b 與其邊都應被刪: nodes=%d edges=%d", len(h.g.Nodes), len(h.g.Edges))
	}
	if len(h.chg) != 1 || h.chg[0].Kind != ChangeBatch {
		t.Errorf("應提交一筆 Batch: %+v", h.chg)
	}
	if !h.ed.Undo() || len(h.g.Nodes) != 3 || len(h.g.Edges) != 1 || h.g.Nodes[0].ID != "a" || h.g.Nodes[1].ID != "b" {
		t.Errorf("undo 應還原 3 節點 1 邊且順序不變: %+v", h.g.Nodes)
	}
}

// 框選：Tester 的 Press 不帶 Mods（只有 ClickAtWith 帶），所以 Shift+拖曳以事件層級驗證。
func TestBoxSelect(t *testing.T) {
	h := newHarness(t)
	ev := func(k ui.InputKind, x, y float32, m ui.Modifiers) {
		h.ed.handleCanvas(ui.InputEvent{Kind: k, X: x, Y: y, Mods: m, Button: 0})
		h.tt.Frame()
	}
	ev(ui.InputPointerDown, 20, 40, ui.Shift)
	if !h.ed.box.on {
		t.Fatal("Shift+按下空白處應開始框選")
	}
	ev(ui.InputPointerMove, 600, 330, 0)
	if len(h.nodeSel()) != 2 {
		t.Errorf("拖曳中即時更新選取: %+v", h.ed.Selection())
	}
	ev(ui.InputPointerUp, 600, 330, 0)
	s := h.ed.Selection()
	if h.ed.box.on || !s.HasNode("a") || !s.HasNode("b") || s.HasNode("c") || !s.HasEdge("e1") {
		t.Errorf("框選結果: %+v box.on=%v", s, h.ed.box.on)
	}
	ev(ui.InputPointerDown, 340, 330, ui.Shift|ui.Ctrl)
	ev(ui.InputPointerUp, 700, 560, 0)
	s = h.ed.Selection()
	if !s.HasNode("a") || !s.HasNode("c") {
		t.Errorf("Shift+Ctrl 應加選: %+v", s)
	}
	h.ed.ClearSelection()
	ev(ui.InputPointerDown, 20, 40, ui.Shift)
	ev(ui.InputPointerMove, 600, 330, 0)
	if h.tt.Image() == nil { // 框選中也能正常繪製
		t.Error("image")
	}
	ev(ui.InputPointerUp, 600, 330, 0)
	h.ed.DeleteSelection()
	if len(h.g.Nodes) != 1 {
		t.Errorf("框選後刪除: nodes=%d", len(h.g.Nodes))
	}
}

func TestUndoRedo(t *testing.T) {
	h := newHarness(t)
	h.ed.History = &History{Limit: 50}
	n := h.g.Node("a")
	x0, y0 := n.X, n.Y
	hx, hy := h.header("a")
	h.drag(hx, hy, hx+70, hy+40)
	if !near(n.X, x0+70) {
		t.Fatal("drag")
	}
	h.tt.Key(ui.Cmd, ui.KeyZ)
	if !near(n.X, x0) || !near(n.Y, y0) {
		t.Errorf("Ctrl+Z 應復原移動: (%v,%v)", n.X, n.Y)
	}
	h.tt.Key(ui.Cmd, ui.KeyY)
	if !near(n.X, x0+70) {
		t.Errorf("Ctrl+Y 應重做: %v", n.X)
	}
	h.tt.Key(ui.Cmd, ui.KeyZ)
	h.tt.Key(ui.Cmd|ui.Shift, ui.KeyZ)
	if !near(n.X, x0+70) {
		t.Errorf("Ctrl+Shift+Z 應重做: %v", n.X)
	}
	ox, oy := h.outPort("a")
	ix, iy := h.inPort("c")
	h.drag(ox, oy, ix, iy)
	if len(h.g.Edges) != 2 {
		t.Fatal("connect")
	}
	h.ed.Undo()
	if len(h.g.Edges) != 1 {
		t.Error("undo 連線")
	}
	h.ed.Redo()
	if len(h.g.Edges) != 2 || h.g.Edges[1].ID != "e2" {
		t.Errorf("redo 連線: %+v", h.g.Edges)
	}
	h.ed.Undo()
	if !h.ed.History.CanRedo() {
		t.Fatal("應可 redo")
	}
	hx, hy = h.header("c")
	h.drag(hx, hy, hx+10, hy+10)
	if h.ed.History.CanRedo() {
		t.Error("新操作應清空 redo")
	}
	if len(h.chg) < 6 {
		t.Errorf("OnChange 串流偏少: %d", len(h.chg))
	}
	hist := &History{Limit: 2}
	for i := 0; i < 5; i++ {
		hist.Push(Change{Kind: ChangeMove})
	}
	if len(hist.undo) != 2 {
		t.Errorf("Limit: %d", len(hist.undo))
	}
	h2 := newHarness(t) // 沒有 History 時 Ctrl+Z 無作用也不 panic
	h2.tt.ClickAt(800, 560)
	h2.tt.Key(ui.Cmd, ui.KeyZ)
}

func TestChangeInverseRoundTrip(t *testing.T) {
	g := &Graph{}
	g.AddNode(mkNode("a", 1, 2))
	g.AddNode(mkNode("b", 3, 4))
	g.AddEdge(&Edge{From: PortRef{"a", "out"}, To: PortRef{"b", "in"}})
	cs := []Change{
		{Kind: ChangeMove, Moves: []Move{{"a", [2]float32{1, 2}, [2]float32{9, 9}}}},
		{Kind: ChangeAddEdge, Edge: Edge{ID: "e9", From: PortRef{"b", "out"}, To: PortRef{"a", "in"}}, Index: 0},
		{Kind: ChangeReconnect, Edge: Edge{ID: "e1", From: PortRef{"a", "out"}, To: PortRef{"a", "in"}}, Old: *g.Edges[0]},
	}
	for _, c := range cs {
		before := fmt.Sprint(g.Nodes[0].X, g.Nodes[0].Y, *g.Edges[0], len(g.Edges))
		g.Apply(c)
		g.Apply(c.Inverse())
		after := fmt.Sprint(g.Nodes[0].X, g.Nodes[0].Y, *g.Edges[0], len(g.Edges))
		if before != after {
			t.Errorf("kind %d 往返不一致:\n%s\n%s", c.Kind, before, after)
		}
	}
}

func TestSnapGrid(t *testing.T) {
	h := newHarness(t)
	h.ed.SnapGrid = 20
	n := h.g.Node("a") // (40,60)
	hx, hy := h.header("a")
	h.drag(hx, hy, hx+33, hy+27)
	if n.X != 80 || n.Y != 80 { // 40+33=73→80；60+27=87→80
		t.Errorf("期望 (80,80)，實際 (%v,%v)", n.X, n.Y)
	}
	h.vp.Zoom = 2
	h.tt.Frame()
	hx, hy = h.header("a")
	h.drag(hx, hy, hx+50, hy+10) // 圖 (25,5) → (105,85) → (100,80)
	if n.X != 100 || n.Y != 80 {
		t.Errorf("zoom=2 期望 (100,80)，實際 (%v,%v)", n.X, n.Y)
	}
}

func TestMinimap(t *testing.T) {
	h := newHarness(t)
	h.ed.Minimap = true
	h.tt.Frame()
	h.tt.Frame()
	mx, my := float32(960-12-180), float32(600-12-120)
	m, ok := h.ed.minimapMap()
	if !ok {
		t.Fatal("minimapMap")
	}
	px, py := mx+60, my+30
	gx, gy := (60-m.ox)/m.s, (30-m.oy)/m.s
	h.tt.ClickAt(px, py)
	cx, cy := h.ed.ScreenToGraph(480, 300)
	if math.Abs(float64(cx-gx)) > 0.5 || math.Abs(float64(cy-gy)) > 0.5 {
		t.Errorf("點 minimap 後視口中心 (%v,%v) 應為 (%v,%v)", cx, cy, gx, gy)
	}
	pan0 := h.vp.PanX
	h.drag(px, py, px+30, py)
	if h.vp.PanX == pan0 {
		t.Error("拖曳 minimap 應移動視口")
	}
	h.ed.SelectNodes("a")
	h.tt.ClickAt(px, py)
	if len(h.nodeSel()) != 1 {
		t.Error("點 minimap 不應清除選取")
	}
	h.vp.PanX, h.vp.PanY = 0, 0
	h.ed.MinimapCache = true
	h.tt.Frame()
	h.tt.Frame()
	pa := append([]byte(nil), h.tt.Image().Pix...)
	h.ed.MinimapCache = false
	h.tt.Frame()
	pb := h.tt.Image().Pix
	diff := 0
	for i := range pa {
		if pa[i] != pb[i] {
			diff++
		}
	}
	t.Logf("minimap 快取 vs 直接畫：差異位元組 %d / %d", diff, len(pa))
	if diff > len(pa)/200 {
		t.Errorf("快取與非快取畫面差異過大: %d", diff)
	}
	h.ed.MinimapCache = true
	h.tt.Frame()
	k1 := h.ed.mm.key
	h.vp.PanX += 5
	h.tt.Frame()
	h.g.Node("a").X += 100
	h.tt.Frame()
	if k2 := h.ed.mm.key; k2 == k1 {
		t.Error("節點移動後 minimap 快取鍵應改變")
	}
}

func TestGridCacheSamePixels(t *testing.T) {
	h := newHarness(t)
	h.vp.PanX, h.vp.PanY = 37, 11 // 整數相位：快取版與直接畫逐像素一致；小數相位會因圖片重取樣而較糊
	h.tt.Frame()
	pa := append([]byte(nil), h.tt.Image().Pix...)
	h.ed.GridCache = true
	h.tt.Frame()
	h.tt.Frame()
	pb := h.tt.Image().Pix
	diff := 0
	for i := range pa {
		if pa[i] != pb[i] {
			diff++
		}
	}
	t.Logf("格線快取 vs 直接畫：差異位元組 %d / %d", diff, len(pa))
	if diff > len(pa)/200 {
		t.Errorf("格線快取畫面差異過大: %d", diff)
	}
}

// 量測：快取是否有幫助（headless CPU 軟體光柵，僅供相對比較）。
func TestCacheTiming(t *testing.T) {
	var nodes []*Node
	for i := 0; i < 3000; i++ {
		nodes = append(nodes, mkNode(ID(fmt.Sprintf("n%d", i)), float32(i%60)*260, float32(i/60)*200))
	}
	run := func(name string, f func(e *Editor)) {
		h := newHarness(t, nodes...)
		h.ed.Minimap = true
		f(h.ed)
		h.tt.Frame()
		start := time.Now()
		const frames = 120
		for i := 0; i < frames; i++ {
			h.vp.PanX -= 3
			h.tt.Frame()
		}
		t.Logf("%-14s %.2f ms/frame", name, float64(time.Since(start).Microseconds())/1000/frames)
	}
	run("無快取", func(e *Editor) { e.GridCache, e.MinimapCache = false, false })
	run("僅格線快取", func(e *Editor) { e.GridCache, e.MinimapCache = true, false })
	run("僅minimap快取", func(e *Editor) { e.GridCache, e.MinimapCache = false, true })
	run("兩者快取", func(e *Editor) { e.GridCache, e.MinimapCache = true, true })
}

// 畫布不在視窗原點時（例如上方有工具列），Painter 的座標是視窗 layout 座標：
// 邊必須畫在畫布左上角偏移後的位置。以像素檢查邊的中點確實落在曲線上。
// （早期版本在真實視窗發現邊整體上移了工具列高度，因為 headless 測試的畫布原點恰為 (0,0)。）
func TestCanvasOffsetEdgeAlignment(t *testing.T) {
	g := &Graph{}
	g.AddNode(mkNode("a", 40, 60))
	g.AddNode(mkNode("b", 360, 160))
	g.AddEdge(&Edge{From: PortRef{"a", "out"}, To: PortRef{"b", "in"}})
	vp := &Viewport{}
	ed := NewEditor(g, vp)
	ed.Content = content
	ed.Style.Edge = ui.RGB(255, 0, 0) // 純紅，好辨識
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
	if oy < 40 {
		t.Fatalf("畫布應下移（origin=%v,%v）", ox, oy)
	}
	for _, z := range []float32{1, 1.5} {
		vp.Zoom = z
		tt.Frame()
		ax, ay, bx, by, _ := ed.edgeEnds(g.Edges[0])
		sx, sy := ed.GraphToScreen((ax+bx)/2, (ay+by)/2) // 曲線中點（畫布局部）
		img := tt.Image()
		found := false
		for dy := -2; dy <= 2 && !found; dy++ {
			for dx := -2; dx <= 2 && !found; dx++ {
				r, gg, b, _ := img.At(int(ox+sx)+dx, int(oy+sy)+dy).RGBA()
				if r>>8 > 200 && gg>>8 < 90 && b>>8 < 90 {
					found = true
				}
			}
		}
		if !found {
			t.Errorf("zoom %v：視窗座標 (%v,%v) 附近應有紅色邊像素", z, ox+sx, oy+sy)
		}
	}
	// 事件座標是畫布局部：點邊的中點（視窗座標 = origin + 局部）應選到邊
	ax, ay, bx, by, _ := ed.edgeEnds(g.Edges[0])
	sx, sy := ed.GraphToScreen((ax+bx)/2, (ay+by)/2)
	tt.ClickAt(ox+sx, oy+sy)
	if !ed.Selection().HasEdge(g.Edges[0].ID) {
		t.Errorf("在偏移畫布上點邊應選到: %+v", ed.Selection())
	}
}

// minimap 的縮放只取決於節點：視口平移/縮放到很遠，節點矩形不變；節點移動才重算。
func TestMinimapScaleStableWhilePanning(t *testing.T) {
	h := newHarness(t)
	h.ed.Minimap = true
	h.tt.Frame()
	h.tt.Frame()
	mx, my := float32(960-12-180), float32(600-12-120) // minimap 左上角（視窗座標）
	m0, _ := h.ed.minimapMap()
	k0 := h.ed.minimapKey(m0)
	nodeRectPix := func() (cx, cy int) { // 節點 b 在 minimap 中的中心像素
		b := h.g.Node("b")
		w, hh := h.ed.NodeSize(b)
		return int(mx + (b.X+w/2)*m0.s + m0.ox), int(my + (b.Y+hh/2)*m0.s + m0.oy)
	}
	isNode := func(cx, cy int) bool {
		r, g, bl, _ := h.tt.Image().At(cx, cy).RGBA()
		n := h.ed.Style.MinimapNode
		d := func(a uint32, b uint8) int {
			v := int(a>>8) - int(b)
			if v < 0 {
				v = -v
			}
			return v
		}
		return d(r, n.R) < 30 && d(g, n.G) < 30 && d(bl, n.B) < 30
	}
	cx, cy := nodeRectPix()
	if !isNode(cx, cy) {
		t.Fatalf("節點 b 的 minimap 中心像素 (%d,%d) 應為節點色", cx, cy)
	}
	for _, step := range [][2]float32{{-5000, -3000}, {8000, 6000}, {-200000, 90000}} {
		h.vp.PanX += step[0]
		h.vp.PanY += step[1]
		h.tt.Frame()
		h.tt.Frame()
		if m1, _ := h.ed.minimapMap(); m1 != m0 {
			t.Fatalf("pan 後 minimap 映射改變: %+v -> %+v", m0, m1)
		}
		if k1 := h.ed.mm.key; k1 != k0 {
			t.Errorf("pan 不應使節點層快取失效: key %v -> %v", k0, k1)
		}
		if !isNode(cx, cy) {
			t.Errorf("pan %v 後節點 b 的 minimap 矩形應不變", step)
		}
	}
	// 視口很遠時：minimap 內有「夾在邊緣的指示點」（視口色），而不是縮小節點
	found := false
	vc := h.ed.Style.MinimapView
	for y := int(my); y < int(my)+120 && !found; y++ {
		for x := int(mx); x < int(mx)+180 && !found; x++ {
			r, g, b, _ := h.tt.Image().At(x, y).RGBA()
			if int(r>>8) > int(vc.R)-25 && int(g>>8) > int(vc.G)-25 && int(b>>8) < int(vc.B)+40 && int(g>>8) < int(vc.G)+25 {
				found = true
			}
		}
	}
	if !found {
		t.Error("視口在 minimap 之外時應畫出夾在邊緣的指示點")
	}
	// 縮放視口同樣不改變映射
	h.tt.Pinch(300, 300, 3)
	h.tt.Frame()
	if m1, _ := h.ed.minimapMap(); m1 != m0 {
		t.Error("視口縮放不應改變 minimap 映射")
	}
	// 遠處點擊 minimap 仍能導航：視口中心 = 被點的圖座標
	px, py := mx+40, my+30
	gx, gy := (40-m0.ox)/m0.s, (30-m0.oy)/m0.s
	h.tt.ClickAt(px, py)
	ccx, ccy := h.ed.ScreenToGraph(h.ed.size[0]/2, h.ed.size[1]/2)
	if math.Abs(float64(ccx-gx)) > 0.5 || math.Abs(float64(ccy-gy)) > 0.5 {
		t.Errorf("遠處點 minimap 後視口中心 (%v,%v) 應為 (%v,%v)", ccx, ccy, gx, gy)
	}
	// 節點移動 → 映射/快取鍵才改變
	h.g.Node("c").X += 400
	h.tt.Frame()
	if m2, _ := h.ed.minimapMap(); m2 == m0 {
		t.Error("節點移動後 minimap 應重新縮放")
	}
	if h.ed.mm.key == k0 {
		t.Error("節點移動後快取應失效")
	}
}

// 視口框超出 minimap 時被裁切在 minimap 範圍內（Draw callback 不會自動被元素 Clip 裁切）。
func TestMinimapViewportRectClipped(t *testing.T) {
	h := newHarness(t)
	h.ed.Minimap = true
	h.tt.Frame()
	h.tt.Frame()
	mx, my := 960-12-180, 600-12-120
	vc := h.ed.Style.MinimapView
	near := func(x, y int) bool {
		r, g, b, _ := h.tt.Image().At(x, y).RGBA()
		return int(r>>8) > int(vc.R)-30 && int(g>>8) > int(vc.G)-30 && int(b>>8) < int(vc.B)+40
	}
	// 預設視口比節點外框大，框的右/下邊會超出 minimap：minimap 之外的像素不能是視口色
	for dx := 2; dx <= 8; dx++ {
		for y := my; y < my+120; y++ {
			if near(mx+180+dx, y) {
				t.Fatalf("視口框畫出了 minimap 右側 (%d,%d)", mx+180+dx, y)
			}
		}
	}
}
