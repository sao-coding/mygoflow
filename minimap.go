package mygoflow

import (
	"math"

	"github.com/egoist/mygo/ui"
)

// ---- 背景格線 ----

func (e *Editor) drawGrid(p *ui.Painter, r ui.Rect) {
	v := e.Viewport
	step := 24 * v.Zoom
	if step <= 6 {
		return
	}
	ox := float32(math.Mod(float64(v.PanX), float64(step)))
	oy := float32(math.Mod(float64(v.PanY), float64(step)))
	if ox < 0 {
		ox += step
	}
	if oy < 0 {
		oy += step
	}
	if !e.GridCache {
		e.paintGrid(p, r.X, r.Y, r.W, r.H, ox, oy, step)
		return
	}
	// 快取：把「一個視窗大小 + 一格」的格線/點陣畫進 Canvas（只在 zoom、大小或樣式改變時重畫），
	// 之後每幀只畫一張圖，位移 = pan 對格距的餘數。
	cw, ch := int(r.W+step)+1, int(r.H+step)+1
	g := &e.grid
	if g.cv == nil {
		g.cv = ui.NewCanvas(cw, ch)
	}
	if g.zoom != v.Zoom || g.size != [2]int{cw, ch} || g.dots != e.GridDots {
		if g.size != [2]int{cw, ch} {
			g.cv = ui.NewCanvas(cw, ch)
		}
		g.zoom, g.size, g.dots = v.Zoom, [2]int{cw, ch}, e.GridDots
		g.cv.Draw(p, func(cp *ui.Painter) { e.paintGrid(cp, 0, 0, float32(cw), float32(ch), 0, 0, step) })
	}
	p.Image(g.cv.Bitmap(), ui.Rect{X: r.X + ox - step, Y: r.Y + oy - step, W: float32(cw), H: float32(ch)}, ui.FillBox)
}

// paintGrid 在 (bx,by) 起、w×h 的區域內，從偏移 (ox,oy) 起每 step 畫一條格線或一個圓點。
func (e *Editor) paintGrid(p *ui.Painter, bx, by, w, h, ox, oy, step float32) {
	col := e.Style.Grid
	if e.GridDots {
		for x := ox; x < w; x += step {
			for y := oy; y < h; y += step {
				p.Fill(ui.Rect{X: bx + x - 1, Y: by + y - 1, W: 2, H: 2}, col, 1)
			}
		}
		return
	}
	for x := ox; x < w; x += step {
		p.Line(bx+x, by, bx+x, by+h, 1, col)
	}
	for y := oy; y < h; y += step {
		p.Line(bx, by+y, bx+w, by+y, 1, col)
	}
}

// ---- Minimap ----

// minimapMargin 是 minimap 與畫布右下角的距離（螢幕 px）。
const minimapMargin = 12

type mmap struct{ s, ox, oy float32 } // 圖座標 → minimap 局部座標：x = gx*s + ox

// minimapMap 計算「節點外框」如何縮放進 minimap（留 8px 邊）。世界只由節點決定，不含視口：
// 平移/縮放視口不會改變縮放比例（只有節點增減、移動、尺寸改變才會），所以節點矩形在 pan 時保持不動，
// 節點層快取也不會因 pan 失效。
func (e *Editor) minimapMap() (mmap, bool) {
	if e.size[0] <= 0 {
		return mmap{}, false
	}
	x0, y0, x1, y1 := e.graphBounds()
	if len(e.Graph.Nodes) == 0 {
		x0, y0, x1, y1 = 0, 0, 1, 1
	}
	const pad = 8
	w, h := e.MinimapSize[0], e.MinimapSize[1]
	bw, bh := max(x1-x0, 1), max(y1-y0, 1)
	s := min((w-2*pad)/bw, (h-2*pad)/bh)
	return mmap{s, (w-bw*s)/2 - x0*s, (h-bh*s)/2 - y0*s}, true
}

func (e *Editor) minimapView(c *ui.Context) {
	w, h := e.MinimapSize[0], e.MinimapSize[1]
	mm := ui.Box(c).Absolute().Right(minimapMargin).Bottom(minimapMargin).Size(w, h).Radius(6).Clip().Background(e.Style.MinimapBackground)
	mm.Draw(e.drawMinimap)
	mm.HandleInput(e.minimapInput)
}

// minimapKey 是節點層的內容雜湊：節點位置/尺寸/數量、minimap 映射改變才重畫快取。
func (e *Editor) minimapKey(m mmap) uint64 {
	h := uint64(14695981039346656037)
	mix := func(f float32) {
		h ^= uint64(math.Float32bits(f))
		h *= 1099511628211
	}
	mix(m.s)
	mix(m.ox)
	mix(m.oy)
	for _, n := range e.drawOrder() {
		w, hh := e.NodeSize(n)
		x, y := e.abs(n)
		mix(x)
		mix(y)
		if e.groups[n.ID] {
			mix(1)
		}
		mix(w)
		mix(hh)
		mix(float32(n.Color.R)*65536 + float32(n.Color.G)*256 + float32(n.Color.B))
	}
	return h
}

