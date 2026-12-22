package mygoflow

import (
	"fmt"
	"math"
	"slices"

	"github.com/egoist/mygo/ui"
)

// ---- 動態群組：拖放納管、自動撐大、群組化與解散 ----
//
// 只有 Node.Group 為 true 的節點是「群組」：一般節點（即使已有子節點）不會接收拖放，也不會自動調整大小。

// fitEpsilon 以下的尺寸差異視為沒有改變，避免浮點誤差產生多餘的 Change。
const fitEpsilon = 0.01

// groupDrop 是一個被拖曳節點放開後應有的父群組（nil = 根）。
type groupDrop struct {
	n, to *Node
}

// dropTargets 依目前位置決定每個「可改換父節點」的拖曳節點放開後的父群組。
// 只看最上層的拖曳節點（drag.origin）中實際移動過的；以節點中心判定，巢狀時取最內層。
func (e *Editor) dropTargets() []groupDrop {
	d := &e.drag
	if !e.DragToGroup || e.ReadOnly || !d.moved {
		return nil
	}
	var res []groupDrop
	var order []*Node
	for _, n := range e.draggedNodes() {
		if o := d.origin[n.ID]; n.X == o[0] && n.Y == o[1] {
			continue
		}
		// 一般節點的子節點不受影響；ExtentParent 的子節點不可離開父節點。
		if p := e.parentOf(n); p != nil && (!p.Group || n.Extent == ExtentParent) {
			continue
		}
		if order == nil {
			order = e.drawOrder()
		}
		w, h := e.NodeSize(n)
		x, y := e.abs(n)
		cx, cy := x+w/2, y+h/2
		var best *Node
		depth := 0
		for _, g := range order { // 同深度時後畫（在上面）的優先
			if !g.Group || e.inDragged(g) {
				continue
			}
			gw, gh := e.NodeSize(g)
			gx, gy := e.abs(g)
			if cx < gx || cx > gx+gw || cy < gy || cy > gy+gh {
				continue
			}
			if k := len(ancestry(g, e.lookup)); k >= depth {
				best, depth = g, k
			}
		}
		res = append(res, groupDrop{n, best})
	}
	return res
}

// inDragged 回報 n 是否為某個拖曳中節點本身或其子孫（走訪原始的 ParentID 鏈，與 SetParent 的循環檢查一致）。
func (e *Editor) inDragged(n *Node) bool {
	seen := map[*Node]bool{}
	for a := n; a != nil && !seen[a]; a = e.lookup(a.ParentID) {
		if _, ok := e.drag.origin[a.ID]; ok {
			return true
		}
		seen[a] = true
	}
	return false
}

// updateDropHint 更新拖曳中要高亮的目標群組。
func (e *Editor) updateDropHint() {
	e.drag.targets = nil
	for _, t := range e.dropTargets() {
		if t.to != nil {
			if e.drag.targets == nil {
				e.drag.targets = map[ID]bool{}
			}
			e.drag.targets[t.to.ID] = true
		}
	}
}

// drawDropHint 在拖曳目標群組上畫高亮（畫在內容之上，自訂卡片也看得到）。
func (e *Editor) drawDropHint(box ui.Element, n *Node, st nodeStyle) {
	if !e.drag.on || !e.drag.targets[n.ID] {
		return
	}
	box.DrawOver(func(p *ui.Painter, r ui.Rect) {
		c := st.selected
		p.Fill(r, ui.RGBA(c.R, c.G, c.B, 0.12), st.radius)
		p.Stroke(r, c, st.radius, 3/max(e.Viewport.Zoom, 1e-3))
	})
}

// dropChanges 在節點拖曳提交時套用「改換父群組」與「自動撐大」，回傳已套用的變更（接在 ChangeMove 之後）。
func (e *Editor) dropChanges(moves []Move) []Change {
	var dirty []ID
	for _, m := range moves {
		if n := e.lookup(m.ID); n != nil {
			if p := e.parentOf(n); p != nil {
				dirty = append(dirty, p.ID)
			}
		}
	}
	var res []Change
	for _, t := range e.dropTargets() {
		if t.to == e.parentOf(t.n) {
			continue
		}
		c := e.reparent(t.n, t.to)
		e.Graph.Apply(c)
		res = append(res, c)
		if t.to != nil {
			dirty = append(dirty, t.to.ID)
		}
	}
	return append(res, e.fitGroups(dirty...)...)
}

