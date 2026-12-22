package mygoflow

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func paletteHarness(t *testing.T, nodes ...*Node) *harness {
	t.Helper()
	h := newHarness(t, nodes...)
	h.ed.History = &History{}
	h.ed.SearchDuration = 0
	h.tt.Frame()
	return h
}

func (h *harness) key(k ui.Key) { h.tt.Key(0, k) }

func (h *harness) shows(s string) bool { _, ok := h.tt.Find(s); return ok }

func (h *harness) centered(id ID) bool {
	x, y, w, ht, _ := h.ed.NodesBounds([]ID{id})
	cx, cy := center(h)
	return close2(cx, x+w/2) && close2(cy, y+ht/2)
}

func (h *harness) openSearch() {
	h.ed.OpenNodeSearch()
	h.tt.Frame()
}

func template(name, id string, keywords ...string) NodeTemplate {
	return NodeTemplate{Name: name, Keywords: keywords, New: func() *Node {
		return &Node{ID: ID(id), Title: name, W: 100, H: 60, Data: &nd{}}
	}}
}

func TestSearchFiltersSelectsAndCenters(t *testing.T) {
	h := paletteHarness(t)
	h.g.Node("b").Title = "Language Model"
	h.openSearch()
	if !h.ed.PaletteOpen() || !h.tt.Focused("Search nodes") {
		t.Fatal("search not open and focused")
	}
	h.tt.Type("lANGUAGE")
	if !h.shows("Go to Language Model (b)") || h.shows("Go to a (a)") || h.shows("Go to c (c)") {
		t.Fatalf("filter by title: %v", h.tt.Texts())
	}
	h.key(ui.KeyEnter)
	if h.ed.PaletteOpen() || h.shows("Search nodes") {
		t.Error("still open")
	}
	if s := h.nodeSel(); len(s) != 1 || s[0] != "b" || !h.centered("b") {
		t.Errorf("sel=%v centered=%v", s, h.centered("b"))
	}
	// 焦點回到畫布：Delete 刪掉選到的節點，Undo 復原。
	h.key(ui.KeyDelete)
	if h.g.Node("b") != nil {
		t.Fatal("Delete after search did nothing")
	}
	h.tt.Key(ui.Cmd, ui.KeyZ)
	if h.g.Node("b") == nil {
		t.Fatal("Undo after search did nothing")
	}
}

func TestSearchByIDAndCustomMatcher(t *testing.T) {
	h := paletteHarness(t)
	h.g.Node("c").Title = "Output"
	h.openSearch()
	h.tt.Type("C")
	if !h.shows("Go to Output (c)") || h.shows("Go to a (a)") {
		t.Fatalf("filter by ID: %v", h.tt.Texts())
	}
	h.ed.ClosePalette()
	h.ed.NodeMatcher = func(n *Node, q string) bool { return n.ID != "a" && (q == "" || (n.ID == "b" && q == "llm")) }
	h.openSearch()
	if h.shows("Go to a (a)") || !h.shows("Go to b (b)") {
		t.Fatal("matcher can hide nodes on an empty query")
	}
	h.tt.Type(" llm ")
	if !h.shows("Go to b (b)") || h.shows("Go to Output (c)") {
		t.Fatalf("custom matcher: %v", h.tt.Texts())
	}
}

func TestSearchChildNodeCentersAtAbsolutePosition(t *testing.T) {
	p := &Node{ID: "p", Title: "Parent", X: 900, Y: 700, W: 400, H: 300, Data: &nd{}}
	k := &Node{ID: "k", Title: "Kid", ParentID: "p", X: 200, Y: 100, W: 100, H: 60, Data: &nd{}}
	h := paletteHarness(t, p, k)
	h.openSearch()
	h.tt.Type("kid")
	h.key(ui.KeyEnter)
	if x, y := center(h); !close2(x, 900+200+50) || !close2(y, 700+100+30) {
		t.Errorf("center = %v,%v", x, y)
	}
}

