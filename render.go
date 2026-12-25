package mygoflow

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

// ---- 埠的邊與位置 ----

type sideKey struct {
	edge ID
	end  uint8 // 0 = From 端，1 = To 端
}

type useKey struct {
	node ID
	out  bool
	port string
	side PortSide
}

func portList(n *Node, out bool) []Port {
	if out {
		return n.Outputs
	}
	return n.Inputs
}

// portSide 回傳埠的設定邊：SideAuto → 輸入左、輸出右；SideBoth 原樣回傳（要依邊決定）。
func portSide(p Port, out bool) PortSide {
	if p.Side != SideAuto {
		return p.Side
	}
	if out {
		return SideRight
	}
	return SideLeft
}

// headerH 是標題列佔用的高度（HeaderNone = 0）。列式埠與預設埠位置都從它之後開始。
func (e *Editor) headerH(n *Node) float32 {
	if e.styleOf(n).header == HeaderNone {
		return 0
	}
	return e.HeaderHeight
}

// portPosSide 回傳埠在指定邊的位置。
func (e *Editor) portPosSide(n *Node, out bool, i int, side PortSide) (float32, float32) {
	w, h := e.NodeSize(n)
	ports := portList(n, out)
	nx, ny := e.abs(n)
	x := nx
	if verticalSide(side) {
		dx := ports[i].X
		if dx <= 0 {
			k, cnt := edgeSlot(n, out, i, side)
			dx = w * float32(k+1) / float32(cnt+1)
		}
		if side == SideTop {
			return x + dx, ny
		}
		return x + dx, ny + h
	}
	if side == SideRight {
		x = nx + w
	}
	if ports[i].Y > 0 { // 固定在內容中的某個位置（例如資料表的某一欄）
		return x, ny + ports[i].Y
	}
	hh := e.headerH(n)
	k, cnt := sideSlot(ports, i)
	if hasPortLabels(n) { // 列式：不依賴量測高度，位置由 layout 規則直接決定
		return x, ny + hh + e.PortRowHeight*(float32(k)+0.5)
	}
	return x, ny + hh + (h-hh)*float32(k+1)/float32(cnt+1)
}

// portPos 回傳埠的預設位置（SideBoth/SideAll 以右側計；有邊連著時實際位置由 edgeRoute 依邊決定）。
func (e *Editor) portPos(n *Node, out bool, i int) (float32, float32) {
	s := portSide(portList(n, out)[i], out)
	if s == SideBoth || s == SideAll {
		s = SideRight
	}
	return e.portPosSide(n, out, i, s)
}

// resolveSide 決定一條邊在某個埠上實際使用的邊。SideBoth：依「另一端節點中心」相對於本節點中心的水平位置選較近的一側；
// 兩個中心水平相差在 ±SideHysteresis 內時沿用上一次的選擇（拖曳時不會在邊界附近閃爍），沒有上一次就取右側。
// SideAll：同樣的遲滯，但四邊皆為候選（見 autoSide）。
func (e *Editor) resolveSide(key sideKey, p Port, out bool, n, m *Node) PortSide {
	s := portSide(p, out)
	if s != SideBoth && s != SideAll {
		return s
	}
	prev, had := e.sideChoice[key]
	if n == m {
		if !had {
			prev = SideRight
			if s == SideAll {
				prev = SideTop // 上緣的輸入/輸出埠一定錯開；左右緣可能重合成零長度
			}
		}
		e.sideChoice[key] = prev
		return prev
	}
	a, b := e.nodeRect(n), e.nodeRect(m)
	if s == SideAll {
		s = autoSide(a, b, prev, had, e.SideHysteresis)
		e.sideChoice[key] = s
		return s
	}
	dx := (b[0]+b[2])/2 - (a[0]+a[2])/2
	switch {
	case dx > e.SideHysteresis:
		s = SideRight
	case dx < -e.SideHysteresis:
		s = SideLeft
	case had:
		s = prev
	case dx < 0:
		s = SideLeft
	default:
		s = SideRight
	}
	e.sideChoice[key] = s
	return s
}

// route 是一條邊算出來的幾何。
type route struct {
	q                poly
	gs, ge           float32 // 兩端箭頭/記號與端點的間隙（可見埠 = 埠半徑，隱藏 = 0）
	fromSide, toSide PortSide
	fi, ti           int
	from, to         *Node
}

