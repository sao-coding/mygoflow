package mygoflow

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// resizeHarness：c(360,340 200x150) 可縮放且已選取。
func resizeHarness(t *testing.T, zoom float32) *harness {
	h := newHarness(t)
	h.g.Edges = nil
	h.ed.History = &History{}
	h.ed.NodesResizable = true
	h.vp.Zoom, h.vp.PanX, h.vp.PanY = zoom, 480-460*zoom, 300-415*zoom // c 置中
	h.ed.SelectNode("c")
	h.tt.Frame()
	h.tt.Frame()
	return h
}

// corner 回傳節點某角/邊中點的視窗座標；fx、fy 為 0、0.5、1。
func (h *harness) corner(id ID, fx, fy float32) (float32, float32) {
	n := h.g.Node(id)
	x, y := h.g.NodePosition(n)
	w, hh := h.ed.NodeSize(n)
	return h.ed.GraphToScreen(x+w*fx, y+hh*fy)
}

// pull 從 (fx,fy) 把手拖曳 (dx,dy) 圖單位。
func (h *harness) pull(id ID, fx, fy, dx, dy float32) {
	x, y := h.corner(id, fx, fy)
	h.drag(x, y, x+dx*h.vp.Zoom, y+dy*h.vp.Zoom)
}

func (h *harness) wantRect(id ID, x, y, w, hh float32) {
	h.t.Helper()
	n := h.g.Node(id)
	if !near2(n.X, x) || !near2(n.Y, y) || !near2(n.W, w) || !near2(n.H, hh) {
		h.t.Errorf("%s = (%v,%v %vx%v)，應為 (%v,%v %vx%v)", id, n.X, n.Y, n.W, n.H, x, y, w, hh)
	}
}

func TestResizeCornersEdgesAndUndo(t *testing.T) {
	for _, z := range []float32{0.6, 1, 1.5} {
		h := resizeHarness(t, z)
		stops, steps := 0, 0
		h.ed.OnNodeResize = func(*Node) { steps++ }
		h.ed.OnNodeResizeStop = func(*Node) { stops++ }
		h.pull("c", 1, 1, 60, 40)
		h.wantRect("c", 360, 340, 260, 190)
		if stops != 1 || steps == 0 || len(h.chg) != 1 || h.chg[0].Kind != ChangeResize {
			t.Fatalf("z=%v stops=%d steps=%d chg=%+v", z, stops, steps, h.chg)
		}
		h.pull("c", 0, 0, -20, -10) // 左上：右下角固定
		h.wantRect("c", 340, 330, 280, 200)
		h.pull("c", 1, 0.5, 20, 99) // 右緣只改寬
		h.wantRect("c", 340, 330, 300, 200)
		h.pull("c", 0.5, 0, 99, 20) // 上緣只改高
		h.wantRect("c", 340, 350, 300, 180)
		for range 4 {
			h.ed.Undo()
		}
		h.wantRect("c", 360, 340, 200, 150)
		h.ed.Redo()
		h.wantRect("c", 360, 340, 260, 190)
		if s := h.nodeSel(); len(s) != 1 || s[0] != "c" {
			t.Errorf("選取應不變: %v", s)
		}
	}
}

// 下限：左/上拖到超過下限時，右/下緣仍固定。
func TestResizeMinimum(t *testing.T) {
	h := resizeHarness(t, 1.25)
	h.pull("c", 0, 0, 900, 900)
	h.wantRect("c", 480, 450, 80, 40)
	h.ed.Undo()
	h.g.Node("c").MinWidth, h.g.Node("c").MinHeight = 150, 100
	h.tt.Frame()
	h.pull("c", 0, 0, 900, 900)
	h.wantRect("c", 410, 390, 150, 100)
	h.pull("c", 1, 1, -900, -900)
	h.wantRect("c", 410, 390, 150, 100)
}

// 自動尺寸的節點：只固定拖過的軸，undo 回到自動。
func TestResizeAutoSizeUndoReturnsToAuto(t *testing.T) {
	h := resizeHarness(t, 1)
	n := h.g.Node("c")
	n.W, n.H = 0, 0
	h.tt.Frame()
	h.tt.Frame()
	w0, h0 := h.ed.NodeSize(n)
	h.pull("c", 1, 0.5, 80, 0)
	if !near2(n.W, w0+80) || n.H != 0 {
		t.Fatalf("W=%v H=%v (w0=%v)", n.W, n.H, w0)
	}
	h.pull("c", 0.5, 1, 0, 50)
	h.ed.Undo()
	h.ed.Undo()
	h.tt.Frame()
	if n.W != 0 || n.H != 0 {
		t.Fatalf("undo 應回到自動: %v %v", n.W, n.H)
	}
	if w, hh := h.ed.NodeSize(n); w != w0 || hh != h0 {
		t.Errorf("量測尺寸: %vx%v，原為 %vx%v", w, hh, w0, h0)
	}
}

