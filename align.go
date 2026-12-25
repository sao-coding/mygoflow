package mygoflow

import (
	"math"
	"slices"

	"github.com/egoist/mygo/ui"
)

// ---- 輔助線（拖曳節點時對齊其他節點） ----

// bounds 是圖座標的外框：lo/hi 的索引 0 = X、1 = Y。
type bounds struct{ lo, hi [2]float32 }

// anchors 回傳某軸的三條對齊基準：起緣、中線、末緣。
func (b bounds) anchors(axis int) [3]float32 {
	return [3]float32{b.lo[axis], (b.lo[axis] + b.hi[axis]) / 2, b.hi[axis]}
}

func (b bounds) union(o bounds) bounds {
	for i := range 2 {
		b.lo[i], b.hi[i] = min(b.lo[i], o.lo[i]), max(b.hi[i], o.hi[i])
	}
	return b
}

// helperLine 是一條輔助線：axis 0 = 垂直線（x = pos）、1 = 水平線（y = pos），from..to 是另一軸的範圍。
type helperLine struct {
	axis          int
	pos, from, to float32
}

type helperState struct {
	targets []bounds // 本次拖曳移動可對齊的節點外框
	lines   []helperLine
}

func (e *Editor) absBounds(n *Node) bounds {
	x, y := e.abs(n)
	w, h := e.NodeSize(n)
	return bounds{[2]float32{x, y}, [2]float32{x + w, y + h}}
}

// dragBounds 回傳拖曳中節點的整體外框（絕對座標）；start = true 時以拖曳開始前的位置計算。
// 拖曳中節點的祖先不會移動，所以起始的絕對位置 = 父節點的絕對位置 + 起始的相對座標。
func (e *Editor) dragBounds(start bool) (res bounds, ok bool) {
	for id, o := range e.drag.origin {
		n := e.lookup(id)
		if n == nil {
			continue
		}
		b := e.absBounds(n)
		if start {
			for i, d := range [2]float32{o[0] - n.X, o[1] - n.Y} {
				b.lo[i], b.hi[i] = b.lo[i]+d, b.hi[i]+d
			}
		}
		if ok {
			b = res.union(b)
		}
		res, ok = b, true
	}
	return
}

// helperTargets 回傳可對齊的節點外框：排除拖曳中的節點、它們的子孫與祖先，以及視口外看不見的節點。
func (e *Editor) helperTargets() []bounds {
	skip := map[*Node]bool{}
	for id := range e.drag.origin {
		if n := e.lookup(id); n != nil {
			for _, a := range ancestry(n, e.lookup) {
				skip[a] = true
			}
		}
	}
	var res []bounds
next:
	for _, n := range e.Graph.Nodes {
		if skip[n] {
			continue
		}
		for _, a := range ancestry(n, e.lookup) {
			if _, moving := e.drag.origin[a.ID]; moving {
				continue next
			}
		}
		if b := e.absBounds(n); e.visible(b.lo[0], b.lo[1], b.hi[0], b.hi[1], 0) {
			res = append(res, b)
		}
	}
	return res
}

// snapDrag 把錨點節點的目標（相對）座標 (x, y) 依輔助線與 SnapGrid 對齊。
// x、y 直接由目前指標位置算出（不是由上一步累加），所以吸附不會累積誤差，指標移開就脫離。
// 兩軸獨立：某軸在 HelperLineDistance 內有可對齊的節點就用它，否則用 SnapGrid。
func (e *Editor) snapDrag(x, y float32) (float32, float32) {
	d := &e.drag
	raw := [2]float32{x, y}
	res := raw
	if s := e.SnapGrid; s > 0 {
		for i := range res {
			res[i] = float32(math.Round(float64(raw[i]/s))) * s
		}
	}
	e.helpers.targets, e.helpers.lines = nil, nil
	if !e.HelperLines {
		return res[0], res[1]
	}
	e.helpers.targets = e.helperTargets()
	org := d.origin[d.anchor]
	start, ok := e.dragBounds(true)
	// 指標還沒有實際移動時不吸附，避免按一下就讓節點跳動。
	if !ok || !d.moved && near32(raw[0], org[0]) && near32(raw[1], org[1]) {
		return res[0], res[1]
	}
	for axis := range 2 {
		best := e.HelperLineDistance / max(e.Viewport.Zoom, 1e-3)
		delta, hit := float32(0), false
		moving := start.anchors(axis)
		for _, t := range e.helpers.targets {
			for _, to := range t.anchors(axis) {
				for _, from := range moving {
					v := to - (from + raw[axis] - org[axis])
					if a := max(v, -v); a < best || !hit && a == best {
						best, delta, hit = a, v, true
					}
				}
			}
		}
		if hit {
			res[axis] = raw[axis] + delta
		}
	}
	return res[0], res[1]
}

