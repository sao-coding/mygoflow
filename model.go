package mygoflow

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

// ID 是節點與邊的穩定識別，不可重複。
type ID string

// PortSide 是埠所在的節點邊。
type PortSide uint8

const (
	SideAuto   PortSide = iota // 預設：Inputs 在左、Outputs 在右
	SideLeft                   // 左緣（邊從此埠向左伸出）
	SideRight                  // 右緣（邊從此埠向右伸出）
	SideBoth                   // 左右皆可：每條邊依「另一端節點的相對位置」自動選較近的一側（帶遲滯，拖曳時不閃爍）
	SideTop                    // 上緣（邊從此埠向上伸出）
	SideBottom                 // 下緣（邊從此埠向下伸出）
	SideAll                    // 四邊皆可：同 SideBoth 的自動選邊，但候選包含上下緣
)

// Port 是節點上的連接埠。預設 Inputs 畫在左側、Outputs 畫在右側，沿節點高度等距排列；
// Side 可改放到上下緣（沿節點寬度等距排列）。上下緣埠的 Label 不繪製。
type Port struct {
	ID    string
	Label string
	// Color 是埠與其資料型別的顏色（零值 = Style.Port）。從此埠出發的邊預設沿用此顏色（Edge.Color 可覆寫）。
	Color ui.Color
	// Side 覆寫埠所在的邊（零值 = Inputs 左、Outputs 右）。邊的貝茲曲線會依埠的邊決定出入方向。
	Side PortSide
	// Y > 0：埠固定在「距節點頂端 Y（圖單位）」處，不再依等距/列式排版；用於把埠對齊到節點內容中的某一列
	// （例如資料表的欄位）。Y 通常 = HeaderHeight + BodyPadding + 列索引*列高 + 列高/2，與內容的 layout 一致。
	Y float32
	// X > 0：上/下緣的埠固定在「距節點左緣 X（圖單位）」處，不再等距排列。左右緣忽略 X，上下緣忽略 Y。
	X float32
	// Hidden：不畫圓點、不可拖曳，但邊仍連到它的位置（唯讀圖表中只顯示有連線的埠時使用）。
	Hidden bool
}

// PortRef 指向某節點的某個埠。
type PortRef struct {
	Node ID
	Port string
}

// Node 是圖中的節點。X、Y 為圖座標（graph space），與視口無關；有 ParentID 時為相對於父節點左上角的座標。
//
// W、H 為 0 表示該軸「自動貼合內容」（量測自上一幀 layout，見 Editor.DefaultWidth/DefaultHeight）；
// 大於 0 表示固定尺寸覆寫。埠位置、命中與裁剪使用有效尺寸（固定值或量測值）。
type Node struct {
	ID      ID
	Title   string
	X, Y    float32
	W, H    float32
	Inputs  []Port
	Outputs []Port
	Color   ui.Color // 標題列顏色，例如依節點類別區分（零值 = Style.Header）
	Data    any      // 使用者自訂資料，函式庫不碰
	// Type 選擇節點的繪製方式：對應 Editor.NodeTypes 中的自訂渲染器；空字串或查不到 = 內建卡片。
	Type string
	// Style 非 nil 時覆寫此節點的卡片樣式（只覆寫有設定的欄位，見 NodeStyle）。
	Style *NodeStyle
	// ParentID 非空時此節點是子節點（見 subflow.go）；Extent 限制其移動範圍。
	ParentID ID
	Extent   Extent
	// Resizable：選取時顯示縮放把手（Editor.NodesResizable 可全域開啟）。
	// MinWidth、MinHeight 是縮放下限，0 = Editor.ResizeMinWidth/ResizeMinHeight。
	Resizable           bool
	MinWidth, MinHeight float32
	// 互動限制（零值 = 全部允許）。NoDrag：不能拖曳（父節點移動時仍跟著走）；NoSelect：點擊與框選不會選取它
	// （仍可拖曳；程式化選取不受限）；NoDelete：DeleteSelection 不會刪除它。
	NoDrag, NoSelect, NoDelete bool
}

// ArrowKind 是邊的箭頭：End = 在 To 端（輸入埠）指向節點，Start = 在 From 端（輸出埠）指向來源節點。
type ArrowKind uint8

const (
	ArrowNone  ArrowKind = iota
	ArrowEnd             // 箭頭在 To 端
	ArrowStart           // 箭頭在 From 端
	ArrowBoth
)

