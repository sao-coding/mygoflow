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
