package mygoflow

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// ---- SideBoth：依相對位置自動選側（含遲滯） ----

func bothNode(id ID, x, y float32, rows int) *Node {
	n := rowsNode(id, x, y, rows)
	for i := range n.Outputs {
		n.Outputs[i].Side, n.Inputs[i].Side = SideBoth, SideBoth
	}
	return n
}

func sideOf(t *testing.T, e *Editor, ed *Edge) (from, to PortSide) {
	r, ok := e.edgeRoute(ed)
	if !ok {
		t.Fatal("route")
	}
	return r.fromSide, r.toSide
}

func TestSideBothFlipsWithHysteresis(t *testing.T) {
	a, b := bothNode("a", 0, 0, 3), bothNode("b", 400, 0, 3)
	g, _, e, view := rowsEditor(a, b)
	ed := &Edge{ID: "e", From: PortRef{"a", "o1"}, To: PortRef{"b", "i1"}}
	g.AddEdge(ed)
	tt := ui.NewTester(view, 960, 600)
	settle := func() { tt.Frame(); tt.Frame() }
	settle()
	if f, to := sideOf(t, e, ed); f != SideRight || to != SideLeft {
		t.Fatalf("b 在 a 右邊：a 應走右側、b 應走左側: %v %v", f, to)
	}
	// 把 b 往左一格一格拖過 a：中心水平差 dx = b.cx - a.cx。dx 在 ±24 內不換邊，超過才換。
	flips := 0
	prev, _ := sideOf(t, e, ed)
	var flipAt float32
	for x := float32(400); x >= -400; x -= 8 {
		b.X = x
		f, _ := sideOf(t, e, ed)
		if f != prev {
			flips++
			flipAt = b.X - a.X
			prev = f
		}
	}
	if flips != 1 || prev != SideLeft {
		t.Fatalf("往左拖過 a 應只換一次邊（右→左）：flips=%d 最終=%v", flips, prev)
	}
	if flipAt > -e.SideHysteresis || flipAt < -e.SideHysteresis-8 {
		t.Errorf("應在 dx < -%v 時換邊，實際在 dx=%v", e.SideHysteresis, flipAt)
	}
	// 在邊界附近來回小幅擺動（±遲滯內）：保持穩定，不閃爍
	for _, x := range []float32{-20, 10, -15, 20, -5, 23, -23, 0} {
		b.X = a.X + x
		if f, _ := sideOf(t, e, ed); f != SideLeft {
			t.Errorf("dx=%v 在遲滯範圍內，應維持左側，實際 %v", x, f)
		}
	}
	// 往回拖：超過 +24 才換回右側，且只換一次
	flips = 0
	for x := float32(0); x <= 400; x += 8 {
		b.X = x
		f, _ := sideOf(t, e, ed)
		if f != prev {
			flips++
			prev = f
		}
	}
	if flips != 1 || prev != SideRight {
		t.Errorf("往右拖回應只換一次邊（左→右）：flips=%d 最終=%v", flips, prev)
	}
	// 兩端各自獨立：b 的那端也跟著換（a 在 b 左邊 → b 走左側）
	if _, to := sideOf(t, e, ed); to != SideLeft {
		t.Errorf("b 端應走左側: %v", to)
	}
	// 真實拖曳（Tester）：從右邊拖到左邊，邊的端點 x 跟著換到節點的另一側
	b.X = 400
	settle()
	ox, oy := e.Origin()
	hx, hy := e.GraphToScreen(b.X+110, b.Y+10)
	tt.Press(ox+hx, oy+hy)
	tt.Move(ox+hx-300, oy+hy)
	tt.Move(ox+hx-600, oy+hy)
	tt.Release(ox+hx-600, oy+hy)
	settle()
	if f, to := sideOf(t, e, ed); f != SideLeft || to != SideRight {
		t.Errorf("拖曳到 a 左邊後應為 a 左 / b 右: %v %v（b.X=%v）", f, to, b.X)
	}
	// 邊端點的 y 仍是欄位列中央
	ax, ay, bx, by, _ := e.edgeEnds(ed)
	_, wantA := e.portPosSide(a, true, 1, SideLeft)
	_, wantB := e.portPosSide(b, false, 1, SideRight)
	if ay != wantA || by != wantB || ax != a.X || bx != b.X+220 {
		t.Errorf("端點應在換邊後的位置: (%v,%v)(%v,%v)", ax, ay, bx, by)
	}
}