// Edge 從 From 節點的輸出埠連到 To 節點的輸入埠。
type Edge struct {
	ID       ID
	From, To PortRef
	Label    string    // 非空：在路徑中點畫標籤
	Arrow    ArrowKind // 箭頭（相容用）；等同 StartMarker/EndMarker = MarkerArrow
	Color    ui.Color  // 邊的顏色（零值 = 來源輸出埠的 Port.Color，再沒有就用 Style.Edge）

	StartMarker, EndMarker MarkerKind // 兩端記號（箭頭、ER 的一/多…）；零值 = 沿用 Arrow
	Path                   EdgeType   // 路徑型態；零值 = Editor.EdgeType
	Radius                 float32    // EdgeSmoothStep 的圓角半徑（圖單位）；0 = Editor.CornerRadius
	Dash                   [2]float32 // {線段, 間隙}，螢幕 px（不隨 zoom 縮放）；零值 = 實線（Animated 時預設 {6,4}）
	Animated               bool       // 虛線沿著來源→目標流動
}

// Graph 是文件狀態。
type Graph struct {
	Nodes []*Node
	Edges []*Edge
}

// Viewport：螢幕座標 = 圖座標 * Zoom + Pan。
type Viewport struct {
	PanX, PanY, Zoom float32
}

// Selection 為目前選取（可多選）。
type Selection struct {
	Nodes []ID
	Edges []ID
}

func has(ids []ID, id ID) bool {
	for _, x := range ids {
		if x == id {
			return true
		}
	}
	return false
}

// HasNode / HasEdge 回報 id 是否在選取中。
func (s Selection) HasNode(id ID) bool { return has(s.Nodes, id) }
func (s Selection) HasEdge(id ID) bool { return has(s.Edges, id) }

// Empty 回報是否沒有任何選取。
func (s Selection) Empty() bool { return len(s.Nodes) == 0 && len(s.Edges) == 0 }

func sameSet(a, b []ID) bool {
	if len(a) != len(b) {
		return false
	}
	for _, x := range a {
		if !has(b, x) {
			return false
		}
	}
	return true
}

func (s Selection) equal(o Selection) bool {
	return sameSet(s.Nodes, o.Nodes) && sameSet(s.Edges, o.Edges)
}

// Node 依 ID 取節點，找不到回傳 nil。
func (g *Graph) Node(id ID) *Node {
	for _, n := range g.Nodes {
		if n.ID == id {
			return n
		}
	}
	return nil
}

// Edge 依 ID 取邊，找不到回傳 nil。
func (g *Graph) Edge(id ID) *Edge {
	for _, e := range g.Edges {
		if e.ID == id {
			return e
		}
	}
	return nil
}

// NextEdgeID 產生未被使用的邊 ID（"e1"、"e2"…）。
func (g *Graph) NextEdgeID() ID {
	for i := len(g.Edges) + 1; ; i++ {
		id := ID(fmt.Sprintf("e%d", i))
		if g.Edge(id) == nil {
			return id
		}
	}
}

// AddNode 加入節點（程式化修改不觸發回呼、不進 undo 歷史）。
func (g *Graph) AddNode(n *Node) { g.Nodes = append(g.Nodes, n) }

// AddEdge 加入邊。ID 為空時自動產生唯一 ID。
func (g *Graph) AddEdge(e *Edge) {
	if e.ID == "" {
		e.ID = g.NextEdgeID()
	}
	g.Edges = append(g.Edges, e)
}

// Incomers 回傳所有有邊連入 id 節點的上游節點（去重）。
func (g *Graph) Incomers(id ID) []*Node {
	var res []*Node
	seen := map[ID]bool{}
	for _, ed := range g.Edges {
		if ed.To.Node == id && !seen[ed.From.Node] {
			if n := g.Node(ed.From.Node); n != nil {
				seen[ed.From.Node] = true
				res = append(res, n)
			}
		}
	}
	return res
}

// Outgoers 回傳所有由 id 節點連出的下游節點（去重）。
func (g *Graph) Outgoers(id ID) []*Node {
	var res []*Node
	seen := map[ID]bool{}
	for _, ed := range g.Edges {
		if ed.From.Node == id && !seen[ed.To.Node] {
			if n := g.Node(ed.To.Node); n != nil {
				seen[ed.To.Node] = true
				res = append(res, n)
			}
		}
	}
	return res
}

// ConnectedEdges 回傳所有與 ids 中任一節點相連的邊（依 Graph.Edges 順序，去重）。
func (g *Graph) ConnectedEdges(ids []ID) []*Edge {
	if len(ids) == 0 {
		return nil
	}
	var res []*Edge
	for _, ed := range g.Edges {
		if has(ids, ed.From.Node) || has(ids, ed.To.Node) {
			res = append(res, ed)
		}
	}
	return res
}

func portIndex(ports []Port, id string) int {
	for i, p := range ports {
		if p.ID == id {
			return i
		}
	}
	return -1
}

// MarkerKind 是邊端點的記號。畫在曲線端點外、對齊該處路徑切線，大小為 Editor.ArrowSize（圖單位，隨 zoom 縮放）。
type MarkerKind uint8

