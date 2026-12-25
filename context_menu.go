package mygoflow

import (
	"errors"
	"fmt"

	"github.com/egoist/mygo/ui"
)

// ---- 右鍵選單與「拉線放開處」選單 ----
//
// 右鍵選單用 MyGo 的 PopoverMenu 掛在畫布上，所以節點內自帶選單的 widget（如 TextInput）仍顯示自己的選單。
// 放開連線的選單沒有右鍵可觸發，改用放在放開處的零尺寸 PopoverMenuButton，以 Open 開啟。

type menuKind uint8

const (
	menuNone menuKind = iota
	menuNode
	menuEdge
	menuPane
)

type menuTarget struct {
	kind   menuKind
	id     ID
	gx, gy float32 // 按下處的圖座標
}

type menuState struct {
	target menuTarget // 最近一次右鍵命中的對象
	// showing：上一次 build 有建立右鍵選單。focus：選單第一次建立時把焦點移到畫布，關閉後焦點就回到畫布。
	showing, focus bool
	drop           struct {
		on, focus bool
		seq       int // 每次放開都換一個錨點元素，選單狀態才不會沿用上一次的
		from      PortRef
		out       bool
		gx, gy    float32
	}
}

func (e *Editor) hasMenus() bool { return e.NodeMenu != nil || e.EdgeMenu != nil || e.PaneMenu != nil }

// menuHit 回傳畫布局部座標 (sx, sy) 上最上層的對象。minimap 上沒有對象。
func (e *Editor) menuHit(sx, sy float32) menuTarget {
	if e.Minimap && e.size[0] > 0 {
		x, y := e.size[0]-minimapMargin-e.MinimapSize[0], e.size[1]-minimapMargin-e.MinimapSize[1]
		if sx >= x && sx <= x+e.MinimapSize[0] && sy >= y && sy <= y+e.MinimapSize[1] {
			return menuTarget{}
		}
	}
	gx, gy := e.ScreenToGraph(sx, sy)
	t := menuTarget{kind: menuPane, gx: gx, gy: gy}
	order := e.drawOrder()
	for i := len(order) - 1; i >= 0; i-- { // 由上往下
		n := order[i]
		x, y := e.abs(n)
		w, h := e.NodeSize(n)
		port := e.onPort(n, gx-x, gy-y)
		if !port && (gx < x || gx > x+w || gy < y || gy > y+h) {
			continue
		}
		if !port && e.groupEdgeAt(n, gx, gy) {
			break // 群組本體上壓著邊：歸邊所有
		}
		t.kind, t.id = menuNode, n.ID
		return t
	}
	if ed := e.edgeUnder(sx, sy); ed != nil {
		t.kind, t.id = menuEdge, ed.ID
	}
	return t
}

// contextMenu 把右鍵選單掛到畫布元素上。三個 *Menu 都沒設定時什麼都不做。
func (e *Editor) contextMenu(outer ui.Element) {
	if !e.hasMenus() {
		return
	}
	outer.ObserveInput(func(ev ui.InputEvent) {
		switch ev.Kind {
		case ui.InputPointerDown:
			if ev.Button != 1 {
				e.menus.target = menuTarget{} // 例如觸控長按：不可沿用上一次的對象
				return
			}
			e.menus.target = e.menuHit(ev.X, ev.Y)
			// 選單已開著時，焦點早在它開啟時就在畫布上了；此時不可再搶焦點（新按下處可能是文字輸入框）。
			e.menus.focus = !e.menus.showing
		case ui.InputKeyDown:
			// 選單鍵 / Shift+F10 沒有命中位置：不顯示選單（也不可沿用上一次右鍵的對象）。
			if ev.Key == ui.KeyContextMenu || ev.Key == ui.KeyF10 && ev.Mods == ui.Shift {
				e.menus.target = menuTarget{}
			}
		}
	})
	e.menus.showing = false
	// 只有畫布自己的選單開啟時才會呼叫這裡，所以節點內 widget 的選單不會被搶走焦點。
	outer.PopoverMenu(func(m *ui.Menu) {
		e.menus.showing = true
		if e.menus.focus {
			e.menus.focus = false
			outer.Focus(ui.FocusOptions{PreventScroll: true})
		}
		e.fillContextMenu(m)
	})
}

// fillContextMenu 依目前的對象填選單；對象已被刪除時不加任何項目，MyGo 便關閉選單。
func (e *Editor) fillContextMenu(m *ui.Menu) {
	switch t := e.menus.target; t.kind {
	case menuNode:
		if n := e.Graph.Node(t.id); n != nil && e.NodeMenu != nil {
			e.NodeMenu(m, n, t.gx, t.gy)
		}
	case menuEdge:
		if ed := e.Graph.Edge(t.id); ed != nil && e.EdgeMenu != nil {
			e.EdgeMenu(m, ed, t.gx, t.gy)
		}
	case menuPane:
		if e.PaneMenu != nil {
			e.PaneMenu(m, t.gx, t.gy)
		}
	}
}

