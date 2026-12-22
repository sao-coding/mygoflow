package mygoflow

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
)

type menuLog struct {
	*harness
	got    []string
	x, y   float32
	delete bool
}

// menuHarness：三個選單各有一個以對象命名的項目。
func menuHarness(t *testing.T, nodes ...*Node) *menuLog {
	m := &menuLog{harness: newHarness(t, nodes...)}
	m.ed.History = &History{}
	m.ed.NodeMenu = func(menu *ui.Menu, n *Node, gx, gy float32) {
		if menu.Item("node " + string(n.ID)).Chosen() {
			m.got, m.x, m.y = append(m.got, "node "+string(n.ID)), gx, gy
		}
	}
	m.ed.EdgeMenu = func(menu *ui.Menu, e *Edge, gx, gy float32) {
		if menu.Item("edge " + string(e.ID)).Chosen() {
			m.got, m.x, m.y = append(m.got, "edge "+string(e.ID)), gx, gy
		}
	}
	m.ed.PaneMenu = func(menu *ui.Menu, gx, gy float32) {
		if menu.Item("pane").Chosen() {
			m.got, m.x, m.y = append(m.got, "pane"), gx, gy
		}
	}
	m.tt.Frame()
	return m
}

func (m *menuLog) wantMenu(items ...string) {
	m.t.Helper()
	if got := m.tt.Menu(); !slices.Equal(got, items) {
		m.t.Errorf("menu = %q, want %q", got, items)
	}
}

func (m *menuLog) rightClick(x, y float32) {
	m.tt.RightClickAt(x, y)
	m.tt.Frame()
}

func (m *menuLog) choose(item string) {
	m.t.Helper()
	if err := m.tt.ChooseMenuItem(item); err != nil {
		m.t.Fatal(err)
	}
}

func TestContextMenuTargetsAndCallbacks(t *testing.T) {
	m := menuHarness(t)
	var cb []string
	m.ed.OnNodeContextMenu = func(n *Node, _, _ float32) { cb = append(cb, "node "+string(n.ID)) }
	m.ed.OnEdgeContextMenu = func(e *Edge, _, _ float32) { cb = append(cb, "edge "+string(e.ID)) }
	m.ed.OnPaneContextMenu = func(_, _ float32) { cb = append(cb, "pane") }
	m.vp.Zoom, m.vp.PanX, m.vp.PanY = 0.8, 30, 20
	m.tt.Frame()
	m.tt.Frame()

	hx, hy := m.header("a")
	mx, my := m.edgeMid(m.g.Edges[0])
	px, py := float32(100), float32(500)
	for _, c := range []struct {
		x, y float32
		item string
	}{{hx, hy, "node a"}, {mx, my, "edge e1"}, {px, py, "pane"}, {hx, hy, "node a"}} {
		cb, m.got = nil, nil
		m.rightClick(c.x, c.y)
		m.wantMenu(c.item)
		m.choose(c.item)
		gx, gy := m.ed.ScreenToGraph(c.x, c.y)
		if !slices.Equal(m.got, []string{c.item}) || !near2(m.x, gx) || !near2(m.y, gy) {
			t.Errorf("chosen %q at (%v,%v), want %q at (%v,%v)", m.got, m.x, m.y, c.item, gx, gy)
		}
		if !slices.Equal(cb, []string{c.item}) {
			t.Errorf("callbacks = %q, want %q", cb, c.item)
		}
		if m.tt.Menu() != nil {
			t.Error("menu should close after a choice")
		}
	}
}

// 前一個選單開著時直接右鍵別處，內容換成新的對象。
func TestContextMenuRetargetWhileOpen(t *testing.T) {
	m := menuHarness(t)
	ax, ay := m.header("a")
	m.rightClick(ax, ay)
	m.wantMenu("node a")
	cx, cy := m.header("c")
	m.rightClick(cx, cy)
	m.wantMenu("node c")
}