const (
	MarkerNone       MarkerKind = iota
	MarkerArrow                 // 實心箭頭
	MarkerOne                   // 恰好一個：兩條短橫槓（ER：||）
	MarkerMany                  // 多個：雞爪（ER：>）
	MarkerZeroOrOne             // 零或一個：一條橫槓 + 空心圓（ER：o|）
	MarkerZeroOrMany            // 零或多個：雞爪 + 空心圓（ER：o<）
)

// markers 回傳兩端實際使用的記號：StartMarker/EndMarker 有設定就用它，否則由 Arrow 推得。
func (ed *Edge) markers() (start, end MarkerKind) {
	start, end = ed.StartMarker, ed.EndMarker
	if start == MarkerNone && (ed.Arrow == ArrowStart || ed.Arrow == ArrowBoth) {
		start = MarkerArrow
	}
	if end == MarkerNone && (ed.Arrow == ArrowEnd || ed.Arrow == ArrowBoth) {
		end = MarkerArrow
	}
	return
}

// EdgeType 是邊的路徑型態（同 React Flow 的 edge types）。
type EdgeType uint8

const (
	EdgeDefault    EdgeType = iota // 沿用 Editor.EdgeType
	EdgeBezier                     // 三次貝茲曲線
	EdgeStraight                   // 直線
	EdgeStep                       // 正交折線：垂直於埠所在的邊離開/進入
	EdgeSmoothStep                 // 正交折線 + 圓角（半徑 Edge.Radius / Editor.CornerRadius）
)

// 常用的虛線樣式（螢幕 px：{線段, 間隙}）。
var (
	DashDashed = [2]float32{6, 4}
	DashDotted = [2]float32{1.5, 4}
)

// HeaderMode 是內建卡片的標題列樣式。
type HeaderMode uint8

const (
	HeaderInherit HeaderMode = iota // 沿用上一層（節點 → Editor.NodeStyle）
	HeaderPlain                     // 只有標題文字與底部細線（預設；Node.Color 以小圓點呈現）
	HeaderColored                   // 實心色塊標題列（顏色 = NodeStyle.HeaderColor → Node.Color → Style.Header）
	HeaderNone                      // 沒有標題列（內容從節點頂端開始）
)

// NodeStyle 是內建卡片的樣式。所有欄位的零值都表示「沿用」：Node.Style 沒設的欄位沿用 Editor.NodeStyle，
// Editor.NodeStyle 沒設的欄位沿用 Style 與內建預設。
type NodeStyle struct {
	Background    ui.Color // 底色（預設 Style.NodeBackground）
	Border        ui.Color // 外框顏色（預設 Style.NodeBorder）
	BorderWidth   float32  // 外框寬度（預設 1）
	Radius        float32  // 圓角（預設 Editor.NodeRadius）
	Shadow        ui.Color // 陰影顏色（預設 Style.NodeShadow）
	NoShadow      bool     // true = 不畫陰影
	Header        HeaderMode
	HeaderColor   ui.Color // HeaderColored 的色塊色
	TitleColor    ui.Color // 標題文字色（預設 Style.HeaderText）
	Selected      ui.Color // 選取外框顏色（預設 Style.Selection）
	SelectedWidth float32  // 選取外框寬度，螢幕 px（預設 1.5；不隨 zoom 縮放）
	SelectedGlow  bool     // true = 另外畫柔光外圈（預設關；預設的選取只有一圈清楚的實線外框）
	Hover         ui.Color // 滑鼠移上時的外框顏色（預設不變）
}

// merge 以 o 覆寫 s 中有設定的欄位。
func (s NodeStyle) merge(o *NodeStyle) NodeStyle {
	if o == nil {
		return s
	}
	set := func(dst *ui.Color, v ui.Color) {
		if v != (ui.Color{}) {
			*dst = v
		}
	}
	set(&s.Background, o.Background)
	set(&s.Border, o.Border)
	set(&s.Shadow, o.Shadow)
	set(&s.HeaderColor, o.HeaderColor)
	set(&s.TitleColor, o.TitleColor)
	set(&s.Selected, o.Selected)
	set(&s.Hover, o.Hover)
	if o.BorderWidth != 0 {
		s.BorderWidth = o.BorderWidth
	}
	if o.Radius != 0 {
		s.Radius = o.Radius
	}
	if o.SelectedWidth != 0 {
		s.SelectedWidth = o.SelectedWidth
	}
	if o.SelectedGlow {
		s.SelectedGlow = true
	}
	if o.NoShadow {
		s.NoShadow = true
	}
	if o.Header != HeaderInherit {
		s.Header = o.Header
	}
	return s
}