// near32 回報兩個座標是否相等（容許 float32 的捨入誤差）。
func near32(a, b float32) bool {
	return math.Abs(float64(a-b)) <= max(1e-3, math.Abs(float64(a))*4e-7)
}

// updateHelperLines 依節點「實際」的位置建立輔助線（在 NodeExtent、ExtentParent 與回呼調整之後），
// 所以被夾限而沒對齊時不會畫出線。
func (e *Editor) updateHelperLines() {
	h := &e.helpers
	h.lines = h.lines[:0]
	if !e.HelperLines {
		return
	}
	box, ok := e.dragBounds(false)
	if !ok {
		return
	}
	for axis := range 2 {
		other := 1 - axis
		moving := box.anchors(axis)
		for _, t := range h.targets {
			for _, pos := range t.anchors(axis) {
				if !slices.ContainsFunc(moving[:], func(v float32) bool { return near32(v, pos) }) {
					continue
				}
				l := helperLine{axis, pos, min(box.lo[other], t.lo[other]), max(box.hi[other], t.hi[other])}
				i := slices.IndexFunc(h.lines, func(x helperLine) bool { return x.axis == axis && near32(x.pos, pos) })
				if i < 0 {
					h.lines = append(h.lines, l)
					continue
				}
				h.lines[i].from, h.lines[i].to = min(h.lines[i].from, l.from), max(h.lines[i].to, l.to)
			}
		}
	}
}

// drawHelperLines 在 world 座標畫輔助線（r 為 world 的 layout 矩形）；線寬固定 1 螢幕 px。
func (e *Editor) drawHelperLines(p *ui.Painter, r ui.Rect) {
	if !e.drag.on {
		return
	}
	col := e.Style.HelperLine
	if col == zeroColor {
		col = e.Style.Selection
	}
	w := 1 / max(e.Viewport.Zoom, 1e-3)
	for _, l := range e.helpers.lines {
		var path ui.Path
		if l.axis == 0 {
			path.MoveTo(r.X+l.pos, r.Y+l.from).LineTo(r.X+l.pos, r.Y+l.to)
		} else {
			path.MoveTo(r.X+l.from, r.Y+l.pos).LineTo(r.X+l.to, r.Y+l.pos)
		}
		p.StrokePath(&path, w, col)
	}
}

// ---- 對齊與分佈 ----

// Alignment 是 AlignSelection 的對齊方式。
type Alignment uint8

const (
	AlignLeft   Alignment = iota + 1 // 左緣對齊
	AlignCenter                      // 水平置中（X 軸中線）
	AlignRight                       // 右緣對齊
	AlignTop                         // 上緣對齊
	AlignMiddle                      // 垂直置中（Y 軸中線）
	AlignBottom                      // 下緣對齊
)

// Distribution 是 DistributeSelection 的分佈方向。
type Distribution uint8

const (
	DistributeHorizontal Distribution = iota + 1 // 沿 X 軸
	DistributeVertical                           // 沿 Y 軸
)

// arrangeable 回傳對齊/分佈要移動的節點（依 Graph.Nodes 順序）：選取中、非 NoDrag，
// 且沒有祖先也在其中（子節點跟著父節點走，不可移動兩次）。規則與群組拖曳相同。
func (e *Editor) arrangeable() []*Node {
	clear(e.missing)
	picked := map[*Node]bool{}
	for _, id := range e.sel.Nodes {
		if n := e.lookup(id); n != nil && !n.NoDrag {
			picked[n] = true
		}
	}
	var res []*Node
	for _, n := range e.Graph.Nodes {
		if picked[n] && !slices.ContainsFunc(ancestry(n, e.lookup)[1:], func(a *Node) bool { return picked[a] }) {
			res = append(res, n)
		}
	}
	return res
}