func TestSearchAnimatesAndKeepsSelectionForNoSelect(t *testing.T) {
	h := paletteHarness(t)
	h.ed.SearchDuration = 200 * time.Millisecond
	h.g.Node("c").NoSelect = true
	h.ed.SelectNode("a")
	h.openSearch()
	h.tt.Type("c")
	h.key(ui.KeyEnter)
	if h.centered("c") {
		t.Fatal("should animate, not jump")
	}
	for range 10 {
		h.tt.Advance(50 * time.Millisecond)
	}
	if !h.centered("c") {
		t.Error("not centered after the transition")
	}
	if s := h.nodeSel(); len(s) != 1 || s[0] != "a" {
		t.Errorf("NoSelect result changed the selection: %v", s)
	}
}

func TestPaletteKeyboardNavigationAndClamp(t *testing.T) {
	h := paletteHarness(t)
	pick := func(keys ...ui.Key) ID {
		h.ed.ClearSelection()
		h.openSearch()
		for _, k := range keys {
			h.key(k)
		}
		h.key(ui.KeyEnter)
		if s := h.nodeSel(); len(s) == 1 {
			return s[0]
		}
		return ""
	}
	for _, tc := range []struct {
		keys []ui.Key
		want ID
	}{
		{nil, "a"},
		{[]ui.Key{ui.KeyDown}, "b"},
		{[]ui.Key{ui.KeyDown, ui.KeyDown, ui.KeyUp}, "b"},
		{[]ui.Key{ui.KeyUp}, "c"},
		{[]ui.Key{ui.KeyDown, ui.KeyDown, ui.KeyDown}, "a"},
	} {
		if got := pick(tc.keys...); got != tc.want {
			t.Errorf("%v: got %q want %q", tc.keys, got, tc.want)
		}
	}
	// 選到最後一項後過濾到剩一項：不可越界。
	h.ed.ClearSelection()
	h.openSearch()
	h.key(ui.KeyUp)
	h.tt.Type("b")
	h.key(ui.KeyEnter)
	if s := h.nodeSel(); len(s) != 1 || s[0] != "b" {
		t.Errorf("after filtering: %v", s)
	}
	// 沒有結果時 Enter 與方向鍵不動作。
	h.openSearch()
	h.tt.Type("zzz")
	h.key(ui.KeyDown)
	h.key(ui.KeyEnter)
	if !h.ed.PaletteOpen() || !h.shows("No results") {
		t.Error("empty list should stay open")
	}
	// 結果在開啟中被刪掉也不越界。
	h.g.Nodes = nil
	h.tt.Frame()
	h.key(ui.KeyEnter)
}

func TestPaletteEscapeAndTypingDoesNotDeleteNodes(t *testing.T) {
	h := paletteHarness(t)
	h.ed.SelectNode("a")
	h.openSearch()
	h.tt.Type("ab")
	for _, k := range []ui.Key{ui.KeyBackspace, ui.KeyBackspace, ui.KeyBackspace, ui.KeyDelete} {
		h.key(k)
	}
	h.tt.Key(ui.Cmd, ui.KeyZ)
	h.tt.Key(ui.Cmd, ui.KeyY)
	if len(h.g.Nodes) != 3 || len(h.chg) != 0 {
		t.Fatalf("typing in the palette changed the graph: %v", h.chg)
	}
	h.key(ui.KeyEscape)
	if h.ed.PaletteOpen() || h.shows("Search nodes") {
		t.Fatal("Escape did not close")
	}
	h.key(ui.KeyDelete)
	if h.g.Node("a") != nil {
		t.Error("canvas did not get the focus back")
	}
}

func TestPaletteClosesOnOutsidePressAndShields(t *testing.T) {
	h := paletteHarness(t)
	h.openSearch()
	vp := *h.vp
	r := findText(t, h, "Search nodes")
	h.drag(r.X+2, r.Y-3, r.X+80, r.Y+60) // 面板內距上拖曳
	h.tt.Scroll(r.X+10, r.Y+10, 20, 20)
	h.tt.Scroll(r.X+10, r.Y+40, 20, 20)
	h.tt.RightClickAt(r.X+10, r.Y+40)
	h.tt.Pinch(r.X+10, r.Y+40, 1.5)
	if *h.vp != vp || !h.ed.PaletteOpen() || h.g.Node("b").X != 360 {
		t.Fatalf("input leaked through the palette: vp=%+v open=%v", *h.vp, h.ed.PaletteOpen())
	}
	if !h.tt.Focused("Search nodes") {
		t.Error("pressing the panel took the focus from the input")
	}
	h.tt.ClickAt(900, 550) // 畫布空白處
	if h.ed.PaletteOpen() {
		t.Error("pressing outside should close the palette")
	}
}

