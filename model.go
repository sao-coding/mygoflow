package mygoflow

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

// ID 是節點與邊的穩定識別，不可重複。
type ID string

// Port 是節點上的連接埠。Inputs 畫在左側、Outputs 畫在右側，沿節點高度等距排列。
// Label 目前僅保留（尚未繪製）。
type Port struct {
	ID    string
	Label string
	// Color 是埠與其資料型別的顏色（零值 = Style.Port）。從此埠出發的邊預設沿用此顏色（Edge.Color 可覆寫）。
	Color ui.Color
}

// PortRef 指向某節點的某個埠。
type PortRef struct {
	Node ID
	Port string
}

// Node 是圖中的節點。X、Y 為圖座標（graph space），與視口無關。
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
	Label    string    // 非空：在曲線中點（t=0.5）畫標籤
	Arrow    ArrowKind // 箭頭
	Color    ui.Color  // 邊的顏色（零值 = 來源輸出埠的 Port.Color，再沒有就用 Style.Edge）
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

func portIndex(ports []Port, id string) int {
	for i, p := range ports {
		if p.ID == id {
			return i
		}
	}
	return -1
}
