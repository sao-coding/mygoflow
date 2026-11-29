package mygoflow

import (
	"math"

	"github.com/egoist/mygo/ui"
)

// Style 為外觀設定，NewEditor 填入深色預設。
type Style struct {
	Background, Grid, Edge, EdgeSelected, NodeBackground, Header, HeaderText, Port, Selection ui.Color
	MinimapBackground, MinimapNode, MinimapView                                               ui.Color
	// NodeBorder：節點 1px 外框；NodeShadow：節點陰影（透明 = 無）；MinimapBorder：minimap 外框。
	NodeBorder, NodeShadow, MinimapBorder     ui.Color
	EdgeLabel, EdgeLabelBackground, PortLabel ui.Color
}

// Editor 是節點編輯器。用 NewEditor 建立後常駐於使用者的 app 狀態，
// 在 view 函式中每幀呼叫 View。只能在 UI 執行緒使用。
type Editor struct {
	Graph    *Graph
	Viewport *Viewport
	Style    Style

	// Content 在每個「可見」節點的內容區呼叫，可放任意 ui widget。
	Content func(c *ui.Context, n *Node)

	MinZoom, MaxZoom float32 // 預設 0.2 / 4
	ZoomSpeed        float32 // Ctrl+滾輪：factor = exp(-DY*ZoomSpeed)，預設 0.01
	HeaderHeight     float32 // 節點標題列高（圖單位），預設 28
	PortRadius       float32 // 預設 6
	HitTolerance     float32 // 邊的點選容忍度（螢幕 px），預設 6；換算圖座標為 /Zoom
	PortSnap         float32 // 放開連線時吸附埠的半徑（螢幕 px），預設 16
	SnapGrid         float32 // >0：拖曳節點時對齊到此圖單位的格點（預設 0 = 關）

	// 節點尺寸：Node.W/H 為 0 的軸自動貼合內容。量測前（第一幀）用 Default*，
	// 寬度自動時最小寬度為 MinNodeWidth。
	DefaultWidth, DefaultHeight, MinNodeWidth float32 // 預設 200 / 120 / 160

	DisableCull bool // true = 不做視口裁剪（build 全部節點）
	DisableGrid bool
	GridDots    bool    // true（預設）= 以點陣畫背景；false = 格線
	EdgeWidth   float32 // 邊的線寬（圖單位），預設 2
	NodeRadius  float32 // 節點圓角，預設 10
	GridCache   bool    // 以 ui.NewCanvas 快取背景格線（見 docs/API.md 的量測）

	Minimap      bool       // 顯示右下角 minimap
	MinimapSize  [2]float32 // 預設 {180, 120}
	MinimapCache bool       // 以 ui.NewCanvas 快取 minimap 的節點層，預設 true

	// History 非 nil 時，Editor 自動記錄使用者操作並處理 Ctrl+Z / Ctrl+Y / Ctrl+Shift+Z。
	// 邊標籤：固定「螢幕」字級 EdgeLabelSize（不隨 zoom 縮放，任何縮放下都可讀；pill 與點擊範圍亦為螢幕大小），
	// zoom 低於 EdgeLabelMinZoom 時隱藏以免擁擠。箭頭 ArrowSize 為圖單位，隨 zoom 縮放（與節點、邊同比例）。
	EdgeLabelSize, EdgeLabelMinZoom, ArrowSize float32 // 預設 12 / 0.4 / 10
	// 埠標籤：只要節點有任一埠有 Label，就改用「列式埠」排版：標題列下方每列 PortRowHeight（預設 22），
	// 第 i 個輸入與第 i 個輸出共用一列，埠中心在列中央；標籤是節點 layout 的一部分，所以計入自動尺寸。
	PortLabelSize, PortRowHeight float32 // 預設 12 / 22
	// InitEdge 在連線建立前呼叫，可設定新邊的 Label/Arrow 預設值。
	InitEdge func(e *Edge)

	History *History

	// 連線驗證（在內建規則之後呼叫：不可自連、不可重複）。from 為輸出埠、to 為輸入埠。
	CanConnect func(from, to PortRef) bool

	// 互動回呼（皆可為 nil）。Editor 已先就地修改 Graph/Viewport，再呼叫它們。
	OnNodeMoved       func(n *Node)               // 拖曳中每個被移動的節點每次移動都會呼叫
	OnConnect         func(e *Edge)               // 已加入 Graph.Edges
	OnEdgeRemoved     func(e *Edge)               // 已自 Graph.Edges 移除
	OnEdgeReconnected func(e *Edge, old Edge)     // 邊的端點已改接；old 為改接前的值
	OnEdgeDropped     func(e *Edge) (remove bool) // 拖曳邊的端點後放在空白處；回傳 true（或不設）= 刪除該邊，false = 還原
	OnNodeRemoved     func(n *Node)               // 已自 Graph.Nodes 移除
	OnSelectionChange func(s Selection)
	OnViewportChange  func(v Viewport)
	// OnChange 是「完整的圖變更串流」：使用者操作的提交（一次拖曳 = 一筆 ChangeMove）、
	// 以及 Undo/Redo/ApplyChange 套用的變更都會呼叫。內容可逆，見 Change.Inverse。
	OnChange func(c Change)

	// ---- 內部狀態 ----
	canvas ui.Handle
	sel    Selection
	size   [2]float32        // 上一幀畫布大小（螢幕 px）
	origin [2]float32        // 上一幀畫布左上角（視窗座標）
	built  int               // 最近一幀 build 的節點數
	pos    map[ID][2]float32 // 節點上次 build 時的圖座標（事件座標以上一幀 layout 換算）
	meas   map[ID][2]float32 // 節點上次量測的 layout 尺寸

	panning            bool
	psx, psy, ppx, ppy float32

	drag struct {
		on, moved bool
		primary   ID
		origin    map[ID][2]float32
		grabX     float32
		grabY     float32
		collapse  ID // 放開時若沒移動，把多選收斂成此節點
	}
	conn struct {
		on       bool
		fixed    PortRef
		fixedOut bool  // 固定端是輸出埠（游標端找輸入埠），否則相反
		re       *Edge // 非 nil = 正在改接此邊
		x, y     float32
	}
	box struct {
		on             bool
		x0, y0, x1, y1 float32 // 螢幕（畫布局部）座標
		additive       bool
		base           Selection
	}
	mm struct {
		cv   *ui.Canvas
		key  uint64
		size [2]int
	}
	grid struct {
		cv   *ui.Canvas
		zoom float32
		size [2]int
		dots bool
	}
	applying   bool
	labelRects map[ID]ui.Rect // 上一次繪製的邊標籤 pill（畫布局部座標），供點擊命中
}

