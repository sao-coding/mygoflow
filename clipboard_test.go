package mygoflow

import (
	"maps"
	"testing"

	"github.com/egoist/mygo/ui"
)

func clipHarness(t *testing.T) *harness { return flagHarness(t, 1) }

func (h *harness) click(id ID) {
	x, y := h.hdr(id)
	h.tt.ClickAt(x, y)
}

// wantGraph 檢查節點／邊數量、ID 不重複、父節點排在子節點之前。
func (h *harness) wantGraph(nodes, edges int) {
	h.t.Helper()
	if len(h.g.Nodes) != nodes || len(h.g.Edges) != edges {
		h.t.Fatalf("nodes=%d edges=%d，應為 %d/%d", len(h.g.Nodes), len(h.g.Edges), nodes, edges)
	}
	seen := map[ID]bool{}
	for _, ed := range h.g.Edges {
		if seen[ed.ID] {
			h.t.Errorf("邊 ID 重複 %s", ed.ID)
		}
		seen[ed.ID] = true
		if h.g.Node(ed.From.Node) == nil || h.g.Node(ed.To.Node) == nil {
			h.t.Errorf("懸空的邊 %+v", ed)
		}
	}
	clear(seen)
	for _, n := range h.g.Nodes {
		if seen[n.ID] {
			h.t.Errorf("節點 ID 重複 %s", n.ID)
		}
		seen[n.ID] = true
	}
}

func (h *harness) wantAbs(id ID, x, y float32) {
	h.t.Helper()
	n := h.g.Node(id)
	if n == nil {
		h.t.Fatalf("沒有節點 %s", id)
	}
	if ax, ay := h.g.NodePosition(n); !near2(ax, x) || !near2(ay, y) {
		h.t.Errorf("%s 絕對位置 (%v,%v)，應為 (%v,%v)", id, ax, ay, x, y)
	}
}

func TestCopyPasteShortcuts(t *testing.T) {
	h := clipHarness(t)
	h.g.Edges[0].Label = "L"
	h.ed.SelectNodes("a", "b")
	h.tt.Frame()
	h.click("c")
	h.ed.SelectNodes("a", "b") // 焦點在節點 c，選取 a、b
	h.tt.Key(ui.Cmd, ui.KeyC)
	h.wantGraph(3, 1)
	h.tt.Key(ui.Cmd, ui.KeyV)
	h.wantGraph(5, 2)
	h.wantAbs("a-2", 60, 80)
	h.wantAbs("b-2", 380, 140)
	ed := h.g.Edges[1]
	if ed.From != (PortRef{"a-2", "out"}) || ed.To != (PortRef{"b-2", "in"}) || ed.Label != "L" || ed.ID == h.g.Edges[0].ID {
		t.Errorf("邊=%+v", ed)
	}
	if s := h.ed.Selection(); !sameSet(s.Nodes, []ID{"a-2", "b-2"}) || !sameSet(s.Edges, []ID{ed.ID}) {
		t.Errorf("選取=%+v", s)
	}
	h.tt.Key(ui.Cmd, ui.KeyV) // 連續貼上：位移遞增
	h.wantGraph(7, 3)
	h.wantAbs("a-3", 80, 100)
	if len(h.chg) != 2 {
		t.Errorf("每次貼上一筆 Change: %d", len(h.chg))
	}
	h.tt.Key(ui.Cmd, ui.KeyZ)
	h.wantGraph(5, 2)
	h.tt.Key(ui.Cmd, ui.KeyZ)
	h.wantGraph(3, 1)
	h.tt.Key(ui.Cmd, ui.KeyY)
	h.wantGraph(5, 2)
	h.wantAbs("b-2", 380, 140)
}

// 只有一端被複製的邊不貼上；只選邊時 Copy 不動剪貼簿。
func TestCopyKeepsOnlyInnerEdges(t *testing.T) {
	h := clipHarness(t)
	h.ed.SelectNode("a")
	if !h.ed.Copy() {
		t.Fatal("Copy")
	}
	h.ed.SelectEdge(h.g.Edges[0].ID)
	if h.ed.Copy() || h.ed.Duplicate() || h.ed.Cut() {
		t.Error("只選邊時不應有動作")
	}
	if !h.ed.Paste() {
		t.Fatal("Paste")
	}
	h.wantGraph(4, 1)
}

