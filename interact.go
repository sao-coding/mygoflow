package mygoflow

import (
	"math"

	"github.com/egoist/mygo/ui"
)

// ---- 變更提交 / undo / redo ----

func (e *Editor) notify(c Change, record bool) {
	if record {
		c = e.withAutoFit(c)
	}
	if record && e.History != nil && !e.applying {
		e.History.Push(c)
	}
	if e.OnChange != nil {
		e.OnChange(c)
	}
}

// ApplyChange 把一筆 Change 套用到 Graph，修剪失效的選取並呼叫 OnChange（不進 History）。
// 用於 redo/undo、或把外部來源（協作、腳本）的變更套進來。互動用的 On* 回呼不會觸發。
func (e *Editor) ApplyChange(c Change) {
	e.Graph.Apply(c)
	clear(e.missing)
	e.remeasure(c)
	e.pruneSelection()
	e.notify(c, false)
}

func (e *Editor) pruneSelection() {
	var s Selection
	for _, id := range e.sel.Nodes {
		if e.Graph.Node(id) != nil {
			s.Nodes = append(s.Nodes, id)
		}
	}
	for _, id := range e.sel.Edges {
		if e.Graph.Edge(id) != nil {
			s.Edges = append(s.Edges, id)
		}
	}
	e.setSel(s)
}

// Undo 復原 History 的最後一筆。沒有 History 或沒有可復原的回傳 false。
func (e *Editor) Undo() bool {
	h := e.History
	if h == nil || !h.CanUndo() {
		return false
	}
	c := h.undo[len(h.undo)-1]
	h.undo = h.undo[:len(h.undo)-1]
	e.ApplyChange(c.Inverse())
	h.redo = append(h.redo, c)
	return true
}

// Redo 重做。
func (e *Editor) Redo() bool {
	h := e.History
	if h == nil || !h.CanRedo() {
		return false
	}
	c := h.redo[len(h.redo)-1]
	h.redo = h.redo[:len(h.redo)-1]
	e.ApplyChange(c)
	h.undo = append(h.undo, c)
	return true
}

// DeleteSelection 刪除目前選取的邊與節點（節點連帶其邊），一次提交為一筆 Change。
func (e *Editor) DeleteSelection() bool {
	if e.ReadOnly {
		return false
	}
	if e.sel.Empty() {
		return false
	}
	g := e.Graph
	var batch []Change
	rmEdge := func(ed *Edge) {
		idx := -1
		for i, x := range g.Edges {
			if x == ed {
				idx = i
			}
		}
		if idx < 0 {
			return
		}
		c := Change{Kind: ChangeRemoveEdge, Edge: *ed, Index: idx}
		g.Apply(c)
		batch = append(batch, c)
		if e.OnEdgeRemoved != nil {
			e.OnEdgeRemoved(ed)
		}
	}
	for _, id := range e.sel.Edges {
		if ed := g.Edge(id); ed != nil {
			rmEdge(ed)
		}
	}
	// 要刪的節點 = 選取的節點 + 它們的子孫（NoDelete 除外）。
	doomed := e.doomedNodes(e.sel.Nodes)
	// 父節點要被刪、自己留下的節點：改掛到最近的存活祖先（絕對位置不變）。須在移除任何節點前做。
	for _, n := range g.Nodes {
		if p := e.parentOf(n); p != nil && !doomed[n.ID] && doomed[p.ID] {
			for p != nil && doomed[p.ID] {
				p = e.parentOf(p)
			}
			c := e.reparent(n, p)
			g.Apply(c)
			batch = append(batch, c)
		}
	}
	// 失去子節點的父群組（刪除後依剩下的子節點調整尺寸）。
	var dirty []ID
	for _, n := range g.Nodes {
		if p := e.parentOf(n); p != nil && doomed[n.ID] && !doomed[p.ID] {
			dirty = append(dirty, p.ID)
		}
	}
	// 依 Graph.Nodes 順序由後往前刪。
	var nodes []*Node
	for i := len(g.Nodes) - 1; i >= 0; i-- {
		if doomed[g.Nodes[i].ID] {
			nodes = append(nodes, g.Nodes[i])
		}
	}
	for _, ed := range append([]*Edge(nil), g.Edges...) {
		if doomed[ed.From.Node] || doomed[ed.To.Node] {
			rmEdge(ed)
		}
	}
	for _, n := range nodes {
		idx := 0
		for i, x := range g.Nodes {
			if x == n {
				idx = i
			}
		}
		c := Change{Kind: ChangeRemoveNode, Node: n, Index: idx}
		g.Apply(c)
		batch = append(batch, c)
		delete(e.pos, n.ID)
		delete(e.meas, n.ID)
		if e.OnNodeRemoved != nil {
			e.OnNodeRemoved(n)
		}
	}
	batch = append(batch, e.fitGroups(dirty...)...)
	e.pruneSelection() // 受保護的節點仍保持選取
	if len(batch) == 0 {
		return false
	}
	e.commit(batch)
	return true
}