func (e *Editor) drawMinimap(p *ui.Painter, r ui.Rect) {
	m, ok := e.minimapMap()
	if !ok {
		return
	}
	nodes := func(cp *ui.Painter, ox, oy float32) {
		for _, n := range e.drawOrder() {
			w, h := e.NodeSize(n)
			x, y := e.abs(n)
			nc := e.Style.MinimapNode
			if n.Color != zeroColor {
				nc = n.Color
			}
			if e.groups[n.ID] {
				nc = nc.Alpha(0.4)
			}
			cp.Fill(ui.Rect{X: ox + x*m.s + m.ox, Y: oy + y*m.s + m.oy, W: max(w*m.s, 1), H: max(h*m.s, 1)}, nc, 1.5)
		}
	}
	if e.MinimapCache {
		cw, ch := int(e.MinimapSize[0])+1, int(e.MinimapSize[1])+1
		g := &e.mm
		if g.cv == nil || g.size != [2]int{cw, ch} {
			g.cv, g.size, g.key = ui.NewCanvas(cw, ch), [2]int{cw, ch}, 0
		}
		if k := e.minimapKey(m); k != g.key || g.key == 0 {
			g.key = k
			g.cv.Draw(p, func(cp *ui.Painter) { nodes(cp, 0, 0) })
		}
		p.Image(g.cv.Bitmap(), ui.Rect{X: r.X, Y: r.Y, W: float32(cw), H: float32(ch)}, ui.FillBox)
	} else {
		nodes(p, r.X, r.Y)
	}
	v := e.Viewport
	vx0, vy0 := -v.PanX/v.Zoom, -v.PanY/v.Zoom
	vw, vh := e.size[0]/v.Zoom, e.size[1]/v.Zoom
	// 視口框以 minimap 局部座標表示。Draw callback 不會被元素的 Clip 裁切（實測：框會畫出 minimap 之外），
	// 所以明確用 Painter.Clip 把視口框與指示點限制在 minimap 範圍內。
	vr := ui.Rect{X: vx0*m.s + m.ox, Y: vy0*m.s + m.oy, W: vw * m.s, H: vh * m.s}
	mw, mh := e.MinimapSize[0], e.MinimapSize[1]
	p.Clip(ui.Rect{X: r.X, Y: r.Y, W: mw, H: mh}, 6, func() {
		vrw := ui.Rect{X: r.X + vr.X, Y: r.Y + vr.Y, W: vr.W, H: vr.H}
		p.Fill(vrw, ui.RGBA(e.Style.MinimapView.R, e.Style.MinimapView.G, e.Style.MinimapView.B, 0.07), 2)
		p.Stroke(vrw, e.Style.MinimapView, 2, 1.25)
		// 視口完全在 minimap 範圍外：在邊緣畫一個「夾住」的圓點，指出視口的方向。
		if vr.X+vr.W < 0 || vr.X > mw || vr.Y+vr.H < 0 || vr.Y > mh {
			const rad = 4
			cx := min(max(vr.X+vr.W/2, rad+2), mw-rad-2)
			cy := min(max(vr.Y+vr.H/2, rad+2), mh-rad-2)
			p.Fill(ui.Rect{X: r.X + cx - rad, Y: r.Y + cy - rad, W: 2 * rad, H: 2 * rad}, e.Style.MinimapView, rad)
		}
	})
	if e.Style.MinimapBorder != zeroColor {
		p.Stroke(ui.Rect{X: r.X, Y: r.Y, W: mw, H: mh}, e.Style.MinimapBorder, 6, 1)
	}
}

// minimapInput：在 minimap 上按下/拖曳，把視口中心移到該點。
func (e *Editor) minimapInput(ev ui.InputEvent) bool {
	switch ev.Kind {
	case ui.InputPointerDown, ui.InputPointerMove:
		if ev.Kind == ui.InputPointerDown && ev.Button != 0 {
			return false
		}
		if ev.Kind == ui.InputPointerMove && ev.Button != 0 {
			return false // 只在按住主鍵拖曳時（捕獲後的 move）
		}
		m, ok := e.minimapMap()
		if !ok || m.s <= 0 {
			return true
		}
		gx, gy := (ev.X-m.ox)/m.s, (ev.Y-m.oy)/m.s
		v := e.Viewport
		v.PanX = e.size[0]/2 - gx*v.Zoom
		v.PanY = e.size[1]/2 - gy*v.Zoom
		e.viewChanged()
		return true
	case ui.InputPointerUp:
		return true
	}
	return false
}