func TestResizeCancelAndNoopDrag(t *testing.T) {
	h := resizeHarness(t, 0.8)
	x, y := h.corner("c", 0, 0)
	h.tt.Press(x, y)
	h.tt.Move(x-30, y-30)
	if h.g.Node("c").W <= 200 {
		t.Fatal("拖曳中應已變大")
	}
	h.tt.CancelPress()
	h.tt.Frame()
	h.wantRect("c", 360, 340, 200, 150)
	h.tt.Press(x, y)
	h.tt.Move(x-30, y-30)
	h.tt.Move(x, y)
	h.tt.Release(x, y)
	h.tt.Frame()
	h.wantRect("c", 360, 340, 200, 150)
	if len(h.chg) != 0 {
		t.Errorf("不應有變更: %+v", h.chg)
	}
}

func TestResizeParentKeepsChildrenInPlace(t *testing.T) {
	h := subHarness(t, 0.7)
	h.ed.NodesResizable = true
	h.ed.SelectNode("g")
	h.tt.Frame()
	kx, ky := h.g.NodePosition(h.g.Node("k1"))
	h.pull("g", 0, 0, -40, -30)
	h.wantRect("g", 60, 70, 640, 430)
	h.wantPos("k1", 60, 80)
	if x, y := h.g.NodePosition(h.g.Node("k1")); !near2(x, kx) || !near2(y, ky) {
		t.Errorf("子節點應原地不動: %v,%v", x, y)
	}
	if len(h.chg) != 1 || len(h.chg[0].Moves) != 2 {
		t.Fatalf("chg = %+v", h.chg)
	}
	h.ed.Undo()
	h.wantRect("g", 100, 100, 600, 400)
	h.wantPos("k1", 20, 50)
	h.ed.Redo()
	h.wantPos("k1", 60, 80)
	h.ed.Undo()
	// ExtentParent 的子節點擋住父節點的邊界
	h.g.Node("k1").Extent, h.g.Node("k2").Extent = ExtentParent, ExtentParent
	h.tt.Frame()
	h.pull("g", 0, 0, 900, 900)
	h.wantRect("g", 120, 150, 580, 350)
	h.wantPos("k1", 0, 0)
	h.pull("g", 1, 1, -900, -900)
	h.wantRect("g", 120, 150, 420, 260) // k2 右下角 = (440,310) 相對原父節點
}

func TestResizeSnapAndExtentParent(t *testing.T) {
	h := subHarness(t, 1.3)
	h.ed.NodesResizable = true
	k := h.g.Node("k2")
	k.Extent = ExtentParent
	h.ed.SelectNode("k2")
	h.tt.Frame()
	h.pull("k2", 1, 1, 900, 900)
	h.wantRect("k2", 300, 200, 300, 200)
	h.ed.SnapGrid = 50
	h.pull("k2", 0, 0, -23, -23)
	h.wantRect("k2", 300, 200, 300, 200)
	h.pull("k2", 0, 0, -80, -30)
	h.wantRect("k2", 200, 150, 400, 250)
}

// 把手在螢幕上大小固定：任何縮放下，角外 4px 仍按得到；游標形狀正確。
func TestResizeHandleScreenSizeAndCursor(t *testing.T) {
	for _, z := range []float32{0.3, 3} {
		h := resizeHarness(t, z)
		x, y := h.corner("c", 1, 1)
		if z == 3 { // 放大時角落在畫面外，改測左上角
			h.vp.PanX, h.vp.PanY = 100-360*z, 100-340*z
			h.tt.Frame()
			x, y = h.corner("c", 0, 0)
			x, y = x-4, y-4
		} else {
			x, y = x+4, y+4
		}
		h.tt.Move(x, y)
		if c := h.tt.Cursor(); c != ui.CursorResizeNWSE {
			t.Errorf("z=%v cursor=%v", z, c)
		}
		h.drag(x, y, x+10*z, y+10*z)
		if len(h.chg) != 1 || h.chg[0].Kind != ChangeResize {
			t.Errorf("z=%v chg=%+v", z, h.chg)
		}
	}
}

// 埠優先於把手；ReadOnly、未選取、未開啟時沒有把手。
func TestResizePortsWinAndDisabled(t *testing.T) {
	h := resizeHarness(t, 1)
	px, py := h.outPort("c")
	h.drag(px, py, px+80, py+40)
	h.wantRect("c", 360, 340, 200, 150)
	if len(h.chg) != 0 {
		t.Errorf("chg=%+v", h.chg)
	}
	ex, ey := h.corner("c", 1, 1)
	for name, set := range map[string]func(){
		"readonly": func() { h.ed.ReadOnly = true },
		"off":      func() { h.ed.ReadOnly, h.ed.NodesResizable = false, false },
		"unselected": func() {
			h.ed.NodesResizable = true
			h.ed.ClearSelection()
		},
	} {
		h.ed.ReadOnly, h.ed.NodesResizable = false, true
		h.ed.SelectNode("c")
		set()
		h.tt.Frame()
		h.drag(ex+3, ey+3, ex+40, ey+40)
		if n := h.g.Node("c"); n.W != 200 || n.H != 150 {
			t.Errorf("%s: 不應可縮放 %vx%v", name, n.W, n.H)
		}
	}
	// 逐節點開啟
	h.ed.ReadOnly, h.ed.NodesResizable = false, false
	h.g.Node("c").Resizable = true
	h.vp.PanX, h.vp.PanY = 480-460, 300-415
	h.ed.SelectNode("c")
	h.tt.Frame()
	h.pull("c", 1, 1, 30, 30)
	h.wantRect("c", 360, 340, 230, 180)
}
