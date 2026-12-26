package mygoflow

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// center 回傳畫布中央對應的圖座標。
func center(h *harness) (float32, float32) {
	w, ch := h.ed.CanvasSize()
	return h.ed.ScreenToGraph(w/2, ch/2)
}

func close2(a, b float32) bool { return math.Abs(float64(a-b)) < 0.05 }

func TestSetCenterFitBoundsAndCenterOnNode(t *testing.T) {
	h := newHarness(t)
	h.tt.Frame() // 量測畫布
	h.ed.SetCenter(100, 200, 2)
	if x, y := center(h); !close2(x, 100) || !close2(y, 200) || h.vp.Zoom != 2 {
		t.Errorf("SetCenter: %v %v z=%v", x, y, h.vp.Zoom)
	}
	h.ed.SetCenter(0, 0, 100) // 夾在 MaxZoom
	if h.vp.Zoom != h.ed.MaxZoom {
		t.Errorf("zoom = %v", h.vp.Zoom)
	}
	h.ed.SetCenter(0, 0, 0.5)
	h.ed.CenterOnNode("b") // b = (360,120) 200x150
	if x, y := center(h); !close2(x, 460) || !close2(y, 195) || h.vp.Zoom != 0.5 {
		t.Errorf("CenterOnNode: %v %v z=%v", x, y, h.vp.Zoom)
	}
	h.ed.CenterOnNode("nope")
	if x, _ := center(h); !close2(x, 460) {
		t.Errorf("unknown node moved the view")
	}
	h.ed.FitBounds(ui.Rect{X: 1000, Y: 1000, W: 960, H: 200}, 0)
	if x, y := center(h); !close2(x, 1480) || !close2(y, 1100) || h.vp.Zoom != 1 {
		t.Errorf("FitBounds: %v %v z=%v", x, y, h.vp.Zoom)
	}
	h.ed.FitViewNodes([]ID{"c"}, 40)
	if x, y := center(h); !close2(x, 460) || !close2(y, 415) || !close2(h.vp.Zoom, (600-80)/150.0) {
		t.Errorf("FitViewNodes: %v %v z=%v", x, y, h.vp.Zoom)
	}
}

func TestViewportCallsBeforeMeasureAreNoops(t *testing.T) {
	g := &Graph{}
	g.AddNode(mkNode("a", 0, 0))
	vp := &Viewport{}
	e := NewEditor(g, vp)
	want := *vp
	e.FitView(10)
	e.SetCenter(5, 5, 2)
	e.CenterOnNode("a")
	e.Transition(time.Second).FitView(10)
	if *vp != want || e.anim.on {
		t.Errorf("viewport = %+v", *vp)
	}
}

func TestTransitionAnimatesAndEndsExactly(t *testing.T) {
	h := newHarness(t)
	h.tt.Frame()
	h.ed.FitViewNodes([]ID{"c"}, 40)
	target := *h.vp
	h.ed.SetCenter(100, 100, 1)
	h.tt.Frame()
	start := *h.vp
	n0 := h.count("viewport")
	h.ed.Transition(200*time.Millisecond).FitViewNodes([]ID{"c"}, 40)
	h.tt.Frame()
	if *h.vp != start {
		t.Fatalf("clock has not advanced, viewport moved: %+v", *h.vp)
	}
	if !h.tt.FramePending() {
		t.Fatal("no frame requested while animating")
	}
	h.tt.Advance(100 * time.Millisecond)
	mid := *h.vp
	if !(mid.Zoom > start.Zoom && mid.Zoom < target.Zoom) {
		t.Errorf("mid zoom %v not between %v and %v", mid.Zoom, start.Zoom, target.Zoom)
	}
	if h.count("viewport") <= n0+2 {
		t.Errorf("OnViewportChange not called per step: %d", h.count("viewport")-n0)
	}
	// 動畫中畫面也要重建：節點標題的螢幕位置跟著走
	r, ok := h.tt.Find("c")
	if sx, _ := h.ed.GraphToScreen(360, 340); !ok || r.X < sx || r.X > sx+40*h.vp.Zoom {
		t.Errorf("node not rebuilt with viewport: %+v %v", r, sx)
	}
	h.tt.Advance(150 * time.Millisecond)
	if *h.vp != target {
		t.Errorf("end = %+v, want %+v", *h.vp, target)
	}
	if h.tt.FramePending() {
		t.Error("still requesting frames after the animation")
	}
	n1 := h.count("viewport")
	h.tt.Advance(time.Second)
	if h.count("viewport") != n1 {
		t.Error("viewport changed after the animation")
	}
}

