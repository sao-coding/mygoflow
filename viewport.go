package mygoflow

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

// ---- 視口控制：FitView / 置中 / 動畫 / 平移範圍 ----

// viewAnim 是進行中的視口動畫。內插的是「畫布中心對應的圖座標」與 log(zoom)。
type viewAnim struct {
	on       bool
	from, to Viewport
	last     Viewport   // 動畫自己最後一次寫入的值；不同代表別人改過 Viewport
	size     [2]float32 // 計算 to 時的畫布大小
	start    time.Time  // 零值 = 尚未開始（第一次 build 時起算）
	dur      time.Duration
}

// ViewportTransition 是帶動畫時間的視口操作，由 Editor.Transition 建立。
type ViewportTransition struct {
	e   *Editor
	dur time.Duration
}

// Transition 回傳以 d 為動畫時間的視口操作，例如 e.Transition(300*time.Millisecond).FitView(48)。
// d <= 0 時立即套用（與直接呼叫 Editor 的同名方法相同）。
// 動畫中任何使用者平移/縮放、minimap 操作、ZoomBy、新的視口呼叫或直接改寫 Viewport 都會取消它。
func (e *Editor) Transition(d time.Duration) ViewportTransition { return ViewportTransition{e, d} }

// FitView 讓所有節點完整落在上一幀的畫布內（留 pad 螢幕 px 邊）。畫布尚未量測時不動作。
func (e *Editor) FitView(pad float32) { e.Transition(0).FitView(pad) }

// FitViewNodes 讓指定節點落在畫布內（ids 為 nil 時為全部節點）。沒有符合的節點時不動作。
func (e *Editor) FitViewNodes(ids []ID, pad float32) { e.Transition(0).FitViewNodes(ids, pad) }

// FitBounds 讓圖座標矩形 r 落在畫布內（留 pad 螢幕 px 邊）。
func (e *Editor) FitBounds(r ui.Rect, pad float32) { e.Transition(0).FitBounds(r, pad) }

// CenterOnNode 把節點移到畫布中央，縮放不變。
func (e *Editor) CenterOnNode(id ID) { e.Transition(0).CenterOnNode(id) }

// SetCenter 把圖座標 (x, y) 移到畫布中央並設定縮放（夾在 MinZoom..MaxZoom；zoom <= 0 = 維持目前縮放）。
func (e *Editor) SetCenter(x, y, zoom float32) { e.Transition(0).SetCenter(x, y, zoom) }

// FitView 同 Editor.FitView。
func (t ViewportTransition) FitView(pad float32) { t.FitViewNodes(nil, pad) }

// FitViewNodes 同 Editor.FitViewNodes。
func (t ViewportTransition) FitViewNodes(ids []ID, pad float32) {
	if x, y, w, h, ok := t.e.NodesBounds(ids); ok {
		t.FitBounds(ui.Rect{X: x, Y: y, W: w, H: h}, pad)
	}
}

// FitBounds 同 Editor.FitBounds。
func (t ViewportTransition) FitBounds(r ui.Rect, pad float32) {
	e := t.e
	if e.size[0] <= 0 {
		return
	}
	w, h := max(r.W, 1), max(r.H, 1)
	z := min(max(min((e.size[0]-2*pad)/w, (e.size[1]-2*pad)/h), e.MinZoom), e.MaxZoom)
	e.moveViewport(Viewport{PanX: (e.size[0]-w*z)/2 - r.X*z, PanY: (e.size[1]-h*z)/2 - r.Y*z, Zoom: z}, t.dur)
}

// CenterOnNode 同 Editor.CenterOnNode。
func (t ViewportTransition) CenterOnNode(id ID) {
	if x, y, w, h, ok := t.e.NodesBounds([]ID{id}); ok {
		t.SetCenter(x+w/2, y+h/2, 0)
	}
}

// SetCenter 同 Editor.SetCenter。
func (t ViewportTransition) SetCenter(x, y, zoom float32) {
	e := t.e
	if e.size[0] <= 0 {
		return
	}
	if zoom <= 0 {
		zoom = e.Viewport.Zoom
	}
	z := min(max(zoom, e.MinZoom), e.MaxZoom)
	e.moveViewport(Viewport{PanX: e.size[0]/2 - x*z, PanY: e.size[1]/2 - y*z, Zoom: z}, t.dur)
}