// NewEditor 建立編輯器。vp 的 Zoom 為 0 時視為 1。
func NewEditor(g *Graph, vp *Viewport) *Editor {
	e := &Editor{Graph: g, Viewport: vp}
	if vp.Zoom == 0 {
		vp.Zoom = 1
	}
	e.Style = Style{
		Background: ui.RGB(24, 26, 31), Grid: ui.RGB(62, 67, 82), Edge: ui.RGB(130, 140, 160),
		EdgeSelected: ui.RGB(255, 190, 60), NodeBackground: ui.RGB(40, 44, 54), Header: ui.RGB(70, 90, 140),
		HeaderText: ui.RGB(235, 238, 245), Port: ui.RGB(90, 200, 140), Selection: ui.RGB(255, 190, 60),
		NodeBorder: ui.RGBA(255, 255, 255, 0.10), NodeShadow: ui.RGBA(0, 0, 0, 0.45), MinimapBorder: ui.RGBA(255, 255, 255, 0.12),
		EdgeLabel: ui.RGB(235, 238, 245), EdgeLabelBackground: ui.RGB(52, 57, 70), PortLabel: ui.RGB(190, 196, 210),
		MinimapBackground: ui.RGBA(10, 11, 14, 0.85), MinimapNode: ui.RGB(110, 130, 180), MinimapView: ui.RGB(255, 190, 60),
	}
	e.MinZoom, e.MaxZoom, e.ZoomSpeed = 0.2, 4, 0.01
	e.HeaderHeight, e.PortRadius, e.HitTolerance, e.PortSnap = 28, 6, 6, 16
	e.DefaultWidth, e.DefaultHeight, e.MinNodeWidth = 200, 120, 160
	e.MinimapSize, e.MinimapCache = [2]float32{180, 120}, true
	e.EdgeLabelSize, e.EdgeLabelMinZoom, e.ArrowSize = 12, 0.4, 10
	e.EdgeWidth, e.NodeRadius, e.GridDots = 2, 10, true
	e.PortLabelSize, e.PortRowHeight = 12, 22
	e.labelRects = map[ID]ui.Rect{}
	e.pos = map[ID][2]float32{}
	e.meas = map[ID][2]float32{}
	return e
}