func TestTransitionFromButtonAfterCanvas(t *testing.T) {
	g := &Graph{}
	g.AddNode(mkNode("a", 500, 500))
	vp := &Viewport{}
	e := NewEditor(g, vp)
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Width(960).Height(500).Children(func() { e.View(c) })
		if ui.Button(c, "go").Clicked() {
			e.Transition(100 * time.Millisecond).CenterOnNode("a")
		}
	}, 960, 600)
	if err := tt.Click("go"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(200 * time.Millisecond)
	w, h := e.CanvasSize()
	if x, y := e.ScreenToGraph(w/2, h/2); !close2(x, 600) || !close2(y, 575) {
		t.Errorf("center = %v %v", x, y)
	}
}

func TestTransitionCancellation(t *testing.T) {
	cases := map[string]func(h *harness){
		"pan":     func(h *harness) { h.drag(900, 40, 920, 60) },
		"press":   func(h *harness) { h.tt.ClickAt(900, 40) },
		"scroll":  func(h *harness) { h.tt.Scroll(900, 40, 5, 5) },
		"zoomBy":  func(h *harness) { h.ed.ZoomBy(1.1) },
		"minimap": func(h *harness) { h.tt.ClickAt(960-100, 600-70) },
		"newCall": func(h *harness) { h.ed.SetCenter(0, 0, 1) },
		"direct":  func(h *harness) { h.vp.PanX += 7 },
	}
	for name, act := range cases {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			h.ed.Minimap = true
			h.tt.Frame()
			h.ed.Transition(time.Second).SetCenter(2000, 2000, 2)
			h.tt.Frame()
			h.tt.Advance(100 * time.Millisecond)
			act(h)
			h.tt.Frame()
			got := *h.vp
			h.tt.Advance(2 * time.Second)
			if *h.vp != got {
				t.Errorf("animation kept going: %+v -> %+v", got, *h.vp)
			}
			if h.tt.FramePending() {
				t.Error("frames still requested")
			}
		})
	}
}

func visibleRect(h *harness) (x0, y0, x1, y1 float32) {
	w, ch := h.ed.CanvasSize()
	x0, y0 = h.ed.ScreenToGraph(0, 0)
	x1, y1 = h.ed.ScreenToGraph(w, ch)
	return
}

func TestTranslateExtent(t *testing.T) {
	h := newHarness(t)
	h.ed.Minimap = true
	h.ed.TranslateExtent = ui.Rect{X: -500, Y: -500, W: 2000, H: 1600}
	h.tt.Frame()
	inside := func(what string) {
		t.Helper()
		x0, y0, x1, y1 := visibleRect(h)
		if x0 < -500.01 || y0 < -500.01 || x1 > 1500.01 || y1 > 1100.01 {
			t.Errorf("%s: visible %v %v %v %v", what, x0, y0, x1, y1)
		}
	}
	h.drag(900, 40, 5000, 5000)
	inside("drag pan")
	if x0, y0, _, _ := visibleRect(h); !close2(x0, -500) || !close2(y0, -500) {
		t.Errorf("not at the corner: %v %v", x0, y0)
	}
	h.tt.Scroll(900, 40, 9000, 9000)
	inside("scroll")
	h.ed.SetCenter(-9000, 9000, 1)
	inside("SetCenter")
	h.ed.ZoomBy(0.8)
	inside("ZoomBy")
	h.tt.ClickAt(960-13, 600-13)
	inside("minimap")
	h.ed.FitView(20)
	inside("FitView")
	h.ed.Transition(100*time.Millisecond).SetCenter(9000, 9000, 1)
	h.tt.Frame()
	h.tt.Advance(50 * time.Millisecond)
	inside("mid animation")
	h.tt.Advance(100 * time.Millisecond)
	inside("animation end")

	// 可見範圍比限制範圍大：置中
	h.ed.TranslateExtent = ui.Rect{X: 100, Y: 100, W: 50, H: 40}
	h.tt.Frame()
	if x, y := center(h); !close2(x, 125) || !close2(y, 120) {
		t.Errorf("not centred: %v %v", x, y)
	}
	h.drag(900, 40, 500, 300)
	if x, y := center(h); !close2(x, 125) || !close2(y, 120) {
		t.Errorf("drag moved a centred view: %v %v", x, y)
	}
}

func TestTranslateExtentAutoPan(t *testing.T) {
	h := newHarness(t)
	h.ed.AutoPanOnNodeDrag = true
	h.ed.TranslateExtent = ui.Rect{X: 0, Y: 0, W: 970, H: 610}
	h.tt.Frame()
	x, y := h.header("a")
	h.tt.Press(x, y)
	for i := 0; i < 10; i++ {
		h.tt.Move(955, 595-float32(i%2))
	}
	h.tt.Release(955, 595)
	if h.vp.PanX != -10 || h.vp.PanY != -10 {
		t.Errorf("pan = %v %v, want clamped to -10 -10", h.vp.PanX, h.vp.PanY)
	}
}