// moveViewport 是程式化視口變更的唯一入口：立即套用或開始動畫。
func (e *Editor) moveViewport(to Viewport, d time.Duration) {
	to = e.clampViewport(to)
	if d <= 0 {
		e.stopTransition()
		*e.Viewport = to
		e.viewChanged()
	} else {
		v := *e.Viewport
		e.anim = viewAnim{on: true, from: v, to: to, last: v, size: e.size, dur: d}
	}
	e.invalidate() // 可能在事件之外或 world 已建好之後呼叫
}

func (e *Editor) stopTransition() { e.anim.on = false }

func (e *Editor) invalidate() {
	if e.ctx != nil {
		e.ctx.Invalidate()
	}
}

// clampViewport 依 TranslateExtent 限制平移；可見範圍比限制範圍大的軸則置中。
func (e *Editor) clampViewport(v Viewport) Viewport {
	r := e.TranslateExtent
	if r.W <= 0 || r.H <= 0 || e.size[0] <= 0 || v.Zoom <= 0 {
		return v
	}
	axis := func(pan, size, lo, length float32) float32 {
		near, far := -lo*v.Zoom, size-(lo+length)*v.Zoom // 範圍起點/終點貼齊畫布邊緣時的 pan
		if far > near {                                  // 範圍比畫布小
			return (near + far) / 2
		}
		return min(max(pan, far), near)
	}
	v.PanX = axis(v.PanX, e.size[0], r.X, r.W)
	v.PanY = axis(v.PanY, e.size[1], r.Y, r.H)
	return v
}

// stepViewport 在每次 build 時推進動畫；沒有動畫時，畫布大小或 TranslateExtent 改變就重新套用限制。
func (e *Editor) stepViewport(c *ui.Context) {
	key := [6]float32{e.size[0], e.size[1], e.TranslateExtent.X, e.TranslateExtent.Y, e.TranslateExtent.W, e.TranslateExtent.H}
	changed := key != e.clampKey
	e.clampKey = key
	a := &e.anim
	if a.on && *e.Viewport != a.last {
		a.on = false // 外部直接改了 Viewport：不要搶
		return
	}
	if !a.on {
		if changed {
			if v := e.clampViewport(*e.Viewport); v != *e.Viewport {
				*e.Viewport = v
				e.viewChanged()
			}
		}
		return
	}
	now := c.Now()
	if a.start.IsZero() {
		a.start = now
	}
	t := float64(now.Sub(a.start)) / float64(a.dur)
	if t > 0 {
		var v Viewport
		if t >= 1 {
			a.on = false
			v = a.to
			if e.size != a.size { // 動畫中畫布改變大小：保持目標中心
				v.PanX += (e.size[0] - a.size[0]) / 2
				v.PanY += (e.size[1] - a.size[1]) / 2
			}
		} else {
			v = a.at(easeInOut(t), e.size)
		}
		v = e.clampViewport(v)
		*e.Viewport, a.last = v, v
		e.viewChanged()
	}
	if e.anim.on { // 回呼可能取消或另開動畫
		c.AnimationFrame()
	}
}

func easeInOut(t float64) float64 {
	if t < 0.5 {
		return 4 * t * t * t
	}
	u := 2 - 2*t
	return 1 - u*u*u/2
}

// at 回傳進度 k（0..1）的視口：中心點線性內插、縮放以對數內插。
func (a *viewAnim) at(k float64, size [2]float32) Viewport {
	z0, z1 := float64(a.from.Zoom), float64(a.to.Zoom)
	if z0 <= 0 {
		z0 = 1
	}
	z := z0 * math.Pow(z1/z0, k)
	axis := func(p0, p1, s0, s float32) float32 {
		c0 := (float64(s)/2 - float64(p0)) / z0
		c1 := (float64(s0)/2 - float64(p1)) / z1
		return float32(float64(s)/2 - (c0+(c1-c0)*k)*z)
	}
	return Viewport{
		PanX: axis(a.from.PanX, a.to.PanX, a.size[0], size[0]),
		PanY: axis(a.from.PanY, a.to.PanY, a.size[1], size[1]),
		Zoom: float32(z),
	}
}