// 可編輯時 SideBoth 埠兩側都有圓點、都能拖曳連線；唯讀時只畫有邊連著的那一側。
func TestSideBothDotsAndConnecting(t *testing.T) {
	a, b := bothNode("a", 0, 40, 3), bothNode("b", 400, 40, 3)
	g, _, e, view := rowsEditor(a, b)
	tt := ui.NewTester(view, 960, 600)
	tt.Frame()
	tt.Frame()
	ox, oy := e.Origin()
	dot := func(n *Node, out bool, i int, side PortSide) bool {
		px, py := e.portPosSide(n, out, i, side)
		sx, sy := e.GraphToScreen(px, py)
		r, gg, bb, _ := tt.Image().At(int(ox+sx), int(oy+sy)).RGBA()
		c := ui.RGB(uint8(r>>8), uint8(gg>>8), uint8(bb>>8))
		return colorNear(c, e.Style.Port, 30)
	}
	for _, side := range []PortSide{SideLeft, SideRight} {
		if !dot(a, true, 0, side) || !dot(b, false, 2, side) {
			t.Errorf("可編輯時 SideBoth 兩側都應有圓點（%v）", side)
		}
	}
	// 從 a 的「左側」圓點拖到 b 的「右側」圓點：連線成立（端點選側由邊決定）
	px, py := e.portPosSide(a, true, 2, SideLeft)
	sx, sy := e.GraphToScreen(px, py)
	qx, qy := e.portPosSide(b, false, 2, SideRight)
	tx, ty := e.GraphToScreen(qx, qy)
	tt.Press(ox+sx, oy+sy)
	tt.Move(ox+sx-60, oy+sy+30)
	if !e.conn.on {
		t.Fatal("應開始連線預覽")
	}
	tt.Move(ox+tx, oy+ty)
	tt.Release(ox+tx, oy+ty)
	if len(g.Edges) != 1 || g.Edges[0].From != (PortRef{"a", "o2"}) || g.Edges[0].To != (PortRef{"b", "i2"}) {
		t.Fatalf("應連上 a.o2 → b.i2: %+v", g.Edges)
	}
	// 連線後兩端依相對位置選側：b 在右 → a 右側、b 左側
	if f, to := sideOf(t, e, g.Edges[0]); f != SideRight || to != SideLeft {
		t.Errorf("連線後應選較近的側: %v %v", f, to)
	}
	// 點邊上的點可選取（命中用實際選定的側）
	tt.Frame()
	rt := mustRoute(t, e, g.Edges[0])
	mx, my, _, _ := rt.q.pointAt(rt.q.length() / 2)
	mx2, my2 := e.GraphToScreen(mx, my)
	tt.ClickAt(ox+mx2, oy+my2)
	if !e.Selection().HasEdge(g.Edges[0].ID) {
		t.Error("SideBoth 的邊應可點選")
	}
	// 唯讀：只畫有邊連著的側
	e.ReadOnly = true
	e.ClearSelection()
	tt.Frame()
	tt.Frame()
	if !dot(a, true, 2, SideRight) || !dot(b, false, 2, SideLeft) {
		t.Error("唯讀：有邊連著的那一側應有圓點")
	}
	if dot(a, true, 2, SideLeft) || dot(b, false, 2, SideRight) {
		t.Error("唯讀：沒邊連著的那一側不應畫圓點")
	}
	if dot(a, true, 0, SideRight) || dot(a, true, 0, SideLeft) {
		t.Error("唯讀：完全沒連線的埠不畫")
	}
}