func (e *Editor) edgeRoute(ed *Edge) (r route, ok bool) {
	f, t := e.Graph.Node(ed.From.Node), e.Graph.Node(ed.To.Node)
	if f == nil || t == nil {
		return
	}
	i, j := portIndex(f.Outputs, ed.From.Port), portIndex(t.Inputs, ed.To.Port)
	if i < 0 || j < 0 {
		return
	}
	pf, pt := f.Outputs[i], t.Inputs[j]
	sf := e.resolveSide(sideKey{ed.ID, 0}, pf, true, f, t)
	st := e.resolveSide(sideKey{ed.ID, 1}, pt, false, t, f)
	ax, ay := e.portPosSide(f, true, i, sf)
	bx, by := e.portPosSide(t, false, j, st)
	typ := ed.Path
	if typ == EdgeDefault {
		typ = e.EdgeType
	}
	radius := ed.Radius
	if radius == 0 {
		radius = e.CornerRadius
	}
	rp := routeParams{typ: typ, ax: ax, ay: ay, bx: bx, by: by, radius: radius, zoom: e.Viewport.Zoom, ar: e.nodeRect(f), br: e.nodeRect(t)}
	rp.da, rp.day = sideVec(sf)
	rp.db, rp.dby = sideVec(st)
	q := buildRoute(rp)
	r = route{q: q, gs: e.PortRadius, ge: e.PortRadius, fromSide: sf, toSide: st, fi: i, ti: j, from: f, to: t}
	if pf.Hidden {
		r.gs = 0
	}
	if pt.Hidden {
		r.ge = 0
	}
	return r, len(q.p) >= 2
}

// edgeEnds 回傳邊兩端的位置（含 SideBoth 依邊選定的側）。
func (e *Editor) edgeEnds(ed *Edge) (ax, ay, bx, by float32, ok bool) {
	r, ok := e.edgeRoute(ed)
	if !ok {
		return
	}
	return r.q.start().x, r.q.start().y, r.q.end().x, r.q.end().y, true
}

// markUsed 重新計算所有邊使用的埠側（供 SideBoth/SideAll 埠決定要畫哪一側的圓點）。每次 build 呼叫。
func (e *Editor) markUsed() {
	clear(e.used)
	for _, ed := range e.Graph.Edges {
		if r, ok := e.edgeRoute(ed); ok {
			e.used[useKey{r.from.ID, true, ed.From.Port, r.fromSide}] = true
			e.used[useKey{r.to.ID, false, ed.To.Port, r.toSide}] = true
		}
	}
}

// portSides 回傳一個埠要畫（也可操作）的側。SideBoth/SideAll：有邊連著的側；非唯讀時所有候選側都有（才能從任一側拖曳連線）。
func (e *Editor) portSides(n *Node, out bool, i int) []PortSide {
	p := portList(n, out)[i]
	s := portSide(p, out)
	var cand []PortSide
	switch s {
	case SideBoth:
		cand = []PortSide{SideLeft, SideRight}
	case SideAll:
		cand = []PortSide{SideLeft, SideRight, SideTop, SideBottom}
	default:
		return []PortSide{s}
	}
	var res []PortSide
	for _, sd := range cand {
		if !e.ReadOnly || e.used[useKey{n.ID, out, p.ID, sd}] {
			res = append(res, sd)
		}
	}
	return res
}

// ---- 節點樣式 ----

type nodeStyle struct {
	bg, border, shadow, title, selected, hover, headerColor ui.Color
	bw, radius, selW                                        float32
	noShadow, glow                                          bool
	header                                                  HeaderMode
}