func TestClipboardSnapshotIsIndependent(t *testing.T) {
	h := clipHarness(t)
	a := h.g.Node("a")
	a.Style = &NodeStyle{Radius: 3}
	a.Data = map[string]int{"v": 1}
	h.ed.Content = nil
	calls := 0
	h.ed.CloneData = func(d any) any {
		calls++
		if m, ok := d.(map[string]int); ok {
			return maps.Clone(m)
		}
		return d
	}
	h.ed.SelectNodes("a", "b")
	h.ed.Copy()
	a.X, a.Title, a.Style.Radius, a.Inputs[0].ID, a.Outputs[0].ID = 999, "changed", 9, "x", "y"
	a.Data.(map[string]int)["v"] = 2
	h.g.Edges[0].Label = "changed"
	h.ed.DeleteSelection()
	h.ed.Paste()
	h.ed.Paste()
	h.wantGraph(5, 2)
	p, q := h.g.Node("a-2"), h.g.Node("a-3")
	if p == nil || q == nil {
		t.Fatalf("nodes=%v", h.g.Nodes)
	}
	if p.Title != "a" || p.Style.Radius != 3 || p.Inputs[0].ID != "in" || p.Outputs[0].ID != "out" || p.Data.(map[string]int)["v"] != 1 {
		t.Errorf("快照被改到: %+v %+v", p, p.Style)
	}
	if p.Style == q.Style || &p.Inputs[0] == &q.Inputs[0] || h.g.Edges[0].Label != "" {
		t.Error("兩次貼上共用資料，或邊快照被改到")
	}
	p.Data.(map[string]int)["v"] = 5
	if q.Data.(map[string]int)["v"] != 1 {
		t.Error("Data 應各自獨立")
	}
	if calls == 0 {
		t.Error("CloneData 未呼叫")
	}
}

// 預設淺複製：指標 Data 與原件共用。
func TestCopyDataShallowByDefault(t *testing.T) {
	h := clipHarness(t)
	h.ed.SelectNode("a")
	h.ed.Duplicate()
	if h.g.Node("a-2").Data != h.g.Node("a").Data {
		t.Error("預設應沿用同一個值")
	}
}

func TestDuplicate(t *testing.T) {
	h := clipHarness(t)
	h.click("c")
	h.tt.Key(ui.Cmd, ui.KeyD)
	h.wantGraph(4, 1)
	h.wantAbs("c-2", 380, 360)
	h.tt.Key(ui.Cmd, ui.KeyD) // 選取的是副本，位移自然累加
	h.wantAbs("c-3", 400, 380)
	if h.ed.Clipboard != nil {
		t.Error("Duplicate 不應動剪貼簿")
	}
	h.tt.Key(ui.Cmd, ui.KeyZ)
	h.wantGraph(4, 1)
	h.ed.SnapGrid = 16
	h.ed.SelectNode("c")
	h.ed.Duplicate()
	h.wantPos("c-3", 392, 372) // 20 進位成 32
}

// 節點被剪掉後焦點仍在畫布，可以直接貼上與復原。
func TestCutPasteUndo(t *testing.T) {
	h := clipHarness(t)
	h.click("a")
	h.tt.Key(ui.Cmd, ui.KeyX)
	h.wantGraph(2, 0)
	h.tt.Frame()
	h.tt.Key(ui.Cmd, ui.KeyV)
	h.wantGraph(3, 0)
	h.wantAbs("a-2", 60, 80)
	h.tt.Key(ui.Cmd, ui.KeyZ)
	h.tt.Key(ui.Cmd, ui.KeyZ) // Cut 只佔一筆
	h.wantGraph(3, 1)
	h.wantAbs("a", 40, 60)
	h.tt.Key(ui.Cmd, ui.KeyY)
	h.wantGraph(2, 0)
}

