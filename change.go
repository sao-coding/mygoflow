package mygoflow

// ChangeKind 是 Change 的種類。
type ChangeKind uint8

const (
	ChangeMove       ChangeKind = iota + 1 // 一或多個節點移動（拖曳結束時提交一筆）
	ChangeAddEdge                          // 新增邊（連線）
	ChangeRemoveEdge                       // 刪除邊
	ChangeAddNode                          // 新增節點（quick-add 與 undo 產生；app 自行加節點請用 Editor.ApplyChange）
	ChangeRemoveNode                       // 刪除節點（其邊以 Batch 中的 ChangeRemoveEdge 另外記錄）
	ChangeReconnect                        // 邊的端點改接到別的埠
	ChangeEditEdge                         // 邊的 Label/Arrow 改變（Edge 為新值、Old 為舊值）
	ChangeBatch                            // 多個 Change，依序套用；反向則逆序
	ChangeReparent                         // 節點改換父節點（Parent 欄位）
	ChangeResize                           // 節點縮放（Resize 欄位；Moves 為跟著調整的子節點）
)

// Move 是一個節點的位移記錄。
type Move struct {
	ID       ID
	From, To [2]float32 // {X, Y}
}

// Reparent 是一次改換父節點的記錄；FromPos、ToPos 是改換前後的（相對）座標。
type Reparent struct {
	ID             ID
	From, To       ID
	FromPos, ToPos [2]float32
}

// Change 是一筆「可逆」的圖變更記錄。使用者擁有狀態，所以 Editor 不替使用者決定怎麼存；
// 它透過 OnChange 交出 Change，使用者可據以同步外部儲存、或交給 History 做 undo/redo。
// Change 是值，內含的 Edge/Node 是快照（Node 為同一指標，因為還原時要放回同一個物件）。
type Change struct {
	Kind  ChangeKind
	Moves []Move // ChangeMove
	// ChangeAddEdge / ChangeRemoveEdge：Edge 為邊的快照，Index 為它在 Graph.Edges 的位置。
	// ChangeReconnect：Edge 為新值、Old 為舊值（同一個 ID）。
	Edge   Edge
	Old    Edge
	Node   *Node // ChangeAddNode / ChangeRemoveNode
	Index  int   // 邊或節點在切片中的位置（還原時插回原處）
	Batch  []Change
	Parent Reparent // ChangeReparent
	Resize Resize   // ChangeResize
}

// Inverse 回傳 c 的反向變更。
func (c Change) Inverse() Change {
	r := c
	switch c.Kind {
	case ChangeResize:
		r.Resize.From, r.Resize.To = c.Resize.To, c.Resize.From
		r.Moves = make([]Move, len(c.Moves))
		for i, m := range c.Moves {
			r.Moves[i] = Move{m.ID, m.To, m.From}
		}
	case ChangeMove:
		r.Moves = make([]Move, len(c.Moves))
		for i, m := range c.Moves {
			r.Moves[i] = Move{m.ID, m.To, m.From}
		}
	case ChangeAddEdge:
		r.Kind = ChangeRemoveEdge
	case ChangeRemoveEdge:
		r.Kind = ChangeAddEdge
	case ChangeAddNode:
		r.Kind = ChangeRemoveNode
	case ChangeRemoveNode:
		r.Kind = ChangeAddNode
	case ChangeReconnect, ChangeEditEdge:
		r.Edge, r.Old = c.Old, c.Edge
	case ChangeReparent:
		p := c.Parent
		r.Parent = Reparent{p.ID, p.To, p.From, p.ToPos, p.FromPos}
	case ChangeBatch:
		r.Batch = make([]Change, len(c.Batch))
		for i, x := range c.Batch {
			r.Batch[len(c.Batch)-1-i] = x.Inverse()
		}
	}
	return r
}

// Apply 把變更套用到 g（純資料操作，不通知、不處理選取）。
// 一般請用 Editor.ApplyChange，它會一併處理選取與回呼。
func (g *Graph) Apply(c Change) {
	switch c.Kind {
	case ChangeResize:
		if n := g.Node(c.Resize.ID); n != nil {
			t := c.Resize.To
			n.X, n.Y, n.W, n.H = t[0], t[1], t[2], t[3]
		}
		for _, m := range c.Moves {
			if n := g.Node(m.ID); n != nil {
				n.X, n.Y = m.To[0], m.To[1]
			}
		}
	case ChangeMove:
		for _, m := range c.Moves {
			if n := g.Node(m.ID); n != nil {
				n.X, n.Y = m.To[0], m.To[1]
			}
		}
	case ChangeAddEdge:
		e := c.Edge
		i := min(max(c.Index, 0), len(g.Edges))
		g.Edges = append(g.Edges, nil)
		copy(g.Edges[i+1:], g.Edges[i:])
		g.Edges[i] = &e
	case ChangeRemoveEdge:
		for i, e := range g.Edges {
			if e.ID == c.Edge.ID {
				g.Edges = append(g.Edges[:i:i], g.Edges[i+1:]...)
				break
			}
		}
	case ChangeAddNode:
		i := min(max(c.Index, 0), len(g.Nodes))
		g.Nodes = append(g.Nodes, nil)
		copy(g.Nodes[i+1:], g.Nodes[i:])
		g.Nodes[i] = c.Node
	case ChangeRemoveNode:
		for i, n := range g.Nodes {
			if n.ID == c.Node.ID {
				g.Nodes = append(g.Nodes[:i:i], g.Nodes[i+1:]...)
				break
			}
		}
	case ChangeReconnect:
		if e := g.Edge(c.Edge.ID); e != nil {
			e.From, e.To = c.Edge.From, c.Edge.To
		}
	case ChangeEditEdge:
		if e := g.Edge(c.Edge.ID); e != nil {
			n := c.Edge
			n.ID, n.From, n.To = e.ID, e.From, e.To // 只改外觀欄位，不動身分與端點
			*e = n
		}
	case ChangeReparent:
		if n := g.Node(c.Parent.ID); n != nil {
			n.ParentID, n.X, n.Y = c.Parent.To, c.Parent.ToPos[0], c.Parent.ToPos[1]
		}
	case ChangeBatch:
		for _, x := range c.Batch {
			g.Apply(x)
		}
	}
}

// History 是選用的 undo/redo 堆疊。設到 Editor.History 後，Editor 會自動記錄使用者操作產生的
// Change，並處理 Ctrl+Z（macOS 為 Cmd+Z）、Ctrl+Y、Ctrl+Shift+Z。
type History struct {
	Limit      int // 最多保留幾筆，0 = 不限
	undo, redo []Change
}

// Push 記錄一筆新變更（清空 redo）。
func (h *History) Push(c Change) {
	h.undo = append(h.undo, c)
	if h.Limit > 0 && len(h.undo) > h.Limit {
		h.undo = h.undo[len(h.undo)-h.Limit:]
	}
	h.redo = nil
}

func (h *History) CanUndo() bool { return len(h.undo) > 0 }
func (h *History) CanRedo() bool { return len(h.redo) > 0 }

// Clear 清空歷史。
func (h *History) Clear() { h.undo, h.redo = nil, nil }