// placeAlong 把節點沿 axis 移到絕對座標 pos（套用 extent，不動另一軸），有改變時把 Move 附加到 moves。
func (e *Editor) placeAlong(moves []Move, n *Node, axis int, pos float32) []Move {
	abs := e.absBounds(n).lo
	from := [2]float32{n.X, n.Y}
	to := from
	to[axis] = pos - (abs[axis] - from[axis])
	var clamped [2]float32
	clamped[0], clamped[1] = e.clampMove(n, to[0], to[1])
	to[axis] = clamped[axis]
	if near32(from[axis], to[axis]) {
		return moves
	}
	return append(moves, Move{n.ID, from, to})
}

func (e *Editor) commitMoves(moves []Move) bool {
	if len(moves) == 0 {
		return false
	}
	c := Change{Kind: ChangeMove, Moves: moves}
	e.Graph.Apply(c)
	e.notify(c, true)
	return true
}

// AlignSelection 依選取節點的整體外框對齊它們，提交為一筆 ChangeMove（進 History、觸發 OnChange）。
// 子節點以絕對座標計算；祖先也被選取的節點跟著祖先走；NoDrag 節點不移動、也不計入外框；
// 結果受 NodeExtent 與 ExtentParent 限制。ReadOnly、可移動的節點不足 2 個、或沒有任何節點需要移動時回傳 false。
func (e *Editor) AlignSelection(a Alignment) bool {
	if e.ReadOnly || a < AlignLeft || a > AlignBottom {
		return false
	}
	nodes := e.arrangeable()
	if len(nodes) < 2 {
		return false
	}
	box := e.absBounds(nodes[0])
	for _, n := range nodes[1:] {
		box = box.union(e.absBounds(n))
	}
	axis, k := int(a-AlignLeft)/3, int(a-AlignLeft)%3 // k：0 起緣、1 中線、2 末緣
	target := box.anchors(axis)[k]
	var moves []Move
	for _, n := range nodes {
		b := e.absBounds(n)
		moves = e.placeAlong(moves, n, axis, target-(b.anchors(axis)[k]-b.lo[axis]))
	}
	return e.commitMoves(moves)
}

// DistributeSelection 讓選取節點沿某軸以相等的「邊到邊」空隙排列：依中心排序，頭尾兩個固定，
// 中間的重新擺放（空間不足時空隙為負，即等量重疊）。提交為一筆 ChangeMove。
// 節點的挑選與限制同 AlignSelection；被 extent 夾住的節點可能使空隙不相等。
// ReadOnly、可移動的節點不足 3 個、或沒有任何節點需要移動時回傳 false。
func (e *Editor) DistributeSelection(d Distribution) bool {
	if e.ReadOnly || d < DistributeHorizontal || d > DistributeVertical {
		return false
	}
	nodes := e.arrangeable()
	if len(nodes) < 3 {
		return false
	}
	axis := int(d - DistributeHorizontal)
	slices.SortStableFunc(nodes, func(a, b *Node) int {
		x, y := e.absBounds(a).anchors(axis), e.absBounds(b).anchors(axis)
		if x[1] != y[1] {
			return cmpFloat(x[1], y[1])
		}
		return cmpFloat(x[0], y[0])
	})
	first, last := e.absBounds(nodes[0]), e.absBounds(nodes[len(nodes)-1])
	inner := nodes[1 : len(nodes)-1]
	free := last.lo[axis] - first.hi[axis]
	for _, n := range inner {
		b := e.absBounds(n)
		free -= b.hi[axis] - b.lo[axis]
	}
	gap := free / float32(len(nodes)-1)
	pos := first.hi[axis] + gap
	var moves []Move
	for _, n := range inner {
		b := e.absBounds(n)
		moves = e.placeAlong(moves, n, axis, pos)
		pos += b.hi[axis] - b.lo[axis] + gap
	}
	return e.commitMoves(moves)
}

func cmpFloat(a, b float32) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}