func (e *Editor) styleOf(n *Node) nodeStyle {
	s := NodeStyle{Header: HeaderPlain}.merge(&e.NodeStyle).merge(n.Style)
	st := e.Style
	pick := func(v, d ui.Color) ui.Color {
		if v != (ui.Color{}) {
			return v
		}
		return d
	}
	r := nodeStyle{
		bg: pick(s.Background, st.NodeBackground), border: pick(s.Border, st.NodeBorder), shadow: pick(s.Shadow, st.NodeShadow),
		title: pick(s.TitleColor, st.HeaderText), selected: pick(s.Selected, st.Selection), hover: s.Hover,
		bw: s.BorderWidth, radius: s.Radius, selW: s.SelectedWidth, noShadow: s.NoShadow, glow: s.SelectedGlow, header: s.Header,
	}
	r.headerColor = pick(s.HeaderColor, pick(n.Color, st.Header))
	if r.bw == 0 {
		r.bw = 1
	}
	if r.radius == 0 {
		r.radius = e.NodeRadius
	}
	if r.selW == 0 {
		r.selW = 1.5
	}
	if r.header == HeaderInherit {
		r.header = HeaderPlain
	}
	return r
}

// ---- 繪製：邊、標籤、記號 ----

type labelItem struct {
	ed  *Edge
	q   poly
	col ui.Color
}

func (e *Editor) draw(p *ui.Painter, r ui.Rect) {
	var labeled []labelItem
	clear(e.labelRects)
	if !e.DisableGrid {
		e.drawGrid(p, r)
	}
	animated := false
	// 邊與 world 元素用同一個 transform，原點同為畫布左上角。
	p.Transform(e.transform(), r.X, r.Y, func() {
		drawEdge := func(ed *Edge) {
			if e.conn.re == ed {
				return // 改接中：以預覽取代
			}
			rt, ok := e.edgeRoute(ed)
			if !ok {
				return
			}
			x0, y0, x1, y1 := rt.q.bounds()
			if !e.DisableCull && !e.visible(x0, y0, x1, y1, 20) {
				return
			}
			col := e.edgeColor(ed)
			if e.strokeEdge(p, ed, rt, col, e.sel.HasEdge(ed.ID), r) {
				animated = true
			}
			if ed.Label != "" && !e.hasEdgeContent(ed) {
				labeled = append(labeled, labelItem{ed, rt.q, col})
			}
		}
		if e.ElevateEdgesOnSelect {
			for _, ed := range e.Graph.Edges {
				if !e.sel.HasEdge(ed.ID) {
					drawEdge(ed)
				}
			}
			for _, ed := range e.Graph.Edges {
				if e.sel.HasEdge(ed.ID) {
					drawEdge(ed)
				}
			}
		} else {
			for _, ed := range e.Graph.Edges {
				drawEdge(ed)
			}
		}
		if e.conn.on {
			e.drawPreview(p, r)
		}
	})
	if animated {
		// 只有「畫面內有動畫邊」時才要求下一幀；元素在畫面外不會被繪製，也就不會要求。
		// 這是 repaint-only 的幀：不重建 view，只重新繪製（見 ui/repaint.go）。
		p.AnimationFrameRate(e.AnimationFPS)
	}
	e.drawEdgeLabels(p, r, labeled)
	if e.box.on {
		x0, x1 := min(e.box.x0, e.box.x1), max(e.box.x0, e.box.x1)
		y0, y1 := min(e.box.y0, e.box.y1), max(e.box.y0, e.box.y1)
		rr := ui.Rect{X: r.X + x0, Y: r.Y + y0, W: x1 - x0, H: y1 - y0}
		p.Fill(rr, ui.RGBA(e.Style.Selection.R, e.Style.Selection.G, e.Style.Selection.B, 0.12), 0)
		p.Stroke(rr, e.Style.Selection, 0, 1)
	}
}