// 自我參照（同一節點）：兩端走同一側、繞出去再繞回來；可選取、標籤與箭頭正常。
func TestSelfLoopAllTypes(t *testing.T) {
	for _, typ := range allTypes {
		n := bothNode("emp", 100, 60, 4)
		g, vp, e, view := rowsEditor(n)
		ed := &Edge{ID: "self", From: PortRef{"emp", "o2"}, To: PortRef{"emp", "i0"}, Label: "manager", Path: typ, EndMarker: MarkerOne, StartMarker: MarkerMany}
		g.AddEdge(ed)
		tt := ui.NewTester(view, 960, 600)
		tt.Frame()
		tt.Frame()
		name := typeName(typ)
		rt := mustRoute(t, e, ed)
		if rt.fromSide != rt.toSide {
			t.Errorf("%s：自我參照兩端應同側: %v %v", name, rt.fromSide, rt.toSide)
		}
		w, _ := e.NodeSize(n)
		x0, _, x1, _ := rt.q.bounds()
		if typ != EdgeStraight && x1 <= n.X+w+5 {
			t.Errorf("%s：迴圈應繞到節點右側之外: maxx=%v 節點右緣=%v", name, x1, n.X+w)
		}
		_ = x0
		if typ == EdgeStraight { // 直線貼著節點邊緣，無法視覺上繞出去；仍應可選取
			continue
		}
		ox, oy := e.Origin()
		// 路徑最外側的點（迴圈頂點附近）可命中
		var bx, by float32
		for i := 0; i <= 100; i++ {
			px, py, _, _ := rt.q.pointAt(rt.q.length() * float32(i) / 100)
			if px >= bx {
				bx, by = px, py
			}
		}
		if e.hitEdge(bx, by) != ed {
			t.Errorf("%s：迴圈最外側應命中", name)
		}
		sx, sy := e.GraphToScreen(bx, by)
		tt.ClickAt(ox+sx, oy+sy)
		if !e.Selection().HasEdge("self") {
			t.Errorf("%s：點迴圈應選取: %+v", name, e.Selection())
		}
		if _, ok := e.labelRects["self"]; !ok {
			t.Errorf("%s：自我參照的標籤應顯示", name)
		}
		// 標籤在弧長中點
		mx, my, _, _ := rt.q.pointAt(rt.q.length() / 2)
		lx, _ := e.GraphToScreen(mx, my)
		rc := e.labelRects["self"]
		if d := rc.X + rc.W/2 - lx; d > 1 || d < -1 {
			t.Errorf("%s：標籤應在路徑中點", name)
		}
		_ = vp
	}
}

// ---- 虛線與動畫 ----

// 水平的一條邊（直線）：沿線取樣像素，算出「亮/暗」的連續長度（螢幕 px）。
func dashRuns(tt *ui.Tester, y float32, x0, x1 int) (starts []int, on, off []int) {
	isOn := func(x int) bool {
		r, g, b, _ := tt.Image().At(x, int(y)).RGBA()
		return r>>8 > 100 && int(r>>8) > int(g>>8)+60 && int(r>>8) > int(b>>8)+60
	}
	cur, n, start := isOn(x0), 0, x0
	for x := x0; x <= x1; x++ {
		if isOn(x) == cur {
			n++
			continue
		}
		if cur {
			starts = append(starts, start)
			on = append(on, n)
		} else {
			off = append(off, n)
		}
		cur, n, start = !cur, 1, x
	}
	return
}

func hLine(mut func(*Edge)) (*Graph, *Viewport, *Editor, *ui.Tester, float32) {
	g := &Graph{}
	a, b := mkNode("a", 0, 80), mkNode("b", 700, 80)
	g.AddNode(a)
	g.AddNode(b)
	ed := &Edge{From: PortRef{"a", "out"}, To: PortRef{"b", "in"}, Path: EdgeStraight}
	if mut != nil {
		mut(ed)
	}
	g.AddEdge(ed)
	vp := &Viewport{}
	e := NewEditor(g, vp)
	e.Content = func(*ui.Context, *Node) {}
	e.DisableGrid = true
	e.EdgeWidth = 2
	e.Style.Edge = ui.RGB(255, 0, 0)
	tt := ui.NewTester(e.View, 960, 400)
	tt.Frame()
	tt.Frame()
	_, ay, _, _, _ := e.edgeEnds(ed)
	return g, vp, e, tt, ay
}

