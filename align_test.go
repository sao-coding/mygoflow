package mygoflow

import (
	"image/color"
	"testing"
)

// helperHarness：t(100,100 200x100) 是目標，m(400,400 100x60) 用來拖曳。畫布 960x600，節點皆在視口內。
func helperHarness(t *testing.T, zoom float32, extra ...*Node) *harness {
	nodes := append([]*Node{sized("t", 100, 100, 200, 100), sized("m", 400, 320, 80, 60)}, extra...)
	h := newHarness(t, nodes...)
	h.g.Edges = nil
	h.ed.History = &History{}
	h.ed.HelperLines = true
	h.vp.Zoom = zoom
	h.tt.Frame()
	h.tt.Frame()
	return h
}

func sized(id ID, x, y, w, hh float32) *Node {
	return &Node{ID: id, Title: string(id), X: x, Y: y, W: w, H: hh, Data: &nd{}}
}

// hold 按住節點標題列並把指標移動 (dx,dy) 圖單位，不放開；回傳指標的視窗座標。
func (h *harness) hold(id ID, dx, dy float32) (float32, float32) {
	x, y := h.hdr(id)
	h.tt.Press(x, y)
	x, y = x+dx*h.vp.Zoom, y+dy*h.vp.Zoom
	h.tt.Move(x, y)
	h.tt.Frame()
	return x, y
}

func (h *harness) lines(axis int) (res []float32) {
	for _, l := range h.ed.helpers.lines {
		if l.axis == axis {
			res = append(res, l.pos)
		}
	}
	return
}

func wantFloats(t *testing.T, what string, got []float32, want ...float32) {
	t.Helper()
	ok := len(got) == len(want)
	for i := 0; ok && i < len(got); i++ {
		ok = near2(got[i], want[i])
	}
	if !ok {
		t.Errorf("%s = %v，應為 %v", what, got, want)
	}
}

func TestHelperLinesOffByDefault(t *testing.T) {
	h := helperHarness(t, 1)
	h.ed.HelperLines = false
	if NewEditor(h.g, h.vp).HelperLines {
		t.Fatal("HelperLines 應預設關閉")
	}
	h.hold("m", -297, 0)
	h.wantPos("m", 103, 320)
	if len(h.ed.helpers.lines) != 0 {
		t.Errorf("關閉時不應有輔助線: %v", h.ed.helpers.lines)
	}
}

// 吸附距離以螢幕 px 計：任何縮放下，4px 內吸附、7px 不吸附。
func TestHelperSnapDistanceIsScreenPixels(t *testing.T) {
	for _, z := range []float32{0.5, 1, 1.6} {
		h := helperHarness(t, z)
		h.hold("m", -300+4/z, 0)
		h.wantPos("m", 100, 320)
		wantFloats(t, "垂直線", h.lines(0), 100)
		wantFloats(t, "水平線", h.lines(1))

		h = helperHarness(t, z)
		h.hold("m", -300-7/z, 0)
		h.wantPos("m", 100-7/z, 320)
		wantFloats(t, "超出距離的垂直線", h.lines(0))
	}
}

// 起緣、中線、末緣都能對齊，也能對齊到對方的另一側邊緣。
func TestHelperAnchors(t *testing.T) {
	for _, c := range []struct{ x, want, line float32 }{
		{102, 100, 100}, // 左對左
		{162, 160, 200}, // 中對中
		{218, 220, 300}, // 右對右
		{302, 300, 300}, // 左對右
		{22, 20, 100},   // 右對左
	} {
		h := helperHarness(t, 1)
		h.hold("m", c.x-400, 0)
		h.wantPos("m", c.want, 320)
		wantFloats(t, "垂直線", h.lines(0), c.line)
	}
}

// 吸附由原始指標位移計算：小步移動不會黏住，也不累積誤差；放開後線消失，一筆 undo。
func TestHelperNoStickAndRelease(t *testing.T) {
	h := helperHarness(t, 1)
	x, y := h.hdr("m")
	h.tt.Press(x, y)
	for _, s := range []struct{ raw, want float32 }{
		{108, 108}, {104, 100}, {102, 100}, {99, 100}, {96, 100}, {94, 94}, {97, 100}, {110, 110}, {103, 100},
	} {
		h.tt.Move(x+s.raw-400, y)
		h.tt.Frame()
		h.wantPos("m", s.want, 320)
	}
	h.tt.Release(x-297, y)
	h.tt.Frame()
	if len(h.ed.helpers.lines) != 0 {
		t.Errorf("放開後線應消失: %v", h.ed.helpers.lines)
	}
	if len(h.chg) != 1 {
		t.Fatalf("chg = %d", len(h.chg))
	}
	h.ed.Undo()
	h.wantPos("m", 400, 320)
	h.ed.Redo()
	h.wantPos("m", 100, 320)
}