// drawPreview 畫拖曳連線中的預覽（固定端埠的邊 → 游標）。
func (e *Editor) drawPreview(p *ui.Painter, r ui.Rect) {
	f := e.Graph.Node(e.conn.fixed.Node)
	if f == nil {
		return
	}
	out := e.conn.fixedOut
	i := portIndex(portList(f, out), e.conn.fixed.Port)
	if i < 0 {
		return
	}
	side := portSide(portList(f, out)[i], out)
	rc := e.nodeRect(f)
	switch side { // 預覽：依游標相對固定端節點的位置決定從哪側出
	case SideBoth:
		side = SideRight
		if e.conn.x < (rc[0]+rc[2])/2 {
			side = SideLeft
		}
	case SideAll:
		side = autoSide(rc, [4]float32{e.conn.x, e.conn.y, e.conn.x, e.conn.y}, SideAuto, false, 0)
	}
	fx, fy := e.portPosSide(f, out, i, side)
	dx, dy := sideVec(side)
	rp := routeParams{typ: e.EdgeType, radius: e.CornerRadius, zoom: e.Viewport.Zoom}
	if out { // 游標端的法向量與固定端相反
		rp.ax, rp.ay, rp.da, rp.day, rp.bx, rp.by, rp.db, rp.dby = fx, fy, dx, dy, e.conn.x, e.conn.y, -dx, -dy
		rp.ar = rc
	} else {
		rp.ax, rp.ay, rp.da, rp.day, rp.bx, rp.by, rp.db, rp.dby = e.conn.x, e.conn.y, -dx, -dy, fx, fy, dx, dy
		rp.br = rc
	}
	if rp.typ == EdgeDefault {
		rp.typ = EdgeBezier
	}
	p.StrokePath(buildRoute(rp).path(r.X, r.Y), 2, e.previewColor(f, out, i))
}

// dashPhase 回傳動畫虛線的相位偏移（螢幕 px）：圖案以 speed px/s 沿著「來源 → 目標」流動。
// Path.Dash 的 offset 是「從圖案的第幾個位置開始」，所以要隨時間「減少」圖案才會往前流。
func dashPhase(now time.Time, period, speed float32) float32 {
	if period <= 0 || speed <= 0 {
		return 0
	}
	cycle := int64(float64(period) / float64(speed) * 1e9)
	if cycle <= 0 {
		return 0
	}
	frac := float32(now.UnixNano()%cycle) / float32(cycle)
	return period - frac*period
}

// strokeEdge 畫一條邊：筆劃（可虛線、可動畫）、選取強調色、箭頭、ER 記號。回傳是否為動畫邊。
// 座標在 world 空間（已套 transform）；虛線長度以「螢幕 px」指定，這裡除以 zoom 換成 world 單位，
// 所以虛線的視覺大小不隨縮放改變（React Flow 的 stroke-dasharray 同樣是螢幕單位）。
func (e *Editor) strokeEdge(p *ui.Painter, ed *Edge, rt route, col ui.Color, selected bool, r ui.Rect) bool {
	sm, em := ed.markers()
	q, tris := rt.q.withArrows(sm == MarkerArrow, em == MarkerArrow, rt.gs, rt.ge, e.ArrowSize)
	w := e.EdgeWidth
	if selected { // 選取：不加光暈，只改成強調色並稍微加粗
		col = e.Style.EdgeSelected
		w += 0.75
	}
	sp := q.path(r.X, r.Y)
	dash := ed.Dash
	if ed.Animated && dash == ([2]float32{}) {
		dash = DashDashed
	}
	if dash != ([2]float32{}) {
		z := max(e.Viewport.Zoom, 1e-3)
		off := float32(0)
		if ed.Animated {
			off = dashPhase(p.Now(), dash[0]+dash[1], e.AnimationSpeed)
		}
		sp.Cap(ui.ButtCap).Dash(off/z, dash[0]/z, dash[1]/z) // 平頭：圓頭會讓每段多出線寬、縮短間隙
	}
	p.StrokePath(sp, w, col)
	for _, a := range tris {
		hx, hy := -a.Uy*e.ArrowSize*0.45, a.Ux*e.ArrowSize*0.45
		var path ui.Path
		path.MoveTo(r.X+a.Tx, r.Y+a.Ty).LineTo(r.X+a.Bx+hx, r.Y+a.By+hy).LineTo(r.X+a.Bx-hx, r.Y+a.By-hy).Close()
		p.FillPath(&path, col)
	}
	for _, mk := range []struct {
		kind    MarkerKind
		atStart bool
		gap     float32
	}{{sm, true, rt.gs}, {em, false, rt.ge}} {
		if m, ok := rt.q.marker(mk.kind, mk.atStart, mk.gap, e.ArrowSize); ok {
			e.drawMarker(p, m, col, w, r)
		}
	}
	return ed.Animated
}