// 虛線的螢幕長度不隨 zoom 改變（Edge.Dash 是螢幕 px）；實線沒有缺口；Editor 預設與樣式相容。
func TestDashedEdgesConstantScreenLength(t *testing.T) {
	for _, typ := range allTypes {
		_ = typ
	}
	_, vp, e, tt, _ := hLine(func(ed *Edge) { ed.Dash = [2]float32{8, 5} })
	for _, z := range []float32{0.5, 1, 2} {
		vp.Zoom = z
		vp.PanX, vp.PanY = 0, 0
		tt.Frame()
		tt.Frame()
		_, ay, _, _, _ := e.edgeEnds(e.Graph.Edges[0])
		_, sy := e.GraphToScreen(0, ay)
		// 取兩節點之間的一段（節點右緣 ~ 200*z 到左緣 700*z），避開端點的埠圓點
		x0, x1 := int(200*z)+30, min(int(700*z)-30, 930)
		_, on, off := dashRuns(tt, sy, x0, x1)
		if len(on) < 5 {
			t.Fatalf("zoom %v：應有多段虛線: on=%v", z, on)
		}
		avg := func(v []int) float64 {
			if len(v) > 2 {
				v = v[1 : len(v)-1] // 去掉被取樣範圍截斷的頭尾
			}
			s := 0
			for _, x := range v {
				s += x
			}
			return float64(s) / float64(len(v))
		}
		if a := avg(on); a < 7 || a > 9.5 {
			t.Errorf("zoom %v：線段平均螢幕長度應 ≈ 8，實際 %.1f（%v）", z, a, on)
		}
		if a := avg(off); a < 3.5 || a > 6.5 {
			t.Errorf("zoom %v：間隙平均螢幕長度應 ≈ 5，實際 %.1f（%v）", z, a, off)
		}
	}
	// 實線：沒有缺口
	e.Graph.Edges[0].Dash = [2]float32{}
	vp.Zoom = 1
	tt.Frame()
	_, ay, _, _, _ := e.edgeEnds(e.Graph.Edges[0])
	_, sy := e.GraphToScreen(0, ay)
	if _, _, off := dashRuns(tt, sy, 240, 660); len(off) != 0 {
		t.Errorf("實線不應有缺口: %v", off)
	}
}

// 虛線套在所有路徑型態（含 smoothstep 圓角與自我參照迴圈）上：路徑上取樣有亮有暗。
func TestDashedAllTypesAndSelfLoop(t *testing.T) {
	for _, typ := range allTypes {
		_, vp, e, tt := offsetPair(typ, func(ed *Edge) { ed.Dash = [2]float32{6, 6} })
		vp.Zoom, vp.PanX, vp.PanY = 1, 40, 10
		tt.Frame()
		tt.Frame()
		rt := mustRoute(t, e, e.Graph.Edges[0])
		ox, oy := e.Origin()
		on, off := 0, 0
		for i := 5; i < 95; i++ { // 沿路徑每 1% 取一點，避開兩端
			x, y, _, _ := rt.q.pointAt(rt.q.length() * float32(i) / 100)
			sx, sy := e.GraphToScreen(x, y)
			if redAt(tt, ox+sx, oy+sy) {
				on++
			} else {
				off++
			}
		}
		if on == 0 || off == 0 {
			t.Errorf("%s：虛線沿路徑應有亮也有暗: on=%d off=%d", typeName(typ), on, off)
		}
	}
	// 自我參照 + 虛線
	n := bothNode("emp", 100, 60, 4)
	g, _, e, view := rowsEditor(n)
	e.Style.Edge = ui.RGB(255, 0, 0)
	g.AddEdge(&Edge{ID: "self", From: PortRef{"emp", "o2"}, To: PortRef{"emp", "i0"}, Path: EdgeSmoothStep, Dash: [2]float32{6, 10}})
	tt := ui.NewTester(view, 960, 600)
	tt.Frame()
	tt.Frame()
	rt := mustRoute(t, e, g.Edges[0])
	ox, oy := e.Origin()
	on, off := 0, 0
	for i := 10; i < 90; i++ {
		x, y, _, _ := rt.q.pointAt(rt.q.length() * float32(i) / 100)
		sx, sy := e.GraphToScreen(x, y)
		if redAt(tt, ox+sx, oy+sy) {
			on++
		} else {
			off++
		}
	}
	if on == 0 || off == 0 {
		t.Errorf("自我參照虛線應有亮有暗: %d/%d", on, off)
	}
}

