package mygoflow

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
)

// widgetHarness：預設三節點圖，邊 e1（a → b）掛上「標籤 + 刪除 + 插入」widget。
type widgetHarness struct {
	*harness
	deleted, inserted int
	built             map[ID]int
}

func newWidgetHarness(t *testing.T) *widgetHarness {
	h := &widgetHarness{harness: newHarness(t), built: map[ID]int{}}
	h.ed.Content = nil
	h.ed.History = &History{}
	h.ed.OnEdgeClick = func(e *Edge) { h.logf("edgeClick %s", e.ID) }
	h.ed.OnEdgeDoubleClick = func(e *Edge) { h.logf("edgeDouble %s", e.ID) }
	h.ed.OnEdgeContextMenu = func(e *Edge, _, _ float32) { h.logf("edgeMenu %s", e.ID) }
	h.ed.EdgeContent = func(c *ui.Context, e *Edge) {
		h.built[e.ID]++
		ui.Row(c).Gap(4).Padding(4).Background(ui.RGB(36, 40, 50)).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "w:"+string(e.ID))
			if ui.Button(c, "Insert").Clicked() {
				h.inserted++
			}
			if ui.Button(c, "Remove").Clicked() {
				h.deleted++
				h.ed.RemoveEdge(e.ID)
			}
		})
	}
	h.tt.Frame()
	h.tt.Frame()
	return h
}

func (h *widgetHarness) center(s string) (float32, float32) {
	h.t.Helper()
	r, ok := h.tt.Find(s)
	if !ok {
		h.t.Fatalf("找不到 %q：%v", s, h.tt.Texts())
	}
	return r.X + r.W/2, r.Y + r.H/2
}

func (h *widgetHarness) click(s string) {
	x, y := h.center(s)
	h.tt.ClickAt(x, y)
	h.tt.Frame()
}

// widget 的水平中心（由左側文字到右側按鈕外框對稱）與垂直中心應落在路徑中點。
func (h *widgetHarness) assertCentered(id ID) {
	h.t.Helper()
	rt := mustRoute(h.t, h.ed, h.g.Edge(id))
	mx, my, _, _ := rt.q.pointAt(rt.q.length() / 2)
	sx, sy := h.ed.GraphToScreen(mx, my)
	s := h.ed.widgets.size[id]
	l, ok := h.tt.Find("w:" + string(id))
	if !ok {
		h.t.Fatalf("找不到 widget %s", id)
	}
	if math.Abs(float64(l.Y+l.H/2-sy)) > 2 {
		h.t.Errorf("垂直中心 %v 期望 %v", l.Y+l.H/2, sy)
	}
	if math.Abs(float64(l.X-4-(sx-s[0]/2))) > 2 { // 左內距 4
		h.t.Errorf("左緣 %v 期望 %v（寬 %v）", l.X-4, sx-s[0]/2, s[0])
	}
}

// 實際點擊按鈕：觸發、刪邊，且不平移、不改變既有選取；Ctrl+Z 可復原。
func TestEdgeWidgetButtons(t *testing.T) {
	h := newWidgetHarness(t)
	h.ed.SelectNode("c")
	h.tt.Frame()
	h.click("Insert")
	if h.inserted != 1 || h.vp.PanX != 0 || h.vp.PanY != 0 {
		t.Fatalf("inserted=%d vp=%+v", h.inserted, *h.vp)
	}
	if s := h.ed.Selection(); !s.HasNode("c") || len(s.Edges) != 0 {
		t.Errorf("按鈕不應改變選取: %+v", s)
	}
	if h.count("edgeClick") != 0 {
		t.Error("按鈕不應觸發 OnEdgeClick")
	}
	h.click("Remove")
	if h.deleted != 1 || len(h.g.Edges) != 0 || h.count("edgeRemoved") != 1 {
		t.Fatalf("deleted=%d edges=%d %v", h.deleted, len(h.g.Edges), h.events)
	}
	if s := h.ed.Selection(); !s.HasNode("c") {
		t.Errorf("刪邊不應清掉節點選取: %+v", s)
	}
	if len(h.chg) != 1 || h.chg[0].Kind != ChangeRemoveEdge {
		t.Errorf("OnChange: %+v", h.chg)
	}
	h.tt.Frame()
	if h.tt.HasText("w:e1") {
		t.Error("邊刪掉後 widget 應消失")
	}
	h.tt.Key(ui.Cmd, ui.KeyZ) // 焦點已交還畫布
	h.tt.Frame()
	if len(h.g.Edges) != 1 || !h.tt.HasText("w:e1") {
		t.Errorf("Ctrl+Z 應復原: edges=%d", len(h.g.Edges))
	}
}

