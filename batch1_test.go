package mygoflow

import (
	"testing"
	"time"
)

func TestGraphQueryHelpers(t *testing.T) {
	g := &Graph{}
	a := mkNode("a", 0, 0)
	b := mkNode("b", 250, 50)
	c := mkNode("c", 500, 100)
	d := mkNode("d", 100, 300)
	g.AddNode(a)
	g.AddNode(b)
	g.AddNode(c)
	g.AddNode(d)

	e1 := &Edge{ID: "e1", From: PortRef{"a", "out"}, To: PortRef{"b", "in"}}
	e2 := &Edge{ID: "e2", From: PortRef{"a", "out"}, To: PortRef{"b", "in"}} // duplicate pair to test deduplication
	e3 := &Edge{ID: "e3", From: PortRef{"b", "out"}, To: PortRef{"c", "in"}}
	e4 := &Edge{ID: "e4", From: PortRef{"d", "out"}, To: PortRef{"b", "in"}}
	g.AddEdge(e1)
	g.AddEdge(e2)
	g.AddEdge(e3)
	g.AddEdge(e4)

	inc := g.Incomers("b")
	if len(inc) != 2 || inc[0].ID != "a" || inc[1].ID != "d" {
		t.Fatalf("Incomers(b) = %v, want [a, d]", inc)
	}
	if len(g.Incomers("a")) != 0 {
		t.Fatalf("Incomers(a) should be empty")
	}

	out := g.Outgoers("a")
	if len(out) != 1 || out[0].ID != "b" {
		t.Fatalf("Outgoers(a) = %v, want [b]", out)
	}
	if len(g.Outgoers("c")) != 0 {
		t.Fatalf("Outgoers(c) should be empty")
	}

	ce := g.ConnectedEdges([]ID{"c", "d"})
	if len(ce) != 2 || ce[0].ID != "e3" || ce[1].ID != "e4" {
		t.Fatalf("ConnectedEdges([c, d]) = %v, want [e3, e4]", ce)
	}
	if len(g.ConnectedEdges(nil)) != 0 {
		t.Fatalf("ConnectedEdges(nil) should be empty")
	}

	ed := NewEditor(g, &Viewport{})
	x, y, w, h, ok := ed.NodesBounds([]ID{"a", "b"})
	if !ok || x != 0 || y != 0 || w != 450 || h != 200 {
		t.Fatalf("NodesBounds([a, b]) = (%v,%v,%v,%v,%v), want (0,0,450,200,true)", x, y, w, h, ok)
	}
	x, y, w, h, ok = ed.NodesBounds(nil)
	if !ok || x != 0 || y != 0 || w != 700 || h != 450 {
		t.Fatalf("NodesBounds(nil) = (%v,%v,%v,%v,%v), want (0,0,700,450,true)", x, y, w, h, ok)
	}
	if _, _, _, _, ok := ed.NodesBounds([]ID{"missing"}); ok {
		t.Fatalf("NodesBounds([missing]) should return ok=false")
	}
}

func TestElevateNodesAndEdgesOnSelect(t *testing.T) {
	// Two overlapping nodes: a at (40,60), b at (60,80).
	// Normally b is on top (built later). With ElevateNodesOnSelect and a selected, a is built last (on top)
	// so clicking the overlap hits a.
	h := newHarness(t, mkNode("a", 40, 60), mkNode("b", 60, 80))
	h.ed.ElevateNodesOnSelect = true
	h.ed.ElevateEdgesOnSelect = true
	h.ed.SelectNode("a")
	h.tt.Frame()

	var clicked ID
	h.ed.OnNodeClick = func(n *Node) { clicked = n.ID }
	// Overlap point (100, 100) is inside both a(40..240, 60..210) and b(60..260, 80..230)
	h.tt.ClickAt(100, 100)
	if clicked != "a" {
		t.Fatalf("expected elevated selected node 'a' to receive click, got %q", clicked)
	}

	// Verify ElevateEdgesOnSelect renders without panic when an edge is selected
	h.g.AddEdge(&Edge{ID: "e1", From: PortRef{"a", "out"}, To: PortRef{"b", "in"}})
	h.ed.SelectEdge("e1")
	h.tt.Frame()
}