// cancelDrag 中止進行中的節點拖曳並還原位置（Escape）；不提交任何變更。
func (e *Editor) cancelDrag() {
	d := &e.drag
	d.on, d.targets = false, nil
	for _, n := range e.draggedNodes() {
		if o := d.origin[n.ID]; n.X != o[0] || n.Y != o[1] {
			n.X, n.Y = o[0], o[1]
			if e.OnNodeMoved != nil {
				e.OnNodeMoved(n)
			}
		}
	}
}

// commit 把一個使用者動作的所有（已套用的）變更提交為一筆。
func (e *Editor) commit(changes []Change) {
	switch len(changes) {
	case 0:
	case 1:
		e.notify(changes[0], true)
	default:
		e.notify(Change{Kind: ChangeBatch, Batch: changes}, true)
	}
}

// fitGroups 調整 ids 及其祖先中的群組，讓它們包住子節點；由內往外套用，回傳已套用的 ChangeResize。
// AutoFitGroups 未開啟或 ReadOnly 時什麼都不做。
func (e *Editor) fitGroups(ids ...ID) []Change {
	if !e.AutoFitGroups || e.ReadOnly {
		return nil
	}
	depth := map[*Node]int{}
	var groups []*Node
	for _, id := range ids {
		n := e.lookup(id)
		if n == nil {
			continue
		}
		chain := ancestry(n, e.lookup)
		for i, a := range chain {
			if _, seen := depth[a]; a.Group && !seen {
				depth[a] = len(chain) - i
				groups = append(groups, a)
			}
		}
	}
	slices.SortStableFunc(groups, func(a, b *Node) int { return depth[b] - depth[a] })
	var res []Change
	for _, g := range groups {
		if c, ok := e.fitChange(g); ok {
			e.Graph.Apply(c)
			res = append(res, c)
		}
	}
	return res
}

// withAutoFit 對使用者動作 c（已套用）影響到的群組套用自動撐大，併入同一筆變更。
// 由 notify 統一呼叫，所以任何會移動或新增子節點的動作都不必各自處理。
func (e *Editor) withAutoFit(c Change) Change {
	if !e.AutoFitGroups {
		return c
	}
	var dirty []ID
	parent := func(id ID) {
		if n := e.lookup(id); n != nil {
			if p := e.parentOf(n); p != nil {
				dirty = append(dirty, p.ID)
			}
		}
	}
	var walk func(Change)
	walk = func(c Change) {
		switch c.Kind {
		case ChangeBatch:
			for _, b := range c.Batch {
				walk(b)
			}
		case ChangeMove:
			for _, m := range c.Moves {
				parent(m.ID)
			}
		case ChangeAddNode:
			parent(c.Node.ID)
		case ChangeReparent:
			parent(c.Parent.ID)
		case ChangeResize: // 只看它的父群組：使用者手動設定的尺寸不在此覆寫
			parent(c.Resize.ID)
		}
	}
	walk(c)
	fits := e.fitGroups(dirty...)
	if len(fits) == 0 {
		return c
	}
	if c.Kind != ChangeBatch {
		c = Change{Kind: ChangeBatch, Batch: []Change{c}}
	}
	c.Batch = append(slices.Clone(c.Batch), fits...)
	return c
}

// fitAxis 算出一軸上群組應佔的範圍（相對於目前原點）。lo/hi 是子節點加上內距後的範圍，size 是目前長度。
func fitAxis(lo, hi, size, minSize float32, shrink bool) (float32, float32) {
	if !shrink {
		return min(lo, 0), max(hi, size)
	}
	return lo, max(hi, lo+min(minSize, size)) // 不縮到下限以下；原本就比下限小的不強制放大
}