// 從按鈕開始拖曳不平移畫布。
func TestEdgeWidgetDragDoesNotPan(t *testing.T) {
	h := newWidgetHarness(t)
	for _, s := range []string{"Insert", "w:e1"} {
		x, y := h.center(s)
		h.drag(x, y, x+80, y+60)
		if h.vp.PanX != 0 || h.vp.PanY != 0 {
			t.Errorf("%s：拖曳 widget 不應平移: %+v", s, *h.vp)
		}
	}
}

// 按非互動部分 = 點擊邊：選取、單/雙擊回呼、右鍵、Delete 鍵；沒有重複的文字 pill。
func TestEdgeWidgetSelectsEdge(t *testing.T) {
	h := newWidgetHarness(t)
	h.g.Edges[0].Label = "pill-label"
	h.ed.SelectNode("c")
	h.tt.Frame()
	if h.tt.HasText("pill-label") || len(h.ed.labelRects) != 0 {
		t.Error("有 widget 的邊不應另外畫 pill")
	}
	h.click("w:e1")
	if s := h.ed.Selection(); !s.HasEdge("e1") || len(s.Nodes) != 0 {
		t.Fatalf("應只選取邊: %+v", s)
	}
	if h.count("edgeClick e1") != 1 || h.vp.PanX != 0 {
		t.Errorf("%v %+v", h.events, *h.vp)
	}
	x, y := h.center("w:e1")
	h.tt.ClickAt(x, y) // 緊接著的第二下 = 雙擊
	h.tt.Frame()
	if h.count("edgeDouble e1") != 1 {
		t.Errorf("雙擊: %v", h.events)
	}
	h.tt.RightClickAt(x, y)
	h.tt.Frame()
	if h.count("edgeMenu e1") != 1 {
		t.Errorf("右鍵: %v", h.events)
	}
	h.tt.Key(0, ui.KeyDelete)
	if len(h.g.Edges) != 0 {
		t.Error("選取後 Delete 應刪邊")
	}
}

// 置中於路徑中點；跟著 pan、zoom（大小不變）、拖曳節點移動。
func TestEdgeWidgetFollows(t *testing.T) {
	h := newWidgetHarness(t)
	h.assertCentered("e1")
	before, _ := h.tt.Find("w:e1")
	for _, v := range []Viewport{{PanX: 40, PanY: 30, Zoom: 1}, {PanX: 10, PanY: 5, Zoom: 1.4}, {PanX: 0, PanY: 0, Zoom: 0.6}} {
		*h.vp = v
		h.tt.Frame()
		h.tt.Frame()
		h.assertCentered("e1")
		if r, _ := h.tt.Find("w:e1"); math.Abs(float64(r.H-before.H)) > 1 {
			t.Errorf("widget 應為螢幕大小: %v vs %v", r.H, before.H)
		}
	}
	*h.vp = Viewport{Zoom: 1}
	h.tt.Frame()
	hx, hy := h.header("b")
	h.drag(hx, hy, hx+100, hy+150)
	h.tt.Frame()
	h.assertCentered("e1")
}

