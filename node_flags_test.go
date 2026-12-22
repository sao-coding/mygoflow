package mygoflow

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func flagHarness(t *testing.T, zoom float32) *harness {
	h := newHarness(t)
	h.ed.History = &History{}
	h.vp.Zoom = zoom
	h.tt.Frame()
	h.tt.Frame()
	return h
}

func TestNodeExtentClampsDragAndResize(t *testing.T) {
	for _, z := range []float32{0.7, 1.2} {
		h := flagHarness(t, z)
		h.ed.NodeExtent = ui.Rect{X: 0, Y: 0, W: 700, H: 600}
		h.dragBy("a", -500, -500)
		h.wantPos("a", 0, 0)
		h.dragBy("c", 900, 900)
		h.wantPos("c", 500, 450)
		h.ed.NodesResizable = true
		h.ed.SelectNode("a")
		h.tt.Frame()
		h.pull("a", 0, 0, -100, -100)
		h.wantRect("a", 0, 0, 200, 150)
		h.pull("a", 1, 1, 900, 900)
		h.wantRect("a", 0, 0, 700, 600)
	}
}

// 子節點的限制以絕對座標計。
func TestNodeExtentChildAbsolute(t *testing.T) {
	h := subHarness(t, 0.8)
	h.ed.NodeExtent = ui.Rect{X: 0, Y: 0, W: 560, H: 500}
	h.dragBy("k2", 900, 900)
	h.wantPos("k2", 320, 290) // 絕對 (420,390) = (560-140, 500-110)
}

func TestNoDrag(t *testing.T) {
	h := flagHarness(t, 1.25)
	h.g.Node("b").NoDrag = true
	h.tt.Frame()
	h.dragBy("b", 50, 50)
	h.wantPos("b", 360, 120)
	if !h.ed.Selection().HasNode("b") {
		t.Error("NoDrag 仍可選取")
	}
	h.ed.SelectNodes("a", "b")
	h.tt.Frame()
	h.dragBy("a", 30, 20)
	h.wantPos("a", 70, 80)
	h.wantPos("b", 360, 120)
	h.dragBy("b", 30, 20) // 按在 NoDrag 上：整組都不動
	h.wantPos("a", 70, 80)
	if len(h.chg) != 1 {
		t.Errorf("chg=%+v", h.chg)
	}
}

// NoDrag 子節點仍跟著父節點；NoDrag 父節點底下被選取的子節點仍可自己移動。
func TestNoDragInSubflow(t *testing.T) {
	h := subHarness(t, 1)
	h.g.Node("g").NoDrag = true
	h.ed.SelectNodes("g", "k1")
	h.tt.Frame()
	h.dragBy("k1", 30, 30)
	h.wantPos("g", 100, 100)
	h.wantPos("k1", 50, 80)
}

func TestNoSelect(t *testing.T) {
	h := flagHarness(t, 0.9)
	h.g.Node("b").NoSelect = true
	h.ed.SelectNode("a")
	h.tt.Frame()
	x, y := h.hdr("b")
	h.tt.ClickAt(x, y)
	h.tt.ClickAtWith(ui.Shift, x, y)
	if s := h.nodeSel(); len(s) != 1 || s[0] != "a" {
		t.Errorf("點擊不應改變選取: %v", s)
	}
	h.dragBy("b", 40, 30) // 仍可拖曳，且只拖自己
	h.wantPos("b", 400, 150)
	h.wantPos("a", 40, 60)
	h.ed.handleCanvas(ui.InputEvent{Kind: ui.InputPointerDown, Mods: ui.Shift, X: 1, Y: 1})
	h.ed.handleCanvas(ui.InputEvent{Kind: ui.InputPointerUp, X: 900, Y: 590})
	if s := h.ed.Selection(); s.HasNode("b") || !s.HasNode("a") || !s.HasNode("c") {
		t.Errorf("框選: %v", s.Nodes)
	}
}

func TestNoDelete(t *testing.T) {
	h := flagHarness(t, 1)
	h.g.Node("a").NoDelete = true
	h.ed.SelectNode("a")
	if h.ed.DeleteSelection() || len(h.g.Edges) != 1 || !h.ed.Selection().HasNode("a") || len(h.chg) != 0 {
		t.Fatalf("不可刪: %v %v", h.g.Edges, h.nodeSel())
	}
	h.ed.SelectNodes("a", "c")
	h.ed.DeleteSelection()
	if h.g.Node("a") == nil || h.g.Node("c") != nil || len(h.g.Edges) != 1 {
		t.Fatal("只刪 c")
	}
	e := h.g.Edges[0].ID
	h.ed.setSel(Selection{Nodes: []ID{"a"}, Edges: []ID{e}})
	h.ed.DeleteSelection()
	if h.g.Node("a") == nil || len(h.g.Edges) != 0 {
		t.Fatal("選取的邊要刪")
	}
	// 連到被刪節點的邊一併刪除
	h.ed.Undo()
	h.ed.SelectNode("b")
	h.ed.DeleteSelection()
	if len(h.g.Edges) != 0 || h.g.Node("a") == nil {
		t.Fatal("b 的邊要刪")
	}
}

// 受保護的子節點：父節點刪除後改掛到存活的祖先、絕對位置不變，且保留自己的子樹。
func TestNoDeleteChildOfDeletedParent(t *testing.T) {
	h := subHarness(t, 1)
	gg := child("k3", "k1", 5, 5)
	h.g.AddNode(gg)
	h.g.Node("k1").NoDelete = true
	h.g.AddEdge(&Edge{From: PortRef{"k1", "out"}, To: PortRef{"k2", "in"}})
	h.tt.Frame()
	h.ed.SelectNode("g")
	h.ed.DeleteSelection()
	if h.g.Node("g") != nil || h.g.Node("k2") != nil || h.g.Node("k1") == nil || h.g.Node("k3") == nil || len(h.g.Edges) != 0 {
		t.Fatalf("nodes=%d edges=%d", len(h.g.Nodes), len(h.g.Edges))
	}
	if h.g.Node("k1").ParentID != "" || h.g.Node("k3").ParentID != "k1" {
		t.Error("父子關係")
	}
	h.wantPos("k1", 120, 150)
	h.ed.Undo()
	if len(h.g.Nodes) != 4 || len(h.g.Edges) != 1 || h.g.Node("k1").ParentID != "g" {
		t.Fatal("undo")
	}
	h.wantPos("k1", 20, 50)
	h.ed.Redo()
	h.wantPos("k1", 120, 150)
}