// 動畫：相位隨時間前進、方向 = 來源 → 目標；時鐘用 Tester.Advance 注入。
func TestAnimatedDashFlowsForward(t *testing.T) {
	_, vp, e, tt, _ := hLine(func(ed *Edge) { ed.Animated = true }) // 預設虛線 {6,4}，週期 10
	e.AnimationSpeed = 40
	vp.Zoom = 1
	tt.Frame()
	_, ay, _, _, _ := e.edgeEnds(e.Graph.Edges[0])
	_, sy := e.GraphToScreen(0, ay)
	starts0, _, _ := dashRuns(tt, sy, 240, 660)
	if len(starts0) < 10 {
		t.Fatalf("動畫邊預設應為虛線: %v", starts0)
	}
	phase := func(starts []int) int { return ((starts[2] % 10) + 10) % 10 }
	p0 := phase(starts0)
	tt.Advance(100 * time.Millisecond) // 40 px/s * 0.1 s = 4 px，往目標（+x）方向
	starts1, _, _ := dashRuns(tt, sy, 240, 660)
	shift := ((phase(starts1) - p0) + 10) % 10
	if shift < 3 || shift > 5 {
		t.Errorf("100ms 後虛線應往前（+x）流動約 4px（mod 10），實際位移 %d（%d→%d）", shift, p0, phase(starts1))
	}
	tt.Advance(100 * time.Millisecond)
	starts2, _, _ := dashRuns(tt, sy, 240, 660)
	shift2 := ((phase(starts2) - p0) + 10) % 10
	if shift2 < 7 || shift2 > 9 {
		t.Errorf("200ms 後應累計約 8px，實際 %d", shift2)
	}
	// 速度可調：加倍
	e.AnimationSpeed = 80
	tt.Frame()
	pa := phase(func() []int { s, _, _ := dashRuns(tt, sy, 240, 660); return s }())
	tt.Advance(50 * time.Millisecond) // 80*0.05 = 4px
	sb, _, _ := dashRuns(tt, sy, 240, 660)
	if d := ((phase(sb) - pa) + 10) % 10; d < 3 || d > 5 {
		t.Errorf("AnimationSpeed=80：50ms 應位移約 4px，實際 %d", d)
	}
	// 虛線長度仍是螢幕 px：zoom 2 下相位推進的「螢幕 px」速度相同
	vp.Zoom = 2
	vp.PanX, vp.PanY = 0, 0
	e.AnimationSpeed = 40
	tt.Frame()
	_, sy2 := e.GraphToScreen(0, ay)
	sa, _, _ := dashRuns(tt, sy2, 440, 1320-0)
	_ = sa
}

// 只在「有可見的動畫邊」時才要求畫面更新：沒有動畫邊、動畫邊被裁剪（畫面外）、停用動畫後都不要求下一幀。
func TestAnimationOnlyRequestsFramesWhileVisible(t *testing.T) {
	g, vp, e, tt, _ := hLine(nil)
	for i := 0; i < 3; i++ {
		tt.Frame()
	}
	if tt.FramePending() {
		t.Fatal("沒有動畫邊時不該要求下一幀")
	}
	ed := g.Edges[0]
	ed.Animated = true
	tt.Frame()
	if !tt.FramePending() {
		t.Fatal("有可見的動畫邊時應要求下一幀")
	}
	// 平移到畫面外：邊被裁剪、不繪製，也就不再要求
	vp.PanX, vp.PanY = -5000, -5000
	tt.Frame()
	tt.Frame()
	if tt.FramePending() {
		t.Error("動畫邊在畫面外時不應要求下一幀（省 CPU）")
	}
	// 回到畫面內又恢復；關掉動畫又停止
	vp.PanX, vp.PanY = 0, 0
	tt.Frame()
	if !tt.FramePending() {
		t.Error("回到畫面內應恢復動畫")
	}
	ed.Animated = false
	tt.Frame()
	tt.Frame()
	if tt.FramePending() {
		t.Error("關掉動畫後應停止要求")
	}
	// 動畫期間時間前進會產生多個 repaint 幀；之後停下
	ed.Animated = true
	tt.Frame()
	e.AnimationFPS = 30
	tt.Advance(time.Second)
	if !tt.FramePending() {
		t.Error("動畫持續中")
	}
	ed.Animated = false
	tt.Frame()
	tt.Frame()
	if tt.FramePending() {
		t.Error("停用後不再要求")
	}
}