func TestHelperCancelClears(t *testing.T) {
	h := helperHarness(t, 1)
	h.hold("m", -298, 0)
	if len(h.ed.helpers.lines) == 0 {
		t.Fatal("應有輔助線")
	}
	h.tt.CancelPress()
	h.tt.Frame()
	h.wantPos("m", 400, 320)
	if len(h.ed.helpers.lines) != 0 || len(h.chg) != 0 {
		t.Errorf("取消後: lines=%v chg=%v", h.ed.helpers.lines, h.chg)
	}
}

// 指標沒有移動時不吸附。
func TestHelperNoJumpWithoutMovement(t *testing.T) {
	h := helperHarness(t, 1)
	h.g.Node("m").X = 103
	h.tt.Frame()
	h.hold("m", 0, 0)
	h.wantPos("m", 103, 320)
}

// 兩軸獨立：命中的軸用輔助線，另一軸落回 SnapGrid。
func TestHelperWithSnapGrid(t *testing.T) {
	h := helperHarness(t, 1)
	h.ed.SnapGrid = 30
	h.hold("m", -298, -47) // x=102 命中 100（格點為 90）；y=273 無目標 → 270
	h.wantPos("m", 100, 270)
	wantFloats(t, "垂直線", h.lines(0), 100)
	wantFloats(t, "水平線", h.lines(1))
}

// 多選以整體外框對齊，位移相同。
func TestHelperGroupBox(t *testing.T) {
	h := helperHarness(t, 1, sized("m2", 560, 420, 80, 60))
	h.ed.SelectNodes("m", "m2")
	h.tt.Frame()
	// 整體外框 x: 400..640、中線 520。拖到中線距 t 的中線 200 三 px；m、m2 自身的基準都不在範圍內。
	h.hold("m", -317, 0)
	h.wantPos("m", 80, 320)
	h.wantPos("m2", 240, 420)
	wantFloats(t, "垂直線", h.lines(0), 200)
}

// 拖曳中的節點、子孫、祖先與看不見的節點都不是目標。
func TestHelperExcludedTargets(t *testing.T) {
	group := sized("g", 500, 50, 400, 300)
	kid := child("k", "g", 50, 80)
	grand := child("kk", "k", 7, 40)
	far := sized("far", 103, 2000, 100, 60)
	h := helperHarness(t, 1, group, kid, grand, far)
	moving := func(id ID) []bounds {
		h.ed.drag.origin = map[ID][2]float32{id: {}}
		return h.ed.helperTargets()
	}
	if n := len(moving("k")); n != 2 { // t、m；排除自己、子 kk、祖先 g、視口外的 far
		t.Errorf("targets = %d", n)
	}
	if n := len(moving("m")); n != 4 { // t、g、k、kk
		t.Errorf("targets = %d", n)
	}
	h.ed.drag.origin = nil
	// far 的左緣 103 看不見，拖到 108 不可吸附過去。
	h.hold("m", -292, 0)
	h.wantPos("m", 108, 320)
}

// 子節點：以絕對座標對齊、以相對座標儲存；ExtentParent 夾住後不對齊就不畫線。
func TestHelperChildNodeAndExtent(t *testing.T) {
	group := sized("g", 500, 50, 400, 300)
	kid := child("k", "g", 50, 80)
	h := helperHarness(t, 1, group, kid)
	h.hold("k", -248, 0) // 絕對 x 550 → 302，吸附到 t 的右緣 300 = 相對 -200
	h.wantPos("k", -200, 80)
	wantFloats(t, "垂直線", h.lines(0), 300, 440) // 440：k 的右緣同時對上 m 的中線

	h = helperHarness(t, 1, sized("g", 500, 50, 400, 300), child("k", "g", 50, 80))
	h.g.Node("k").Extent = ExtentParent
	h.tt.Frame()
	h.hold("k", -248, 0)
	h.wantPos("k", 0, 80)
	wantFloats(t, "夾限後的垂直線", h.lines(0))
}

