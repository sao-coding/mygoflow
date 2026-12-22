package mygoflow

import "github.com/egoist/mygo/ui"

// ---- 畫布上的浮層（螢幕空間）與 NodeToolbar ----

// ToolbarPosition 是 NodeToolbar 相對節點的位置。
type ToolbarPosition uint8

const (
	ToolbarTop ToolbarPosition = iota // 預設
	ToolbarBottom
	ToolbarLeft
	ToolbarRight
)

// shield 讓浮層元素擋住畫布：按下/拖曳不會平移、清除選取或傳到下面的節點與邊。
// handler 一律不接 press（不搶子 widget 的點擊）；MyGo 只把 press 交給 hit chain 中最內層的
// handler，所以畫布收不到。鍵盤照節點的做法轉給畫布快捷鍵。
func (e *Editor) shield(el ui.Element) {
	el.HandleInput(func(ev ui.InputEvent) bool {
		return ev.Kind == ui.InputKeyDown && e.handleKey(ev)
	})
	if b := el.Bounds(); b.W > 0 { // 上一幀的框，供滾輪判斷
		e.overlayRects = append(e.overlayRects, ui.Rect{X: b.X - e.origin[0], Y: b.Y - e.origin[1], W: b.W, H: b.H})
	}
}

// overOverlay 回報畫布局部座標 (x, y) 是否在浮層上。滾輪事件會沿 hit chain 傳到畫布，
// 在浮層上時畫布不接，讓浮層內的捲動容器處理。
func (e *Editor) overOverlay(x, y float32) bool {
	for _, r := range e.overlayRects {
		if x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H {
			return true
		}
	}
	return false
}

// nodeToolbarView 在唯一被選取的節點旁，以固定螢幕大小顯示 NodeToolbar。
func (e *Editor) nodeToolbarView(c *ui.Context) {
	if e.NodeToolbar == nil || len(e.sel.Nodes) != 1 || e.size[0] <= 0 {
		return
	}
	n := e.Graph.Node(e.sel.Nodes[0])
	if n == nil {
		return
	}
	x, y, w, h, _ := e.NodesBounds([]ID{n.ID})
	x, y = e.GraphToScreen(x, y)
	w, h = w*e.Viewport.Zoom, h*e.Viewport.Zoom
	// 用一個夠大的透明框做對齊，工具列大小不必先量測（沒有一幀延遲）。
	const span = 4000
	off := e.NodeToolbarOffset
	left, top := x+w/2-span/2, y+h/2-span/2
	cross, main := ui.Center, ui.Center // 水平、垂直
	switch e.NodeToolbarPosition {
	case ToolbarBottom:
		top, main = y+h+off, ui.Start
	case ToolbarLeft:
		left, cross = x-off-span, ui.End
	case ToolbarRight:
		left, cross = x+w+off, ui.Start
	default:
		top, main = y-off-span, ui.End
	}
	c.Key("node-toolbar:" + string(n.ID)) // 換節點時不沿用 widget 狀態
	ui.Column(c).Absolute().Left(left).Top(top).Width(span).Height(span).PassThrough().
		Justify(main).AlignItems(cross).Children(func() {
		bar := ui.Row(c)
		e.shield(bar)
		bar.Children(func() { e.NodeToolbar(c, n) })
	})
}