func TestContextMenuAbsent(t *testing.T) {
	m := menuHarness(t)
	m.ed.NodeMenu = nil
	m.ed.EdgeMenu = func(*ui.Menu, *Edge, float32, float32) {} // 沒有項目
	hx, hy := m.header("a")
	m.rightClick(hx, hy)
	m.wantMenu()
	m.rightClick(m.edgeMid(m.g.Edges[0]))
	m.wantMenu()
	m.ed.PaneMenu, m.ed.EdgeMenu = nil, nil
	m.tt.Frame()
	m.rightClick(100, 500)
	m.wantMenu()
}

func TestContextMenuTopmostAndChild(t *testing.T) {
	over := mkNode("over", 80, 80)
	m := menuHarness(t, mkGroup("g", 20, 20, 700, 500), child("k", "g", 300, 200), mkNode("under", 40, 40), over)
	x, y := m.ed.GraphToScreen(100, 100)
	m.rightClick(x, y)
	m.wantMenu("node over")
	x, y = m.ed.GraphToScreen(20+300+60, 20+200+10) // 子節點的絕對位置
	m.rightClick(x, y)
	m.wantMenu("node k")
	x, y = m.ed.GraphToScreen(600, 80) // 群組本體
	m.rightClick(x, y)
	m.wantMenu("node g")
}

func TestContextMenuKeepsWidgetMenu(t *testing.T) {
	m := menuHarness(t)
	hx, hy := m.header("a")
	m.rightClick(hx, hy) // 先留下一個對象
	m.tt.CloseMenu()
	x, y := m.textInput()
	m.rightClick(x, y)
	if got := m.tt.Menu(); !slices.Contains(got, "Paste") {
		t.Errorf("TextInput should keep its own menu: %q", got)
	}
	m.tt.CloseMenu()
	m.tt.Type("hi") // 焦點留在輸入框
	if got := m.g.Node("a").Data.(*nd).text; got != "hi" {
		t.Errorf("text input focus: %q", got)
	}
}

func TestContextMenuRestoresFocus(t *testing.T) {
	m := menuHarness(t)
	for _, closeMenu := range []func(){
		func() { m.tt.Key(0, ui.KeyEscape) },
		func() { m.choose("pane") },
	} {
		m.ed.SelectNode("c")
		m.tt.ClickAt(m.textInput()) // 焦點原本在節點內的輸入框
		m.ed.SelectNode("c")
		m.rightClick(100, 500)
		m.wantMenu("pane")
		closeMenu()
		m.tt.Frame()
		m.tt.Key(0, ui.KeyDelete)
		if m.g.Node("c") != nil {
			t.Fatal("Delete should reach the canvas after the menu closes")
		}
		m.tt.Key(ui.Cmd, ui.KeyZ)
		if m.g.Node("c") == nil {
			t.Fatal("Undo should reach the canvas")
		}
	}
}

func TestContextMenuTargetDeletedWhileOpen(t *testing.T) {
	m := menuHarness(t)
	for _, at := range []func() (float32, float32){
		func() (float32, float32) { return m.header("a") },
		func() (float32, float32) { return m.edgeMid(m.g.Edges[0]) },
	} {
		m.rightClick(at())
		if len(m.tt.Menu()) != 1 {
			t.Fatalf("menu = %q", m.tt.Menu())
		}
		m.ed.SelectNode("a")
		m.ed.DeleteSelection()
		m.tt.Frame()
		m.wantMenu()
		m.ed.Undo()
		m.tt.Frame()
		m.tt.Frame()
		m.wantMenu()
	}
}

// textInput 回傳節點 a 內文字輸入框上的一點（在計數文字下方）。
func (m *menuLog) textInput() (float32, float32) {
	m.t.Helper()
	r, ok := m.tt.Find("a clicks=0")
	if !ok {
		m.t.Fatal("node content")
	}
	return r.X + 20, r.Y + r.H + 8 + 12
}

// ---- AddConnectedNode ----

