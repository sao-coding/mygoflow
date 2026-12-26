package mygoflow

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// toolbarHarness 在節點工具列放一個按鈕，回傳點擊次數。
func toolbarHarness(t *testing.T) (*harness, *int) {
	h := newHarness(t)
	clicks := new(int)
	h.ed.NodeToolbar = func(c *ui.Context, n *Node) {
		if ui.Button(c, "Dup "+string(n.ID)).Clicked() {
			*clicks++
		}
	}
	h.tt.Frame()
	return h, clicks
}

func findText(t *testing.T, h *harness, s string) ui.Rect {
	t.Helper()
	r, ok := h.tt.Find(s)
	if !ok {
		t.Fatalf("%q not shown", s)
	}
	return r
}

func TestNodeToolbarShowsForSingleSelection(t *testing.T) {
	h, clicks := toolbarHarness(t)
	if h.tt.HasText("Dup ") {
		t.Fatal("toolbar without selection")
	}
	h.tt.ClickAt(h.header("a"))
	h.tt.Frame()
	r := findText(t, h, "Dup a")
	sx, sy := h.ed.GraphToScreen(140, 60) // a 的上緣中點
	if mid := r.X + r.W/2; !close2(mid, sx) || r.Y+r.H > sy-h.ed.NodeToolbarOffset+0.5 || r.Y+r.H < sy-30 {
		t.Errorf("toolbar %+v, node top (%v,%v)", r, sx, sy)
	}
	vp := *h.vp
	if err := h.tt.Click("Dup a"); err != nil {
		t.Fatal(err)
	}
	if *clicks != 1 || *h.vp != vp {
		t.Errorf("clicks=%d vp=%+v", *clicks, *h.vp)
	}
	if s := h.nodeSel(); len(s) != 1 || s[0] != "a" {
		t.Errorf("selection = %v", s)
	}
	h.ed.SelectNodes("a", "b")
	h.tt.Frame()
	if h.tt.HasText("Dup ") {
		t.Error("toolbar shown for multi selection")
	}
}

func TestNodeToolbarFollowsAndKeepsScreenSize(t *testing.T) {
	h, _ := toolbarHarness(t)
	h.ed.SelectNode("a")
	h.tt.Frame()
	r0 := findText(t, h, "Dup a")
	h.ed.SetCenter(140, 135, 2)
	h.tt.Frame()
	r1 := findText(t, h, "Dup a")
	sx, sy := h.ed.GraphToScreen(140, 60)
	if !close2(r1.W, r0.W) || !close2(r1.H, r0.H) || !close2(r1.X+r1.W/2, sx) || r1.Y+r1.H > sy {
		t.Errorf("zoomed toolbar %+v (was %+v), anchor %v %v", r1, r0, sx, sy)
	}
	x, y := h.header("a")
	h.drag(x, y, x+50, y+30)
	r2 := findText(t, h, "Dup a")
	if !close2(r2.X-r1.X, 50) || !close2(r2.Y-r1.Y, 30) {
		t.Errorf("toolbar did not follow drag: %+v -> %+v", r1, r2)
	}
}

func TestNodeToolbarPositions(t *testing.T) {
	h, _ := toolbarHarness(t)
	h.ed.SelectNode("a")
	x0, y0 := h.ed.GraphToScreen(40, 60)
	x1, y1 := h.ed.GraphToScreen(240, 210)
	h.ed.NodeToolbarOffset = 20
	for pos, ok := range map[ToolbarPosition]func(r ui.Rect) bool{
		ToolbarTop:    func(r ui.Rect) bool { return r.Y+r.H <= y0-19.5 },
		ToolbarBottom: func(r ui.Rect) bool { return r.Y >= y1+19.5 },
		ToolbarLeft:   func(r ui.Rect) bool { return r.X+r.W <= x0-19.5 },
		ToolbarRight:  func(r ui.Rect) bool { return r.X >= x1+19.5 },
	} {
		h.ed.NodeToolbarPosition = pos
		if pos == ToolbarLeft { // 讓左側有空間
			h.vp.PanX, x0, x1 = 300, x0+300, x1+300
		}
		h.tt.Frame()
		if r := findText(t, h, "Dup a"); !ok(r) {
			t.Errorf("position %d: %+v", pos, r)
		}
		if pos == ToolbarLeft {
			h.vp.PanX, x0, x1 = 0, x0-300, x1-300
		}
	}
}

func TestNodeToolbarShieldsCanvas(t *testing.T) {
	h, _ := toolbarHarness(t)
	h.ed.NodeToolbar = func(c *ui.Context, n *Node) {
		ui.Box(c).Size(300, 40).Children(func() { ui.Text(c, "bar") })
	}
	h.ed.SelectNode("c") // c 的工具列會蓋到 a→b 之間與 b 的下緣
	h.tt.Frame()
	r := findText(t, h, "bar")
	vp := *h.vp
	cx, cy := r.X+250, r.Y+r.H/2 // 工具列框內、遠離文字起點
	h.tt.Frame()
	h.drag(cx, cy, cx+40, cy+40)
	h.tt.Scroll(cx, cy, 10, 10)
	if s := h.nodeSel(); *h.vp != vp || len(s) != 1 || s[0] != "c" {
		t.Errorf("vp=%+v sel=%v", *h.vp, s)
	}
	// 工具列框外的空白畫布仍可平移（對齊用的透明框不擋輸入）
	h.drag(900, r.Y, 920, r.Y)
	if h.vp.PanX != 20 {
		t.Errorf("empty canvas blocked: %+v", *h.vp)
	}
}

// 在浮層上按右鍵不可觸發畫布（或 app 外層）的右鍵選單；浮層內的輸入框仍有自己的選單。
func TestRightClickOnOverlaysDoesNotReachMenusBeneath(t *testing.T) {
	h := newHarness(t)
	text, field := "", ui.Rect{}
	h.ed.NodeToolbar = func(c *ui.Context, _ *Node) { ui.Text(c, "TOOLBAR") }
	h.ed.Overlay = func(c *ui.Context) {
		h.ed.Panel(c, PanelTopRight, func() {
			ui.Text(c, "PANEL")
			field = ui.TextInput(c, &text).Width(120).Bounds()
		})
	}
	h.tt = ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Fill().Children(func() { h.ed.View(c) }).PopoverMenu(func(m *ui.Menu) { m.Item("beneath") })
	}, 960, 600)
	h.ed.SelectNode("a")
	h.tt.Frame()
	h.tt.Frame()
	right := func(s string) []string {
		r := field
		if s != "field" {
			r = findText(t, h, s)
		}
		h.tt.RightClickAt(r.X+r.W/2, r.Y+r.H/2)
		h.tt.Frame()
		return h.tt.Menu()
	}
	for _, s := range []string{"TOOLBAR", "PANEL"} {
		if got := right(s); len(got) != 0 {
			t.Errorf("%s 上開了底下的選單 %q", s, got)
			h.tt.Key(0, ui.KeyEscape)
			h.tt.Frame()
		}
	}
	if got := right("field"); len(got) == 0 || got[0] == "beneath" {
		t.Errorf("輸入框的選單 = %q", got)
	}
}