// ---- 鍵盤 ----

// handleKey 處理畫布或節點取得焦點時的快捷鍵：Delete/Backspace、Undo/Redo，
// 以及（DragToGroup 或 AutoFitGroups 開啟時）以 Escape 取消拖曳中的節點。
func (e *Editor) handleKey(ev ui.InputEvent) bool {
	cmd := ev.Mods&ui.Cmd != 0
	switch {
	case ev.Key == ui.KeyEscape && e.drag.on && (e.DragToGroup || e.AutoFitGroups):
		e.cancelDrag()
		return true
	case !cmd && (ev.Key == ui.KeyDelete || ev.Key == ui.KeyBackspace):
		return e.DeleteSelection()
	case cmd && ev.Key == ui.KeyZ && ev.Mods&ui.Shift == 0:
		return e.Undo()
	case cmd && (ev.Key == ui.KeyY || ev.Key == ui.KeyZ && ev.Mods&ui.Shift != 0):
		return e.Redo()
	}
	return false
}

// ---- 節點拖曳（含群組） ----

func (e *Editor) headerInput(n *Node, ev ui.InputEvent) bool {
	o := e.pos[n.ID]
	gx, gy := o[0]+ev.X, o[1]+ev.Y
	d := &e.drag
	switch ev.Kind {
	case ui.InputPointerDown:
		if e.skipped == n.ID { // 群組的拖曳把手下剛好有邊：按的是把手，補做選取（右鍵選單亦然）
			e.skipped = ""
			e.pressNode(n, ev)
		}
		if ev.Button != 0 {
			return false
		}
		if !e.sel.HasNode(n.ID) && !n.NoSelect { // 例如 Shift 點擊把它取消選取：不拖曳
			return true
		}
		d.on, d.moved, d.primary, d.targets = true, false, n.ID, nil
		e.beginDrag(n, gx, gy)
		d.collapse = ""
		if len(e.sel.Nodes) > 1 && !n.NoSelect && ev.Mods&(ui.Shift|ui.Ctrl) == 0 {
			d.collapse = n.ID
		}
		return true
	case ui.InputPointerMove:
		if !d.on || d.primary != n.ID {
			return true
		}
		org, ok := d.origin[d.anchor]
		if !ok {
			return true
		}
		nx, ny := gx-d.grabX, gy-d.grabY
		if s := e.SnapGrid; s > 0 {
			nx, ny = float32(math.Round(float64(nx/s)))*s, float32(math.Round(float64(ny/s)))*s
		}
		dx, dy := nx-org[0], ny-org[1]
		if dx == 0 && dy == 0 && !d.moved {
			return true
		}
		if !d.moved {
			d.moved = true
			if e.OnNodeDragStart != nil {
				e.OnNodeDragStart(e.draggedNodes())
			}
		}
		for id, o := range d.origin {
			if m := e.Graph.Node(id); m != nil {
				m.X, m.Y = e.clampMove(m, o[0]+dx, o[1]+dy)
				if e.OnNodeMoved != nil {
					e.OnNodeMoved(m)
				}
			}
		}
		e.updateDropHint()
		if e.AutoPanOnNodeDrag {
			sx, sy := e.GraphToScreen(gx, gy)
			e.autoPan(sx, sy)
		}
		return true
	case ui.InputPointerUp:
		if !d.on || d.primary != n.ID {
			return true
		}
		d.on = false
		var moves []Move
		for id, o := range d.origin {
			m := e.Graph.Node(id)
			if m == nil {
				continue
			}
			if ev.Canceled { // 系統取消：還原
				m.X, m.Y = o[0], o[1]
				continue
			}
			if m.X != o[0] || m.Y != o[1] {
				moves = append(moves, Move{id, o, [2]float32{m.X, m.Y}})
			}
		}
		d.targets = nil
		if len(moves) > 0 {
			move := Change{Kind: ChangeMove, Moves: moves}
			e.commit(append([]Change{move}, e.dropChanges(moves)...))
		} else if d.collapse == n.ID && !ev.Canceled {
			e.SelectNode(n.ID) // 沒拖曳的一般點擊：多選收斂成這一個
		}
		if d.moved && !ev.Canceled && e.OnNodeDragStop != nil {
			e.OnNodeDragStop(e.draggedNodes())
		}
		return true
	}
	return e.forward(ev, gx, gy)
}