// ---- 選取 ----

// Selection 回傳目前選取的副本。
func (e *Editor) Selection() Selection {
	return Selection{append([]ID(nil), e.sel.Nodes...), append([]ID(nil), e.sel.Edges...)}
}

func (e *Editor) setSel(s Selection) {
	if s.equal(e.sel) {
		return
	}
	e.sel = s
	if e.OnSelectionChange != nil {
		e.OnSelectionChange(e.Selection())
	}
}

// SelectNode / SelectEdge 以程式「取代」選取為單一項目；SelectNodes 取代為多個節點。
func (e *Editor) SelectNode(id ID)      { e.setSel(Selection{Nodes: []ID{id}}) }
func (e *Editor) SelectEdge(id ID)      { e.setSel(Selection{Edges: []ID{id}}) }
func (e *Editor) SelectNodes(ids ...ID) { e.setSel(Selection{Nodes: append([]ID(nil), ids...)}) }
func (e *Editor) ClearSelection()       { e.setSel(Selection{}) }

// ToggleNode / ToggleEdge 切換單一項目是否在選取中（Shift/Ctrl 點擊的行為）。
func (e *Editor) ToggleNode(id ID) {
	s := e.Selection()
	s.Nodes = toggle(s.Nodes, id)
	e.setSel(s)
}

func (e *Editor) ToggleEdge(id ID) {
	s := e.Selection()
	s.Edges = toggle(s.Edges, id)
	e.setSel(s)
}

func toggle(ids []ID, id ID) []ID {
	for i, x := range ids {
		if x == id {
			return append(ids[:i:i], ids[i+1:]...)
		}
	}
	return append(ids, id)
}

func (e *Editor) singleEdge() *Edge {
	if len(e.sel.Edges) == 1 && len(e.sel.Nodes) == 0 {
		return e.Graph.Edge(e.sel.Edges[0])
	}
	return nil
}

// BuiltNodes 回傳最近一幀實際 build 的節點數（觀察裁剪用）。
func (e *Editor) BuiltNodes() int { return e.built }

// ---- 座標、尺寸與埠位置 ----

// ScreenToGraph / GraphToScreen 在畫布局部座標（螢幕）與圖座標間換算。
func (e *Editor) ScreenToGraph(sx, sy float32) (float32, float32) {
	v := e.Viewport
	return (sx - v.PanX) / v.Zoom, (sy - v.PanY) / v.Zoom
}

func (e *Editor) GraphToScreen(gx, gy float32) (float32, float32) {
	v := e.Viewport
	return gx*v.Zoom + v.PanX, gy*v.Zoom + v.PanY
}

// NodeSize 回傳節點的有效尺寸：固定值，或上一幀量測值（尚未量測時為 Default*）。
func (e *Editor) NodeSize(n *Node) (w, h float32) {
	w, h = n.W, n.H
	m := e.meas[n.ID]
	if w <= 0 {
		if w = m[0]; w <= 0 {
			w = e.DefaultWidth
		}
	}
	if h <= 0 {
		if h = m[1]; h <= 0 {
			h = e.DefaultHeight
		}
	}
	return
}

// hasPortLabels 回報節點是否有任一埠帶 Label（啟用列式埠排版）。
func hasPortLabels(n *Node) bool {
	for _, p := range n.Inputs {
		if p.Label != "" {
			return true
		}
	}
	for _, p := range n.Outputs {
		if p.Label != "" {
			return true
		}
	}
	return false
}

func (e *Editor) portPos(n *Node, out bool, i int) (float32, float32) {
	w, h := e.NodeSize(n)
	x := n.X
	if out {
		x = n.X + w
	}
	if hasPortLabels(n) { // 列式：不依賴量測高度，位置由 layout 規則直接決定
		return x, n.Y + e.HeaderHeight + e.PortRowHeight*(float32(i)+0.5)
	}
	cnt := len(n.Inputs)
	if out {
		cnt = len(n.Outputs)
	}
	return x, n.Y + h*float32(i+1)/float32(cnt+1)
}

