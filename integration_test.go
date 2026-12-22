package mygoflow

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// 跨功能：子節點的上下緣埠與 SideAll 必須以絕對座標計算。
func TestChildVerticalPortsUseAbsolutePosition(t *testing.T) {
	h := subHarness(t, 0.8)
	k1, k2 := h.g.Node("k1"), h.g.Node("k2")
	k1.Outputs = []Port{{ID: "o", Side: SideBottom}}
	k2.Inputs = []Port{{ID: "i", Side: SideTop}}
	h.g.AddEdge(&Edge{ID: "e", From: PortRef{"k1", "o"}, To: PortRef{"k2", "i"}, Path: EdgeStep})
	h.tt.Frame()
	x0, y0, x1, y1, ok := h.ed.EdgeEndpoints("e")
	// 群組在 (100,100)；k1 (20,50) 140x110；k2 (300,200)。
	if !ok || !near2(x0, 190) || !near2(y0, 260) || !near2(x1, 470) || !near2(y1, 300) {
		t.Fatalf("端點 (%v,%v)→(%v,%v) ok=%v", x0, y0, x1, y1, ok)
	}
	if r := h.ed.nodeRect(k1); r != ([4]float32{120, 150, 260, 260}) {
		t.Errorf("nodeRect = %v", r)
	}
	// 從子節點的下緣埠拖曳到另一個子節點的上緣埠可以連線。
	h.g.Edges = nil
	h.tt.Frame()
	sx0, sy0 := h.ed.GraphToScreen(x0, y0)
	sx1, sy1 := h.ed.GraphToScreen(x1, y1)
	h.drag(sx0, sy0, sx1, sy1)
	if len(h.g.Edges) != 1 {
		t.Errorf("子節點間拖曳連線失敗：%d 條邊", len(h.g.Edges))
	}
}

// 群組本體蓋在邊的中點上時，邊 widget 仍可點擊。
func TestEdgeWidgetInsideGroupClickable(t *testing.T) {
	h := subHarness(t, 1)
	h.g.AddEdge(&Edge{ID: "e", From: PortRef{"k1", h.g.Node("k1").Outputs[0].ID}, To: PortRef{"k2", h.g.Node("k2").Inputs[0].ID}})
	h.ed.EdgeContent = func(c *ui.Context, e *Edge) {
		if ui.Button(c, "Remove").Clicked() {
			h.ed.RemoveEdge(e.ID)
		}
	}
	h.tt.Frame()
	h.tt.Frame()
	r, ok := h.tt.Find("Remove")
	if !ok {
		t.Fatal("找不到群組內的邊 widget")
	}
	h.tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
	h.tt.Frame()
	if len(h.g.Edges) != 0 {
		t.Error("群組內的邊 widget 點不到")
	}
	if !h.ed.Undo() || len(h.g.Edges) != 1 {
		t.Error("刪除應可復原")
	}
}

// 視口操作與 NodeToolbar 對子節點使用絕對座標；浮層蓋在群組上仍可點擊。
func TestViewportAndToolbarOnChildNode(t *testing.T) {
	h := subHarness(t, 1)
	clicked := 0
	h.ed.NodeToolbarPosition = ToolbarBottom
	h.ed.NodeToolbar = func(c *ui.Context, n *Node) {
		if ui.Button(c, "TB").Clicked() {
			clicked++
		}
	}
	h.ed.SelectNode("k1")
	h.ed.CenterOnNode("k1")
	h.tt.Frame()
	h.tt.Frame()
	w, hh := h.ed.CanvasSize()
	if gx, gy := h.ed.ScreenToGraph(w/2, hh/2); !near2(gx, 190) || !near2(gy, 205) { // k1 絕對中心
		t.Errorf("畫布中心 = (%v,%v)，應為 (190,205)", gx, gy)
	}
	r, ok := h.tt.Find("TB")
	if !ok {
		t.Fatal("找不到 toolbar")
	}
	if cx := r.X + r.W/2; cx < w/2-3 || cx > w/2+3 {
		t.Errorf("toolbar 中心 x = %v，應約為 %v", cx, w/2)
	}
	h.tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
	h.tt.Frame()
	if clicked != 1 || !h.ed.Selection().HasNode("k1") {
		t.Errorf("clicked=%d sel=%v", clicked, h.ed.Selection())
	}
}