func TestPaletteClickAndScrollAndLimit(t *testing.T) {
	var nodes []*Node
	for i := range 80 {
		nodes = append(nodes, mkNode(ID(fmt.Sprintf("n%02d", i)), float32(i)*300, 0))
	}
	h := paletteHarness(t, nodes...)
	h.openSearch()
	if !h.shows("30 more — keep typing") || h.shows("Go to n50 (n50)") {
		t.Fatalf("result limit: %v", h.tt.Texts())
	}
	in := findText(t, h, "Search nodes")
	visible := func(s string) bool {
		r, ok := h.tt.Find(s)
		return ok && r.H >= 27 && r.Y >= in.Y+in.H && r.Y+r.H <= in.Y+in.H+paletteListHeight+8
	}
	for range 30 {
		h.key(ui.KeyDown)
	}
	if !visible("Go to n30 (n30)") {
		r, ok := h.tt.Find("Go to n30 (n30)")
		t.Errorf("selected row not scrolled into view: %+v %v input %+v", r, ok, in)
	}
	for range 30 {
		h.key(ui.KeyUp)
	}
	if !visible("Go to n00 (n00)") {
		t.Error("did not scroll back up")
	}
	// 滾輪捲清單，不平移畫布。
	vp := *h.vp
	before := findText(t, h, "Go to n00 (n00)")
	h.tt.Scroll(before.X+20, before.Y+40, 0, 100)
	for range 10 {
		h.tt.Advance(50 * time.Millisecond)
	}
	if r, ok := h.tt.Find("Go to n00 (n00)"); *h.vp != vp || ok && r.Y == before.Y && r.H == before.H {
		t.Errorf("wheel: vp=%+v row %+v->%+v", *h.vp, before, r)
	}
	h.ed.PaletteMaxResults = 3
	h.openSearch()
	if !h.shows("77 more — keep typing") {
		t.Error("PaletteMaxResults ignored")
	}
	if err := h.tt.Click("Go to n02 (n02)"); err != nil {
		t.Fatal(err)
	}
	if s := h.nodeSel(); len(s) != 1 || s[0] != "n02" || h.ed.PaletteOpen() || !h.centered("n02") {
		t.Errorf("click: sel=%v", s)
	}
	h.key(ui.KeyDelete)
	if h.g.Node("n02") != nil {
		t.Error("canvas did not get the focus back after a click")
	}
}

func TestQuickAddAtCenterUndoRedo(t *testing.T) {
	h := paletteHarness(t)
	h.ed.NodeCatalog = []NodeTemplate{template("Prompt", "p1"), template("Model", "m1", "LLM", "chat")}
	*h.vp = Viewport{PanX: -100, PanY: 40, Zoom: 2}
	h.tt.Frame()
	if !h.ed.OpenQuickAdd() {
		t.Fatal("not opened")
	}
	h.tt.Frame()
	h.tt.Type("llm")
	if h.shows("Add Prompt") || !h.shows("Add Model") {
		t.Fatalf("keyword filter: %v", h.tt.Texts())
	}
	h.key(ui.KeyEnter)
	n := h.g.Node("m1")
	if n == nil || h.ed.PaletteOpen() {
		t.Fatal("not added")
	}
	cx, cy := center(h)
	if !close2(n.X+50, cx) || !close2(n.Y+30, cy) {
		t.Errorf("at %v,%v want centered on %v,%v", n.X, n.Y, cx, cy)
	}
	if s := h.nodeSel(); len(s) != 1 || s[0] != "m1" {
		t.Errorf("selection %v", s)
	}
	if len(h.chg) != 1 || h.chg[0].Kind != ChangeAddNode {
		t.Fatalf("changes %v", h.chg)
	}
	h.tt.Key(ui.Cmd, ui.KeyZ) // 焦點已回畫布
	if h.g.Node("m1") != nil || h.ed.History.CanUndo() {
		t.Fatal("undo should remove it in one step")
	}
	h.tt.Key(ui.Cmd, ui.KeyY)
	if h.g.Node("m1") == nil {
		t.Fatal("redo")
	}
}