// beginDrag 決定實際要移動的節點：選取中的節點，扣掉祖先也在選取中的（子節點座標是相對的，會跟著父節點走）。
// d.grabX/Y 是游標相對於錨點節點（相對）座標的偏移，錨點的位移即整組的位移。
func (e *Editor) beginDrag(n *Node, gx, gy float32) {
	d := &e.drag
	d.origin = map[ID][2]float32{}
	// 不能選取而未選取的節點：只拖曳自己。按在 NoDrag 節點上：什麼都不動。
	ids := e.sel.Nodes
	if !e.sel.HasNode(n.ID) {
		ids = []ID{n.ID}
	}
	selected := map[ID]bool{}
	for _, id := range ids {
		if m := e.lookup(id); m != nil && !m.NoDrag && !n.NoDrag {
			selected[id] = true
		}
	}
	anchor := n
	for id := range selected {
		m := e.lookup(id)
		covered := false
		for _, a := range ancestry(m, e.lookup)[1:] {
			covered = covered || selected[a.ID]
		}
		if !covered {
			d.origin[id] = [2]float32{m.X, m.Y}
		}
	}
	for _, a := range ancestry(n, e.lookup) { // 由近到遠，最後留下最上層的
		if _, ok := d.origin[a.ID]; ok {
			anchor = a
		}
	}
	d.anchor = anchor.ID
	d.grabX, d.grabY = gx-anchor.X, gy-anchor.Y
}

func (e *Editor) draggedNodes() []*Node {
	var res []*Node
	for _, n := range e.Graph.Nodes {
		if _, ok := e.drag.origin[n.ID]; ok {
			res = append(res, n)
		}
	}
	return res
}

// autoPan 在游標（畫布局部螢幕座標）靠近畫布邊緣 AutoPanMargin 內時平移視口。
func (e *Editor) autoPan(sx, sy float32) {
	w, h := e.size[0], e.size[1]
	m, spd := e.AutoPanMargin, e.AutoPanSpeed
	if w <= 0 || h <= 0 || m <= 0 || spd <= 0 {
		return
	}
	var dx, dy float32
	if sx < m {
		dx = spd * min(max(1-sx/m, 0), 1)
	} else if sx > w-m {
		dx = -spd * min(max(1-(w-sx)/m, 0), 1)
	}
	if sy < m {
		dy = spd * min(max(1-sy/m, 0), 1)
	} else if sy > h-m {
		dy = -spd * min(max(1-(h-sy)/m, 0), 1)
	}
	if dx != 0 || dy != 0 {
		e.Viewport.PanX += dx
		e.Viewport.PanY += dy
		e.viewChanged()
	}
}

// ---- 連線 / 改接 ----

func (e *Editor) beginConnect(ref PortRef, out bool, gx, gy float32) {
	if e.ReadOnly {
		return
	}
	c := &e.conn
	c.on, c.re, c.x, c.y = true, nil, gx, gy
	// 單選的邊，其端點埠 = 改接把手：從該埠拖曳是「改接這條邊」，其餘是新連線。
	if ed := e.singleEdge(); ed != nil {
		if out && ed.From == ref {
			c.fixed, c.fixedOut, c.re = ed.To, false, ed
			return
		}
		if !out && ed.To == ref {
			c.fixed, c.fixedOut, c.re = ed.From, true, ed
			return
		}
	}
	c.fixed, c.fixedOut = ref, out
	if e.OnConnectStart != nil {
		e.OnConnectStart(ref, out)
	}
}