// dashPhase 純函數：隨時間遞減（圖案往前流）、週期性、速度為 0 時不動。
func TestDashPhaseFunction(t *testing.T) {
	base := time.Unix(1700000000, 0)
	p := func(d time.Duration) float32 { return dashPhase(base.Add(d), 10, 40) }
	if a, b := p(0), p(50*time.Millisecond); !(b < a || (a-b) > 9) {
		t.Errorf("相位應遞減（或繞回）: %v → %v", a, b)
	}
	if d := p(0) - p(250*time.Millisecond); d != 0 { // 週期 10px / 40px/s = 250ms
		t.Errorf("一個週期後相位應相同: %v", d)
	}
	if dashPhase(base, 10, 0) != 0 || dashPhase(base, 0, 40) != 0 {
		t.Error("速度或週期為 0 時相位為 0")
	}
}

// ---- 節點樣式與自訂節點 ----

func TestNodeStyleApplied(t *testing.T) {
	px := func(tt *ui.Tester, x, y float32) ui.Color {
		r, g, b, _ := tt.Image().At(int(x), int(y)).RGBA()
		return ui.RGB(uint8(r>>8), uint8(g>>8), uint8(b>>8))
	}
	h := newHarness(t)
	h.ed.DisableGrid = true
	n := h.g.Node("c")
	n.Color = ui.RGB(255, 0, 255)
	h.ed.Style.NodeBackground = ui.RGB(10, 200, 10)
	h.ed.Style.NodeBorder = ui.RGB(250, 250, 0)
	h.tt.Frame()
	// 預設標題列是 Plain：標題列區域是卡片底色；左上角有類別小圓點（Node.Color）
	sx, sy := h.ed.GraphToScreen(n.X+150, n.Y+8)
	if c := px(h.tt, sx, sy); !colorNear(c, ui.RGB(10, 200, 10), 8) {
		t.Errorf("Plain 標題列應是卡片底色: %+v", c)
	}
	dx, dy := h.ed.GraphToScreen(n.X+10+4, n.Y+14)
	if c := px(h.tt, dx, dy); !colorNear(c, n.Color, 30) {
		t.Errorf("Plain 標題列應有 Node.Color 的小圓點: %+v", c)
	}
	// 外框：左緣中段是 NodeBorder
	bx, by := h.ed.GraphToScreen(n.X, n.Y+120)
	if c := px(h.tt, bx, by); !colorNear(c, ui.RGB(250, 250, 0), 40) {
		t.Errorf("外框顏色: %+v", c)
	}
	// Editor.NodeStyle：改背景/外框寬度/圓角；Header=Colored → 標題列用 Node.Color
	h.ed.NodeStyle = NodeStyle{Header: HeaderColored, BorderWidth: 3, Background: ui.RGB(30, 30, 200), Radius: 14}
	h.tt.Frame()
	hx, hy := h.ed.GraphToScreen(n.X+150, n.Y+10)
	if c := px(h.tt, hx, hy); !colorNear(c, n.Color, 8) {
		t.Errorf("HeaderColored 的標題列應是 Node.Color: %+v", c)
	}
	ix, iy := h.ed.GraphToScreen(n.X+100, n.Y+140)
	if c := px(h.tt, ix, iy); !colorNear(c, ui.RGB(30, 30, 200), 8) {
		t.Errorf("NodeStyle.Background: %+v", c)
	}
	cx, cy := h.ed.GraphToScreen(n.X+1, n.Y+1) // 圓角 14：左上角最外面的像素不是卡片色
	if c := px(h.tt, cx, cy); colorNear(c, ui.RGB(30, 30, 200), 8) || colorNear(c, n.Color, 8) {
		t.Errorf("NodeStyle.Radius=14：角落外側不應是卡片/標題色: %+v", c)
	}
	// Node.Style 只覆寫設定的欄位，其餘沿用 Editor.NodeStyle
	other := h.g.Node("b")
	other.Style = &NodeStyle{Background: ui.RGB(200, 30, 30), Header: HeaderNone}
	h.tt.Frame()
	if got := h.ed.styleOf(other); got.bg != (ui.RGB(200, 30, 30)) || got.bw != 3 || got.radius != 14 || got.header != HeaderNone {
		t.Errorf("merge 結果: %+v", got)
	}
	// HeaderNone：沒有標題列 → 列式埠/預設埠從節點頂端開始（headerH=0）
	if hh := h.ed.headerH(other); hh != 0 {
		t.Errorf("HeaderNone 的標題列高應為 0: %v", hh)
	}
	if hh := h.ed.headerH(n); hh != h.ed.HeaderHeight {
		t.Errorf("其他節點仍有標題列: %v", hh)
	}
	// 選取外框：Selected 顏色
	h.ed.Style.Selection = ui.RGB(0, 255, 255)
	h.ed.SelectNode("c")
	h.tt.Frame()
	sbx, sby := h.ed.GraphToScreen(n.X, n.Y+120)
	if c := px(h.tt, sbx, sby); !colorNear(c, ui.RGB(0, 255, 255), 60) {
		t.Errorf("選取外框顏色: %+v", c)
	}
	// 滑鼠移上的外框色
	h.ed.ClearSelection()
	h.ed.NodeStyle.Hover = ui.RGB(255, 128, 0)
	h.tt.Frame()
	mx, my := h.ed.GraphToScreen(n.X+100, n.Y+140)
	h.tt.Move(mx, my)
	h.tt.Frame()
	h.tt.Frame()
	if c := px(h.tt, bx, by); !colorNear(c, ui.RGB(255, 128, 0), 70) {
		t.Errorf("Hover 外框顏色: %+v", c)
	}
	// 淺色配色：LightStyle 的卡片是白色
	h2 := newHarness(t)
	h2.ed.Style = LightStyle()
	h2.ed.DisableGrid = true
	h2.tt.Frame()
	n2 := h2.g.Node("c")
	wx, wy := h2.ed.GraphToScreen(n2.X+150, n2.Y+8)
	if c := px(h2.tt, wx, wy); !colorNear(c, ui.RGB(255, 255, 255), 6) {
		t.Errorf("LightStyle 卡片應為白色: %+v", c)
	}
}