func (e *Editor) edgeEnds(ed *Edge) (ax, ay, bx, by float32, ok bool) {
	f, t := e.Graph.Node(ed.From.Node), e.Graph.Node(ed.To.Node)
	if f == nil || t == nil {
		return
	}
	i, j := portIndex(f.Outputs, ed.From.Port), portIndex(t.Inputs, ed.To.Port)
	if i < 0 || j < 0 {
		return
	}
	ax, ay = e.portPos(f, true, i)
	bx, by = e.portPos(t, false, j)
	return ax, ay, bx, by, true
}

// FitView 讓所有節點完整落在上一幀的畫布內（留 pad 螢幕 px 邊）。畫布尚未量測時不動作。
func (e *Editor) FitView(pad float32) {
	if len(e.Graph.Nodes) == 0 || e.size[0] <= 0 {
		return
	}
	x0, y0, x1, y1 := e.graphBounds()
	w, h := max(x1-x0, 1), max(y1-y0, 1)
	z := min(max(min((e.size[0]-2*pad)/w, (e.size[1]-2*pad)/h), e.MinZoom), e.MaxZoom)
	v := e.Viewport
	v.Zoom = z
	v.PanX = (e.size[0]-w*z)/2 - x0*z
	v.PanY = (e.size[1]-h*z)/2 - y0*z
	e.viewChanged()
}

// graphBounds 是所有節點的外框（圖座標）。
func (e *Editor) graphBounds() (x0, y0, x1, y1 float32) {
	x0, y0 = float32(math.MaxFloat32), float32(math.MaxFloat32)
	x1, y1 = -x0, -y0
	for _, n := range e.Graph.Nodes {
		w, h := e.NodeSize(n)
		x0, y0, x1, y1 = min(x0, n.X), min(y0, n.Y), max(x1, n.X+w), max(y1, n.Y+h)
	}
	return
}

func (e *Editor) viewChanged() {
	if e.OnViewportChange != nil {
		e.OnViewportChange(*e.Viewport)
	}
}

func (e *Editor) transform() ui.Transform {
	v := e.Viewport
	return ui.Scaling(v.Zoom, v.Zoom).Then(ui.Translation(v.PanX, v.PanY))
}

// zoomAt 以 (sx,sy)（畫布局部座標）為錨點縮放，游標下的圖座標點保持不動。
func (e *Editor) zoomAt(sx, sy, factor float32) {
	v := e.Viewport
	nz := min(max(v.Zoom*factor, e.MinZoom), e.MaxZoom)
	if nz == v.Zoom {
		return
	}
	f := nz / v.Zoom
	v.PanX = sx - (sx-v.PanX)*f
	v.PanY = sy - (sy-v.PanY)*f
	v.Zoom = nz
	e.viewChanged()
}

// ---- View ----

// View 建立編輯器的 UI，填滿父容器。每幀在 view 函式中呼叫。
func (e *Editor) View(c *ui.Context) {
	outer := ui.Box(c).Fill().Clip().Background(e.Style.Background).Focusable().FocusRing(false).Bind(&e.canvas)
	outer.Draw(e.draw)
	outer.HandleInput(e.handleCanvas)
	b := outer.Bounds()
	if b.W > 0 {
		e.size = [2]float32{b.W, b.H}
		e.origin = [2]float32{b.X, b.Y}
	}
	outer.Children(func() {
		world := ui.Box(c).Fill().Transform(e.transform()).TransformOrigin(0, 0)
		world.DrawOver(e.drawHandles)
		world.Children(func() {
			e.built = 0
			for _, n := range e.Graph.Nodes {
				w, h := e.NodeSize(n)
				if !e.DisableCull && !e.visible(n.X, n.Y, n.X+w, n.Y+h, 50) {
					continue
				}
				e.built++
				e.nodeView(c, n)
			}
		})
		if e.Minimap && e.size[0] > 0 {
			e.minimapView(c)
		}
	})
}