func TestAddConnectedNode(t *testing.T) {
	for _, fromOutput := range []bool{true, false} {
		h := newHarness(t)
		h.ed.History = &History{}
		connected := 0
		h.ed.OnConnect = func(*Edge) { connected++ }
		h.ed.InitEdge = func(e *Edge) { e.Label = "new" }
		from := PortRef{"c", "in"}
		if fromOutput {
			from.Port = "out"
		}
		n := mkNode("d", 600, 100)
		ed, err := h.ed.AddConnectedNode(n, "", from, fromOutput)
		if err != nil {
			t.Fatal(err)
		}
		want := Edge{ID: ed.ID, From: PortRef{"d", "out"}, To: from, Label: "new"}
		if fromOutput {
			want.From, want.To = from, PortRef{"d", "in"}
		}
		if *ed != want || h.g.Node("d") != n || connected != 1 || len(h.chg) != 1 {
			t.Fatalf("edge %+v want %+v, connected=%d changes=%d", *ed, want, connected, len(h.chg))
		}
		if !h.ed.Undo() || h.g.Node("d") != nil || len(h.g.Edges) != 1 || h.ed.History.CanUndo() {
			t.Fatalf("one undo should remove node and edge: %d nodes %d edges", len(h.g.Nodes), len(h.g.Edges))
		}
		if !h.ed.Redo() || h.g.Node("d") != n || *h.g.Edge(want.ID) != want {
			t.Fatal("redo")
		}
		h.tt.Frame()
	}
}

func TestAddConnectedNodeRejects(t *testing.T) {
	h := newHarness(t)
	h.ed.History = &History{}
	sawNew := false
	h.ed.CanConnect = func(from, to PortRef) bool {
		sawNew = h.g.Node(to.Node) != nil // 手動連線時兩端節點都查得到
		return false
	}
	out := PortRef{"a", "out"}
	nodes := slices.Clone(h.g.Nodes)
	hidden := mkNode("h", 0, 0)
	hidden.Inputs[0].Hidden = true
	orphan := mkNode("o", 0, 0)
	orphan.ParentID = "nope"
	try := func(name string, n *Node, port string, from PortRef, isOut bool) {
		t.Helper()
		if _, err := h.ed.AddConnectedNode(n, port, from, isOut); err == nil {
			t.Errorf("%s: want error", name)
		}
	}
	try("CanConnect", mkNode("d", 0, 0), "", out, true)
	if !sawNew {
		t.Error("CanConnect should find the new node in the graph")
	}
	h.ed.CanConnect = nil
	try("nil", nil, "", out, true)
	try("empty ID", mkNode("", 0, 0), "", out, true)
	try("duplicate ID", mkNode("b", 0, 0), "", out, true)
	try("unknown port", mkNode("d", 0, 0), "zz", out, true)
	try("unknown source", mkNode("d", 0, 0), "", PortRef{"zz", "out"}, true)
	try("wrong direction", mkNode("d", 0, 0), "", out, false)
	try("hidden port", hidden, "", out, true)
	try("missing parent", orphan, "", out, true)
	h.ed.ReadOnly = true
	try("read-only", mkNode("d", 0, 0), "", out, true)
	if !slices.Equal(h.g.Nodes, nodes) || len(h.g.Edges) != 1 || len(h.chg) != 0 || h.ed.History.CanUndo() {
		t.Errorf("graph changed: %d nodes %d edges %d changes", len(h.g.Nodes), len(h.g.Edges), len(h.chg))
	}
}

func TestAddConnectedNodeChild(t *testing.T) {
	m := menuHarness(t, mkGroup("g", 100, 100, 700, 400), child("k", "g", 20, 50))
	n := child("d", "g", 300, 200)
	if _, err := m.ed.AddConnectedNode(n, "in", PortRef{"k", "out"}, true); err != nil {
		t.Fatal(err)
	}
	m.tt.Frame()
	if x, y := m.g.NodePosition(n); x != 400 || y != 300 {
		t.Errorf("position %v,%v", x, y)
	}
	x, y := m.ed.GraphToScreen(460, 310)
	m.rightClick(x, y)
	m.wantMenu("node d")
}

// ---- ConnectMenu ----

func connectHarness(t *testing.T) *menuLog {
	m := menuHarness(t)
	m.ed.ConnectMenu = func(menu *ui.Menu, from PortRef, out bool, gx, gy float32) {
		if menu.Item("Add node").Chosen() {
			if _, err := m.ed.AddConnectedNode(mkNode("d", gx, gy), "", from, out); err != nil {
				t.Error(err)
			}
		}
	}
	m.tt.Frame()
	return m
}