// fitChange 建立讓群組 g 包住子節點的 ChangeResize（尚未套用）；不需改變時 ok = false。
// 左／上緣移動時，子節點的相對座標反向補償（畫面上不動）；沒有改變長度的軸維持原值（自動尺寸仍為 0）。
func (e *Editor) fitChange(g *Node) (Change, bool) {
	inf := float32(math.Inf(1))
	x0, y0, x1, y1 := inf, inf, -inf, -inf
	var kids []*Node
	for _, m := range e.Graph.Nodes {
		if m.ParentID == g.ID && e.parentOf(m) == g {
			w, h := e.NodeSize(m)
			x0, y0, x1, y1 = min(x0, m.X), min(y0, m.Y), max(x1, m.X+w), max(y1, m.Y+h)
			kids = append(kids, m)
		}
	}
	if len(kids) == 0 {
		return Change{}, false
	}
	pad, head := max(e.GroupPadding, 0), e.headerH(g)
	minW, minH := e.minSize(g)
	w, h := e.NodeSize(g)
	l, r := fitAxis(x0-pad, x1+pad, w, minW, e.AutoShrinkGroups)
	t, b := fitAxis(y0-head-pad, y1+pad, h, minH, e.AutoShrinkGroups)

	// 撐大不可超出 NodeExtent；ExtentParent 的群組在父節點不會跟著撐大（非群組）時也不可超出父節點。
	lox, loy, hix, hiy := -inf, -inf, inf, inf
	p := e.parentOf(g)
	if p != nil && g.Extent == ExtentParent && !p.Group {
		pw, ph := e.NodeSize(p)
		lox, loy, hix, hiy = 0, 0, pw, ph
	}
	if x := e.NodeExtent; x.W > 0 && x.H > 0 {
		ax, ay := e.abs(g)
		px, py := ax-g.X, ay-g.Y // 父節點的絕對位置
		lox, loy = max(lox, x.X-px), max(loy, x.Y-py)
		hix, hiy = min(hix, x.X+x.W-px), min(hiy, x.Y+x.H-py)
	}
	l, t = max(l, min(lox-g.X, 0)), max(t, min(loy-g.Y, 0))
	r, b = min(r, max(hix-g.X, w)), min(b, max(hiy-g.Y, h))

	near := func(v float32) bool { return v < fitEpsilon && v > -fitEpsilon }
	from := [4]float32{g.X, g.Y, g.W, g.H}
	to := from
	var dx, dy float32
	if !near(l) {
		dx, to[0] = l, g.X+l
	}
	if !near(t) {
		dy, to[1] = t, g.Y+t
	}
	if !near(r - l - w) {
		to[2] = r - l
	}
	if !near(b - t - h) {
		to[3] = b - t
	}
	if to == from {
		return Change{}, false
	}
	c := Change{Kind: ChangeResize, Resize: Resize{g.ID, from, to}}
	if dx != 0 || dy != 0 {
		for _, m := range kids {
			c.Moves = append(c.Moves, Move{m.ID, [2]float32{m.X, m.Y}, [2]float32{m.X - dx, m.Y - dy}})
		}
	}
	return c, true
}

// minSize 回傳節點的尺寸下限（Node.MinWidth/MinHeight，0 = 編輯器預設）。
func (e *Editor) minSize(n *Node) (w, h float32) {
	w, h = n.MinWidth, n.MinHeight
	if w <= 0 {
		w = e.ResizeMinWidth
	}
	if h <= 0 {
		h = e.ResizeMinHeight
	}
	return
}

// GroupSelection 用一個新群組包住目前選取的節點，節點在畫面上的位置不變，並改為選取新群組。
//
// group 是要加入的群組節點，可設定 ID、Title、樣式、埠等；nil 表示預設（標題 "Group"）。
// 它的 Group 會設為 true，ID 空白時自動產生，X、Y、W、H、ParentID 由本方法決定（寬高含 GroupPadding）。
// 只包住最上層的被選節點（祖先也被選取的節點跟著祖先走）；新群組掛在它們最近的共同祖先底下。
// ExtentParent 的節點若會因此離開原父節點，則不納入。
//
// 整個動作是一筆可復原的變更。ReadOnly、沒有可納入的節點、或 group.ID 已被使用時回傳 false。
func (e *Editor) GroupSelection(group *Node) (ID, bool) {
	if e.ReadOnly {
		return "", false
	}
	clear(e.missing)
	var members []*Node
	for _, n := range e.Graph.Nodes {
		if !e.sel.HasNode(n.ID) {
			continue
		}
		covered := false
		for _, a := range ancestry(n, e.lookup)[1:] {
			covered = covered || e.sel.HasNode(a.ID)
		}
		if !covered {
			members = append(members, n)
		}
	}
	if len(members) == 0 {
		return "", false
	}
	// 最近的共同祖先。
	var common []*Node
	for i, m := range members {
		chain := ancestry(m, e.lookup)[1:]
		if i == 0 {
			common = chain
			continue
		}
		for len(common) > 0 && !slices.Contains(chain, common[0]) {
			common = common[1:]
		}
	}
	var parent *Node
	if len(common) > 0 {
		parent = common[0]
	}
	members = slices.DeleteFunc(members, func(m *Node) bool {
		p := e.parentOf(m)
		return m.Extent == ExtentParent && p != nil && p != parent
	})
	if len(members) == 0 {
		return "", false
	}

	if group == nil {
		group = &Node{Title: "Group"}
	}
	if group.ID == "" {
		for i := 1; group.ID == ""; i++ {
			if id := ID(fmt.Sprintf("g%d", i)); e.Graph.Node(id) == nil {
				group.ID = id
			}
		}
	} else if e.Graph.Node(group.ID) != nil {
		return "", false
	}
	group.Group, group.ParentID = true, ""

	inf := float32(math.Inf(1))
	x0, y0, x1, y1 := inf, inf, -inf, -inf
	index := len(e.Graph.Nodes)
	for _, m := range members {
		w, h := e.NodeSize(m)
		x, y := e.abs(m)
		x0, y0, x1, y1 = min(x0, x), min(y0, y), max(x1, x+w), max(y1, y+h)
		index = min(index, slices.Index(e.Graph.Nodes, m))
	}
	pad := max(e.GroupPadding, 0)
	minW, minH := e.minSize(group)
	group.X, group.Y = x0-pad, y0-pad-e.headerH(group)
	group.W, group.H = max(x1+pad-group.X, minW), max(y1+pad-group.Y, minH)
	if parent != nil {
		px, py := e.abs(parent)
		group.ParentID, group.X, group.Y = parent.ID, group.X-px, group.Y-py
		index = max(index, slices.Index(e.Graph.Nodes, parent)+1) // 維持父節點在前
	}

	add := Change{Kind: ChangeAddNode, Node: group, Index: index}
	e.Graph.Apply(add)
	clear(e.missing)
	changes := []Change{add}
	for _, m := range members {
		c := e.reparent(m, group)
		e.Graph.Apply(c)
		changes = append(changes, c)
	}
	if parent != nil {
		changes = append(changes, e.fitGroups(parent.ID)...)
	}
	e.commit(changes)
	e.SelectNode(group.ID)
	return group.ID, true
}