// visible：圖座標矩形是否與視口（外擴 margin 螢幕 px）相交。畫布未量測時一律可見。
func (e *Editor) visible(x0, y0, x1, y1, margin float32) bool {
	if e.size[0] <= 0 {
		return true
	}
	v := e.Viewport
	vx0, vy0 := (-margin-v.PanX)/v.Zoom, (-margin-v.PanY)/v.Zoom
	vx1, vy1 := (e.size[0]+margin-v.PanX)/v.Zoom, (e.size[1]+margin-v.PanY)/v.Zoom
	return x1 >= vx0 && x0 <= vx1 && y1 >= vy0 && y0 <= vy1
}

func (e *Editor) draw(p *ui.Painter, r ui.Rect) {
	v := e.Viewport
	var labeled []labelItem
	clear(e.labelRects)
	if !e.DisableGrid {
		e.drawGrid(p, r)
	}
	// 邊與 world 元素用同一個 transform，原點同為畫布左上角。
	p.Transform(e.transform(), r.X, r.Y, func() {
		for _, ed := range e.Graph.Edges {
			if e.conn.re == ed {
				continue // 改接中：以預覽取代
			}
			ax, ay, bx, by, ok := e.edgeEnds(ed)
			if !ok {
				continue
			}
			k := newCurve(ax, ay, bx, by)
			x0, y0, x1, y1 := k.bounds()
			if !e.DisableCull && !e.visible(x0, y0, x1, y1, 20) {
				continue
			}
			col, w := e.edgeColor(ed), e.EdgeWidth
			sel := e.sel.HasEdge(ed.ID)
			e.strokeEdge(p, k, ed.Arrow, w, col, r, sel)
			if ed.Label != "" {
				labeled = append(labeled, labelItem{ed, k, col})
			}
		}
		if e.conn.on {
			if f := e.Graph.Node(e.conn.fixed.Node); f != nil {
				if e.conn.fixedOut {
					if i := portIndex(f.Outputs, e.conn.fixed.Port); i >= 0 {
						ax, ay := e.portPos(f, true, i)
						p.StrokePath(newCurve(ax, ay, e.conn.x, e.conn.y).path(r.X, r.Y), 2, e.previewColor(f, true, i))
					}
				} else if i := portIndex(f.Inputs, e.conn.fixed.Port); i >= 0 {
					bx, by := e.portPos(f, false, i)
					p.StrokePath(newCurve(e.conn.x, e.conn.y, bx, by).path(r.X, r.Y), 2, e.previewColor(f, false, i))
				}
			}
		}
	})
	_ = v
	e.drawEdgeLabels(p, r, labeled)
	if e.box.on {
		x0, x1 := min(e.box.x0, e.box.x1), max(e.box.x0, e.box.x1)
		y0, y1 := min(e.box.y0, e.box.y1), max(e.box.y0, e.box.y1)
		rr := ui.Rect{X: r.X + x0, Y: r.Y + y0, W: x1 - x0, H: y1 - y0}
		p.Fill(rr, ui.RGBA(255, 190, 60, 0.12), 0)
		p.Stroke(rr, e.Style.Selection, 0, 1)
	}
}

// drawHandles 在節點上方畫「單選邊」兩端的改接把手（world 座標；r 為 world 的 layout 矩形）。
func (e *Editor) drawHandles(p *ui.Painter, r ui.Rect) {
	ed := e.singleEdge()
	if ed == nil || e.conn.re == ed {
		return
	}
	ax, ay, bx, by, ok := e.edgeEnds(ed)
	if !ok {
		return
	}
	rad := e.PortRadius + 3
	for _, pt := range [][2]float32{{ax, ay}, {bx, by}} {
		p.Stroke(ui.Rect{X: r.X + pt[0] - rad, Y: r.Y + pt[1] - rad, W: 2 * rad, H: 2 * rad}, e.Style.EdgeSelected, rad, 2)
	}
}