func (e *Editor) canConnect(from, to PortRef, ignore *Edge) bool {
	if from.Node == to.Node {
		return false
	}
	for _, ed := range e.Graph.Edges {
		if ed != ignore && ed.From == from && ed.To == to {
			return false
		}
	}
	return e.CanConnect == nil || e.CanConnect(from, to)
}

// portAt 找圖座標 (gx,gy) 附近（PortSnap/Zoom 內）最近的輸出（out=true）或輸入埠。
func (e *Editor) portAt(gx, gy float32, out bool) (PortRef, bool) {
	tol := float64(e.PortSnap / e.Viewport.Zoom)
	best, bd := PortRef{}, tol
	found := false
	for _, n := range e.Graph.Nodes {
		ports := n.Inputs
		if out {
			ports = n.Outputs
		}
		for i, p := range ports {
			if p.Hidden {
				continue
			}
			for _, side := range e.portSides(n, out, i) {
				x, y := e.portPosSide(n, out, i, side)
				if d := math.Hypot(float64(gx-x), float64(gy-y)); d <= bd {
					best, bd, found = PortRef{n.ID, p.ID}, d, true
				}
			}
		}
	}
	return best, found
}

func (e *Editor) finishConnect() {
	c := &e.conn
	tgt, ok := e.portAt(c.x, c.y, !c.fixedOut) // 固定端是輸出 → 找輸入埠（out=false）
	var from, to PortRef
	if c.fixedOut {
		from, to = c.fixed, tgt
	} else {
		from, to = tgt, c.fixed
	}
	g := e.Graph
	if ok && e.canConnect(from, to, c.re) {
		if c.re == nil {
			ed := Edge{ID: g.NextEdgeID(), From: from, To: to}
			if e.InitEdge != nil {
				e.InitEdge(&ed)
			}
			ch := Change{Kind: ChangeAddEdge, Edge: ed, Index: len(g.Edges)}
			g.Apply(ch)
			if e.OnConnect != nil {
				e.OnConnect(g.Edge(ed.ID))
			}
			if e.OnConnectEnd != nil {
				e.OnConnectEnd(c.fixed, c.fixedOut, c.x, c.y, true)
			}
			e.notify(ch, true)
			return
		}
		if from == c.re.From && to == c.re.To {
			return // 放回原處
		}
		old := *c.re
		nw := old
		nw.From, nw.To = from, to
		ch := Change{Kind: ChangeReconnect, Edge: nw, Old: old}
		g.Apply(ch)
		if e.OnEdgeReconnected != nil {
			e.OnEdgeReconnected(g.Edge(old.ID), old)
		}
		e.notify(ch, true)
		return
	}
	if c.re == nil {
		if e.OnConnectEnd != nil {
			e.OnConnectEnd(c.fixed, c.fixedOut, c.x, c.y, false)
		}
		return
	}
	// 改接的邊被放在沒有可用埠的地方：由回呼決定是否刪除（預設刪除）。
	if e.OnEdgeDropped != nil && !e.OnEdgeDropped(c.re) {
		return
	}
	idx := 0
	for i, x := range g.Edges {
		if x == c.re {
			idx = i
		}
	}
	ed := c.re
	ch := Change{Kind: ChangeRemoveEdge, Edge: *ed, Index: idx}
	g.Apply(ch)
	if e.OnEdgeRemoved != nil {
		e.OnEdgeRemoved(ed)
	}
	e.pruneSelection()
	e.notify(ch, true)
}

// ---- 畫布輸入 ----

func (e *Editor) overNode(gx, gy float32) bool {
	m := e.PortRadius
	group := false
	for _, n := range e.Graph.Nodes {
		w, h := e.NodeSize(n)
		x, y := e.abs(n)
		if gx >= x-m && gx <= x+w+m && gy >= y && gy <= y+h {
			if !e.groups[n.ID] {
				return true
			}
			group = true
		}
	}
	// 只壓在群組本體上時，底下的邊仍可點選。
	return group && e.edgeUnder(e.GraphToScreen(gx, gy)) == nil
}