func TestHelperNodeExtentLast(t *testing.T) {
	h := helperHarness(t, 1)
	h.ed.NodeExtent.X, h.ed.NodeExtent.Y, h.ed.NodeExtent.W, h.ed.NodeExtent.H = 104, 0, 800, 600
	h.hold("m", -298, 0)
	h.wantPos("m", 104, 320)
	wantFloats(t, "垂直線", h.lines(0))
}

// auto-pan 平移後，位置仍由指標決定並能吸附。
func TestHelperWithAutoPan(t *testing.T) {
	h := helperHarness(t, 1)
	h.ed.AutoPanOnNodeDrag = true
	h.ed.AutoPanMargin, h.ed.AutoPanSpeed = 40, 10
	x, y := h.hdr("m")
	h.tt.Press(x, y)
	h.tt.Move(955, y)
	h.tt.Frame()
	if h.vp.PanX >= 0 {
		t.Fatalf("PanX = %v", h.vp.PanX)
	}
	// 指標回到目標圖座標 102 對應的螢幕位置（按下時指標在節點內 x+60）。
	h.tt.Move(102+60+h.vp.PanX, y)
	h.tt.Frame()
	h.wantPos("m", 100, 320)
	wantFloats(t, "垂直線", h.lines(0), 100)
}

// 輔助線真的畫在畫面上：細線（含反鋸齒）、使用 Style.HelperLine，放開後消失。
func TestHelperLinePixels(t *testing.T) {
	for _, z := range []float32{0.6, 1, 1.5} {
		h := helperHarness(t, z)
		h.vp.PanX, h.vp.PanY = 30, 10
		h.ed.Style.HelperLine = LightStyle().HelperLine
		h.tt.Frame()
		x, y := h.hold("m", -298, 0)
		count := func() (n int) {
			img := h.tt.Image()
			sx, sy := h.ed.GraphToScreen(100, 260) // t 與 m 之間的線段
			s := float32(img.Bounds().Dx()) / 960
			for dx := -3; dx <= 3; dx++ {
				got := color.RGBAModel.Convert(img.At(int(sx*s)+dx, int(sy*s))).(color.RGBA)
				if int(got.R)-int(got.G) > 50 { // 洋紅色（背景與格點是灰藍）
					n++
				}
			}
			return
		}
		if n := count(); n < 1 || n > 4 {
			t.Errorf("z=%v 線寬像素 = %d", z, n)
		}
		h.tt.Release(x, y)
		h.tt.Frame()
		if n := count(); n != 0 {
			t.Errorf("z=%v 放開後仍有 %d 個像素", z, n)
		}
	}
}

// ---- 對齊與分佈 ----

// arrangeHarness：a、b 是根節點；k 是群組 g 的子節點。絕對位置 a(100,100 100x40)、b(300,200 60x80)、k(520,390)。
func arrangeHarness(t *testing.T) *harness {
	k := child("k", "g", 20, 90)
	k.W, k.H = 80, 50
	h := newHarness(t, sized("a", 100, 100, 100, 40), sized("b", 300, 200, 60, 80), sized("g", 500, 300, 300, 200), k)
	h.g.Edges = nil
	h.ed.History = &History{}
	h.ed.SelectNodes("a", "b", "k")
	h.tt.Frame()
	return h
}

func TestAlignSelectionSixWays(t *testing.T) {
	// 整體外框 x 100..600、y 100..440。
	for _, c := range []struct {
		a    Alignment
		want [3][2]float32 // a、b 絕對 = 相對；k 為相對於 g(500,300)
	}{
		{AlignLeft, [3][2]float32{{100, 100}, {100, 200}, {-400, 90}}},
		{AlignCenter, [3][2]float32{{300, 100}, {320, 200}, {-190, 90}}},
		{AlignRight, [3][2]float32{{500, 100}, {540, 200}, {20, 90}}},
		{AlignTop, [3][2]float32{{100, 100}, {300, 100}, {20, -200}}},
		{AlignMiddle, [3][2]float32{{100, 250}, {300, 230}, {20, -55}}},
		{AlignBottom, [3][2]float32{{100, 400}, {300, 360}, {20, 90}}},
	} {
		h := arrangeHarness(t)
		if !h.ed.AlignSelection(c.a) {
			t.Fatalf("align %d = false", c.a)
		}
		check := func(want [3][2]float32) {
			t.Helper()
			for i, id := range []ID{"a", "b", "k"} {
				h.wantPos(id, want[i][0], want[i][1])
			}
		}
		check(c.want)
		if len(h.chg) != 1 || h.chg[0].Kind != ChangeMove {
			t.Fatalf("align %d chg = %+v", c.a, h.chg)
		}
		if h.ed.AlignSelection(c.a) || len(h.chg) != 1 {
			t.Errorf("align %d：已對齊時不應再產生歷史", c.a)
		}
		h.ed.Undo()
		check([3][2]float32{{100, 100}, {300, 200}, {20, 90}})
		if h.ed.History.CanUndo() {
			t.Error("應只有一筆 undo")
		}
		h.ed.Redo()
		check(c.want)
	}
}