func (e *Editor) drawMarker(p *ui.Painter, m markerShape, col ui.Color, w float32, r ui.Rect) {
	for _, l := range m.lines {
		var path ui.Path
		path.MoveTo(r.X+l[0], r.Y+l[1]).LineTo(r.X+l[2], r.Y+l[3])
		p.StrokePath(&path, w, col)
	}
	if m.r > 0 { // 空心圓：先用畫布底色蓋掉底下的邊，再畫圓框
		rc := ui.Rect{X: r.X + m.cx - m.r, Y: r.Y + m.cy - m.r, W: 2 * m.r, H: 2 * m.r}
		p.Fill(rc, e.Style.Background, m.r)
		p.Stroke(rc, col, m.r, w)
	}
}

// drawHandles 在節點上方畫「單選邊」兩端的改接把手（world 座標；r 為 world 的 layout 矩形）。
func (e *Editor) drawHandles(p *ui.Painter, r ui.Rect) {
	e.drawHelperLines(p, r)
	ed := e.singleEdge()
	if ed == nil || e.conn.re == ed {
		return
	}
	ax, ay, bx, by, ok := e.edgeEnds(ed)
	if !ok {
		return
	}
	rad := e.PortRadius + 3
	for _, pt := range [][2]float32{{ax, ay}, {bx, by}} {
		p.Stroke(ui.Rect{X: r.X + pt[0] - rad, Y: r.Y + pt[1] - rad, W: 2 * rad, H: 2 * rad}, e.Style.EdgeSelected, rad, 2)
	}
}

// drawEdgeLabels 在螢幕空間畫標籤（固定字級、背景 pill），位置 = 路徑弧長中點；並記錄 pill 供點擊命中。
func (e *Editor) drawEdgeLabels(p *ui.Painter, r ui.Rect, items []labelItem) {
	v := e.Viewport
	if len(items) == 0 || v.Zoom < e.EdgeLabelMinZoom {
		return
	}
	for _, it := range items {
		mx, my, _, _ := it.q.pointAt(it.q.length() / 2)
		sx, sy := e.GraphToScreen(mx, my)
		sp := ui.Span{Text: it.ed.Label, Size: e.EdgeLabelSize, Color: e.Style.EdgeLabel}
		w, h := p.MeasureText(0, sp)
		const padX, padY = 6, 2
		pill := ui.Rect{X: sx - w/2 - padX, Y: sy - h/2 - padY, W: w + 2*padX, H: h + 2*padY}
		win := ui.Rect{X: r.X + pill.X, Y: r.Y + pill.Y, W: pill.W, H: pill.H}
		p.Fill(win, e.Style.EdgeLabelBackground, win.H/2)
		if e.sel.HasEdge(it.ed.ID) {
			p.Stroke(win, e.Style.EdgeSelected, win.H/2, 1.5)
		} else {
			p.Stroke(win, ui.RGBA(it.col.R, it.col.G, it.col.B, 0.55), win.H/2, 1) // 與邊同色的細框
		}
		p.RichText(win.X+padX, win.Y+padY, 0, sp)
		e.labelRects[it.ed.ID] = pill
	}
}

// ---- 節點與埠 ----

// NodeRenderer 是自訂的節點卡片渲染器（對應 React Flow 的 nodeTypes）：用你自己的 ui 元素畫卡片「內部」。
// 函式庫仍負責：絕對定位與縮放、拖曳/選取/焦點/快捷鍵、卡片底色/外框/陰影/選取外框（由 NodeStyle 控制，
// 全透明即可完全自繪）、埠與邊。你只需用 Port.Side/Port.Y 宣告埠的錨點。
type NodeRenderer func(c *ui.Context, n *Node, card *Card)

// Card 是傳給 NodeRenderer 的輔助物件。
type Card struct {
	e  *Editor
	n  *Node
	st nodeStyle
}

// Selected 回報此節點是否被選取。
func (k *Card) Selected() bool { return k.e.sel.HasNode(k.n.ID) }

// Drag 把 el 設為此節點的拖曳把手（按住它拖曳整個節點；多選時群組一起移動）並回傳 el。
// 自訂卡片至少要有一個拖曳把手（通常是標題列）。
func (k *Card) Drag(el ui.Element) ui.Element {
	return el.HandleInput(func(ev ui.InputEvent) bool { return k.e.headerInput(k.n, ev) })
}