func TestEventCallbacksClickDoubleClickContextMenu(t *testing.T) {
	h := newHarness(t)
	var nodeClick, nodeDbl, nodeCtx ID
	var edgeClick, edgeDbl, edgeCtx ID
	var paneCtx bool
	var paneX, paneY float32

	h.ed.OnNodeClick = func(n *Node) { nodeClick = n.ID }
	h.ed.OnNodeDoubleClick = func(n *Node) { nodeDbl = n.ID }
	h.ed.OnNodeContextMenu = func(n *Node, gx, gy float32) { nodeCtx = n.ID }
	h.ed.OnEdgeClick = func(e *Edge) { edgeClick = e.ID }
	h.ed.OnEdgeDoubleClick = func(e *Edge) { edgeDbl = e.ID }
	h.ed.OnEdgeContextMenu = func(e *Edge, gx, gy float32) { edgeCtx = e.ID }
	h.ed.OnPaneContextMenu = func(gx, gy float32) { paneCtx, paneX, paneY = true, gx, gy }

	// Single click on node a header
	hx, hy := h.header("a")
	h.tt.ClickAt(hx, hy)
	if nodeClick != "a" {
		t.Fatalf("OnNodeClick = %q, want 'a'", nodeClick)
	}

	// Double click on node a header (second click within double-click window)
	h.tt.Advance(50 * time.Millisecond)
	h.tt.ClickAt(hx, hy)
	if nodeDbl != "a" {
		t.Fatalf("OnNodeDoubleClick = %q, want 'a'", nodeDbl)
	}

	// Right-click on node a
	h.tt.RightClickAt(hx, hy)
	if nodeCtx != "a" {
		t.Fatalf("OnNodeContextMenu = %q, want 'a'", nodeCtx)
	}

	// Edge e1 midpoint
	h.tt.Advance(time.Second)
	mx, my := h.edgeMid(h.g.Edges[0])
	h.tt.ClickAt(mx, my)
	if edgeClick != "e1" {
		t.Fatalf("OnEdgeClick = %q, want 'e1'", edgeClick)
	}

	h.tt.Advance(50 * time.Millisecond)
	h.tt.ClickAt(mx, my)
	if edgeDbl != "e1" {
		t.Fatalf("OnEdgeDoubleClick = %q, want 'e1'", edgeDbl)
	}

	h.tt.RightClickAt(mx, my)
	if edgeCtx != "e1" {
		t.Fatalf("OnEdgeContextMenu = %q, want 'e1'", edgeCtx)
	}

	// Right-click on empty pane at (10, 10)
	h.tt.RightClickAt(10, 10)
	if !paneCtx || paneX != 10 || paneY != 10 {
		t.Fatalf("OnPaneContextMenu = (%v, %v, %v), want (true, 10, 10)", paneCtx, paneX, paneY)
	}
}

func TestNodeDragStartStopAndConnectStartEnd(t *testing.T) {
	h := newHarness(t)
	var dragStarts, dragStops int
	h.ed.OnNodeDragStart = func(nodes []*Node) { dragStarts += len(nodes) }
	h.ed.OnNodeDragStop = func(nodes []*Node) { dragStops += len(nodes) }

	// Plain click without movement should NOT fire drag start/stop
	hx, hy := h.header("a")
	h.tt.ClickAt(hx, hy)
	if dragStarts != 0 || dragStops != 0 {
		t.Fatalf("plain click fired drag callbacks: start=%d stop=%d", dragStarts, dragStops)
	}

	// Drag node a header
	h.drag(hx, hy, hx+50, hy+20)
	if dragStarts != 1 || dragStops != 1 {
		t.Fatalf("drag callbacks: start=%d stop=%d, want 1, 1", dragStarts, dragStops)
	}

	// Connect start & end (drop on empty space -> ok=false)
	var startRef PortRef
	var startOut bool
	var endCalled, endOK bool
	h.ed.OnConnectStart = func(from PortRef, isOutput bool) { startRef, startOut = from, isOutput }
	h.ed.OnConnectEnd = func(from PortRef, isOutput bool, gx, gy float32, ok bool) { endCalled, endOK = true, ok }

	ax, ay := h.outPort("a")
	h.drag(ax, ay, 500, 500)
	if startRef != (PortRef{"a", "out"}) || !startOut {
		t.Fatalf("OnConnectStart = (%v, %v), want ({a out}, true)", startRef, startOut)
	}
	if !endCalled || endOK {
		t.Fatalf("OnConnectEnd = (called=%v, ok=%v), want (true, false)", endCalled, endOK)
	}

	// Connect start & end (valid connection to c -> ok=true)
	endCalled, endOK = false, false
	cx, cy := h.inPort("c")
	h.drag(ax, ay, cx, cy)
	if !endCalled || !endOK {
		t.Fatalf("OnConnectEnd on valid connect = (called=%v, ok=%v), want (true, true)", endCalled, endOK)
	}
}

func TestAutoPanOnNodeDragAndConnect(t *testing.T) {
	h := newHarness(t)
	h.ed.AutoPanOnNodeDrag = true
	h.ed.AutoPanOnConnect = true
	h.ed.AutoPanMargin = 40
	h.ed.AutoPanSpeed = 10

	// Drag node a toward the right edge of the 960x600 canvas
	panBefore := h.vp.PanX
	hx, hy := h.header("a")
	h.drag(hx, hy, 950, hy)
	if h.vp.PanX >= panBefore {
		t.Fatalf("AutoPanOnNodeDrag did not pan left (PanX=%v, before=%v)", h.vp.PanX, panBefore)
	}

	// Reset viewport and test AutoPanOnConnect toward bottom edge (use node b, which is still inside canvas)
	h.vp.PanX, h.vp.PanY = 0, 0
	h.tt.Frame()
	panYBefore := h.vp.PanY
	bx, by := h.outPort("b")
	h.drag(bx, by, bx, 595)
	if h.vp.PanY >= panYBefore {
		t.Fatalf("AutoPanOnConnect did not pan up (PanY=%v, before=%v)", h.vp.PanY, panYBefore)
	}
}