func (e *Editor) nodeView(c *ui.Context, n *Node) {
	st := e.Style
	e.pos[n.ID] = [2]float32{n.X, n.Y}
	box := ui.Box(c).Key(string(n.ID)).Absolute().Left(n.X).Top(n.Y).
		Background(st.NodeBackground).Radius(e.NodeRadius).
		Focusable().TabStop(false).FocusRing(false) // 按到節點非 widget 處時，焦點留在節點（Delete/Undo 才收得到）
	if st.NodeShadow != zeroColor {
		box = box.Shadow(0, 6, 18, 0, st.NodeShadow)
	}
	if e.sel.HasNode(n.ID) { // 選取：外圈柔光
		box = box.Shadow(0, 0, 16, 2, ui.RGBA(st.Selection.R, st.Selection.G, st.Selection.B, 0.40))
	}
	if n.W > 0 {
		box = box.Width(n.W)
	} else {
		box = box.MinWidth(e.MinNodeWidth)
	}
	if n.H > 0 {
		box = box.Height(n.H)
	}
	// 量測：LayoutBounds 是上一幀、變形前的 layout 框。尺寸改變就再要一幀，埠與邊才會對上。
	if lb := box.LayoutBounds(); lb.W > 0 {
		m := [2]float32{lb.W, lb.H}
		if old := e.meas[n.ID]; old != m {
			e.meas[n.ID] = m
			if n.W <= 0 || n.H <= 0 {
				c.Invalidate()
			}
		}
	}
	box.ObserveInput(func(ev ui.InputEvent) {
		// 只旁觀（不攔截）press 來處理選取；不碰焦點，焦點由 Focusable 的節點/widget 自然取得。
		if ev.Kind != ui.InputPointerDown || ev.Button != 0 || e.onPort(n, ev.X, ev.Y) {
			return // 按在埠上：留給埠的 handler（連線/改接），不改變選取（否則會清掉「選取的邊」這個改接前提）
		}
		switch {
		case ev.Mods&(ui.Shift|ui.Ctrl) != 0:
			e.ToggleNode(n.ID)
		case !e.sel.HasNode(n.ID):
			e.SelectNode(n.ID)
		}
	})
	box.HandleInput(func(ev ui.InputEvent) bool {
		// 此 handler 位於節點內所有 widget 的 hit chain 上：press 一律回傳 false（不搶 widget）；
		// 只收鍵盤（節點有焦點時）與縮放（InputZoom 只送第一個有 handler 的元素，需轉交畫布）。
		switch ev.Kind {
		case ui.InputKeyDown:
			return e.handleKey(ev)
		case ui.InputZoom:
			o := e.pos[n.ID]
			return e.forward(ev, o[0]+ev.X, o[1]+ev.Y)
		}
		return false
	})
	box.DrawOver(func(p *ui.Painter, r ui.Rect) {
		if e.sel.HasNode(n.ID) {
			p.Stroke(r, st.Selection, e.NodeRadius, 2)
		} else if st.NodeBorder != zeroColor {
			p.Stroke(r, st.NodeBorder, e.NodeRadius, 1)
		}
	})
	box.Children(func() {
		col := ui.Column(c)
		if n.W > 0 {
			col = col.FillWidth()
		}
		if n.H > 0 {
			col = col.FillHeight()
		}
		col.Children(func() {
			hc := st.Header
			if n.Color != zeroColor {
				hc = n.Color
			}
			head := ui.Box(c).Height(e.HeaderHeight).FillWidth().Background(hc).Padding(6, 10).Radius(e.NodeRadius, e.NodeRadius, 0, 0)
			head.HandleInput(func(ev ui.InputEvent) bool { return e.headerInput(n, ev) })
			head.Children(func() { ui.Text(c, n.Title).FontSize(13).Bold().TextColor(st.HeaderText) })
			if hasPortLabels(n) {
				e.portRows(c, n)
			}
			body := ui.Column(c).Padding(8).Gap(6)
			if n.H > 0 {
				body = body.FillHeight().Clip()
			}
			if e.Content != nil {
				body.Children(func() { e.Content(c, n) })
			}
		})
		for i := range n.Inputs {
			e.port(c, n, i, false)
		}
		for i := range n.Outputs {
			e.port(c, n, i, true)
		}
	})
}