// Header 畫內建的標題列（依 NodeStyle.Header：Plain / Colored / None），並自帶拖曳把手。
func (k *Card) Header(c *ui.Context) { k.e.header(c, k.n, k.st) }

// PortRows 畫內建的「列式埠標籤」（節點有任一埠有 Label 時才有內容）。
func (k *Card) PortRows(c *ui.Context) {
	if hasPortLabels(k.n) {
		k.e.portRows(c, k.n)
	}
}

// Content 畫 Editor.Content 的內容，外包 BodyPadding/BodyGap 的容器。
func (k *Card) Content(c *ui.Context) { k.Body(c, func() { k.e.Content(c, k.n) }) }

// Body 以 BodyPadding/BodyGap 的容器包住 fn 畫出的元素；固定高度的節點會裁切超出的部分。
func (k *Card) Body(c *ui.Context, fn func()) {
	body := ui.Column(c).Padding(k.e.BodyPadding).Gap(k.e.BodyGap)
	if k.n.H > 0 {
		body = body.FillHeight().Clip()
	}
	if fn != nil {
		body.Children(fn)
	}
}

// header 畫標題列。
func (e *Editor) header(c *ui.Context, n *Node, st nodeStyle) {
	if st.header == HeaderNone {
		return
	}
	k := &Card{e, n, st}
	if st.header == HeaderColored {
		head := ui.Box(c).Height(e.HeaderHeight).FillWidth().Background(st.headerColor).Padding(6, 10).Radius(st.radius, st.radius, 0, 0)
		k.Drag(head).Children(func() { ui.Text(c, n.Title).FontSize(13).Bold().TextColor(st.title) })
		return
	}
	head := ui.Box(c).Height(e.HeaderHeight).FillWidth().Padding(6, 10)
	k.Drag(head)
	head.DrawOver(func(p *ui.Painter, r ui.Rect) { // 底部細線
		p.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - 1, W: r.W, H: 1}, ui.RGBA(st.border.R, st.border.G, st.border.B, 0.6), 0)
	})
	head.Children(func() {
		ui.Row(c).Gap(7).AlignItems(ui.Center).Children(func() {
			if n.Color != (ui.Color{}) {
				ui.Box(c).Size(8, 8).Radius(4).Background(n.Color)
			}
			ui.Text(c, n.Title).FontSize(12.5).Bold().TextColor(st.title)
		})
	})
}

// defaultCard 是內建卡片：標題列、列式埠標籤、內容。
func (e *Editor) defaultCard(c *ui.Context, n *Node, k *Card) {
	col := ui.Column(c)
	if n.W > 0 {
		col = col.FillWidth()
	}
	if n.H > 0 {
		col = col.FillHeight()
	}
	col.Children(func() {
		k.Header(c)
		k.PortRows(c)
		if e.Content != nil {
			k.Content(c)
		}
	})
}

