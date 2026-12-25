package mygoflow

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
)

// ---- 複製、剪下、貼上、複製一份 ----

// pasteOffset 是每次貼上／複製一份的位移（圖單位）。
const pasteOffset = 20

// Clipboard 保存 Copy、Cut 拍下的節點與邊快照，零值即可使用。它只存在於本程序的記憶體中
// （Node.Data 是 any，無法可靠序列化），不會讀寫系統剪貼簿，也不能跨程序貼上。
// 把同一個 *Clipboard 指給多個 Editor.Clipboard，就能在它們之間複製貼上。只能在 UI 執行緒使用。
type Clipboard struct {
	snap   snapshot
	pastes int // 這份內容已貼上幾次，位移隨之遞增
}

// Empty 回報是否沒有可貼上的內容。
func (cb *Clipboard) Empty() bool { return len(cb.snap.nodes) == 0 }

// Clear 清空剪貼簿。
func (cb *Clipboard) Clear() { *cb = Clipboard{} }

// snapshot 是一組節點與其間的邊的獨立副本；nodes 中父節點一定排在子節點之前。
type snapshot struct {
	nodes []clipNode
	edges []Edge
}

type clipNode struct {
	node   Node       // X、Y 仍是相對於原父節點的座標
	parent int        // 父節點在 snapshot.nodes 中的位置；-1 = 父節點不在快照中
	owner  *Node      // parent < 0 時的原父節點（貼上時它還在圖中就掛回去）
	x, y   float32    // 複製當下的絕對座標
	meas   [2]float32 // 量測尺寸，讓新節點第一幀就有正確大小
}

// cloneNode 回傳不與 n 共用任何 slice、pointer 的副本；Data 交給 CloneData。
func (e *Editor) cloneNode(n *Node) Node {
	m := *n
	m.Inputs, m.Outputs = slices.Clone(n.Inputs), slices.Clone(n.Outputs)
	if n.Style != nil {
		s := *n.Style
		m.Style = &s
	}
	if n.Data != nil && e.CloneData != nil {
		m.Data = e.CloneData(n.Data)
	}
	return m
}

// selectedSubtrees 回傳選取的節點與它們的子孫。
func (e *Editor) selectedSubtrees() map[ID]bool {
	clear(e.missing) // 使用者可能在上一幀之後加了節點
	res := map[ID]bool{}
	for _, n := range e.Graph.Nodes {
		for _, a := range ancestry(n, e.lookup) {
			if e.sel.HasNode(a.ID) {
				res[n.ID] = true
				break
			}
		}
	}
	return res
}

// snapshot 拍下 want 中的節點，以及兩端都在其中的邊。
func (e *Editor) snapshot(want map[ID]bool) snapshot {
	var s snapshot
	at := map[*Node]int{}
	var add func(*Node) int
	add = func(n *Node) int {
		if i, ok := at[n]; ok {
			return i
		}
		c := clipNode{parent: -1, meas: e.meas[n.ID]}
		if p := e.parentOf(n); p != nil {
			if want[p.ID] {
				c.parent = add(p)
			} else {
				c.owner = p
			}
		}
		c.node = e.cloneNode(n)
		c.x, c.y = e.abs(n)
		at[n] = len(s.nodes)
		s.nodes = append(s.nodes, c)
		return at[n]
	}
	for _, n := range e.Graph.Nodes {
		if want[n.ID] {
			add(n)
		}
	}
	for _, ed := range e.Graph.Edges {
		if want[ed.From.Node] && want[ed.To.Node] {
			s.edges = append(s.edges, *ed)
		}
	}
	return s
}

func (e *Editor) clipboard() *Clipboard {
	if e.Clipboard == nil {
		e.Clipboard = &Clipboard{}
	}
	return e.Clipboard
}

// Copy 把選取的節點（含它們的子孫）與這些節點之間的邊拍成快照放進剪貼簿，之後修改或刪除原件
// 不影響快照。沒有選取節點時回傳 false，剪貼簿維持原狀。ReadOnly 時仍可使用。
func (e *Editor) Copy() bool {
	want := e.selectedSubtrees()
	if len(want) == 0 {
		return false
	}
	*e.clipboard() = Clipboard{snap: e.snapshot(want)}
	return true
}

// Cut 把 DeleteSelection 會刪除的節點放進剪貼簿，再呼叫 DeleteSelection（一筆 undo）。
// NoDelete 的節點留在原處，也不進剪貼簿。沒有可刪除的節點（含只選了邊）或 ReadOnly 時不做任何事，回傳 false。
func (e *Editor) Cut() bool {
	if e.ReadOnly {
		return false
	}
	clear(e.missing)
	doomed := e.doomedNodes(e.sel.Nodes)
	if len(doomed) == 0 {
		return false
	}
	*e.clipboard() = Clipboard{snap: e.snapshot(doomed)}
	return e.DeleteSelection()
}

