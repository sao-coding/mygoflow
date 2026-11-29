package mygoflow

import (
	"image"
	"testing"

	"github.com/egoist/mygo/ui"
)

func rgbAt(img *image.RGBA, x, y int) ui.Color {
	r, g, b, _ := img.At(x, y).RGBA()
	return ui.RGB(uint8(r>>8), uint8(g>>8), uint8(b>>8))
}

// 預設的選取：只有一圈清楚的實線外框，沒有光暈。卡片外圍（外框之外）的像素選取前後完全相同；
// SelectedGlow 是選用的，開了才會在外圍多出柔光。
func TestSelectionHasNoGlowByDefault(t *testing.T) {
	outside := func(h *harness, n *Node) (pix []ui.Color) {
		img := h.tt.Image()
		w, hh := h.ed.NodeSize(n)
		x0, y0 := h.ed.GraphToScreen(n.X, n.Y)
		x1, y1 := h.ed.GraphToScreen(n.X+w, n.Y+hh)
		for d := 4; d <= 16; d += 3 { // 離卡片 4..16 螢幕 px 處（避開外框那一圈）
			pix = append(pix, rgbAt(img, int(x0)-d, int(y0+y1)/2), rgbAt(img, int(x1)+d, int(y0+y1)/2),
				rgbAt(img, int(x0+x1)/2, int(y0)-d), rgbAt(img, int(x0+x1)/2, int(y1)+d))
		}
		return
	}
	h := newHarness(t)
	h.ed.DisableGrid = true
	n := h.g.Node("c")
	h.tt.Frame()
	before := outside(h, n)
	h.ed.SelectNode("c")
	h.tt.Frame()
	after := outside(h, n)
	for i := range before {
		if before[i] != after[i] {
			t.Fatalf("選取不應在卡片外圍加光暈：第 %d 點 %+v → %+v", i, before[i], after[i])
		}
	}
	// 外框本身是強調色（Style.Selection）
	x0, y0 := h.ed.GraphToScreen(n.X, n.Y+120)
	found := false
	for dx := -2; dx <= 2; dx++ {
		if colorNear(rgbAt(h.tt.Image(), int(x0)+dx, int(y0)), h.ed.Style.Selection, 40) {
			found = true
		}
	}
	if !found {
		t.Error("選取外框應為強調色")
	}
	// 選用的光暈
	h.ed.NodeStyle.SelectedGlow = true
	h.tt.Frame()
	glow := outside(h, n)
	diff := false
	for i := range before {
		if before[i] != glow[i] {
			diff = true
		}
	}
	if !diff {
		t.Error("SelectedGlow=true 時外圍應多出柔光")
	}
}

// 選取外框的螢幕寬度不隨 zoom 改變（約 1.5px）。
func TestSelectionOutlineConstantScreenWidth(t *testing.T) {
	for _, z := range []float32{0.5, 1, 2} {
		h := newHarness(t)
		h.ed.DisableGrid = true
		h.ed.NodeStyle.NoShadow = true
		h.ed.Style.NodeBackground = ui.RGB(20, 20, 20)
		h.ed.Style.Background = ui.RGB(0, 0, 0)
		h.ed.Style.Selection = ui.RGB(255, 0, 255)
		n0 := h.g.Node("c")
		h.vp.Zoom, h.vp.PanX, h.vp.PanY = z, 480-(n0.X+100)*z, 300-(n0.Y+75)*z // 節點落在畫面中央
		n := h.g.Node("c")
		h.ed.SelectNode("c")
		h.tt.Frame()
		h.tt.Frame()
		x0, y0 := h.ed.GraphToScreen(n.X, n.Y+60/z*z) // 左緣中段
		_ = y0
		_, ym := h.ed.GraphToScreen(n.X, n.Y+75)
		cnt := 0
		for dx := -6; dx <= 6; dx++ {
			c := rgbAt(h.tt.Image(), int(x0)+dx, int(ym))
			if int(c.R) > 100 && int(c.B) > 100 && int(c.G) < 80 { // 洋紅
				cnt++
			}
		}
		if cnt < 1 || cnt > 3 {
			t.Errorf("zoom %v：選取外框的螢幕寬度應約 1.5px（1~3 個像素），實際 %d", z, cnt)
		}
	}
}

// 選取的邊：沒有光暈、改成強調色並稍微加粗。
func TestSelectedEdgeNoGlow(t *testing.T) {
	g, vp, e, tt := offsetPair(EdgeStraight, nil)
	e.Style.Edge = ui.RGB(255, 0, 0)
	e.Style.EdgeSelected = ui.RGB(0, 255, 255)
	vp.Zoom, vp.PanX, vp.PanY = 1, 40, 10
	tt.Frame()
	ed := g.Edges[0]
	rt, _ := e.edgeRoute(ed)
	x, y, ux, uy := rt.q.pointAt(rt.q.length() / 2)
	ox, oy := e.Origin()
	at := func(off float32) ui.Color {
		sx, sy := e.GraphToScreen(x-uy*off, y+ux*off)
		return rgbAt(tt.Image(), int(ox+sx), int(oy+sy))
	}
	bg := at(10)
	if !colorNear(at(0), ui.RGB(255, 0, 0), 40) {
		t.Fatalf("未選取：邊色: %+v", at(0))
	}
	e.SelectEdge(ed.ID)
	tt.Frame()
	if !colorNear(at(0), ui.RGB(0, 255, 255), 40) {
		t.Errorf("選取：應為強調色: %+v", at(0))
	}
	for _, off := range []float32{4, 6, 8} { // 垂直於邊 4~8px 處沒有光暈：與背景相同
		if c := at(off); !colorNear(c, bg, 3) {
			t.Errorf("選取的邊旁 %vpx 不應有光暈: %+v vs %+v", off, c, bg)
		}
	}
}
