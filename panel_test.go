package mygoflow

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestPanelPositions(t *testing.T) {
	h := newHarness(t)
	names := map[PanelPosition]string{
		PanelTopLeft: "tl", PanelTopCenter: "tc", PanelTopRight: "tr",
		PanelBottomLeft: "bl", PanelBottomCenter: "bc", PanelBottomRight: "br",
		PanelLeftCenter: "lc", PanelRightCenter: "rc",
	}
	h.ed.Overlay = func(c *ui.Context) {
		for p, s := range names {
			c.Key(s)
			h.ed.Panel(c, p, func() { ui.Box(c).Size(40, 20).Label(s) })
		}
	}
	h.tt.Frame()
	// 期望的左上角（畫布 960x600、邊距 12）
	want := map[string][2]float32{
		"tl": {12, 12}, "tc": {460, 12}, "tr": {908, 12},
		"bl": {12, 568}, "bc": {460, 568}, "br": {908, 568},
		"lc": {12, 290}, "rc": {908, 290},
	}
	for s, w := range want {
		r := findText(t, h, s)
		if !close2(r.X, w[0]) || !close2(r.Y, w[1]) {
			t.Errorf("%s at %v,%v want %v", s, r.X, r.Y, w)
		}
	}
	h.ed.Minimap = true
	h.tt.Frame()
	if r := findText(t, h, "br"); r.Y+r.H > 600-12-h.ed.MinimapSize[1] {
		t.Errorf("bottom-right panel overlaps the minimap: %+v", r)
	}
}

// 面板蓋在節點與邊上：點擊、拖曳、右鍵、捲動都不能穿透。
func TestPanelShieldsNodesAndEdges(t *testing.T) {
	h := newHarness(t)
	clicks := 0
	h.ed.OnPaneContextMenu = func(float32, float32) { h.logf("paneMenu") }
	h.ed.OnNodeContextMenu = func(*Node, float32, float32) { h.logf("nodeMenu") }
	h.ed.OnEdgeClick = func(*Edge) { h.logf("edgeClick") }
	h.ed.Overlay = func(c *ui.Context) {
		h.ed.Panel(c, PanelTopLeft, func() {
			ui.Box(c).Size(600, 300).Label("big").Children(func() {
				if ui.Button(c, "Go").Clicked() {
					clicks++
				}
			})
		})
	}
	h.tt.Frame()
	h.ed.SelectNode("c")
	h.tt.Frame()
	vp := *h.vp
	ax, ay := h.header("a") // a 的標題列在面板下
	mx, my := h.edgeMid(h.g.Edges[0])
	h.drag(ax, ay, ax+60, ay+40)
	h.tt.ClickAt(mx, my)
	h.tt.RightClickAt(ax, ay)
	h.tt.RightClickAt(500, 290)
	h.drag(500, 290, 540, 320)
	h.tt.Scroll(500, 290, 10, 10)
	if err := h.tt.Click("Go"); err != nil {
		t.Fatal(err)
	}
	a := h.g.Node("a")
	if clicks != 1 || a.X != 40 || a.Y != 60 || *h.vp != vp {
		t.Errorf("clicks=%d a=%v,%v vp=%+v", clicks, a.X, a.Y, *h.vp)
	}
	if s := h.ed.Selection(); len(s.Nodes) != 1 || s.Nodes[0] != "c" || len(s.Edges) != 0 {
		t.Errorf("selection = %+v", s)
	}
	if n := h.count("paneMenu") + h.count("nodeMenu") + h.count("edgeClick"); n != 0 {
		t.Errorf("events leaked through: %v", h.events)
	}
	// 面板外的空白畫布照常平移、清除選取
	h.drag(900, 40, 930, 60)
	if h.vp.PanX != 30 || h.vp.PanY != 20 || len(h.nodeSel()) != 0 {
		t.Errorf("canvas blocked: %+v %v", *h.vp, h.nodeSel())
	}
}

// 面板裡的捲動容器仍能用滾輪捲動。
func TestPanelScrollContainer(t *testing.T) {
	h := newHarness(t)
	h.ed.Overlay = func(c *ui.Context) {
		h.ed.Panel(c, PanelTopRight, func() {
			ui.Scroll(c).Size(150, 100).Children(func() {
				for _, s := range []string{"r0", "r1", "r2", "r3", "r4", "r5", "r6", "r7", "r8", "r9"} {
					ui.Box(c).Height(30).Shrink(0).Children(func() { ui.Text(c, s) })
				}
			})
		})
	}
	h.tt.Frame()
	r0 := findText(t, h, "r0")
	vp := *h.vp
	h.tt.Scroll(r0.X+5, r0.Y+5, 0, 20)
	h.tt.Frame()
	if r := findText(t, h, "r0"); r.Y >= r0.Y && r.H >= r0.H {
		t.Errorf("list did not scroll: %+v -> %+v", r0, r)
	}
	if *h.vp != vp {
		t.Errorf("canvas panned: %+v", *h.vp)
	}
}

func controlsHarness(t *testing.T) *harness {
	h := newHarness(t)
	h.ed.Controls = true
	h.ed.Minimap = true
	h.ed.OnLockChange = func(l bool) { h.logf("lock %v", l) }
	h.tt.Frame()
	h.tt.Frame()
	return h
}

func click(t *testing.T, h *harness, label string) {
	t.Helper()
	if err := h.tt.Click(label); err != nil {
		t.Fatal(err)
	}
}