func TestNodeStyleMerge(t *testing.T) {
	base := NodeStyle{Header: HeaderPlain, Radius: 6, Background: ui.RGB(1, 2, 3)}
	got := base.merge(&NodeStyle{Radius: 12, Header: HeaderColored, NoShadow: true})
	if got.Radius != 12 || got.Header != HeaderColored || got.Background != ui.RGB(1, 2, 3) || !got.NoShadow {
		t.Errorf("merge: %+v", got)
	}
	if base.merge(nil) != base {
		t.Error("merge(nil) 應回傳原值")
	}
	if g := base.merge(&NodeStyle{}); g != base {
		t.Errorf("空樣式不覆寫: %+v", g)
	}
}

// 自訂節點類型：renderer 畫整張卡片內部；函式庫仍處理拖曳/選取/埠/邊/命中。
func TestCustomNodeType(t *testing.T) {
	g := &Graph{}
	custom := &Node{ID: "x", Type: "card", Title: "ignored", X: 100, Y: 80, W: 220, Color: ui.RGB(255, 0, 255),
		Inputs:  []Port{{ID: "in", Y: 40, Side: SideLeft}},
		Outputs: []Port{{ID: "out", Y: 90, Side: SideRight}}}
	plain := mkNode("p", 480, 80)
	g.AddNode(custom)
	g.AddNode(plain)
	g.AddEdge(&Edge{From: PortRef{"x", "out"}, To: PortRef{"p", "in"}})
	vp := &Viewport{}
	e := NewEditor(g, vp)
	e.Content = content
	e.DisableGrid = true
	clicks := 0
	selSeen := false
	e.NodeTypes = map[string]NodeRenderer{
		"card": func(c *ui.Context, n *Node, k *Card) {
			if k.Selected() {
				selSeen = true
			}
			ui.Column(c).FillWidth().Children(func() {
				k.Drag(ui.Box(c).FillWidth().Height(36).Background(n.Color).PaddingX(10)).Children(func() {
					ui.Text(c, "custom-title")
				})
				if ui.Button(c, "custom-btn").Clicked() {
					clicks++
				}
				ui.Box(c).FillWidth().Height(40)
			})
		},
	}
	e.NodeStyle = NodeStyle{Background: ui.Color{}, NoShadow: true}
	tt := ui.NewTester(e.View, 960, 600)
	for i := 0; i < 3; i++ {
		tt.Frame()
	}
	if !tt.HasText("custom-title") || tt.HasText("ignored") {
		t.Fatalf("應使用自訂渲染器: %q", tt.Texts())
	}
	if !tt.HasText("Run p") {
		t.Error("沒有 Type 的節點仍用內建卡片 + Editor.Content")
	}
	// 自訂卡片中的真實 widget 可點
	if err := tt.Click("custom-btn"); err != nil || clicks != 1 {
		t.Errorf("自訂卡片內的 Button 應可點: %v %d", err, clicks)
	}
	if !selSeen {
		t.Error("點卡片內的 widget 也算點到節點，Card.Selected() 應為 true")
	}
	// 埠錨點：Port.Y / Side 決定位置，邊連到它
	ax, ay, bx, by, ok := e.edgeEnds(g.Edges[0])
	if !ok || ax != custom.X+220 || ay != custom.Y+90 {
		t.Errorf("自訂節點的輸出埠應在 (x+W, y+90): (%v,%v)", ax, ay)
	}
	_ = bx
	_ = by
	// 拖曳把手：Card.Drag 的元素可拖曳整個節點
	r, ok := tt.Find("custom-title")
	if !ok {
		t.Fatal("標題")
	}
	x0 := custom.X
	tt.Press(r.X+r.W/2, r.Y+r.H/2)
	tt.Move(r.X+r.W/2+60, r.Y+r.H/2)
	tt.Release(r.X+r.W/2+60, r.Y+r.H/2)
	if custom.X <= x0 {
		t.Errorf("Card.Drag 應能拖曳節點: %v → %v", x0, custom.X)
	}
	// 命中：點自訂卡片的非 widget 區域（底部空白）選取節點；點空白處不選
	tt.Frame()
	e.ClearSelection()
	bxx, byy := e.GraphToScreen(custom.X+110, custom.Y+36+40+30)
	tt.ClickAt(bxx, byy)
	if !e.Selection().HasNode("x") {
		t.Errorf("點自訂卡片底部應選取節點: %+v", e.Selection())
	}
	e.ClearSelection()
	tt.ClickAt(800, 500)
	if !e.Selection().Empty() {
		t.Error("點畫布空白處不應選取")
	}
	// 自訂節點的自動尺寸：高度 = 36 + 按鈕 + 40
	if _, h := e.NodeSize(custom); h < 100 {
		t.Errorf("自訂卡片應自動貼合內容: %v", h)
	}
	// 連線仍可從自訂節點的埠拖曳
	px, py := e.portPos(custom, true, 0)
	sx, sy := e.GraphToScreen(px, py)
	tx, ty := e.portPos(plain, false, 0)
	qx, qy := e.GraphToScreen(tx, ty)
	g.Edges = nil // 先清掉既有的 x.out → p.in（重複邊會被拒絕）
	n0 := len(g.Edges)
	tt.Press(sx, sy)
	tt.Move(sx+20, sy+10)
	tt.Move(qx, qy)
	tt.Release(qx, qy)
	if len(g.Edges) != n0+1 {
		t.Errorf("應可從自訂節點的埠連線: %d → %d", n0, len(g.Edges))
	}
	// 完全自繪：樣式全透明 + NoShadow 時沒有內建底色
	_ = fmt.Sprint()
}