func TestConnectMenu(t *testing.T) {
	for _, out := range []bool{true, false} {
		m := connectHarness(t)
		var ends []bool
		m.ed.OnConnectEnd = func(_ PortRef, _ bool, _, _ float32, ok bool) { ends = append(ends, ok) }
		x, y := m.port("c", out)
		m.drag(x, y, 100, 450)
		m.wantMenu("Add node")
		if !slices.Equal(ends, []bool{false}) {
			t.Errorf("OnConnectEnd = %v", ends)
		}
		m.choose("Add node")
		n := m.g.Node("d")
		gx, gy := m.ed.ScreenToGraph(100, 450)
		if n == nil || !near2(n.X, gx) || !near2(n.Y, gy) || len(m.g.Edges) != 2 {
			t.Fatalf("node %+v, edges %d", n, len(m.g.Edges))
		}
		if ed := m.g.Edges[1]; (ed.From.Node == "c") != out {
			t.Errorf("direction: %+v", *ed)
		}
		m.tt.Frame()
		m.wantMenu()
		m.tt.Key(ui.Cmd, ui.KeyZ) // 焦點回到畫布
		if m.g.Node("d") != nil || len(m.g.Edges) != 1 {
			t.Error("Ctrl+Z should undo node and edge")
		}
		// 可再開一次
		x, y = m.port("c", out)
		m.drag(x, y, 100, 450)
		m.wantMenu("Add node")
		m.tt.Key(0, ui.KeyEscape)
		m.tt.Frame()
		m.wantMenu()
		if m.g.Node("d") != nil {
			t.Error("Escape must not add a node")
		}
	}
}

func TestConnectMenuOnlyOnEmptyCanvas(t *testing.T) {
	m := connectHarness(t)
	x, y := m.outPort("c")
	bx, by := m.header("b")
	m.drag(x, y, bx, by) // 放在節點上（無效目標）
	m.wantMenu()
	m.tt.ClickAt(x, y) // 只點一下埠
	m.wantMenu()
	m.drag(x, y, -20, 100) // 畫布外
	m.wantMenu()
	m.ed.CanConnect = func(PortRef, PortRef) bool { return false }
	ix, iy := m.inPort("b")
	m.drag(x, y, ix, iy) // 被拒絕的埠
	m.wantMenu()
}

func TestConnectMenuSourceDeletedWhileOpen(t *testing.T) {
	m := connectHarness(t)
	x, y := m.outPort("c")
	m.drag(x, y, 100, 450)
	m.wantMenu("Add node")
	m.ed.SelectNode("c")
	m.ed.DeleteSelection()
	m.tt.Frame()
	m.wantMenu()
}

// 鍵盤的選單鍵沒有命中位置，不可沿用上一次右鍵的對象；minimap 上也沒有選單。
func TestContextMenuNoStaleTarget(t *testing.T) {
	m := menuHarness(t)
	m.ed.Minimap = true
	m.tt.Frame()
	ax, ay := m.header("a")
	m.rightClick(ax, ay)
	m.tt.Key(0, ui.KeyEscape)
	m.tt.Key(ui.Shift, ui.KeyF10)
	m.tt.Frame()
	m.wantMenu()
	m.rightClick(ax, ay)
	m.tt.Key(0, ui.KeyEscape)
	m.rightClick(960-12-20, 600-12-20)
	m.wantMenu()
}

func TestContextMenuFocusAfterRetarget(t *testing.T) {
	m := menuHarness(t)
	m.ed.SelectNode("c")
	ax, ay := m.header("a")
	m.rightClick(ax, ay)
	m.rightClick(100, 500)
	m.wantMenu("pane")
	m.tt.Key(0, ui.KeyEscape)
	m.tt.Frame()
	m.wantMenu()
	m.tt.Key(0, ui.KeyDelete)
	if m.g.Node("c") != nil {
		t.Error("Delete should reach the canvas")
	}
}
