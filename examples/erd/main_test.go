package main

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/sao-coding/mygoflow"
)

func settle(tt *ui.Tester) {
	for i := 0; i < 6; i++ {
		tt.Frame()
	}
}

// Smoke test: 7 tables / 7 foreign keys (one self-referencing); each edge lands on its column row; dragging a table
// across another flips the side automatically (SideBoth) while the edge stays on the same row; the diagram is read-only.
func TestERDSmoke(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.view, 1360, 800)
	settle(tt)

	for _, s := range []string{"users", "orders", "order_items", "reviews", "products", "categories", "employees", "user_id", "manager_id", "PK", "FK"} {
		if !tt.HasText(s) {
			t.Errorf("should show %q: %q", s, tt.Texts())
		}
	}
	if len(a.graph.Nodes) != 7 || len(a.graph.Edges) != 7 {
		t.Fatalf("want 7 tables and 7 foreign keys: %d/%d", len(a.graph.Nodes), len(a.graph.Edges))
	}
	if z := a.viewport.Zoom; z < 0.3 || z > 2 {
		t.Errorf("zoom after FitView: %v", z)
	}

	// Edge endpoints sit on the column row (screen coordinates: the Fit zoom is not 1 and the canvas is offset).
	_, oy := a.editor.Origin()
	rowCenter := func(text string) float32 {
		r, ok := tt.Find(text)
		if !ok {
			t.Fatalf("cannot find %q", text)
		}
		return r.Y + r.H/2
	}
	// order_id and category_id each appear once in the whole diagram.
	for _, c := range []struct{ id, col string }{{"fk_order_items_order_id", "order_id"}, {"fk_products_category_id", "category_id"}} {
		_, ay, _, _, ok := a.editor.EdgeEndpoints(mygoflow.ID(c.id))
		if !ok {
			t.Fatalf("%s endpoints", c.id)
		}
		_, sy := a.editor.GraphToScreen(0, ay)
		if d := oy + sy - rowCenter(c.col); d > 2 || d < -2 {
			t.Errorf("%s: the edge end is %.1f px off the column row", c.id, d)
		}
	}
	// The referenced end is the "id" row (row 0) of the parent table.
	for _, ed := range a.graph.Edges {
		parent := a.graph.Node(ed.To.Node)
		_, _, _, by, ok := a.editor.EdgeEndpoints(ed.ID)
		if !ok || by != parent.Y+rowY(0) {
			t.Errorf("%s should end on the parent's id row: %v vs %v", ed.ID, by, parent.Y+rowY(0))
		}
	}

	// Drag orders to the left of users: orders.user_id → users.id flips to "orders right side → users left side".
	ed := mygoflow.ID("fk_orders_user_id")
	users, orders := a.graph.Node("users"), a.graph.Node("orders")
	ax, ay, bx, _, _ := a.editor.EdgeEndpoints(ed)
	if ax != orders.X || bx != users.X+nodeW {
		t.Fatalf("orders is right of users: want left(orders)->right(users): %v %v", ax, bx)
	}
	r, ok := tt.Find("orders")
	if !ok {
		t.Fatal("orders header")
	}
	z := a.viewport.Zoom
	x0 := orders.X
	tt.Press(r.X+r.W/2, r.Y+r.H/2)
	tt.Move(r.X+r.W/2-480*z/2, r.Y+r.H/2)
	tt.Move(r.X+r.W/2-480*z, r.Y+r.H/2)
	tt.Release(r.X+r.W/2-480*z, r.Y+r.H/2)
	settle(tt)
	if orders.X > x0-400 {
		t.Fatalf("orders should have moved left: %v -> %v", x0, orders.X)
	}
	ax2, ay2, bx2, _, _ := a.editor.EdgeEndpoints(ed)
	if ax2 != orders.X+nodeW || bx2 != users.X {
		t.Errorf("after the move the edge should flip sides: %v %v (orders.X=%v)", ax2, bx2, orders.X)
	}
	if ay2 != ay {
		t.Errorf("the edge must stay on the same row: %v vs %v", ay2, ay)
	}

	// The self-referencing FK leaves and re-enters on the same side.
	sx0, _, sx1, _, ok := a.editor.EdgeEndpoints("fk_employees_manager_id")
	if !ok || sx0 != sx1 {
		t.Errorf("self-reference should use one side: %v %v", sx0, sx1)
	}

	// Read-only: deleting is ignored.
	a.editor.SelectEdge(ed)
	tt.Frame()
	tt.Key(0, ui.KeyDelete)
	if a.editor.DeleteSelection() || len(a.graph.Edges) != 7 {
		t.Errorf("a read-only diagram must not delete edges: %d", len(a.graph.Edges))
	}
}