// Paste 把剪貼簿內容加進圖中並選取它，一次提交為一筆 Change（只呼叫 OnChange 與 OnSelectionChange）。
// 節點與邊都配新的 ID；每貼一次多位移一格。剪貼簿為空或 ReadOnly 時回傳 false。
//
// 父節點一起被複製的，掛到新的父節點下；否則原父節點若還在這張圖中就掛回它底下，不在就變成根節點，
// 放在複製當下的絕對位置（加上位移）。
func (e *Editor) Paste() bool {
	cb := e.Clipboard
	if e.ReadOnly || cb == nil || cb.Empty() {
		return false
	}
	cb.pastes++
	e.insert(cb.snap, float32(cb.pastes)*e.pasteStep())
	return true
}

// Duplicate 在原處旁複製一份選取的節點（含子孫）與其間的邊並選取副本，規則同 Paste，
// 但不動剪貼簿。沒有選取節點或 ReadOnly 時回傳 false。
func (e *Editor) Duplicate() bool {
	if e.ReadOnly {
		return false
	}
	want := e.selectedSubtrees()
	if len(want) == 0 {
		return false
	}
	e.insert(e.snapshot(want), e.pasteStep())
	return true
}

// pasteStep 是一格位移；開啟 SnapGrid 時進位到格點的整數倍，對齊過的節點貼上後仍對齊。
func (e *Editor) pasteStep() float32 {
	if s := e.SnapGrid; s > 0 {
		return float32(math.Ceil(float64(pasteOffset/s))) * s
	}
	return pasteOffset
}

// insert 把快照以新 ID、位移 d 加進圖中。呼叫端保證 s 不為空。
func (e *Editor) insert(s snapshot, d float32) {
	g := e.Graph
	// 懸空的 ParentID 與邊端點也算用過，新節點才不會意外認領它們。
	used := map[ID]bool{}
	for _, n := range g.Nodes {
		used[n.ID], used[n.ParentID] = true, true
	}
	for _, ed := range g.Edges {
		used[ed.From.Node], used[ed.To.Node] = true, true
	}
	var batch []Change
	var sel Selection
	ids := map[ID]ID{} // 舊節點 ID → 新 ID
	for _, c := range s.nodes {
		n := e.cloneNode(&c.node) // 每次貼上各自一份
		n.ID = freshID(c.node.ID, used)
		ids[c.node.ID] = n.ID
		switch {
		case c.parent >= 0: // 相對座標不變，跟著新父節點走
			n.ParentID = sel.Nodes[c.parent]
		case c.owner != nil && g.Node(c.owner.ID) == c.owner:
			n.ParentID, n.X, n.Y = c.owner.ID, n.X+d, n.Y+d
		default:
			n.ParentID, n.X, n.Y = "", c.x+d, c.y+d
		}
		e.meas[n.ID] = c.meas
		ch := Change{Kind: ChangeAddNode, Node: &n, Index: len(g.Nodes)}
		g.Apply(ch)
		clear(e.missing)
		if c.parent < 0 {
			n.X, n.Y = e.clampMove(&n, n.X, n.Y) // Extent、NodeExtent
		}
		batch = append(batch, ch)
		sel.Nodes = append(sel.Nodes, n.ID)
	}
	for _, ed := range s.edges {
		ed.ID = g.NextEdgeID()
		ed.From.Node, ed.To.Node = ids[ed.From.Node], ids[ed.To.Node]
		ch := Change{Kind: ChangeAddEdge, Edge: ed, Index: len(g.Edges)}
		g.Apply(ch)
		batch = append(batch, ch)
		sel.Edges = append(sel.Edges, ed.ID)
	}
	e.setSel(sel)
	if len(batch) == 1 {
		e.notify(batch[0], true)
	} else {
		e.notify(Change{Kind: ChangeBatch, Batch: batch}, true)
	}
}

// freshID 由舊 ID 衍生未用過的 ID："a" → "a-2"、"a-2" → "a-3"。
func freshID(old ID, used map[ID]bool) ID {
	base := string(old)
	if i := strings.LastIndexByte(base, '-'); i > 0 {
		if _, err := strconv.Atoi(base[i+1:]); err == nil {
			base = base[:i]
		}
	}
	for k := 2; ; k++ {
		if id := ID(fmt.Sprintf("%s-%d", base, k)); !used[id] {
			used[id] = true
			return id
		}
	}
}

// clipboardKey 處理 Ctrl/Cmd+C、X、V、D，以及 macOS「編輯」選單送來的 copy/cut/paste 命令。
// 只有畫布或節點本身有焦點時才會收到，節點內的輸入框不受影響。
func (e *Editor) clipboardKey(ev ui.InputEvent) bool {
	var action string
	switch {
	case ev.Kind == ui.InputCommand:
		action = ev.Text
	case ev.Mods != ui.Cmd:
	case ev.Key == ui.KeyC:
		action = "copy"
	case ev.Key == ui.KeyX:
		action = "cut"
	case ev.Key == ui.KeyV:
		action = "paste"
	case ev.Key == ui.KeyD:
		action = "duplicate"
	}
	switch action {
	case "copy":
		return e.Copy()
	case "cut":
		if !e.Cut() {
			return false
		}
		e.refocus = true // 有焦點的節點可能剛被剪掉；把焦點留在畫布，才能接著貼上或復原
		return true
	case "paste":
		return e.Paste()
	case "duplicate":
		return e.Duplicate()
	}
	return false
}