func TestCutNoDelete(t *testing.T) {
	h := clipHarness(t)
	h.g.Node("a").NoDelete = true
	h.ed.SelectNode("a")
	if h.ed.Cut() {
		t.Error("全部受保護時 Cut 不動作")
	}
	h.ed.SelectNodes("a", "b")
	if !h.ed.Cut() {
		t.Fatal("Cut")
	}
	h.wantGraph(2, 0)
	h.ed.Paste()
	h.wantGraph(3, 0)
	if h.g.Node("b-2") == nil || h.g.Node("a-2") != nil {
		t.Error("受保護的節點不應進剪貼簿")
	}
}

func TestClipboardReadOnly(t *testing.T) {
	h := clipHarness(t)
	h.ed.ReadOnly = true
	h.click("a")
	h.tt.Key(ui.Cmd, ui.KeyC)
	for _, k := range []ui.Key{ui.KeyX, ui.KeyV, ui.KeyD} {
		h.tt.Key(ui.Cmd, k)
	}
	if h.ed.Cut() || h.ed.Paste() || h.ed.Duplicate() {
		t.Error("ReadOnly")
	}
	h.wantGraph(3, 1)
	if h.ed.Clipboard == nil || h.ed.Clipboard.Empty() || len(h.chg) != 0 {
		t.Error("ReadOnly 仍可 Copy")
	}
}

// macOS 的編輯選單送的是命令而不是按鍵。
func TestClipboardMenuCommands(t *testing.T) {
	h := clipHarness(t)
	h.click("a")
	h.tt.Command("copy")
	h.tt.Command("paste")
	h.wantGraph(4, 1)
	h.click("b")
	h.tt.Command("cut")
	h.wantGraph(3, 0)
	h.tt.Frame()
	h.tt.Command("paste") // 焦點在畫布
	h.wantGraph(4, 0)
}

func TestClipboardShortcutsIgnoredInTextInput(t *testing.T) {
	h := clipHarness(t)
	h.ed.SelectNode("b")
	h.ed.Copy() // 剪貼簿有內容，若快捷鍵漏出去就會貼上
	h.ed.SelectNode("a")
	h.tt.Frame()
	rc, ok := h.tt.Find("a clicks=0")
	if !ok {
		t.Fatal("找不到節點內容")
	}
	h.tt.ClickAt(rc.X+10, rc.Y+rc.H+20) // TextInput
	h.tt.Frame()
	h.tt.Type("hello")
	for _, k := range []ui.Key{ui.KeyA, ui.KeyC, ui.KeyX, ui.KeyV, ui.KeyD} {
		h.tt.Key(ui.Cmd, k)
		h.wantGraph(3, 1)
	}
	for _, c := range []string{"selectAll", "copy", "cut", "paste"} {
		h.tt.Command(c)
		h.wantGraph(3, 1)
	}
	if got := h.g.Node("a").Data.(*nd).text; got != "hello" {
		t.Errorf("輸入框內容 %q（剪下再貼上應還原）", got)
	}
	if len(h.chg) != 0 || h.ed.Clipboard.snap.nodes[0].node.ID != "b" {
		t.Error("節點剪貼簿不應被動到")
	}
}

func TestCopyGroup(t *testing.T) {
	h := subHarness(t, 1)
	h.g.AddEdge(&Edge{From: PortRef{"k1", "out"}, To: PortRef{"k2", "in"}})
	h.ed.SelectNodes("k1", "g") // 父子同時選取：子節點不重複位移
	h.ed.Copy()
	h.ed.Paste()
	h.wantGraph(6, 2)
	h.wantAbs("g-2", 120, 120)
	h.wantAbs("k1-2", 140, 170)
	h.wantAbs("k2-2", 420, 320)
	h.wantPos("k1-2", 20, 50)
	if h.g.Node("k1-2").ParentID != "g-2" || h.g.Node("k2-2").ParentID != "g-2" || h.g.Nodes[3].ID != "g-2" {
		t.Error("父子關係或順序錯誤")
	}
	if ed := h.g.Edges[1]; ed.From.Node != "k1-2" || ed.To.Node != "k2-2" {
		t.Errorf("邊=%+v", ed)
	}
	if !h.ed.Undo() {
		t.Fatal("undo")
	}
	h.wantGraph(3, 1)
	h.ed.Redo()
	h.wantGraph(6, 2)
	h.wantAbs("k2-2", 420, 320)
}