// openConnectMenu 在新連線放開於空白處時排定 ConnectMenu。(gx, gy) 在節點、minimap 或畫布外時不開。
func (e *Editor) openConnectMenu(from PortRef, out bool, gx, gy float32) {
	if e.ConnectMenu == nil {
		return
	}
	sx, sy := e.GraphToScreen(gx, gy)
	if sx < 0 || sy < 0 || sx > e.size[0] || sy > e.size[1] {
		return
	}
	if k := e.menuHit(sx, sy).kind; k != menuPane && k != menuEdge {
		return
	}
	d := &e.menus.drop
	d.on, d.focus, d.from, d.out, d.gx, d.gy = true, true, from, out, gx, gy
	d.seq++
}

type connectMenuKey struct{ seq int }

// connectMenu 建立放開處的錨點元素與其選單。
func (e *Editor) connectMenu(c *ui.Context, outer ui.Element) {
	d := &e.menus.drop
	if !d.on || e.ConnectMenu == nil {
		return
	}
	if d.focus {
		d.focus = false
		outer.Focus(ui.FocusOptions{PreventScroll: true})
	}
	sx, sy := e.GraphToScreen(d.gx, d.gy)
	anchor := ui.Box(c).Key(connectMenuKey{d.seq}).Absolute().Left(sx).Top(sy).Size(0, 0)
	open := true
	anchor.PopoverMenuButton(func(m *ui.Menu) {
		if n := e.Graph.Node(d.from.Node); n != nil && portIndex(portList(n, d.out), d.from.Port) >= 0 {
			e.ConnectMenu(m, d.from, d.out, d.gx, d.gy)
		}
	}, ui.PopoverMenuButtonOptions{Open: &open})
	anchor.TabStop(false)
	d.on = open
}

// AddConnectedNode 把 n 加入圖中並與既有節點的埠 from 連線，兩者合為一筆 ChangeBatch（一次 undo）。
// 常用於 ConnectMenu 或 OnConnectEnd(ok=false)。
//
// fromOutput 表示 from 是輸出埠（新邊為 from → n 的輸入埠），否則 from 是輸入埠（n 的輸出埠 → from）。
// port 是 n 上要連接的埠；空字串 = 第一個可連接的埠。n.ID 必須非空且未被使用；有 ParentID 時父節點必須存在，
// n.X、n.Y 依 Node 的慣例是相對父節點的座標。
//
// 規則與手動連線相同（不可連到隱藏埠、不可自連或重複、CanConnect；呼叫 CanConnect 時 n 已在 Graph 中），
// 邊會先經過 InitEdge，成功後呼叫 OnConnect 與 OnChange。任何錯誤（含 ReadOnly）都不會改動圖。
// 不會改變選取。
func (e *Editor) AddConnectedNode(n *Node, port string, from PortRef, fromOutput bool) (*Edge, error) {
	g := e.Graph
	switch {
	case e.ReadOnly:
		return nil, errors.New("mygoflow: editor is read-only")
	case n == nil || n.ID == "":
		return nil, errors.New("mygoflow: node needs an ID")
	case g.Node(n.ID) != nil:
		return nil, fmt.Errorf("mygoflow: node %q already exists", n.ID)
	case n.ParentID != "" && g.Node(n.ParentID) == nil:
		return nil, fmt.Errorf("mygoflow: parent node %q not found", n.ParentID)
	}
	src := g.Node(from.Node)
	if src == nil {
		return nil, fmt.Errorf("mygoflow: node %q not found", from.Node)
	}
	ports := portList(src, fromOutput)
	if i := portIndex(ports, from.Port); i < 0 || ports[i].Hidden {
		return nil, fmt.Errorf("mygoflow: node %q has no connectable port %q", from.Node, from.Port)
	}

	old := g.Nodes
	g.Nodes = append(g.Nodes, n) // 讓 CanConnect 查得到新節點；失敗時還原
	var a, b PortRef
	found := false
	for _, p := range portList(n, !fromOutput) {
		if p.Hidden || port != "" && p.ID != port {
			continue
		}
		a, b = from, PortRef{n.ID, p.ID}
		if !fromOutput {
			a, b = b, a
		}
		if found = e.canConnect(a, b, nil); found {
			break
		}
	}
	g.Nodes = old
	if !found {
		return nil, fmt.Errorf("mygoflow: cannot connect node %q to %s.%s", n.ID, from.Node, from.Port)
	}

	ed := Edge{ID: g.NextEdgeID(), From: a, To: b}
	if e.InitEdge != nil {
		e.InitEdge(&ed)
	}
	ch := Change{Kind: ChangeBatch, Batch: []Change{
		{Kind: ChangeAddNode, Node: n, Index: len(g.Nodes)},
		{Kind: ChangeAddEdge, Edge: ed, Index: len(g.Edges)},
	}}
	g.Apply(ch)
	delete(e.meas, n.ID) // 同 ID 的舊節點可能留下量測值
	delete(e.pos, n.ID)
	clear(e.missing)
	res := g.Edge(ed.ID)
	if e.OnConnect != nil {
		e.OnConnect(res)
	}
	e.notify(ch, true)
	return res, nil
}
