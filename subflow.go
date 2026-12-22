package mygoflow

import "github.com/egoist/mygo/ui"

// ---- 子流程（父子節點） ----
//
// Node.ParentID 非空時，X、Y 是「相對於父節點左上角」的座標；可多層巢狀。
// 父節點不存在、或節點本身位在循環上時，視為根節點（X、Y 即圖座標），不會卡住或崩潰。

// Extent 限制節點可移動／調整的範圍。
type Extent uint8

const (
	ExtentNone   Extent = iota // 預設：不限制
	ExtentParent               // 限制在父節點的矩形內（沒有父節點時無作用）
)

// ancestry 回傳 [n, 父, 祖父, …, 根]。遇到循環時，第一個重複到的節點視為根。
func ancestry(n *Node, lookup func(ID) *Node) []*Node {
	chain := []*Node{n}
	for cur := n; cur.ParentID != ""; {
		p := lookup(cur.ParentID)
		if p == nil {
			break
		}
		for k, x := range chain {
			if x == p {
				return chain[:k+1]
			}
		}
		chain = append(chain, p)
		cur = p
	}
	return chain
}

func chainPosition(chain []*Node) (x, y float32) {
	for _, n := range chain {
		x, y = x+n.X, y+n.Y
	}
	return
}

// NodePosition 回傳節點左上角的絕對圖座標（沿 ParentID 累加）。根節點就是 (n.X, n.Y)。
// 每一層需線性查找一次父節點；Editor 內部另有索引。
func (g *Graph) NodePosition(n *Node) (x, y float32) {
	if n.ParentID == "" {
		return n.X, n.Y
	}
	return chainPosition(ancestry(n, g.Node))
}

// lookup 是帶索引的 Graph.Node。命中時以「該位置的節點 ID 是否相符」驗證，使用者增刪節點後不會拿到過期資料；
// 不存在的 ID 會記到下一次 View 為止，避免懸空的 ParentID 讓每次查找都重建索引。
func (e *Editor) lookup(id ID) *Node {
	nodes := e.Graph.Nodes
	if i, ok := e.idx[id]; ok && i < len(nodes) && nodes[i].ID == id {
		return nodes[i]
	}
	if e.missing[id] {
		return nil
	}
	clear(e.idx)
	for i := len(nodes) - 1; i >= 0; i-- { // 倒序：重複 ID 時與 Graph.Node 一樣取第一個
		e.idx[nodes[i].ID] = i
	}
	if i, ok := e.idx[id]; ok {
		return nodes[i]
	}
	e.missing[id] = true
	return nil
}

// abs 是 Graph.NodePosition 的索引版。
func (e *Editor) abs(n *Node) (x, y float32) {
	if n.ParentID == "" {
		return n.X, n.Y
	}
	return chainPosition(ancestry(n, e.lookup))
}

// parentOf 回傳實際生效的父節點（不存在或位在循環上時為 nil）。
func (e *Editor) parentOf(n *Node) *Node {
	if n.ParentID == "" {
		return nil
	}
	if c := ancestry(n, e.lookup); len(c) > 1 {
		return c[1]
	}
	return nil
}

// drawOrder 回傳由下到上的繪製順序：父節點一定在其子孫之前（深度優先），同層依 Graph.Nodes 順序。
// ElevateNodesOnSelect 時，含有選取節點的子樹排到同層的最上面。同時更新 e.groups。
func (e *Editor) drawOrder() []*Node {
	nodes := e.Graph.Nodes
	clear(e.groups)
	nested := false
	for _, n := range nodes {
		if n.Group {
			e.groups[n.ID] = true
		}
		nested = nested || n.ParentID != ""
	}
	if !nested && !e.ElevateNodesOnSelect {
		return nodes
	}
	var roots []*Node
	children := map[*Node][]*Node{}
	raised := map[*Node]bool{}
	for _, n := range nodes {
		if p := e.parentOf(n); p != nil {
			children[p] = append(children[p], n)
			e.groups[p.ID] = true
		} else {
			roots = append(roots, n)
		}
	}
	if e.ElevateNodesOnSelect {
		for _, id := range e.sel.Nodes {
			if n := e.lookup(id); n != nil {
				for _, a := range ancestry(n, e.lookup) {
					raised[a] = true
				}
			}
		}
	}
	res := make([]*Node, 0, len(nodes))
	var walk func([]*Node)
	walk = func(list []*Node) {
		for _, up := range []bool{false, true} {
			for _, n := range list {
				if raised[n] == up {
					res = append(res, n)
					walk(children[n])
				}
			}
		}
	}
	walk(roots)
	return res
}

