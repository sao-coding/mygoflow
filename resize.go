package mygoflow

import (
	"math"

	"github.com/egoist/mygo/ui"
)

// ---- 節點縮放（resizer） ----

// 把手大小以螢幕 px 計（任何縮放下都一樣大）。
const (
	resizeCorner = 10 // 角把手的命中邊長
	resizeEdge   = 6  // 邊緣把手的命中寬度
)

// Resize 是一次節點縮放的記錄：From、To 為 {X, Y, W, H}（W/H 為 0 = 自動）。
type Resize struct {
	ID       ID
	From, To [4]float32
}

// resizeHandle 是一個把手：hx/hy 表示它移動哪一側（-1 左/上、1 右/下、0 不動該軸）。
type resizeHandle struct {
	hx, hy int
	cursor ui.Cursor
}

// 邊緣在前、角在後（後畫的在上面）。
var resizeHandles = [8]resizeHandle{
	{-1, 0, ui.CursorResizeEW}, {1, 0, ui.CursorResizeEW}, {0, -1, ui.CursorResizeNS}, {0, 1, ui.CursorResizeNS},
	{-1, -1, ui.CursorResizeNWSE}, {1, 1, ui.CursorResizeNWSE}, {1, -1, ui.CursorResizeNESW}, {-1, 1, ui.CursorResizeNESW},
}

type resizeState struct {
	on         bool
	id         ID
	hx, hy     int
	gx, gy     float32    // 按下時的游標（圖座標）
	raw        [4]float32 // 原本的 X, Y, W, H（W/H 可能為 0）
	w, h       float32    // 原本的有效尺寸
	kids       []kidPos   // 直接子節點的原位置
	last, lost [2]float32 // 上一次回報的有效尺寸 / 位置
}

type kidPos struct {
	n    *Node
	x, y float32
	w, h float32
}

func (e *Editor) resizable(n *Node) bool { return !e.ReadOnly && (n.Resizable || e.NodesResizable) }

// handleRect 回傳把手在節點局部座標（圖單位）的矩形。
func (e *Editor) handleRect(n *Node, k resizeHandle) ui.Rect {
	z := max(e.Viewport.Zoom, 1e-3)
	w, h := e.NodeSize(n)
	c, t := resizeCorner/z, resizeEdge/z
	span := func(dir int, size float32) (pos, length float32) {
		switch dir {
		case -1:
			return -c / 2, c
		case 1:
			return size - c/2, c
		}
		return c / 2, max(size-c, 0)
	}
	x, wd := span(k.hx, w)
	y, ht := span(k.hy, h)
	switch {
	case k.hy == 0: // 左右邊緣
		x, wd = x+(c-t)/2, t
	case k.hx == 0: // 上下邊緣
		y, ht = y+(c-t)/2, t
	}
	return ui.Rect{X: x, Y: y, W: wd, H: ht}
}

// onResizeHandle 回報節點局部座標 (lx, ly) 是否落在縮放把手上（這種按下不改變選取）。
func (e *Editor) onResizeHandle(n *Node, lx, ly float32) bool {
	if !e.resizable(n) || !e.sel.HasNode(n.ID) {
		return false
	}
	for _, k := range resizeHandles {
		if e.handleRect(n, k).Contains(lx, ly) {
			return true
		}
	}
	return false
}

// resizers 建立選取節點的把手；須在埠之前呼叫，讓重疊處由埠取得按下。
func (e *Editor) resizers(c *ui.Context, n *Node, st nodeStyle) {
	if !e.resizable(n) || !e.sel.HasNode(n.ID) {
		return
	}
	z := max(e.Viewport.Zoom, 1e-3)
	for i, k := range resizeHandles {
		r := e.handleRect(n, k)
		el := ui.Box(c).Key([...]string{"rz-l", "rz-r", "rz-t", "rz-b", "rz-tl", "rz-br", "rz-tr", "rz-bl"}[i]).
			Absolute().Left(r.X).Top(r.Y).Size(r.W, r.H).Cursor(k.cursor)
		if k.hx != 0 && k.hy != 0 { // 只有角畫出小方塊；邊緣用選取外框即可
			el.Draw(func(p *ui.Painter, b ui.Rect) {
				d := b.W * 0.1
				sq := ui.Rect{X: b.X + d, Y: b.Y + d, W: b.W - 2*d, H: b.H - 2*d}
				p.Fill(sq, st.bg, 1.5/z)
				p.Stroke(sq, st.selected, 1.5/z, 1.5/z)
			})
		}
		el.HandleInput(func(ev ui.InputEvent) bool {
			o := e.pos[n.ID]
			gx, gy := o[0]+r.X+ev.X, o[1]+r.Y+ev.Y
			switch ev.Kind {
			case ui.InputPointerDown:
				if ev.Button != 0 {
					return false
				}
				e.beginResize(n, k, gx, gy)
				return true
			case ui.InputPointerMove:
				e.moveResize(gx, gy)
				return true
			case ui.InputPointerUp:
				if !ev.Canceled {
					e.moveResize(gx, gy)
				}
				e.endResize(ev.Canceled)
				return true
			}
			return e.forward(ev, gx, gy)
		})
	}
}

func (e *Editor) beginResize(n *Node, k resizeHandle, gx, gy float32) {
	w, h := e.NodeSize(n)
	s := resizeState{on: true, id: n.ID, hx: k.hx, hy: k.hy, gx: gx, gy: gy,
		raw: [4]float32{n.X, n.Y, n.W, n.H}, w: w, h: h, last: [2]float32{w, h}, lost: [2]float32{n.X, n.Y}}
	for _, m := range e.Graph.Nodes {
		if m.ParentID == n.ID && e.parentOf(m) == n {
			kw, kh := e.NodeSize(m)
			s.kids = append(s.kids, kidPos{m, m.X, m.Y, kw, kh})
		}
	}
	e.rz = s
}

