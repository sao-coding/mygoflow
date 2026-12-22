package mygoflow

import "github.com/egoist/mygo/ui"

// ---- 邊上的 widget（Editor.EdgeContent） ----
//
// widget 是畫布元素的子元素（螢幕空間，不隨 zoom 縮放），疊放順序與文字 pill 相同：在邊之上、節點之下；
// 例外是端點為子節點的邊（見 edgeWidgets）。
// 每個 widget 外面包一層 wrapper：它的 HandleInput 是 hit chain 上最內層的 handler 且對 press 回傳 false，
// 因此畫布不會收到這次 press（不平移、不清除選取），而內部的 Button 等 widget 照常取得它。

type edgeWidgetKey ID

// edgeWidget 狀態：上一幀量到的尺寸（裁剪用）與目前含有焦點的 widget。
type edgeWidgetState struct {
	size  map[ID][2]float32
	focus ID
	press struct {
		mods   ui.Modifiers
		clicks int
		gx, gy float32
	}
}

// hasEdgeContent 回報此邊是否以 widget 取代文字 pill。
func (e *Editor) hasEdgeContent(ed *Edge) bool {
	return e.EdgeContent != nil && (e.HasEdgeContent == nil || e.HasEdgeContent(ed))
}

// edgeWidgets 建立邊的 widget。端點是子節點的邊（grouped）另外畫在節點之上，否則會被父節點的本體擋住而點不到。
func (e *Editor) edgeWidgets(c *ui.Context, grouped bool) {
	if e.EdgeContent == nil {
		return
	}
	w := &e.widgets
	if w.focus != "" && e.Graph.Edge(w.focus) == nil { // 按鈕刪掉自己的邊：焦點交還畫布，Undo 才收得到
		w.focus = ""
		e.canvas.Focus(c)
	}
	if e.Viewport.Zoom < e.EdgeLabelMinZoom {
		return
	}
	edges := append([]*Edge(nil), e.Graph.Edges...) // EdgeContent 內可能增刪邊
	for _, selected := range []bool{false, true} {
		for _, ed := range edges {
			if (e.ElevateEdgesOnSelect && e.sel.HasEdge(ed.ID)) == selected && e.edgeGrouped(ed) == grouped {
				e.edgeWidget(c, ed)
			}
		}
	}
}

// edgeGrouped 回報邊是否有任一端點是子節點。
func (e *Editor) edgeGrouped(ed *Edge) bool {
	for _, id := range []ID{ed.From.Node, ed.To.Node} {
		if n := e.lookup(id); n != nil && e.parentOf(n) != nil {
			return true
		}
	}
	return false
}

func (e *Editor) edgeWidget(c *ui.Context, ed *Edge) {
	if e.conn.re == ed || !e.hasEdgeContent(ed) {
		return
	}
	rt, ok := e.edgeRoute(ed)
	if !ok {
		return
	}
	mx, my, _, _ := rt.q.pointAt(rt.q.length() / 2)
	sx, sy := e.GraphToScreen(mx, my)
	w := &e.widgets
	if !e.DisableCull && e.size[0] > 0 {
		s, ok := w.size[ed.ID]
		if !ok {
			s = [2]float32{200, 200} // 尚未量測：寬鬆一點
		}
		if sx+s[0]/2 < 0 || sx-s[0]/2 > e.size[0] || sy+s[1]/2 < 0 || sy-s[1]/2 > e.size[1] {
			return
		}
	}
	box := ui.Box(c).Key(edgeWidgetKey(ed.ID)).Absolute().Left(sx).Top(sy).TranslatePercent(-50, -50)
	if lb := box.LayoutBounds(); lb.W > 0 {
		if w.size == nil {
			w.size = map[ID][2]float32{}
		}
		w.size[ed.ID] = [2]float32{lb.W, lb.H}
	}
	b := box.Bounds() // 視窗座標（上一幀），把 wrapper 局部座標換成畫布局部座標
	box.HandleInput(func(ev ui.InputEvent) bool {
		x, y := ev.X+b.X-e.origin[0], ev.Y+b.Y-e.origin[1]
		switch ev.Kind {
		case ui.InputPointerDown: // 只記錄，不攔截
			w.press.mods, w.press.clicks = ev.Mods, ev.Clicks
			w.press.gx, w.press.gy = e.ScreenToGraph(x, y)
		case ui.InputZoom: // 只送給最內層的 handler，需轉交畫布（滾輪會自行往外傳）
			ev.X, ev.Y = x, y
			return e.handleCanvas(ev)
		}
		return false
	})
	// Clicked 只在按到非互動部分時成立：內部的 Button 等會自己收下點擊。
	if box.Clicked() {
		e.clickEdge(ed, w.press.mods, w.press.clicks)
	}
	if box.RightClicked() && e.OnEdgeContextMenu != nil {
		e.OnEdgeContextMenu(ed, w.press.gx, w.press.gy)
	}
	box.Children(func() { e.EdgeContent(c, ed) })
	if box.FocusWithin() {
		w.focus = ed.ID
	} else if w.focus == ed.ID {
		w.focus = ""
	}
}

// clickEdge 是左鍵點擊邊（曲線、文字 pill 或 widget 的非互動部分）的選取與回呼。
func (e *Editor) clickEdge(ed *Edge, mods ui.Modifiers, clicks int) {
	if mods&(ui.Shift|ui.Ctrl) != 0 {
		e.ToggleEdge(ed.ID)
	} else if !e.sel.HasEdge(ed.ID) || len(e.sel.Edges)+len(e.sel.Nodes) > 1 {
		e.SelectEdge(ed.ID)
	}
	if clicks >= 2 {
		if e.OnEdgeDoubleClick != nil {
			e.OnEdgeDoubleClick(ed)
		}
	} else if e.OnEdgeClick != nil {
		e.OnEdgeClick(ed)
	}
}

// RemoveEdge 刪除一條邊：可復原（進 History）、觸發 OnEdgeRemoved 與 OnChange。
// ReadOnly 或找不到邊時回傳 false。
func (e *Editor) RemoveEdge(id ID) bool {
	if e.ReadOnly {
		return false
	}
	for i, ed := range e.Graph.Edges {
		if ed.ID != id {
			continue
		}
		if e.conn.re == ed {
			e.conn.on, e.conn.re = false, nil
		}
		ch := Change{Kind: ChangeRemoveEdge, Edge: *ed, Index: i}
		e.Graph.Apply(ch)
		if e.OnEdgeRemoved != nil {
			e.OnEdgeRemoved(ed)
		}
		e.pruneSelection()
		e.notify(ch, true)
		return true
	}
	return false
}
