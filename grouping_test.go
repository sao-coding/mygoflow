package mygoflow

import (
	"reflect"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
)

func grp(id ID, parent ID, x, y, w, h float32) *Node {
	return &Node{ID: id, Title: string(id), X: x, Y: y, W: w, H: h, ParentID: parent, Group: true, Data: &nd{}}
}

// groupHarness：拖放納管開啟，沒有邊，有 History。畫布 960x600，Pan (20,10)。
func groupHarness(t *testing.T, zoom float32, nodes ...*Node) *harness {
	h := newHarness(t, nodes...)
	h.g.Edges = nil
	h.ed.History = &History{}
	h.ed.DragToGroup = true
	h.ed.Content = func(c *ui.Context, n *Node) {
		if n.Data != nil { // GroupSelection 建立的群組沒有測試資料
			content(c, n)
		}
	}
	h.vp.Zoom, h.vp.PanX, h.vp.PanY = zoom, 20, 10
	h.tt.Frame()
	h.tt.Frame()
	return h
}

// press 開始拖曳節點但不放開。
func (h *harness) press(id ID, dx, dy float32) (x, y float32) {
	x0, y0 := h.hdr(id)
	x, y = x0+dx*h.vp.Zoom, y0+dy*h.vp.Zoom
	h.tt.Press(x0, y0)
	h.tt.Move((x0+x)/2, (y0+y)/2)
	h.tt.Move(x, y)
	return
}

type placed struct {
	parent     ID
	x, y, w, h float32
}

func (h *harness) snapshot() map[ID]placed {
	m := map[ID]placed{}
	for _, n := range h.g.Nodes {
		m[n.ID] = placed{n.ParentID, n.X, n.Y, n.W, n.H}
	}
	return m
}

func (h *harness) wantParent(id, parent ID) {
	h.t.Helper()
	if got := h.g.Node(id).ParentID; got != parent {
		h.t.Errorf("%s 的父節點 = %q，應為 %q", id, got, parent)
	}
}

func (h *harness) wantAbsPos(id ID, x, y float32) {
	h.t.Helper()
	gx, gy := h.g.NodePosition(h.g.Node(id))
	if !near2(gx, x) || !near2(gy, y) {
		h.t.Errorf("%s 絕對位置 = (%v,%v)，應為 (%v,%v)", id, gx, gy, x, y)
	}
}

// undoRedo 確認整個動作恰好是一筆 undo，且 undo/redo 完全還原。
func (h *harness) undoRedo(before map[ID]placed) {
	h.t.Helper()
	after := h.snapshot()
	if n := len(h.ed.History.undo); n != 1 {
		h.t.Fatalf("History 應恰好一筆，實得 %d", n)
	}
	h.ed.Undo()
	h.tt.Frame()
	if got := h.snapshot(); !reflect.DeepEqual(got, before) {
		h.t.Errorf("undo 後 %v，應為 %v", got, before)
	}
	h.ed.Redo()
	h.tt.Frame()
	if got := h.snapshot(); !reflect.DeepEqual(got, after) {
		h.t.Errorf("redo 後 %v，應為 %v", got, after)
	}
}

func TestDragIntoAndOutOfGroup(t *testing.T) {
	for _, z := range []float32{0.6, 1, 1.4} {
		h := groupHarness(t, z, grp("g", "", 300, 50, 400, 350), child("a", "", 20, 100))
		before := h.snapshot()
		h.press("a", 350, 20)
		if !h.ed.drag.targets["g"] {
			t.Fatalf("z=%v 拖曳中應高亮 g: %v", z, h.ed.drag.targets)
		}
		x, y := h.hdr("a")
		h.tt.Release(x, y)
		h.tt.Frame()
		h.wantParent("a", "g")
		h.wantAbsPos("a", 370, 120)
		h.wantPos("a", 70, 70)
		if h.ed.drag.targets != nil {
			t.Error("放開後不應保留高亮")
		}
		if c := h.chg[len(h.chg)-1]; c.Kind != ChangeBatch || len(c.Batch) != 2 {
			t.Errorf("應為移動+改掛的一筆 Batch: %+v", c)
		}
		h.undoRedo(before)

		h.ed.History.Clear()
		before = h.snapshot()
		h.press("a", -340, 0)
		if len(h.ed.drag.targets) != 0 {
			t.Errorf("拖出群組時不應高亮: %v", h.ed.drag.targets)
		}
		x, y = h.hdr("a")
		h.tt.Release(x, y)
		h.tt.Frame()
		h.wantParent("a", "")
		h.wantPos("a", 30, 120)
		h.undoRedo(before)
	}
}