func (e *Editor) port(c *ui.Context, n *Node, i int, out bool) {
	r := e.PortRadius
	px, py := e.portPos(n, out, i)
	ox, oy := px-n.X-r, py-n.Y-r // 埠元素左上角相對節點
	pe := ui.Box(c).Absolute().Left(ox).Top(oy).Size(2*r, 2*r).Radius(r).Background(e.portColor(n, out, i)).Border(2, e.Style.NodeBackground)
	var ref PortRef
	if out {
		ref = PortRef{n.ID, n.Outputs[i].ID}
	} else {
		ref = PortRef{n.ID, n.Inputs[i].ID}
	}
	pe.HandleInput(func(ev ui.InputEvent) bool {
		// 事件座標 = 該元素的局部座標；圖座標 = build 時的元素圖座標 + 局部座標。
		o := e.pos[n.ID]
		gx, gy := o[0]+ox+ev.X, o[1]+oy+ev.Y
		switch ev.Kind {
		case ui.InputPointerDown:
			if ev.Button != 0 {
				return false
			}
			e.beginConnect(ref, out, gx, gy)
			return true
		case ui.InputPointerMove:
			if e.conn.on {
				e.conn.x, e.conn.y = gx, gy
			}
			return true
		case ui.InputPointerUp:
			if e.conn.on {
				e.conn.x, e.conn.y = gx, gy
				if !ev.Canceled {
					e.finishConnect()
				}
				e.conn.on, e.conn.re = false, nil
			}
			return true
		}
		return e.forward(ev, gx, gy)
	})
}

// forward 把節點上的 handler 收到、但屬於畫布的輸入（滾輪、縮放）轉交畫布。
// 原因：InputZoom 只會送給 hit chain 中第一個有 handler 的元素（ui/input.go zoom()），
// 它不接就沒人收；滾輪雖會往外傳，這裡一併轉交以求一致。
func (e *Editor) forward(ev ui.InputEvent, gx, gy float32) bool {
	if ev.Kind != ui.InputScroll && ev.Kind != ui.InputZoom {
		return false
	}
	ev.X, ev.Y = e.GraphToScreen(gx, gy)
	return e.handleCanvas(ev)
}

// onPort 回報節點局部座標 (lx,ly) 是否落在該節點某個埠上（含 2px 餘裕）。
func (e *Editor) onPort(n *Node, lx, ly float32) bool {
	r := e.PortRadius + 2
	for _, out := range []bool{false, true} {
		cnt := len(n.Inputs)
		if out {
			cnt = len(n.Outputs)
		}
		for i := 0; i < cnt; i++ {
			px, py := e.portPos(n, out, i)
			if math.Hypot(float64(lx-(px-n.X)), float64(ly-(py-n.Y))) <= float64(r) {
				return true
			}
		}
	}
	return false
}

// Origin 回傳上一幀畫布左上角在視窗中的位置。ScreenToGraph/GraphToScreen 與事件座標都是「畫布局部」座標，
// 與 Tester 或視窗座標相差 Origin（畫布不在視窗左上角時，如上方有工具列）。
func (e *Editor) Origin() (x, y float32) { return e.origin[0], e.origin[1] }

// portRows 建立列式埠標籤：每列固定 PortRowHeight，左為輸入標籤、右為輸出標籤。
// 埠圓點本身仍由 port() 以 portPos 的位置（列中央）絕對定位。
func (e *Editor) portRows(c *ui.Context, n *Node) {
	rows := max(len(n.Inputs), len(n.Outputs))
	st := e.Style
	label := func(ports []Port, i int) {
		if i < len(ports) && ports[i].Label != "" {
			ui.Text(c, ports[i].Label).FontSize(e.PortLabelSize).TextColor(st.PortLabel)
		}
	}
	ui.Column(c).FillWidth().Children(func() {
		for i := 0; i < rows; i++ {
			ui.Row(c).FillWidth().Height(e.PortRowHeight).AlignItems(ui.Center).PaddingX(12).Children(func() {
				label(n.Inputs, i)
				ui.Box(c).Grow(1).MinWidth(16)
				label(n.Outputs, i)
			})
		}
	})
}

type labelItem struct {
	ed  *Edge
	k   curve
	col ui.Color
}