func TestCopyChildOnly(t *testing.T) {
	h := subHarness(t, 1)
	h.ed.SelectNode("k1")
	h.ed.Copy()
	h.ed.Paste() // 原父節點還在：留在裡面
	h.wantAbs("k1-2", 140, 170)
	if h.g.Node("k1-2").ParentID != "g" {
		t.Error("應掛回原父節點")
	}
	h.g.Node("g").X = 200 // 父節點移動後，貼上的跟著父節點
	h.ed.Paste()
	h.wantAbs("k1-3", 260, 190)
	h.ed.SelectNode("g")
	h.ed.DeleteSelection()
	h.ed.Paste() // 原父節點已刪除：變成根節點，放在複製當下的絕對位置 + 3 格
	n := h.g.Node("k1-2")
	if n == nil || n.ParentID != "" {
		t.Fatalf("應脫離父節點: %+v", n)
	}
	h.wantAbs("k1-2", 180, 210)
}

func TestCutChildAndParentDeletedLater(t *testing.T) {
	h := subHarness(t, 1)
	h.ed.SelectNode("k1")
	h.ed.Cut()
	h.ed.Paste()
	h.wantAbs("k1-2", 140, 170)
	if h.g.Node("k1-2").ParentID != "g" {
		t.Error("剪下的子節點應貼回原父節點")
	}
	// 同 ID 的另一個節點不算原父節點。
	h.g.Edges = nil
	h.g.Nodes = []*Node{mkGroup("g", 0, 0, 100, 100)}
	h.ed.Paste()
	if n := h.g.Nodes[1]; n.ParentID != "" {
		t.Errorf("不應掛到同 ID 的新節點: %+v", n)
	}
}

// 貼上的節點遵守 ExtentParent 與 NodeExtent。
func TestPasteRespectsExtent(t *testing.T) {
	h := subHarness(t, 1)
	k := h.g.Node("k2")
	k.Extent, k.X, k.Y = ExtentParent, 460, 290 // 貼著父節點右下角
	h.ed.SelectNode("k2")
	h.ed.Duplicate()
	h.wantPos("k2-2", 460, 290)
}

func TestSharedClipboard(t *testing.T) {
	a, b := clipHarness(t), clipHarness(t)
	cb := &Clipboard{}
	a.ed.Clipboard, b.ed.Clipboard = cb, cb
	a.ed.SelectNodes("a", "b")
	a.ed.Copy()
	if !b.ed.Paste() {
		t.Fatal("Paste")
	}
	b.wantGraph(5, 2)
	a.wantGraph(3, 1)
	cb.Clear()
	if b.ed.Paste() {
		t.Error("清空後不應貼上")
	}
}

// 用 Delete 刪掉有焦點的節點後，不必先點畫布就能復原與貼上。
func TestUndoRightAfterDeleteKey(t *testing.T) {
	h := newHarness(t)
	h.ed.History = &History{}
	h.tt.Frame()
	h.tt.ClickAt(h.header("a"))
	h.tt.Key(0, ui.KeyDelete)
	h.tt.Frame()
	if h.g.Node("a") != nil {
		t.Fatal("Delete 沒有刪掉節點")
	}
	h.tt.Key(ui.Cmd, ui.KeyZ)
	h.tt.Frame()
	if h.g.Node("a") == nil {
		t.Error("Delete 後 Ctrl+Z 沒有作用")
	}
}

// 同一個 Editor 顯示在兩個視窗時，Delete 與剪下不可 panic。
func TestDeleteAndCutWithTwoWindows(t *testing.T) {
	h := newHarness(t)
	h.tt.Frame()
	other := ui.NewTester(h.ed.View, 960, 600)
	other.Frame()
	h.tt.ClickAt(h.header("a"))
	h.tt.Key(0, ui.KeyDelete)
	h.tt.ClickAt(h.header("b"))
	h.tt.Key(ui.Cmd, ui.KeyX)
	h.wantGraph(1, 0)
}