func TestDropUsesNodeCenter(t *testing.T) {
	h := groupHarness(t, 1, grp("g", "", 300, 50, 400, 350), child("a", "", 20, 100))
	h.dragBy("a", 200, 0) // 中心 x = 290，在群組外（雖然右半部已重疊）
	h.wantParent("a", "")
	h.dragBy("a", 20, 0) // 中心 x = 310
	h.wantParent("a", "g")
	h.wantAbsPos("a", 240, 100)
}

// 預設關閉，一般節點（即使有子節點）也不會吸附。
func TestDropOptIn(t *testing.T) {
	h := groupHarness(t, 1, grp("g", "", 300, 50, 400, 350), child("a", "", 20, 100))
	h.ed.DragToGroup = false
	h.dragBy("a", 350, 20)
	h.wantParent("a", "")
	if c := h.chg[len(h.chg)-1]; c.Kind != ChangeMove {
		t.Errorf("未開啟時仍應是單一 ChangeMove: %+v", c)
	}

	plain := grp("p", "", 300, 50, 400, 350)
	plain.Group = false
	h = groupHarness(t, 1, plain, child("k", "p", 10, 200), child("a", "", 20, 100))
	h.dragBy("a", 350, 0)
	h.wantParent("a", "")
	h.dragBy("k", 500, 0) // 一般父節點的子節點拖出去也不脫離
	h.wantParent("k", "p")
}

func TestDropInnermostGroup(t *testing.T) {
	// 內層群組排在外層之前：以深度而非順序決定。
	h := groupHarness(t, 1, grp("in", "out", 40, 60, 300, 260), grp("out", "", 300, 40, 500, 420), child("a", "", 20, 100))
	h.press("a", 380, 30)
	if want := map[ID]bool{"in": true}; !reflect.DeepEqual(h.ed.drag.targets, want) {
		t.Fatalf("targets = %v", h.ed.drag.targets)
	}
	x, y := h.hdr("a")
	h.tt.Release(x, y)
	h.tt.Frame()
	h.wantParent("a", "in")
	h.wantAbsPos("a", 400, 130)
}

func TestDropIntoSelfOrDescendant(t *testing.T) {
	h := groupHarness(t, 1, grp("g", "", 100, 40, 500, 420), grp("in", "g", 40, 60, 300, 260))
	// 外層群組移一點點，其中心仍落在自己與子群組內。
	h.press("g", 10, 10)
	if len(h.ed.drag.targets) != 0 {
		t.Fatalf("不可放進自己或子孫: %v", h.ed.drag.targets)
	}
	x, y := h.hdr("g")
	h.tt.Release(x, y)
	h.tt.Frame()
	h.wantParent("g", "")
	h.wantParent("in", "g")
}

func TestDropMultiSelection(t *testing.T) {
	h := groupHarness(t, 1, grp("g", "", 450, 40, 450, 500),
		grp("sub", "", 20, 40, 220, 200), child("k", "sub", 20, 50), child("a", "", 20, 300))
	h.ed.SelectNodes("sub", "k", "a")
	h.tt.Frame()
	before := h.snapshot()
	h.dragBy("a", 500, 0)
	h.wantParent("sub", "g")
	h.wantParent("a", "g")
	h.wantParent("k", "sub") // 祖先也被選取的節點跟著祖先走
	h.wantAbsPos("sub", 520, 40)
	h.wantAbsPos("k", 540, 90)
	h.wantAbsPos("a", 520, 300)
	h.undoRedo(before)
}

func TestDragCancelKeepsParent(t *testing.T) {
	for name, cancel := range map[string]func(*harness){
		"escape":   func(h *harness) { h.tt.Key(0, ui.KeyEscape) },
		"canceled": func(h *harness) { h.tt.CancelPress() },
	} {
		h := groupHarness(t, 1, grp("g", "", 300, 50, 400, 350), child("a", "", 20, 100))
		h.ed.AutoFitGroups = true
		before := h.snapshot()
		x, y := h.press("a", 350, 20)
		cancel(h)
		h.tt.Frame()
		h.tt.Move(x+10, y+10)
		h.tt.Release(x+10, y+10)
		h.tt.Frame()
		if got := h.snapshot(); !reflect.DeepEqual(got, before) {
			t.Errorf("%s: %v，應為 %v", name, got, before)
		}
		if len(h.chg) != 0 || h.ed.History.CanUndo() || h.ed.drag.targets != nil {
			t.Errorf("%s: 不應有變更或高亮: %+v", name, h.chg)
		}
	}
}