// Ungroup 解散群組：子節點回到群組的上一層父節點（畫面上位置不變），群組節點與它的邊被刪除。
// ids 省略時解散目前選取的群組。不是群組（Node.Group 為 false）或 NoDelete 的節點會略過。
//
// 整個動作是一筆可復原的變更，並觸發 OnEdgeRemoved / OnNodeRemoved；之後選取被釋出的子節點
// 與原本仍存在的選取。ReadOnly 或沒有可解散的群組時回傳 false。
func (e *Editor) Ungroup(ids ...ID) bool {
	if e.ReadOnly {
		return false
	}
	if len(ids) == 0 {
		ids = e.sel.Nodes
	}
	ids = slices.Clone(ids)
	g := e.Graph
	clear(e.missing)
	var changes []Change
	var released, dirty []ID
	for _, id := range ids {
		group := g.Node(id)
		if group == nil || !group.Group || group.NoDelete {
			continue
		}
		parent := e.parentOf(group)
		var kids []*Node
		for _, m := range g.Nodes { // 先全部找出來：改掛後 parentOf 的結果會改變
			if m.ParentID == id && e.parentOf(m) == group {
				kids = append(kids, m)
			}
		}
		for _, m := range kids {
			c := e.reparent(m, parent)
			g.Apply(c)
			changes = append(changes, c)
			released = append(released, m.ID)
		}
		for _, ed := range slices.Clone(g.Edges) {
			if ed.From.Node != id && ed.To.Node != id {
				continue
			}
			c := Change{Kind: ChangeRemoveEdge, Edge: *ed, Index: slices.Index(g.Edges, ed)}
			g.Apply(c)
			changes = append(changes, c)
			if e.OnEdgeRemoved != nil {
				e.OnEdgeRemoved(ed)
			}
		}
		c := Change{Kind: ChangeRemoveNode, Node: group, Index: slices.Index(g.Nodes, group)}
		g.Apply(c)
		clear(e.missing)
		changes = append(changes, c)
		delete(e.pos, id)
		delete(e.meas, id)
		if parent != nil {
			dirty = append(dirty, parent.ID)
		}
		if e.OnNodeRemoved != nil {
			e.OnNodeRemoved(group)
		}
	}
	if len(changes) == 0 {
		return false
	}
	changes = append(changes, e.fitGroups(dirty...)...)
	e.commit(changes)
	sel := e.Selection()
	for _, id := range released {
		if !sel.HasNode(id) {
			sel.Nodes = append(sel.Nodes, id)
		}
	}
	sel.Nodes = slices.DeleteFunc(sel.Nodes, func(id ID) bool { return g.Node(id) == nil })
	sel.Edges = slices.DeleteFunc(sel.Edges, func(id ID) bool { return g.Edge(id) == nil })
	e.setSel(sel)
	return true
}
