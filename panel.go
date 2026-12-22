package mygoflow

import "github.com/egoist/mygo/ui"

// ---- Panel 與內建 Controls ----

// PanelPosition 是浮層在畫布上的位置。
type PanelPosition uint8

const (
	PanelTopLeft PanelPosition = iota
	PanelTopCenter
	PanelTopRight
	PanelBottomLeft
	PanelBottomCenter
	PanelBottomRight
	PanelLeftCenter
	PanelRightCenter
)

const panelMargin = 12 // 與畫布邊緣的距離（同 minimap）

func (p PanelPosition) align() (horizontal, vertical ui.Align) {
	switch p {
	case PanelTopCenter:
		return ui.Center, ui.Start
	case PanelTopRight:
		return ui.End, ui.Start
	case PanelBottomLeft:
		return ui.Start, ui.End
	case PanelBottomCenter:
		return ui.Center, ui.End
	case PanelBottomRight:
		return ui.End, ui.End
	case PanelLeftCenter:
		return ui.Start, ui.Center
	case PanelRightCenter:
		return ui.End, ui.Center
	}
	return ui.Start, ui.Start
}

// Panel 在畫布的指定位置建立浮層（螢幕空間、蓋在節點與邊之上），fn 建立其中的 widget。
// 只能在 Editor.Overlay 裡呼叫。回傳的元素可再設定外觀（背景、內距…）。
// 在面板上按下、拖曳或捲動不會傳到畫布；面板以外的畫布照常可操作。
// 同一位置的多個面板會重疊。
func (e *Editor) Panel(c *ui.Context, pos PanelPosition, fn func()) ui.Element {
	h, v := pos.align()
	bottom := float32(panelMargin)
	if pos == PanelBottomRight && e.Minimap {
		bottom += e.MinimapSize[1] + panelMargin // 讓開 minimap
	}
	var panel ui.Element
	// 透明的全畫布框只負責對齊，不擋輸入。
	frame := ui.Column(c).Absolute().Left(0).Top(0).Right(0).Bottom(0).PassThrough()
	noMenuBeneath(frame)
	frame.
		Padding(panelMargin, panelMargin, bottom, panelMargin).Justify(v).AlignItems(h).Children(func() {
		panel = ui.Column(c)
		e.shield(panel)
		panel.Children(fn)
	})
	return panel
}

type controlIcon uint8

const (
	iconZoomIn controlIcon = iota
	iconZoomOut
	iconFitView
	iconLock
	iconUnlock
)

// controlsView 建立內建的控制列：放大、縮小、FitView、鎖定。
func (e *Editor) controlsView(c *ui.Context) {
	st := e.Style
	c.Key("mygoflow-controls")
	e.Panel(c, e.ControlsPosition, func() {
		var bar ui.Element
		if e.ControlsHorizontal {
			bar = ui.Row(c)
		} else {
			bar = ui.Column(c)
		}
		bar.KeepFocus() // 點控制列不搶焦點，Delete / Undo 仍有效
		bar.Padding(3).Gap(2).Radius(6).Background(st.NodeBackground).Border(1, st.NodeBorder).Children(func() {
			z := e.Viewport.Zoom
			if !e.ControlsHideZoom {
				if e.controlButton(c, "Zoom in", iconZoomIn, z >= e.MaxZoom, st.HeaderText) {
					e.ZoomBy(1.2)
				}
				if e.controlButton(c, "Zoom out", iconZoomOut, z <= e.MinZoom, st.HeaderText) {
					e.ZoomBy(1 / 1.2)
				}
			}
			if !e.ControlsHideFitView && e.controlButton(c, "Fit view", iconFitView, false, st.HeaderText) {
				e.FitView(e.ControlsFitPadding)
			}
			if !e.ControlsHideLock {
				label, icon, col := "Lock", iconUnlock, st.HeaderText
				if e.ReadOnly {
					label, icon, col = "Unlock", iconLock, st.EdgeSelected
				}
				c.Key("lock") // 標籤改變時仍是同一顆按鈕（保留焦點）
				if e.controlButton(c, label, icon, false, col) {
					e.ReadOnly = !e.ReadOnly
					if e.OnLockChange != nil {
						e.OnLockChange(e.ReadOnly)
					}
					c.Invalidate() // world 已經建好，下一幀才反映
				}
			}
		})
	})
}

func (e *Editor) controlButton(c *ui.Context, label string, icon controlIcon, disabled bool, col ui.Color) bool {
	b := ui.ButtonBase(c).Size(26, 26).Radius(4).Label(label).Tooltip(label).Disabled(disabled)
	if !disabled && b.Hovered() {
		b.Background(ui.RGBA(e.Style.Port.R, e.Style.Port.G, e.Style.Port.B, 0.22))
	}
	b.Draw(func(p *ui.Painter, r ui.Rect) { drawControlIcon(p, r, icon, col) })
	return b.Clicked()
}

// drawControlIcon 以向量路徑畫圖示（14×14，置中），不依賴字型。
func drawControlIcon(p *ui.Painter, r ui.Rect, icon controlIcon, col ui.Color) {
	x, y := r.X+(r.W-14)/2, r.Y+(r.H-14)/2
	var path ui.Path
	line := func(pts ...float32) {
		path.MoveTo(x+pts[0], y+pts[1])
		for i := 2; i+1 < len(pts); i += 2 {
			path.LineTo(x+pts[i], y+pts[i+1])
		}
	}
	switch icon {
	case iconZoomIn:
		line(2, 7, 12, 7)
		line(7, 2, 7, 12)
	case iconZoomOut:
		line(2, 7, 12, 7)
	case iconFitView: // 四個角
		line(1, 5, 1, 1, 5, 1)
		line(9, 1, 13, 1, 13, 5)
		line(13, 9, 13, 13, 9, 13)
		line(5, 13, 1, 13, 1, 9)
	case iconLock, iconUnlock:
		line(2.5, 6.5, 11.5, 6.5, 11.5, 13, 2.5, 13, 2.5, 6.5)
		path.MoveTo(x+4.5, y+6.5).LineTo(x+4.5, y+4).CubeTo(x+4.5, y+0.5, x+9.5, y+0.5, x+9.5, y+4)
		if icon == iconLock {
			path.LineTo(x+9.5, y+6.5)
		}
	}
	p.StrokePath(&path, 1.5, col)
}