// hitEdge 回傳圖座標 (gx,gy) 命中的邊（取最近者）。容忍度 = HitTolerance 螢幕 px，
// 即 HitTolerance/Zoom 圖單位，所以不論縮放，手感都是螢幕上固定的像素寬。
func (e *Editor) hitEdge(gx, gy float32) *Edge {
	tol := e.HitTolerance / e.Viewport.Zoom
	var best *Edge
	bestD := tol
	for _, ed := range e.Graph.Edges {
		rt, ok := e.edgeRoute(ed)
		if !ok {
			continue
		}
		x0, y0, x1, y1 := rt.q.bounds()
		if gx < x0-tol || gx > x1+tol || gy < y0-tol || gy > y1+tol {
			continue
		}
		if d := rt.q.dist(gx, gy); d <= bestD {
			best, bestD = ed, d
		}
	}
	return best
}

// boxSelect 以螢幕（畫布局部）矩形選取：與矩形相交的節點，加上兩端節點都被選到的邊。
func (e *Editor) boxSelect() {
	b := &e.box
	sx0, sx1 := min(b.x0, b.x1), max(b.x0, b.x1)
	sy0, sy1 := min(b.y0, b.y1), max(b.y0, b.y1)
	gx0, gy0 := e.ScreenToGraph(sx0, sy0)
	gx1, gy1 := e.ScreenToGraph(sx1, sy1)
	s := Selection{}
	if b.additive {
		s = Selection{append([]ID(nil), b.base.Nodes...), append([]ID(nil), b.base.Edges...)}
	}
	for _, n := range e.Graph.Nodes {
		w, h := e.NodeSize(n)
		x, y := e.abs(n)
		if !n.NoSelect && x+w >= gx0 && x <= gx1 && y+h >= gy0 && y <= gy1 && !has(s.Nodes, n.ID) {
			s.Nodes = append(s.Nodes, n.ID)
		}
	}
	for _, ed := range e.Graph.Edges {
		if has(s.Nodes, ed.From.Node) && has(s.Nodes, ed.To.Node) && !has(s.Edges, ed.ID) {
			s.Edges = append(s.Edges, ed.ID)
		}
	}
	e.setSel(s)
}

// handleCanvas 處理畫布（外層元素）收到的輸入，ev.X/Y 為畫布局部座標。
//
// 重要：祖先的 HandleInput 回傳 true 會搶走子孫 widget 的 press
// （ui/handler.go handler(chain) 取 hit chain 中第一個有 input 的元素），
// 所以按在節點上時回傳 false，讓 Button/TextInput 自己處理。
func (e *Editor) handleCanvas(ev ui.InputEvent) bool {
	v := e.Viewport
	switch ev.Kind {
	case ui.InputPointerDown:
		if ev.Button == 1 {
			gx, gy := e.ScreenToGraph(ev.X, ev.Y)
			if e.overNode(gx, gy) {
				return false
			}
			ed := e.labelAt(ev.X, ev.Y)
			if ed == nil {
				ed = e.hitEdge(gx, gy)
			}
			if ed != nil {
				if e.OnEdgeContextMenu != nil {
					e.OnEdgeContextMenu(ed, gx, gy)
				}
				return true
			}
			if e.OnPaneContextMenu != nil {
				e.OnPaneContextMenu(gx, gy)
			}
			return true
		}
		if ev.Button != 0 {
			return false
		}
		gx, gy := e.ScreenToGraph(ev.X, ev.Y)
		if e.overNode(gx, gy) {
			return false
		}
		multi := ev.Mods&(ui.Shift|ui.Ctrl) != 0
		ed := e.labelAt(ev.X, ev.Y) // 標籤 pill（螢幕空間）優先於曲線命中
		if ed == nil {
			ed = e.hitEdge(gx, gy)
		}
		if ed != nil {
			if multi {
				e.ToggleEdge(ed.ID)
			} else if !e.sel.HasEdge(ed.ID) || len(e.sel.Edges)+len(e.sel.Nodes) > 1 {
				e.SelectEdge(ed.ID)
			}
			if ev.Clicks >= 2 {
				if e.OnEdgeDoubleClick != nil {
					e.OnEdgeDoubleClick(ed)
				}
			} else if e.OnEdgeClick != nil {
				e.OnEdgeClick(ed)
			}
			return true
		}
		if ev.Mods&ui.Shift != 0 { // Shift+拖曳空白處：框選（Shift+Ctrl = 加選）
			e.box.on, e.box.x0, e.box.y0, e.box.x1, e.box.y1 = true, ev.X, ev.Y, ev.X, ev.Y
			e.box.additive = ev.Mods&ui.Ctrl != 0
			e.box.base = e.Selection()
			if !e.box.additive {
				e.ClearSelection()
			}
			return true
		}
		if ev.Mods&ui.Ctrl == 0 {
			e.ClearSelection()
		}
		e.panning, e.psx, e.psy, e.ppx, e.ppy = true, ev.X, ev.Y, v.PanX, v.PanY
		return true
	case ui.InputPointerMove:
		if e.box.on {
			e.box.x1, e.box.y1 = ev.X, ev.Y
			e.boxSelect()
			return true
		}
		if !e.panning {
			return false
		}
		v.PanX, v.PanY = e.ppx+ev.X-e.psx, e.ppy+ev.Y-e.psy
		e.viewChanged()
		return true
	case ui.InputPointerUp:
		if e.box.on {
			e.box.x1, e.box.y1 = ev.X, ev.Y
			e.boxSelect()
			e.box.on = false
		}
		e.panning = false
		return true
	case ui.InputScroll:
		if ev.Mods&ui.Ctrl != 0 { // Windows 滑鼠滾輪 Ctrl+wheel
			e.zoomAt(ev.X, ev.Y, float32(math.Exp(float64(-ev.DY*e.ZoomSpeed))))
		} else {
			v.PanX -= ev.DX
			v.PanY -= ev.DY
			e.viewChanged()
		}
		return true
	case ui.InputZoom:
		e.zoomAt(ev.X, ev.Y, ev.Scale)
		return true
	case ui.InputKeyDown:
		return e.handleKey(ev)
	}
	return false
}