// clampMove 依節點的 Extent 限制（相對）座標 (x, y)。
func (e *Editor) clampMove(n *Node, x, y float32) (float32, float32) {
	if n.Extent == ExtentParent {
		if p := e.parentOf(n); p != nil {
			w, h := e.NodeSize(n)
			pw, ph := e.NodeSize(p)
			x, y = max(min(x, pw-w), 0), max(min(y, ph-h), 0)
		}
	}
	if r := e.NodeExtent; r.W > 0 && r.H > 0 { // 比範圍大的節點對齊左上
		w, h := e.NodeSize(n)
		ax, ay := e.abs(n)
		px, py := ax-n.X, ay-n.Y // 父節點的絕對位置
		x = max(min(x, r.X+r.W-w-px), r.X-px)
		y = max(min(y, r.Y+r.H-h-py), r.Y-py)
	}
	return x, y
}

// edgeUnder 回傳畫布局部座標 (sx, sy) 上的邊（先看標籤，再看路徑）。
func (e *Editor) edgeUnder(sx, sy float32) *Edge {
	if ed := e.labelAt(sx, sy); ed != nil {
		return ed
	}
	return e.hitEdge(e.ScreenToGraph(sx, sy))
}

// groupEdgeAt：圖座標 (gx, gy) 在群組節點 n 的本體上、且壓著一條邊。此時按壓歸邊所有（群組底下的邊才點得到）。
func (e *Editor) groupEdgeAt(n *Node, gx, gy float32) bool {
	return e.groups[n.ID] && e.edgeUnder(e.GraphToScreen(gx, gy)) != nil
}

// groupBackground 是有子節點的節點底色：半透明，讓畫在節點下方的邊透出來。
func (e *Editor) groupBackground(c ui.Color) ui.Color { return c.Alpha(e.GroupOpacity) }

// SetParent 把節點改掛到 parent 底下（parent 為空 = 變成根節點），畫面上的絕對位置不變。
// 以可逆的 ChangeReparent 提交（進 History、觸發 OnChange）；
// AutoFitGroups 調整到群組時併成一筆 ChangeBatch。節點或父節點不存在、會形成循環、
// 或父節點沒有改變時回傳 false。
func (e *Editor) SetParent(id, parent ID) bool {
	n := e.Graph.Node(id)
	if n == nil || n.ParentID == parent {
		return false
	}
	var p *Node
	if parent != "" {
		if p = e.Graph.Node(parent); p == nil {
			return false
		}
		// 走訪原始的 ParentID 鏈：新父節點不可是自己或自己的子孫。
		seen := map[*Node]bool{}
		for a := p; a != nil && !seen[a]; a = e.Graph.Node(a.ParentID) {
			if a == n {
				return false
			}
			seen[a] = true
		}
	}
	var dirty []ID
	if old := e.parentOf(n); old != nil {
		dirty = append(dirty, old.ID)
	}
	c := e.reparent(n, p)
	e.Graph.Apply(c)
	if p != nil {
		dirty = append(dirty, p.ID)
	}
	e.commit(append([]Change{c}, e.fitGroups(dirty...)...))
	return true
}

// reparent 建立把 n 掛到 p（nil = 根）底下且絕對位置不變的 Change（尚未套用）。
func (e *Editor) reparent(n, p *Node) Change {
	x, y := e.Graph.NodePosition(n)
	r := Reparent{ID: n.ID, From: n.ParentID, FromPos: [2]float32{n.X, n.Y}}
	if p != nil {
		px, py := e.Graph.NodePosition(p)
		r.To, x, y = p.ID, x-px, y-py
	}
	r.ToPos = [2]float32{x, y}
	return Change{Kind: ChangeReparent, Parent: r}
}

// doomedNodes 回傳 DeleteSelection 要刪除的節點：選取的節點與其子孫。NoDelete 的節點會保留，
// 它底下的子樹也一併保留（除非子樹中的節點本身被選取）。
func (e *Editor) doomedNodes(selected []ID) map[ID]bool {
	sel := map[ID]bool{}
	for _, id := range selected {
		sel[id] = true
	}
	res := map[ID]bool{}
	if len(sel) == 0 {
		return res
	}
	for _, n := range e.Graph.Nodes {
		for _, a := range ancestry(n, e.lookup) { // 由自己往上：先遇到受保護的就留下
			if a.NoDelete {
				break
			}
			if sel[a.ID] {
				res[n.ID] = true
				break
			}
		}
	}
	return res
}