func TestExtentParentNeverDetaches(t *testing.T) {
	k := child("k", "g", 20, 50)
	k.Extent = ExtentParent
	h := groupHarness(t, 1, grp("g", "", 100, 50, 400, 350), k)
	h.dragBy("k", 600, 0)
	h.wantParent("k", "g")
	h.wantPos("k", 260, 50) // 夾在父節點右緣
}

// 撐大（含向左上）：原點改變時兄弟節點的絕對位置不變。
func TestAutoFitGrow(t *testing.T) {
	for _, z := range []float32{0.7, 1, 1.3} {
		h := groupHarness(t, z, grp("g", "", 300, 200, 300, 260), child("b", "g", 40, 40), child("a", "g", 100, 100))
		h.ed.DragToGroup, h.ed.AutoFitGroups = false, true
		before := h.snapshot()
		h.dragBy("a", -200, -150) // a 的絕對位置 (200,150)
		h.wantAbsPos("a", 200, 150)
		h.wantAbsPos("b", 340, 240)
		h.wantRect("g", 180, 102, 420, 358) // 左 200-20，上 150-20-28
		h.undoRedo(before)

		h.ed.History.Clear()
		before = h.snapshot()
		h.dragBy("a", 500, 300) // 向右下：原點不動
		h.wantRect("g", 180, 102, 680, 478)
		h.wantAbsPos("b", 340, 240)
		h.undoRedo(before)
	}
}

// 拖入群組 + 撐大 + 巢狀傳遞 = 一筆 undo。
func TestAutoFitNestedAttach(t *testing.T) {
	h := groupHarness(t, 1, grp("out", "", 250, 40, 350, 350), grp("in", "out", 30, 50, 280, 260),
		child("k", "in", 20, 50), child("a", "", 20, 250))
	h.ed.AutoFitGroups = true
	before := h.snapshot()
	h.dragBy("a", 350, 0) // a 中心 (440,305) 在 in（280..560 x 90..350）內
	h.wantParent("a", "in")
	h.wantAbsPos("a", 370, 250)
	h.wantAbsPos("k", 300, 140)
	h.wantRect("in", 30, 50, 280, 290)   // 下緣：250+110+20 = 380
	h.wantRect("out", 250, 40, 350, 360) // 下緣：380+20 = 400
	h.undoRedo(before)
}

func TestAutoFitShrinkAndMinSize(t *testing.T) {
	h := groupHarness(t, 1, grp("g", "", 100, 50, 500, 450), child("a", "g", 300, 300), child("b", "g", 40, 60))
	h.ed.DragToGroup, h.ed.AutoFitGroups, h.ed.AutoShrinkGroups = false, true, true
	before := h.snapshot()
	h.dragBy("a", -200, -200)
	// 子節點範圍（舊座標）x 40..240、y 60..210。
	h.wantRect("g", 120, 62, 240, 218)
	h.wantAbsPos("a", 200, 150)
	h.wantAbsPos("b", 140, 110)
	h.undoRedo(before)

	small := child("s", "g", 100, 100)
	small.W, small.H = 80, 40
	g := grp("g", "", 100, 50, 500, 450)
	g.MinWidth, g.MinHeight = 300, 200
	h = groupHarness(t, 1, g, small)
	h.ed.DragToGroup, h.ed.AutoFitGroups, h.ed.AutoShrinkGroups = false, true, true
	h.dragBy("s", 10, 0)
	h.wantRect("g", 190, 102, 300, 200)
	h.wantAbsPos("s", 210, 150)
}

// 自動尺寸的群組與子節點用量測值；沒有改變的軸維持 0。
func TestAutoFitAutoSizedNodes(t *testing.T) {
	g := grp("g", "", 100, 50, 0, 0)
	k := mkAuto("k", 20, 50)
	k.ParentID = "g"
	h := groupHarness(t, 1, g, k)
	h.ed.DragToGroup, h.ed.AutoFitGroups = false, true
	gw, gh := h.ed.NodeSize(g)
	kw, _ := h.ed.NodeSize(k)
	before := h.snapshot()
	h.dragBy("k", 300, 0)
	if g.W != 320+kw+20 || kw == h.ed.DefaultWidth {
		t.Errorf("寬度應依量測值撐大: g.W=%v kw=%v gw=%v", g.W, kw, gw)
	}
	if _, kh := h.ed.NodeSize(k); 50+kh+20 > gh && g.H != 50+kh+20 {
		t.Errorf("高度: g.H=%v kh=%v gh=%v", g.H, kh, gh)
	} else if 50+kh+20 <= gh && g.H != 0 {
		t.Errorf("未改變的軸應維持自動: g.H=%v", g.H)
	}
	h.undoRedo(before)
}