func (e *Editor) nodeView(c *ui.Context, n *Node) {
	st := e.styleOf(n)
	nx, ny := e.abs(n)
	e.pos[n.ID] = [2]float32{nx, ny}
	sel := e.sel.HasNode(n.ID)
	bg := st.bg
	if e.groups[n.ID] { // 群組：半透明底、不畫陰影，底下的邊才看得見
		bg, st.noShadow = e.groupBackground(bg), true
	}
	box := ui.Box(c).Key(string(n.ID)).Absolute().Left(nx).Top(ny).
		Background(bg).Radius(st.radius).
		Focusable().TabStop(false).FocusRing(false) // 按到節點非 widget 處時，焦點留在節點（Delete/Undo 才收得到）
	if !st.noShadow && st.shadow != (ui.Color{}) {
		box = box.Shadow(0, 4, 14, 0, st.shadow)
	}
	if sel && st.glow { // 選用：選取的柔光外圈（預設關）
		box = box.Shadow(0, 0, 14, 2, ui.RGBA(st.selected.R, st.selected.G, st.selected.B, 0.40))
	}
	if n.W > 0 {
		box = box.Width(n.W)
	} else {
		box = box.MinWidth(e.MinNodeWidth)
	}
	if n.H > 0 {
		box = box.Height(n.H)
	}
	// 量測：LayoutBounds 是上一幀、變形前的 layout 框。尺寸改變就再要一幀，埠與邊才會對上。
	if lb := box.LayoutBounds(); lb.W > 0 {
		m := [2]float32{lb.W, lb.H}
		if old := e.meas[n.ID]; old != m {
			e.meas[n.ID] = m
			if n.W <= 0 || n.H <= 0 {
				c.Invalidate()
			}
		}
	}
	box.ObserveInput(func(ev ui.InputEvent) {
		// 只旁觀（不攔截）press 來處理選取；不碰焦點，焦點由 Focusable 的節點/widget 自然取得。
		if ev.Kind != ui.InputPointerDown || e.onPort(n, ev.X, ev.Y) || e.onResizeHandle(n, ev.X, ev.Y) {
			return // 按在埠上：留給埠的 handler（連線/改接），不改變選取（否則會清掉「選取的邊」這個改接前提）
		}
		o := e.pos[n.ID]
		e.skipped = ""
		if e.groupEdgeAt(n, o[0]+ev.X, o[1]+ev.Y) {
			e.skipped = n.ID // 交給邊；若實際按到拖曳把手，headerInput 會補做節點的選取
			return
		}
		e.pressNode(n, ev)
	})
	box.HandleInput(func(ev ui.InputEvent) bool {
		// 此 handler 位於節點內所有 widget 的 hit chain 上：press 一律回傳 false（不搶 widget）；
		// 只收鍵盤（節點有焦點時）與縮放（InputZoom 只送第一個有 handler 的元素，需轉交畫布）。
		switch ev.Kind {
		case ui.InputPointerDown:
			o := e.pos[n.ID]
			if gx, gy := o[0]+ev.X, o[1]+ev.Y; !e.onPort(n, ev.X, ev.Y) && e.groupEdgeAt(n, gx, gy) {
				ev.X, ev.Y = e.GraphToScreen(gx, gy)
				return e.handleCanvas(ev)
			}
		case ui.InputKeyDown:
			return e.handleKey(ev)
		case ui.InputZoom:
			o := e.pos[n.ID]
			return e.forward(ev, o[0]+ev.X, o[1]+ev.Y)
		}
		return false
	})
	hovered := st.hover != (ui.Color{}) && box.Hovered()
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		// 外框寬度以「螢幕 px」計：除以 zoom，任何縮放下都是同樣清楚的細線。
		z := max(e.Viewport.Zoom, 1e-3)
		switch {
		case sel:
			p.Stroke(r, st.selected, st.radius, st.selW/z)
		case hovered:
			p.Stroke(r, st.hover, st.radius, st.bw/z)
		case st.border != (ui.Color{}):
			p.Stroke(r, st.border, st.radius, st.bw/z)
		}
	})
	box.Children(func() {
		k := &Card{e, n, st}
		if render := e.NodeTypes[n.Type]; n.Type != "" && render != nil {
			render(c, n, k)
		} else {
			e.defaultCard(c, n, k)
		}
		e.resizers(c, n, st)
		for i := range n.Inputs {
			e.port(c, n, i, false, st)
		}
		for i := range n.Outputs {
			e.port(c, n, i, true, st)
		}
	})
}

// pressNode 處理節點上的按下：右鍵選單回呼、選取、點擊回呼。ev 的座標是節點局部座標。
func (e *Editor) pressNode(n *Node, ev ui.InputEvent) {
	if ev.Button == 1 {
		if e.OnNodeContextMenu != nil {
			o := e.pos[n.ID]
			e.OnNodeContextMenu(n, o[0]+ev.X, o[1]+ev.Y)
		}
		return
	}
	if ev.Button != 0 {
		return
	}
	switch {
	case n.NoSelect: // 不改變目前的選取
	case ev.Mods&(ui.Shift|ui.Ctrl) != 0:
		e.ToggleNode(n.ID)
	case !e.sel.HasNode(n.ID):
		e.SelectNode(n.ID)
	}
	if ev.Clicks >= 2 {
		if e.OnNodeDoubleClick != nil {
			e.OnNodeDoubleClick(n)
		}
	} else if e.OnNodeClick != nil {
		e.OnNodeClick(n)
	}
}