// resizeAxis 算出一軸的新起點與長度。lo/hi 為移動側不可超出的範圍；kidLo/kidHi 為必須包住的子節點範圍。
func (e *Editor) resizeAxis(dir int, d, pos, size, minSize, lo, hi, kidLo, kidHi float32) (float32, float32) {
	a, b := pos, pos+size
	snap := func(v float32) float32 {
		if s := e.SnapGrid; s > 0 {
			return float32(math.Round(float64(v/s))) * s
		}
		return v
	}
	if dir < 0 {
		a = min(max(snap(a+d), lo), kidLo)
		a = min(a, b-minSize)
	} else {
		b = max(min(snap(b+d), hi), kidHi)
		b = max(b, a+minSize)
	}
	return a, b - a
}

func (e *Editor) moveResize(gx, gy float32) {
	s := &e.rz
	if !s.on {
		return
	}
	n := e.lookup(s.id)
	if n == nil {
		s.on = false
		return
	}
	inf := float32(math.Inf(1))
	lox, loy, hix, hiy := -inf, -inf, inf, inf
	if p := e.parentOf(n); p != nil && n.Extent == ExtentParent {
		pw, ph := e.NodeSize(p)
		lox, loy, hix, hiy = 0, 0, pw, ph
	}
	if r := e.NodeExtent; r.W > 0 && r.H > 0 {
		ax, ay := e.abs(n)
		px, py := ax-n.X, ay-n.Y // 父節點的絕對位置
		lox, loy = max(lox, r.X-px), max(loy, r.Y-py)
		hix, hiy = min(hix, r.X+r.W-px), min(hiy, r.Y+r.H-py)
	}
	// ExtentParent 的子節點（原本就在裡面的）不可被縮到外面。
	klx, kly, khx, khy := inf, inf, -inf, -inf
	for _, k := range s.kids {
		if k.n.Extent != ExtentParent || k.x < 0 || k.y < 0 || k.x+k.w > s.w || k.y+k.h > s.h {
			continue
		}
		klx, kly = min(klx, s.raw[0]+k.x), min(kly, s.raw[1]+k.y)
		khx, khy = max(khx, s.raw[0]+k.x+k.w), max(khy, s.raw[1]+k.y+k.h)
	}
	pick := func(v, d float32) float32 {
		if v > 0 {
			return v
		}
		return d
	}
	x, y, w, h := s.raw[0], s.raw[1], s.raw[2], s.raw[3]
	ew, eh := s.w, s.h
	// 沒有移動（或被夾回原狀）的軸維持原值，自動尺寸的 0 才不會被固定下來。
	if dx := gx - s.gx; s.hx != 0 && dx != 0 {
		if nx, nw := e.resizeAxis(s.hx, dx, s.raw[0], s.w, pick(n.MinWidth, e.ResizeMinWidth), lox, hix, klx, khx); nx != s.raw[0] || nw != s.w {
			x, w, ew = nx, nw, nw
		}
	}
	if dy := gy - s.gy; s.hy != 0 && dy != 0 {
		if ny, nh := e.resizeAxis(s.hy, dy, s.raw[1], s.h, pick(n.MinHeight, e.ResizeMinHeight), loy, hiy, kly, khy); ny != s.raw[1] || nh != s.h {
			y, h, eh = ny, nh, nh
		}
	}
	n.X, n.Y, n.W, n.H = x, y, w, h
	for _, k := range s.kids { // 父節點左/上緣移動時，子節點在畫面上保持不動
		k.n.X, k.n.Y = k.x-(x-s.raw[0]), k.y-(y-s.raw[1])
	}
	if size, pos := [2]float32{ew, eh}, [2]float32{x, y}; size != s.last || pos != s.lost {
		s.last, s.lost = size, pos
		if e.OnNodeResize != nil {
			e.OnNodeResize(n)
		}
	}
}

func (e *Editor) endResize(canceled bool) {
	s := &e.rz
	if !s.on {
		return
	}
	s.on = false
	n := e.lookup(s.id)
	if n == nil {
		return
	}
	if canceled { // 系統取消：還原
		n.X, n.Y, n.W, n.H = s.raw[0], s.raw[1], s.raw[2], s.raw[3]
		for _, k := range s.kids {
			k.n.X, k.n.Y = k.x, k.y
		}
		delete(e.meas, n.ID) // 自動尺寸重新量測
		return
	}
	to := [4]float32{n.X, n.Y, n.W, n.H}
	if to == s.raw {
		return
	}
	c := Change{Kind: ChangeResize, Resize: Resize{n.ID, s.raw, to}}
	for _, k := range s.kids {
		if k.n.X != k.x || k.n.Y != k.y {
			c.Moves = append(c.Moves, Move{k.n.ID, [2]float32{k.x, k.y}, [2]float32{k.n.X, k.n.Y}})
		}
	}
	changes := []Change{c}
	if p := e.parentOf(n); p != nil { // 只調整祖先群組：使用者手動設定的尺寸不在此覆寫
		changes = append(changes, e.fitGroups(p.ID)...)
	}
	e.commit(changes)
	if e.OnNodeResizeStop != nil {
		e.OnNodeResizeStop(n)
	}
}

// remeasure 丟棄 c 中縮放節點的量測快取：還原成自動尺寸時，舊的固定尺寸不可沿用。
func (e *Editor) remeasure(c Change) {
	switch c.Kind {
	case ChangeResize:
		delete(e.meas, c.Resize.ID)
	case ChangeBatch:
		for _, x := range c.Batch {
			e.remeasure(x)
		}
	}
}