// labelAt 回傳畫布局部座標 (x,y) 落在其標籤 pill 內的邊（上一次繪製的）。
func (e *Editor) labelAt(x, y float32) *Edge {
	for id, rc := range e.labelRects {
		if x >= rc.X && x <= rc.X+rc.W && y >= rc.Y && y <= rc.Y+rc.H {
			return e.Graph.Edge(id)
		}
	}
	return nil
}

// SetEdgeLabel / SetEdgeArrow 以可逆的 ChangeEditEdge 修改邊（進 History、觸發 OnChange）。
// 與其他程式化修改不同，它們走 Editor 是為了讓 undo/redo 與 OnChange 涵蓋標籤編輯；
// 直接改 Edge 欄位當然也可以，但不會被記錄。
func (e *Editor) SetEdgeLabel(id ID, label string) bool {
	return e.editEdge(id, func(x *Edge) { x.Label = label })
}

func (e *Editor) SetEdgeArrow(id ID, k ArrowKind) bool {
	return e.editEdge(id, func(x *Edge) { x.Arrow = k })
}

func (e *Editor) editEdge(id ID, f func(*Edge)) bool {
	ed := e.Graph.Edge(id)
	if ed == nil {
		return false
	}
	old := *ed
	nw := old
	f(&nw)
	if nw == old {
		return false
	}
	ch := Change{Kind: ChangeEditEdge, Edge: nw, Old: old}
	e.Graph.Apply(ch)
	e.notify(ch, true)
	return true
}

// SetEdgePath / SetEdgeMarkers / SetEdgeDash / SetEdgeAnimated 以可逆的 ChangeEditEdge 修改邊的外觀（進 History、觸發 OnChange）。
func (e *Editor) SetEdgePath(id ID, t EdgeType) bool {
	return e.editEdge(id, func(x *Edge) { x.Path = t })
}

func (e *Editor) SetEdgeMarkers(id ID, start, end MarkerKind) bool {
	return e.editEdge(id, func(x *Edge) { x.StartMarker, x.EndMarker = start, end })
}

func (e *Editor) SetEdgeDash(id ID, dash [2]float32) bool {
	return e.editEdge(id, func(x *Edge) { x.Dash = dash })
}

func (e *Editor) SetEdgeAnimated(id ID, on bool) bool {
	return e.editEdge(id, func(x *Edge) { x.Animated = on })
}