func (e *Editor) port(c *ui.Context, n *Node, i int, out bool, st nodeStyle) {
	if portList(n, out)[i].Hidden {
		return
	}
	for _, side := range e.portSides(n, out, i) {
		e.portDot(c, n, i, out, side, st)
	}
}

func (e *Editor) portDot(c *ui.Context, n *Node, i int, out bool, side PortSide, st nodeStyle) {
	r := e.PortRadius
	px, py := e.portPosSide(n, out, i, side)
	nx, ny := e.abs(n)
	ox, oy := px-nx-r, py-ny-r // 埠元素左上角相對節點
	pe := ui.Box(c).Absolute().Left(ox).Top(oy).Size(2*r, 2*r).Radius(r).Background(e.portColor(n, out, i)).Border(1.5, st.bg)
	var ref PortRef
	if out {
		ref = PortRef{n.ID, n.Outputs[i].ID}
	} else {
		ref = PortRef{n.ID, n.Inputs[i].ID}
	}
	pe.HandleInput(func(ev ui.InputEvent) bool {
		// 事件座標 = 該元素的局部座標；圖座標 = build 時的元素圖座標 + 局部座標。
		o := e.pos[n.ID]
		gx, gy := o[0]+ox+ev.X, o[1]+oy+ev.Y
		switch ev.Kind {
		case ui.InputPointerDown:
			if ev.Button != 0 {
				return false
			}
			e.beginConnect(ref, out, gx, gy)
			return true
		case ui.InputPointerMove:
			if e.conn.on {
				e.conn.x, e.conn.y = gx, gy
				if e.AutoPanOnConnect {
					sx, sy := e.GraphToScreen(gx, gy)
					e.autoPan(sx, sy)
				}
			}
			return true
		case ui.InputPointerUp:
			if e.conn.on {
				e.conn.x, e.conn.y = gx, gy
				if !ev.Canceled {
					e.finishConnect()
				}
				e.conn.on, e.conn.re = false, nil
			}
			return true
		}
		return e.forward(ev, gx, gy)
	})
}

// onPort 回報節點局部座標 (lx,ly) 是否落在該節點某個（會畫出來的）埠上（含 2px 餘裕）。
func (e *Editor) onPort(n *Node, lx, ly float32) bool {
	r := e.PortRadius + 2
	for _, out := range []bool{false, true} {
		for i := range portList(n, out) {
			if portList(n, out)[i].Hidden {
				continue
			}
			for _, side := range e.portSides(n, out, i) {
				px, py := e.portPosSide(n, out, i, side)
				nx, ny := e.abs(n)
				if math.Hypot(float64(lx-(px-nx)), float64(ly-(py-ny))) <= float64(r) {
					return true
				}
			}
		}
	}
	return false
}

// portRows 建立列式埠標籤：每列固定 PortRowHeight，左為輸入標籤、右為輸出標籤。
// 埠圓點本身仍由 port() 以 portPos 的位置（列中央）絕對定位。
func (e *Editor) portRows(c *ui.Context, n *Node) {
	in, out := horizontalPorts(n.Inputs), horizontalPorts(n.Outputs) // 上下緣埠不佔列
	rows := max(len(in), len(out))
	st := e.Style
	label := func(ports []Port, idx []int, i int) {
		if i < len(idx) && ports[idx[i]].Label != "" {
			ui.Text(c, ports[idx[i]].Label).FontSize(e.PortLabelSize).TextColor(st.PortLabel)
		}
	}
	ui.Column(c).FillWidth().Children(func() {
		for i := 0; i < rows; i++ {
			ui.Row(c).FillWidth().Height(e.PortRowHeight).AlignItems(ui.Center).PaddingX(12).Children(func() {
				label(n.Inputs, in, i)
				ui.Box(c).Grow(1).MinWidth(16)
				label(n.Outputs, out, i)
			})
		}
	})
}

// EdgeEndpoints 回傳邊兩端的位置（圖座標），已套用 SideBoth/SideAll 依相對位置選定的側與埠的 X/Y。找不到邊/埠時 ok = false。
func (e *Editor) EdgeEndpoints(id ID) (x0, y0, x1, y1 float32, ok bool) {
	ed := e.Graph.Edge(id)
	if ed == nil {
		return
	}
	return e.edgeEnds(ed)
}