func TestAutoFitOnResizeDeleteAndSetParent(t *testing.T) {
	h := groupHarness(t, 1, grp("g", "", 100, 50, 300, 250), child("a", "g", 20, 48), child("free", "", 600, 50))
	h.ed.AutoFitGroups, h.ed.AutoShrinkGroups, h.ed.NodesResizable = true, true, true
	h.ed.SelectNode("a")
	h.tt.Frame()
	before := h.snapshot()
	h.pull("a", 1, 1, 200, 100)
	h.wantRect("g", 100, 50, 380, 278)
	h.undoRedo(before)

	h.ed.History.Clear()
	before = h.snapshot()
	if !h.ed.SetParent("free", "g") {
		t.Fatal("SetParent")
	}
	h.wantAbsPos("free", 600, 50)
	h.wantAbsPos("a", 120, 98)
	if x, _, w, _, _ := h.ed.NodesBounds([]ID{"g"}); x != 100 || w != 660 {
		t.Errorf("g 應撐大到包住 free: x=%v w=%v", x, w)
	}
	h.undoRedo(before)

	h.ed.History.Clear()
	before = h.snapshot()
	h.ed.SelectNode("free")
	h.ed.DeleteSelection()
	h.wantAbsPos("a", 120, 98)
	if w := h.g.Node("g").W; w != 380 {
		t.Errorf("刪除後應收縮: %v", w)
	}
	h.ed.Undo()
	if got := h.snapshot(); !reflect.DeepEqual(got, before) {
		t.Errorf("undo 刪除: %v，應為 %v", got, before)
	}
}

func TestGroupSelectionAndUngroup(t *testing.T) {
	h := groupHarness(t, 1, grp("p", "", 50, 40, 800, 500), child("a", "p", 100, 100), child("b", "p", 400, 200), child("c", "", 700, 20))
	h.g.AddEdge(&Edge{From: PortRef{"a", "out"}, To: PortRef{"b", "in"}})
	h.ed.SelectNodes("a", "b")
	before := h.snapshot()
	id, ok := h.ed.GroupSelection(nil)
	if !ok {
		t.Fatal("GroupSelection")
	}
	h.tt.Frame()
	g := h.g.Node(id)
	if !g.Group || g.ParentID != "p" {
		t.Fatalf("新群組: %+v", g)
	}
	h.wantRect(id, 80, 52, 480, 278)
	h.wantParent("a", id)
	h.wantParent("b", id)
	h.wantAbsPos("a", 150, 140)
	h.wantAbsPos("b", 450, 240)
	if s := h.nodeSel(); !slices.Equal(s, []ID{id}) {
		t.Errorf("應選取新群組: %v", s)
	}
	order := func() (ids []ID) {
		for _, n := range h.g.Nodes {
			ids = append(ids, n.ID)
		}
		return
	}
	if want := []ID{"p", id, "a", "b", "c"}; !slices.Equal(order(), want) {
		t.Errorf("順序 %v", order())
	}
	h.undoRedo(before)

	h.ed.History.Clear()
	g.Inputs = []Port{{ID: "in"}}
	h.g.AddEdge(&Edge{From: PortRef{"c", "out"}, To: PortRef{id, "in"}})
	h.ed.SelectNode(id)
	before = h.snapshot()
	if !h.ed.Ungroup() {
		t.Fatal("Ungroup")
	}
	h.tt.Frame()
	h.wantParent("a", "p")
	h.wantParent("b", "p")
	h.wantAbsPos("a", 150, 140)
	h.wantAbsPos("b", 450, 240)
	if h.g.Node(id) != nil || len(h.g.Edges) != 1 {
		t.Errorf("群組與它的邊應移除: edges=%d", len(h.g.Edges))
	}
	if s := h.nodeSel(); !sameSet(s, []ID{"a", "b"}) {
		t.Errorf("應選取釋出的子節點: %v", s)
	}
	h.undoRedo(before)
	h.ed.Undo()
	if len(h.g.Edges) != 2 || !slices.Equal(order(), []ID{"p", id, "a", "b", "c"}) {
		t.Errorf("undo 應還原邊與順序: %d %v", len(h.g.Edges), order())
	}
}