// 在 widget 上滾輪 = 平移、pinch = 縮放（按鈕上與非互動部分皆然）。
func TestEdgeWidgetScrollAndPinch(t *testing.T) {
	h := newWidgetHarness(t)
	for _, s := range []string{"w:e1", "Insert"} {
		x, y := h.center(s)
		py := h.vp.PanY
		h.tt.Scroll(x, y, 0, 10)
		if h.vp.PanY >= py {
			t.Errorf("%s：滾輪應平移", s)
		}
		h.tt.Frame()
		x, y = h.center(s)
		z := h.vp.Zoom
		gx, gy := h.ed.ScreenToGraph(x, y)
		h.tt.Pinch(x, y, 1.25)
		if !near(h.vp.Zoom, z*1.25) {
			t.Errorf("%s：pinch 應縮放: %v → %v", s, z, h.vp.Zoom)
		}
		if hx, hy := h.ed.ScreenToGraph(x, y); math.Abs(float64(hx-gx)) > 1 || math.Abs(float64(hy-gy)) > 1 {
			t.Errorf("%s：縮放錨點應在游標: (%v,%v) → (%v,%v)", s, gx, gy, hx, hy)
		}
		h.tt.Frame()
	}
}

// 畫面外裁剪、低於 EdgeLabelMinZoom、改接中都不建 widget。
func TestEdgeWidgetHidden(t *testing.T) {
	h := newWidgetHarness(t)
	gone := func(why string) {
		t.Helper()
		h.tt.Frame()
		n := h.built["e1"]
		h.tt.Frame()
		if h.built["e1"] != n || h.tt.HasText("w:e1") {
			t.Errorf("%s：widget 不應建立", why)
		}
	}
	h.vp.PanX = 5000
	gone("畫面外")
	h.vp.PanX = 0
	h.vp.Zoom = h.ed.EdgeLabelMinZoom - 0.05
	gone("低於 EdgeLabelMinZoom")
	h.vp.Zoom = 1
	h.tt.Frame()
	h.tt.Frame()
	h.ed.SelectEdge("e1")
	h.tt.Frame()
	x, y := h.inPort("b")
	h.tt.Press(x, y)
	h.tt.Move(x-40, y+150)
	if h.ed.conn.re == nil {
		t.Fatal("應進入改接")
	}
	gone("改接中")
	h.tt.Release(x, y)
	h.tt.Move(x, y)
	h.tt.Frame()
}

// HasEdgeContent 為 false 的邊保留文字 pill。
func TestEdgeWidgetPredicate(t *testing.T) {
	h := newWidgetHarness(t)
	h.g.AddEdge(&Edge{ID: "e2", From: PortRef{"a", "out"}, To: PortRef{"c", "in"}, Label: "plain"})
	h.g.Edges[0].Label = "hidden-label"
	h.ed.HasEdgeContent = func(e *Edge) bool { return e.ID == "e1" }
	h.tt.Frame()
	h.tt.Frame()
	if h.built["e2"] != 0 || !h.tt.HasText("w:e1") {
		t.Errorf("只有 e1 有 widget: %v", h.built)
	}
	if _, ok := h.ed.labelRects["e2"]; !ok {
		t.Error("e2 應保留 pill")
	}
	if _, ok := h.ed.labelRects["e1"]; ok {
		t.Error("e1 不應有 pill")
	}
}

func TestRemoveEdge(t *testing.T) {
	h := newHarness(t)
	h.ed.History = &History{}
	id := h.g.Edges[0].ID
	h.ed.ReadOnly = true
	if h.ed.RemoveEdge(id) || len(h.g.Edges) != 1 {
		t.Fatal("ReadOnly 不可刪")
	}
	h.ed.ReadOnly = false
	h.ed.SelectEdge(id)
	if h.ed.RemoveEdge("nope") || !h.ed.RemoveEdge(id) {
		t.Fatal("RemoveEdge 回傳值錯誤")
	}
	if len(h.g.Edges) != 0 || !h.ed.Selection().Empty() || h.count("edgeRemoved") != 1 {
		t.Fatalf("edges=%d sel=%+v %v", len(h.g.Edges), h.ed.Selection(), h.events)
	}
	if !h.ed.Undo() || len(h.g.Edges) != 1 || !h.ed.Redo() || len(h.g.Edges) != 0 {
		t.Error("應可 undo/redo")
	}
}