// drawEdgeLabels 在螢幕空間畫標籤（固定字級、背景 pill），並記錄 pill 供點擊命中。
func (e *Editor) drawEdgeLabels(p *ui.Painter, r ui.Rect, items []labelItem) {
	v := e.Viewport
	if len(items) == 0 || v.Zoom < e.EdgeLabelMinZoom {
		return
	}
	for _, it := range items {
		mx, my := it.k.at(0.5)
		sx, sy := e.GraphToScreen(mx, my)
		sp := ui.Span{Text: it.ed.Label, Size: e.EdgeLabelSize, Color: e.Style.EdgeLabel}
		w, h := p.MeasureText(0, sp)
		const padX, padY = 6, 2
		pill := ui.Rect{X: sx - w/2 - padX, Y: sy - h/2 - padY, W: w + 2*padX, H: h + 2*padY}
		win := ui.Rect{X: r.X + pill.X, Y: r.Y + pill.Y, W: pill.W, H: pill.H}
		p.Fill(win, e.Style.EdgeLabelBackground, win.H/2)
		if e.sel.HasEdge(it.ed.ID) {
			p.Stroke(win, e.Style.EdgeSelected, win.H/2, 1.5)
		} else {
			p.Stroke(win, ui.RGBA(it.col.R, it.col.G, it.col.B, 0.55), win.H/2, 1) // 與邊同色的細框
		}
		p.RichText(win.X+padX, win.Y+padY, 0, sp)
		e.labelRects[it.ed.ID] = pill
	}
}

// strokeEdge 畫邊（含箭頭）。座標在 world 空間（已套 transform），所以 ArrowSize（圖單位）隨 zoom 縮放。
// 筆劃被截到箭頭底邊，箭頭尖端停在埠圓邊緣；細節見 curve.withArrows。只影響繪製，不參與命中。
func (e *Editor) strokeEdge(p *ui.Painter, k curve, kind ArrowKind, w float32, col ui.Color, r ui.Rect, glow bool) {
	stroke, tris := k.withArrows(kind, e.PortRadius, e.ArrowSize)
	sp := stroke.path(r.X, r.Y)
	if glow { // 選取：同色的柔光底 + 加粗
		p.StrokePath(sp, w+6, ui.RGBA(col.R, col.G, col.B, 0.28))
		w += 1
	}
	p.StrokePath(sp, w, col)
	for _, a := range tris {
		hx, hy := -a.Uy*e.ArrowSize*0.45, a.Ux*e.ArrowSize*0.45
		var path ui.Path
		path.MoveTo(r.X+a.Tx, r.Y+a.Ty).LineTo(r.X+a.Bx+hx, r.Y+a.By+hy).LineTo(r.X+a.Bx-hx, r.Y+a.By-hy).Close()
		p.FillPath(&path, col)
	}
}

var zeroColor ui.Color

// edgeColor：Edge.Color，否則來源輸出埠的 Port.Color，否則 Style.Edge。
func (e *Editor) edgeColor(ed *Edge) ui.Color {
	if ed.Color != zeroColor {
		return ed.Color
	}
	if f := e.Graph.Node(ed.From.Node); f != nil {
		if i := portIndex(f.Outputs, ed.From.Port); i >= 0 && f.Outputs[i].Color != zeroColor {
			return f.Outputs[i].Color
		}
	}
	return e.Style.Edge
}

// portColor：Port.Color，否則 Style.Port。
func (e *Editor) portColor(n *Node, out bool, i int) ui.Color {
	ports := n.Inputs
	if out {
		ports = n.Outputs
	}
	if i < len(ports) && ports[i].Color != zeroColor {
		return ports[i].Color
	}
	return e.Style.Port
}

// previewColor 是拖曳連線預覽的顏色：固定端埠有指定顏色就用它，否則 Style.EdgeSelected。
func (e *Editor) previewColor(n *Node, out bool, i int) ui.Color {
	if c := e.portColor(n, out, i); c != e.Style.Port {
		return c
	}
	return e.Style.EdgeSelected
}

// ZoomBy 以畫布中心為錨點把縮放乘上 factor（夾在 MinZoom..MaxZoom），供工具列的 +/− 按鈕使用。
func (e *Editor) ZoomBy(factor float32) {
	if e.size[0] > 0 {
		e.zoomAt(e.size[0]/2, e.size[1]/2, factor)
	}
}

// CanvasSize 回傳上一幀畫布的大小（螢幕 px）；尚未量測時為 0。視窗縮放時它會改變，
// 可據此重新 FitView。
func (e *Editor) CanvasSize() (w, h float32) { return e.size[0], e.size[1] }