func TestQuickAddAtPositionChildAndSnap(t *testing.T) {
	p := &Node{ID: "p", Title: "Parent", X: 100, Y: 100, W: 400, H: 300, Data: &nd{}}
	h := paletteHarness(t, p)
	h.ed.SnapGrid = 10
	h.ed.NodeCatalog = []NodeTemplate{
		{Name: "Root", New: func() *Node { return &Node{W: 100, H: 60, Data: &nd{}} }},
		{Name: "Child", New: func() *Node { return &Node{ID: "k", ParentID: "p", Extent: ExtentParent, W: 100, H: 60, Data: &nd{}} }},
	}
	h.ed.OpenQuickAddAt(203, 148)
	h.tt.Frame()
	h.key(ui.KeyEnter)
	if n := h.g.Node("n2"); n == nil || n.X != 200 || n.Y != 150 {
		t.Fatalf("root with generated ID: %+v", h.g.Nodes[len(h.g.Nodes)-1])
	}
	h.ed.OpenQuickAddAt(200, 150)
	h.tt.Frame()
	if err := h.tt.Click("Add Child"); err != nil {
		t.Fatal(err)
	}
	k := h.g.Node("k")
	if k == nil || k.X != 100 || k.Y != 50 {
		t.Fatalf("child position is relative to the parent: %+v", k)
	}
}

func TestQuickAddRejectsBadNodesAndReadOnly(t *testing.T) {
	h := paletteHarness(t)
	if h.ed.OpenQuickAdd() {
		t.Error("opened with an empty catalog")
	}
	a := h.g.Node("a")
	h.ed.NodeCatalog = []NodeTemplate{
		{Name: "Nil", New: func() *Node { return nil }},
		{Name: "NoFunc"},
		template("Dup", "a"),
		{Name: "Same", New: func() *Node { return a }},
		template("Good", "g"),
	}
	h.ed.OpenQuickAddAt(500, 500)
	h.tt.Frame()
	for _, name := range []string{"Nil", "NoFunc", "Dup", "Same"} {
		if err := h.tt.Click("Add " + name); err != nil {
			t.Fatal(err)
		}
		if !h.ed.PaletteOpen() || !h.shows("Couldn't add "+name) {
			t.Errorf("%s: should stay open with a message", name)
		}
	}
	if len(h.g.Nodes) != 3 || len(h.chg) != 0 || h.ed.History.CanUndo() || a.X != 40 || a.Y != 60 {
		t.Fatalf("graph changed: %v a=%v,%v", h.chg, a.X, a.Y)
	}
	// 開啟中切成唯讀：關閉且不可新增。
	h.ed.ReadOnly = true
	h.tt.Frame()
	if h.ed.PaletteOpen() || h.ed.OpenQuickAdd() || h.ed.OpenQuickAddAt(0, 0) {
		t.Error("quick-add must be unavailable when read-only")
	}
	if len(h.g.Nodes) != 3 {
		t.Error("added while read-only")
	}
}

func TestPaletteOpenedByShortcutAndSwitching(t *testing.T) {
	h := newHarness(t)
	h.ed.NodeCatalog = []NodeTemplate{template("Prompt", "p1")}
	h.tt = ui.NewTester(func(c *ui.Context) {
		h.ed.View(c)
		c.OnShortcut(ui.Cmd, ui.KeyK, h.ed.OpenNodeSearch) // View 之後呼叫也要生效
	}, 960, 600)
	h.tt.Frame()
	h.tt.ClickAt(900, 550)
	h.tt.Key(ui.Cmd, ui.KeyK)
	if !h.tt.Focused("Search nodes") {
		t.Fatal("shortcut did not open and focus the search")
	}
	h.tt.Type("abc")
	h.ed.OpenQuickAdd()
	h.tt.Frame()
	if !h.tt.Focused("Add node") || !h.shows("Add Prompt") || h.shows("Search nodes") {
		t.Fatalf("switching palettes: %v", strings.Join(h.tt.Texts(), "|"))
	}
	h.ed.ClosePalette()
	h.ed.ClosePalette()
	h.tt.Frame()
	h.ed.SelectNode("a")
	h.key(ui.KeyDelete)
	if h.g.Node("a") != nil {
		t.Error("ClosePalette did not return the focus")
	}
}
