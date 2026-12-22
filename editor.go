package mygoflow

import (
	"math"
	"time"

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

	// EdgeContent 非 nil 時，在邊路徑的弧長中點掛上任意 widget（螢幕大小，不隨 zoom 縮放），取代該邊的文字 pill；
	// 按在非互動部分等同點擊邊。HasEdgeContent 決定哪些邊有 widget（nil = 全部），其餘邊照常畫 Label。
	EdgeContent    func(c *ui.Context, ed *Edge)
	HasEdgeContent func(ed *Edge) bool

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
	// ReadOnly：不可新增/改接/刪除邊或節點（仍可移動節點、選取、pan/zoom）。用於唯讀圖表（如 ER 圖）。
	ReadOnly bool
	// 節點內容區（標題列下方）的內距與子元素間距，預設 8 / 6。想讓內容貼齊節點邊緣（如表格列）就設 0。
	// 固定在內容某一列的埠（Port.Y）要用這兩個值算出位置。
	BodyPadding, BodyGap float32
	NodeRadius           float32 // 節點圓角，預設 6

	// 節點卡片：NodeStyle 是全域預設樣式（Node.Style 可逐節點覆寫）；NodeTypes 讓 Node.Type 對應自訂渲染器。
	NodeStyle NodeStyle
	NodeTypes map[string]NodeRenderer

	// 邊：EdgeType 是預設路徑型態（Edge.Path 可覆寫）；CornerRadius 是 EdgeSmoothStep 的圓角（圖單位，預設 8）；
	// AnimationSpeed 是動畫虛線的流動速度（螢幕 px/秒，預設 40）；AnimationFPS 是動畫幀率上限（預設 30）；
	// SideHysteresis：SideBoth 埠換邊所需的水平位移門檻（圖單位，預設 24）。
	EdgeType       EdgeType
	CornerRadius   float32
	AnimationSpeed float32
	AnimationFPS   float32
	SideHysteresis float32
	GridCache      bool // 以 ui.NewCanvas 快取背景格線（見 docs/API.md 的量測）

	Minimap      bool       // 顯示右下角 minimap
	MinimapSize  [2]float32 // 預設 {180, 120}
	MinimapCache bool       // 以 ui.NewCanvas 快取 minimap 的節點層，預設 true

	// Overlay 在每次 View 時呼叫，用 e.Panel 在畫布上放固定螢幕位置的 widget。
	Overlay func(c *ui.Context)

	// 內建控制列（放大、縮小、FitView、鎖定），預設關閉。鎖定 = 切換 ReadOnly。
	Controls                                               bool
	ControlsPosition                                       PanelPosition // 預設 PanelBottomLeft
	ControlsHorizontal                                     bool          // 預設直排
	ControlsHideZoom, ControlsHideFitView, ControlsHideLock bool
	ControlsFitPadding                                     float32          // FitView 按鈕的留邊，預設 40
	OnLockChange                                           func(locked bool) // 使用者按下鎖定按鈕後

	// 選取時自動將節點/邊浮到最上層繪製。
	ElevateNodesOnSelect bool
	ElevateEdgesOnSelect bool

	// 拖曳節點或連線靠近畫布邊緣時自動平移視口。
	AutoPanOnNodeDrag bool
	AutoPanOnConnect  bool
	AutoPanMargin     float32 // 觸發自動平移的邊緣距離（螢幕 px），預設 30
	AutoPanSpeed      float32 // 每次移動的最大平移量（螢幕 px），預設 12

	// GroupOpacity 是有子節點的節點底色不透明度（乘上原本的 alpha），預設 0.35，讓子節點之間的邊看得見。
	GroupOpacity float32

	// 縮放：NodesResizable 讓所有節點可縮放（或逐一設 Node.Resizable）；ReadOnly 時停用。
	// ResizeMinWidth/Height 是預設下限（圖單位，預設 80 / 40）。
	NodesResizable                  bool
	ResizeMinWidth, ResizeMinHeight float32
	OnNodeResize                    func(n *Node) // 縮放中尺寸或位置改變時
	OnNodeResizeStop                func(n *Node) // 縮放提交後（有改變且未取消）

	// NodeExtent 是拖曳與縮放節點時不可超出的範圍（圖座標）；W 或 H <= 0（零值）= 不限制。
	NodeExtent ui.Rect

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

	// 節點搜尋與 quick-add 面板（見 palette.go），預設不開啟、不綁快捷鍵。
	// NodeMatcher 非 nil 時取代預設的「標題或 ID」比對（query 已去除頭尾空白，可能為空）。
	NodeMatcher       func(n *Node, query string) bool
	NodeCatalog       []NodeTemplate // quick-add 可新增的節點類型
	PalettePosition   PanelPosition  // 預設 PanelTopCenter
	PaletteMaxResults int            // 清單最多顯示筆數，預設 50
	SearchDuration    time.Duration  // 搜尋結果置中的動畫時間，預設 250ms；<= 0 = 立即

	// TranslateExtent 限制平移範圍（圖座標矩形，W 或 H <= 0 = 不限制）。可見範圍比它大時置中。
	TranslateExtent ui.Rect

	// NodeToolbar 非 nil 時，在「唯一被選取的節點」旁以固定螢幕大小顯示任意 widget（例如刪除、複製按鈕）。
	NodeToolbar         func(c *ui.Context, n *Node)
	NodeToolbarPosition ToolbarPosition // 預設 ToolbarTop
	NodeToolbarOffset   float32         // 與節點的間距（螢幕 px），預設 8

	// 連線驗證（在內建規則之後呼叫：不可自連、不可重複）。from 為輸出埠、to 為輸入埠。
	CanConnect func(from, to PortRef) bool

	// 互動回呼（皆可為 nil）。Editor 已先就地修改 Graph/Viewport，再呼叫它們。
	OnNodeMoved       func(n *Node)                                                // 拖曳中每個被移動的節點每次移動都會呼叫
	OnNodeDragStart   func(nodes []*Node)                                          // 開始拖曳節點（首次實際移動時）
	OnNodeDragStop    func(nodes []*Node)                                          // 結束拖曳節點（有實際移動且未取消時）
	OnNodeClick       func(n *Node)                                                // 左鍵點擊節點
	OnNodeDoubleClick func(n *Node)                                                // 左鍵雙擊節點
	OnNodeContextMenu func(n *Node, gx, gy float32)                                // 右鍵點擊節點（圖座標）
	OnEdgeClick       func(e *Edge)                                                // 左鍵點擊邊或邊標籤
	OnEdgeDoubleClick func(e *Edge)                                                // 左鍵雙擊邊或邊標籤
	OnEdgeContextMenu func(e *Edge, gx, gy float32)                                // 右鍵點擊邊或邊標籤（圖座標）
	OnPaneContextMenu func(gx, gy float32)                                         // 右鍵點擊畫布空白處（圖座標）
	OnConnectStart    func(from PortRef, isOutput bool)                            // 開始從埠拖曳新連線
	OnConnectEnd      func(from PortRef, isOutput bool, gx, gy float32, ok bool)   // 結束新連線拖曳（ok=false 表示放開在空白或無效目標，可用於拉線新增節點）
	OnConnect         func(e *Edge)                                                // 已加入 Graph.Edges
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
		anchor    ID // 吸附格點所依據的移動中節點（primary 或其被選取的最上層祖先）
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
	rz         resizeState
	idx        map[ID]int  // lookup 的節點索引
	missing    map[ID]bool // 本幀查不到的 ID
	groups     map[ID]bool // 有子節點的節點（最近一次 drawOrder）
	anim       viewAnim
	clampKey   [6]float32  // 上次套用平移限制時的畫布大小與 TranslateExtent
	ctx        *ui.Context // 供事件之外的視口呼叫要求重畫
	applying   bool
	skipped    ID // 本次按下因壓在群組內的邊上而略過選取的節點
	// scrollShielded：目前的滾輪事件經過浮層，畫布不處理（見 shield）。
	scrollShielded bool
	labelRects map[ID]ui.Rect       // 上一次繪製的邊標籤 pill（畫布局部座標），供點擊命中
	sideChoice map[sideKey]PortSide // SideBoth 埠每條邊上一次選的側（遲滯用）
	used       map[useKey]bool      // 本幀被邊使用的埠側
	widgets    edgeWidgetState      // EdgeContent 的狀態
	palette    paletteState         // 搜尋 / quick-add 面板
}