func TestAlignParentAndChildSelected(t *testing.T) {
	h := arrangeHarness(t)
	h.ed.SelectNodes("a", "g", "k")
	h.ed.AlignSelection(AlignLeft)
	h.wantPos("g", 100, 300)
	h.wantPos("k", 20, 90) // 跟著父節點走，不重複位移
	if m := h.chg[0].Moves; len(m) != 1 || m[0].ID != "g" {
		t.Errorf("moves = %+v", m)
	}
}

func TestAlignRespectsLimits(t *testing.T) {
	h := arrangeHarness(t)
	h.g.Node("a").NoDrag = true // 不移動，也不計入外框
	h.ed.AlignSelection(AlignLeft)
	h.wantPos("a", 100, 100)
	h.wantPos("b", 300, 200)
	h.wantPos("k", -200, 90)

	h = arrangeHarness(t)
	h.g.Node("k").Extent = ExtentParent
	h.ed.AlignSelection(AlignLeft)
	h.wantPos("k", 0, 90)

	h = arrangeHarness(t)
	h.ed.NodeExtent.X, h.ed.NodeExtent.W, h.ed.NodeExtent.H = 150, 800, 600
	h.ed.AlignSelection(AlignLeft)
	h.wantPos("a", 150, 100)
	h.wantPos("b", 150, 200)
	h.wantPos("k", -350, 90)

	h = arrangeHarness(t)
	h.ed.ReadOnly = true
	if h.ed.AlignSelection(AlignLeft) || h.ed.DistributeSelection(DistributeHorizontal) {
		t.Error("ReadOnly 應無效")
	}
	h.ed.ReadOnly = false
	h.ed.SelectNodes("a")
	if h.ed.AlignSelection(AlignLeft) || h.ed.AlignSelection(0) {
		t.Error("單一節點或未知對齊方式應回傳 false")
	}
	h.ed.SelectNodes("a", "b")
	if h.ed.DistributeSelection(DistributeHorizontal) || h.ed.DistributeSelection(0) {
		t.Error("少於 3 個節點應回傳 false")
	}
	if len(h.chg) != 0 {
		t.Errorf("chg = %+v", h.chg)
	}
}

func TestDistributeSelection(t *testing.T) {
	h := arrangeHarness(t)
	// x：a 100..200、b 寬 60、k 520..600 → 空隙 (520-200-60)/2 = 130。
	if !h.ed.DistributeSelection(DistributeHorizontal) {
		t.Fatal("false")
	}
	h.wantPos("a", 100, 100)
	h.wantPos("b", 330, 200)
	h.wantPos("k", 20, 90)
	if h.ed.DistributeSelection(DistributeHorizontal) || len(h.chg) != 1 {
		t.Error("已等距時不應產生歷史")
	}
	// y：a 100..140、b 高 80、k 390..440 → 空隙 (390-140-80)/2 = 85。
	h.ed.DistributeSelection(DistributeVertical)
	h.wantPos("b", 330, 225)
	h.ed.Undo()
	h.ed.Undo()
	h.wantPos("b", 300, 200)
	h.ed.Redo()
	h.wantPos("b", 330, 200)
}

// 子節點排在中間時，以絕對座標計算再轉回相對座標；空間不足時等量重疊。
func TestDistributeChildAndOverlap(t *testing.T) {
	h := arrangeHarness(t)
	h.g.Node("b").X = 700 // 順序：a(100..200)、k(520..600)、b(700..760) → 空隙 (700-200-80)/2 = 210
	h.ed.DistributeSelection(DistributeHorizontal)
	h.wantPos("k", -90, 90)
	h.ed.Undo()
	h.wantPos("k", 20, 90)

	h = arrangeHarness(t)
	h.g.Node("b").X, h.g.Node("k").X = 130, -320 // a 100..200、b 130..190、k 180..260
	h.ed.DistributeSelection(DistributeHorizontal)
	h.wantPos("b", 160, 200) // 空隙 (180-200-60)/2 = -40
}