func TestControlsZoomAndFit(t *testing.T) {
	h := controlsHarness(t)
	h.ed.SelectNode("a")
	click(t, h, "Zoom in")
	if !close2(h.vp.Zoom, 1.2) {
		t.Errorf("zoom = %v", h.vp.Zoom)
	}
	click(t, h, "Zoom out")
	click(t, h, "Zoom out")
	if !close2(h.vp.Zoom, 1/1.2) {
		t.Errorf("zoom = %v", h.vp.Zoom)
	}
	click(t, h, "Fit view")
	want := *h.vp
	h.ed.FitView(40)
	if *h.vp != want {
		t.Errorf("Fit view = %+v want %+v", want, *h.vp)
	}
	if s := h.nodeSel(); len(s) != 1 || s[0] != "a" {
		t.Errorf("selection = %v", s)
	}
}

func TestControlsDisabledAtZoomLimits(t *testing.T) {
	h := controlsHarness(t)
	h.ed.MaxZoom, h.ed.MinZoom = 1.2, 0.9
	click(t, h, "Zoom in")
	h.tt.Frame()
	in, ok := h.tt.Access("Zoom in")
	if !ok || !in.Disabled {
		t.Errorf("Zoom in should be disabled at max: %+v", in)
	}
	if out, _ := h.tt.Access("Zoom out"); out.Disabled {
		t.Error("Zoom out disabled")
	}
	h.ed.ZoomBy(0.1)
	h.tt.Frame()
	if out, _ := h.tt.Access("Zoom out"); !out.Disabled {
		t.Error("Zoom out should be disabled at min")
	}
}

func TestControlsLock(t *testing.T) {
	h := controlsHarness(t)
	click(t, h, "Lock")
	h.tt.Frame()
	if !h.ed.ReadOnly || h.count("lock true") != 1 {
		t.Fatalf("readonly=%v events=%v", h.ed.ReadOnly, h.events)
	}
	// 鎖定後拉不出新連線
	x0, y0 := h.outPort("a")
	x1, y1 := h.inPort("c")
	h.drag(x0, y0, x1, y1)
	if len(h.g.Edges) != 1 {
		t.Errorf("connected while locked")
	}
	click(t, h, "Unlock")
	if h.ed.ReadOnly || h.count("lock false") != 1 {
		t.Errorf("readonly=%v", h.ed.ReadOnly)
	}
}

func TestControlsPlacementAndFlags(t *testing.T) {
	h := controlsHarness(t)
	in, _ := h.tt.Access("Zoom in")
	lock, _ := h.tt.Access("Lock")
	if in.Bounds.X > 40 || lock.Bounds.Y < 500 || lock.Bounds.Y <= in.Bounds.Y {
		t.Errorf("default should be a column at bottom-left: %+v %+v", in.Bounds, lock.Bounds)
	}
	mmLeft := 960 - 12 - h.ed.MinimapSize[0]
	for _, p := range []PanelPosition{PanelBottomLeft, PanelBottomRight} {
		h.ed.ControlsPosition, h.ed.ControlsHorizontal = p, true
		h.tt.Frame()
		for _, l := range []string{"Zoom in", "Zoom out", "Fit view", "Lock"} {
			a, ok := h.tt.Access(l)
			b := a.Bounds
			if !ok || b.X+b.W > mmLeft && b.Y+b.H > 600-12-h.ed.MinimapSize[1] {
				t.Errorf("position %d: %s overlaps minimap: %+v", p, l, b)
			}
		}
	}
	h.ed.ControlsHideZoom, h.ed.ControlsHideLock = true, true
	h.tt.Frame()
	for l, want := range map[string]bool{"Zoom in": false, "Zoom out": false, "Fit view": true, "Lock": false} {
		if _, ok := h.tt.Access(l); ok != want {
			t.Errorf("%s shown=%v", l, ok)
		}
	}
}

// 點控制列不搶焦點：之後 Delete 仍作用在選取上。
func TestControlsKeepShortcuts(t *testing.T) {
	h := controlsHarness(t)
	h.tt.ClickAt(h.header("c"))
	click(t, h, "Zoom in")
	h.tt.Key(0, ui.KeyDelete)
	if h.g.Node("c") != nil {
		t.Error("Delete ignored after clicking a control button")
	}
}

// 面板裡的文字框照常取得焦點與輸入。
func TestPanelTextInput(t *testing.T) {
	h := newHarness(t)
	text := ""
	h.ed.Overlay = func(c *ui.Context) {
		h.ed.Panel(c, PanelTopRight, func() { ui.TextInput(c, &text).Label("search") })
	}
	h.tt.Frame()
	h.ed.SelectNode("c")
	if err := h.tt.Click("search"); err != nil {
		t.Fatal(err)
	}
	h.tt.Type("ab")
	h.tt.Key(0, ui.KeyBackspace)
	if text != "a" || h.g.Node("c") == nil {
		t.Errorf("text=%q node c=%v", text, h.g.Node("c"))
	}
}

// 圖示要畫得出來（深色與淺色樣式都和按鈕底色不同）。
func TestControlsIconsPainted(t *testing.T) {
	for name, st := range map[string]Style{"dark": DarkStyle(), "light": LightStyle()} {
		h := controlsHarness(t)
		h.ed.Style = st
		h.tt.Frame()
		img := h.tt.Image()
		for _, l := range []string{"Zoom in", "Zoom out", "Fit view", "Lock"} {
			a, _ := h.tt.Access(l)
			b := a.Bounds
			n := 0
			for y := int(b.Y) + 4; y < int(b.Y+b.H)-4; y++ {
				for x := int(b.X) + 4; x < int(b.X+b.W)-4; x++ {
					if !colorNear(rgbAt(img, x, y), st.NodeBackground, 40) {
						n++
					}
				}
			}
			if n < 8 {
				t.Errorf("%s: icon %q not visible (%d px)", name, l, n)
			}
		}
	}
}