func TestGroupSelectionAcrossParents(t *testing.T) {
	pinned := child("x", "g1", 10, 50)
	pinned.Extent = ExtentParent
	h := groupHarness(t, 1, grp("g1", "", 40, 40, 300, 300), child("a", "g1", 100, 100), pinned, child("c", "", 500, 100))
	h.ed.SelectNodes("a", "c", "x")
	id, ok := h.ed.GroupSelection(&Node{ID: "new", Title: "N"})
	if !ok || id != "new" {
		t.Fatal(id, ok)
	}
	h.wantParent("new", "")
	h.wantParent("a", "new")
	h.wantParent("c", "new")
	h.wantParent("x", "g1") // ExtentParent 不可離開父節點
	h.wantAbsPos("a", 140, 140)
	h.wantAbsPos("c", 500, 100)
	h.ed.SelectNode("a")
	if _, ok := h.ed.GroupSelection(&Node{ID: "c"}); ok {
		t.Error("重複的 ID 應拒絕")
	}
}

func TestGroupingReadOnly(t *testing.T) {
	h := groupHarness(t, 1, grp("g", "", 300, 50, 400, 350), child("k", "g", 20, 50), child("a", "", 20, 100))
	h.ed.ReadOnly, h.ed.AutoFitGroups = true, true
	h.ed.SelectNode("a")
	if _, ok := h.ed.GroupSelection(nil); ok {
		t.Error("ReadOnly 不可群組化")
	}
	if h.ed.Ungroup("g") {
		t.Error("ReadOnly 不可解散")
	}
	h.dragBy("a", 350, 20) // 仍可移動，但不改掛、不撐大
	h.wantParent("a", "")
	h.wantRect("g", 300, 50, 400, 350)
}

// 撐大不超出 NodeExtent，也不超出不會跟著撐大的 ExtentParent 父節點；NoDelete 的群組不解散。
func TestAutoFitLimitsAndNoDelete(t *testing.T) {
	g := grp("g", "p", 20, 40, 300, 250)
	g.Extent, g.NoDelete = ExtentParent, true
	plain := grp("p", "", 40, 40, 500, 400)
	plain.Group = false
	h := groupHarness(t, 1, plain, g, child("k", "g", 20, 50))
	h.ed.DragToGroup, h.ed.AutoFitGroups = false, true
	h.dragBy("k", 450, 0)
	h.wantRect("g", 20, 40, 480, 250) // 寬度停在父節點右緣 500
	if h.ed.Ungroup("g") {
		t.Error("NoDelete 的群組不應解散")
	}
	h.ed.Undo()
	h.ed.NodeExtent = ui.Rect{X: 0, Y: 0, W: 400, H: 600}
	h.tt.Frame()
	h.dragBy("k", 450, 0)
	h.wantRect("g", 20, 40, 340, 250) // 絕對右緣停在 400
}

// 任何經由 notify 提交的動作（移動、新增節點）都會撐大群組，並併成一筆 undo。
func TestAutoFitCoversEveryCommittedChange(t *testing.T) {
	for _, on := range []bool{false, true} {
		h := groupHarness(t, 1, grp("g", "", 100, 100, 200, 180), child("k", "g", 40, 50))
		h.ed.AutoFitGroups = on
		before := h.snapshot()
		move := Change{Kind: ChangeMove, Moves: []Move{{"k", [2]float32{40, 50}, [2]float32{400, 50}}}}
		h.g.Apply(move)
		h.ed.notify(move, true)
		w, _ := h.ed.NodeSize(h.g.Node("k"))
		want := float32(200)
		if on {
			want = 400 + w + 20
		}
		if got := h.g.Node("g").W; !near2(got, want) {
			t.Errorf("AutoFitGroups=%v：移動後群組寬 %v，應為 %v", on, got, want)
		}
		h.undoRedo(before)

		h.ed.Undo()
		add := Change{Kind: ChangeAddNode, Node: child("z", "g", 40, 400), Index: len(h.g.Nodes)}
		h.g.Apply(add)
		h.ed.notify(add, true)
		if got := h.g.Node("g").H; (got > 400) != on {
			t.Errorf("AutoFitGroups=%v：新增節點後群組高 %v", on, got)
		}
		h.undoRedo(before)
	}
}