// NewEditor 建立編輯器。vp 的 Zoom 為 0 時視為 1。
func NewEditor(g *Graph, vp *Viewport) *Editor {
	e := &Editor{Graph: g, Viewport: vp}
	if vp.Zoom == 0 {
		vp.Zoom = 1
	}
	e.Style = DarkStyle()
	e.MinZoom, e.MaxZoom, e.ZoomSpeed = 0.2, 4, 0.01
	e.HeaderHeight, e.PortRadius, e.HitTolerance, e.PortSnap = 28, 5, 6, 16
	e.DefaultWidth, e.DefaultHeight, e.MinNodeWidth = 200, 120, 160
	e.MinimapSize, e.MinimapCache = [2]float32{180, 120}, true
	e.AutoPanMargin, e.AutoPanSpeed = 30, 12
	e.NodeToolbarOffset = 8
	e.PalettePosition, e.PaletteMaxResults, e.SearchDuration = PanelTopCenter, paletteMaxResults, 250*time.Millisecond
	e.ControlsPosition, e.ControlsFitPadding = PanelBottomLeft, 40
	e.EdgeLabelSize, e.EdgeLabelMinZoom, e.ArrowSize = 12, 0.4, 10
	e.EdgeWidth, e.NodeRadius, e.GridDots = 1.75, 6, true
	e.EdgeType, e.CornerRadius, e.SideHysteresis = EdgeBezier, 8, 24
	e.AnimationSpeed, e.AnimationFPS = 40, 30
	e.NodeStyle = NodeStyle{Header: HeaderPlain}
	e.sideChoice = map[sideKey]PortSide{}
	e.used = map[useKey]bool{}
	e.BodyPadding, e.BodyGap = 8, 6
	e.PortLabelSize, e.PortRowHeight = 12, 22
	e.labelRects = map[ID]ui.Rect{}
	e.pos = map[ID][2]float32{}
	e.meas = map[ID][2]float32{}
	e.GroupOpacity = 0.35
	e.ResizeMinWidth, e.ResizeMinHeight = 80, 40
	e.idx, e.missing, e.groups = map[ID]int{}, map[ID]bool{}, map[ID]bool{}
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

// hasPortLabels 回報節點是否有任一左右緣埠帶 Label（啟用列式埠排版）。
func hasPortLabels(n *Node) bool {
	for _, p := range n.Inputs {
		if p.Label != "" && !verticalSide(p.Side) {
			return true
		}
	}
	for _, p := range n.Outputs {
		if p.Label != "" && !verticalSide(p.Side) {
			return true
		}
	}
	return false
}

// NodesBounds 回傳指定節點（ids 為 nil 時為全部節點）在圖座標中的外框 (x, y, w, h)。
// 沒有符合的節點時 ok = false。
func (e *Editor) NodesBounds(ids []ID) (x, y, w, h float32, ok bool) {
	x0, y0 := float32(math.MaxFloat32), float32(math.MaxFloat32)
	x1, y1 := -x0, -y0
	for _, n := range e.Graph.Nodes {
		if ids != nil && !has(ids, n.ID) {
			continue
		}
		nw, nh := e.NodeSize(n)
		nx, ny := e.abs(n)
		x0, y0, x1, y1 = min(x0, nx), min(y0, ny), max(x1, nx+nw), max(y1, ny+nh)
		ok = true
	}
	if !ok {
		return 0, 0, 0, 0, false
	}
	return x0, y0, x1 - x0, y1 - y0, true
}

// graphBounds 是所有節點的外框（圖座標）。
func (e *Editor) graphBounds() (x0, y0, x1, y1 float32) {
	x0, y0 = float32(math.MaxFloat32), float32(math.MaxFloat32)
	x1, y1 = -x0, -y0
	for _, n := range e.Graph.Nodes {
		w, h := e.NodeSize(n)
		x, y := e.abs(n)
		x0, y0, x1, y1 = min(x0, x), min(y0, y), max(x1, x+w), max(y1, y+h)
	}
	return
}

func (e *Editor) viewChanged() {
	*e.Viewport = e.clampViewport(*e.Viewport) // 所有視口變更都經過這裡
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
	e.stopTransition()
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
	e.ctx = c
	e.stepViewport(c) // 必須在建立 world 之前
	outer.Children(func() {
		clear(e.missing)
		e.edgeWidgets(c, false) // 在 world 之前：畫在節點之下
		// PassThrough：world 的空白處不擋住下面的邊 widget（節點仍照常命中）。
		world := ui.Box(c).Key("world").Fill().Transform(e.transform()).TransformOrigin(0, 0).PassThrough()
		world.DrawOver(e.drawHandles)
		world.Children(func() {
			e.built = 0
			e.markUsed() // 先算出每條邊用的埠側（SideBoth 埠據此決定畫哪一側的圓點）
			for _, n := range e.drawOrder() {
				w, h := e.NodeSize(n)
				x, y := e.abs(n)
				if !e.DisableCull && !e.visible(x, y, x+w, y+h, 50) {
					continue
				}
				e.built++
				e.nodeView(c, n)
			}
		})
		e.edgeWidgets(c, true) // 群組內的邊：畫在節點之上
		e.nodeToolbarView(c)
		if e.Minimap && e.size[0] > 0 {
			e.minimapView(c)
		}
		if e.Overlay != nil {
			e.Overlay(c)
		}
		if e.Controls {
			e.controlsView(c)
		}
		e.paletteView(c) // 最後建立：蓋在其他浮層之上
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

// Origin 回傳上一幀畫布左上角在視窗中的位置。ScreenToGraph/GraphToScreen 與事件座標都是「畫布局部」座標，
// 與 Tester 或視窗座標相差 Origin（畫布不在視窗左上角時，如上方有工具列）。
func (e *Editor) Origin() (x, y float32) { return e.origin[0], e.origin[1] }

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
		e.stopTransition()
		e.zoomAt(e.size[0]/2, e.size[1]/2, factor)
		e.invalidate()
	}
}

// CanvasSize 回傳上一幀畫布的大小（螢幕 px）；尚未量測時為 0。視窗縮放時它會改變，
// 可據此重新 FitView。
func (e *Editor) CanvasSize() (w, h float32) { return e.size[0], e.size[1] }
