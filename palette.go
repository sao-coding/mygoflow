package mygoflow

import (
	"fmt"
	"math"
	"strings"

	"github.com/egoist/mygo/ui"
)

// ---- 節點搜尋與快速新增面板 ----
//
// 兩者共用同一個元件（輸入框 + 清單），同一時間只會開一個。面板以 Editor.Panel 畫在畫布上，
// 預設不綁任何快捷鍵，由 app 呼叫 OpenNodeSearch / OpenQuickAdd 開啟。

// NodeTemplate 是 quick-add 目錄的一項。
type NodeTemplate struct {
	Name     string   // 清單顯示的名稱
	Keywords []string // 額外的搜尋關鍵字（不顯示）
	// New 建立一個「尚未加入 Graph」的節點。X、Y 會被覆寫成新增位置；ID 為空時自動產生（"n1"、"n2"…）。
	// 回傳 nil 或 ID 與既有節點重複時不新增。
	New func() *Node
}

type paletteMode uint8

const (
	paletteClosed paletteMode = iota
	paletteSearch
	paletteQuickAdd
)

const (
	paletteWidth      = 320
	paletteListHeight = 280
	paletteMaxResults = 50
)

type paletteState struct {
	mode   paletteMode
	serial int // 每次開啟 +1：讓輸入框等 widget 狀態重新開始
	query  string
	last   string // 上一次過濾用的 query
	sel    int
	move   int    // 尚未套用的上下鍵移動
	enter  bool   // 尚未處理的 Enter
	reveal bool   // 把目前項目捲進清單
	focus  bool   // 下一次 build 讓輸入框取得焦點
	held   bool   // 輸入框曾取得焦點（之後失去焦點就關閉）
	back   bool   // 把焦點交還畫布
	failed string // 上一次新增失敗的訊息
	at     *[2]float32
}

// paletteItem 是清單中的一列。
type paletteItem struct {
	key           any
	title, detail string
	label         string // 無障礙標籤
	accept        func()
}

// OpenNodeSearch 開啟節點搜尋面板：依標題或 ID（不分大小寫）或 Editor.NodeMatcher 過濾，
// 選定後選取該節點（NoSelect 節點除外）並把視口置中到它。
func (e *Editor) OpenNodeSearch() { e.openPalette(paletteSearch, nil) }

// OpenQuickAdd 開啟 quick-add 面板，選定的節點置中新增在（新增當下的）視口中心。
// ReadOnly 或 NodeCatalog 為空時不開啟並回傳 false。
func (e *Editor) OpenQuickAdd() bool { return e.openQuickAdd(nil) }

// OpenQuickAddAt 同 OpenQuickAdd，但新節點的左上角放在圖座標 (x, y)。
// 事件或視窗座標請先用 ScreenToGraph（畫布局部座標，見 Origin）換算。
func (e *Editor) OpenQuickAddAt(x, y float32) bool { return e.openQuickAdd(&[2]float32{x, y}) }

func (e *Editor) openQuickAdd(at *[2]float32) bool {
	if e.ReadOnly || len(e.NodeCatalog) == 0 {
		return false
	}
	e.openPalette(paletteQuickAdd, at)
	return true
}

func (e *Editor) openPalette(m paletteMode, at *[2]float32) {
	e.palette = paletteState{mode: m, serial: e.palette.serial + 1, focus: true, reveal: true, at: at}
	e.invalidate()
}

// ClosePalette 關閉搜尋或 quick-add 面板，焦點交還畫布（Delete、Undo 立即可用）。沒有開啟時不動作。
func (e *Editor) ClosePalette() {
	if e.palette.mode == paletteClosed {
		return
	}
	e.palette = paletteState{serial: e.palette.serial, back: true}
	e.invalidate()
}

// PaletteOpen 回報搜尋或 quick-add 面板是否開啟中。
func (e *Editor) PaletteOpen() bool { return e.palette.mode != paletteClosed }

// restoreFocus 在面板關閉後把焦點交還畫布。
func (e *Editor) restoreFocus(c *ui.Context) {
	if e.palette.back {
		e.palette.back = false
		e.canvas.Focus(c)
		c.Invalidate()
	}
}

// containsFold 回報 s 是否包含小寫字串 q。
func containsFold(s, q string) bool { return strings.Contains(strings.ToLower(s), q) }

// paletteItems 回傳過濾後的前 limit 項與符合的總數。
func (e *Editor) paletteItems(limit int) (items []paletteItem, total int) {
	query := strings.TrimSpace(e.palette.query)
	q := strings.ToLower(query)
	add := func(it func() paletteItem) {
		if total < limit {
			items = append(items, it())
		}
		total++
	}
	if e.palette.mode == paletteSearch {
		for _, n := range e.Graph.Nodes {
			var ok bool
			if e.NodeMatcher != nil {
				ok = e.NodeMatcher(n, query)
			} else {
				ok = containsFold(n.Title, q) || containsFold(string(n.ID), q)
			}
			if !ok {
				continue
			}
			add(func() paletteItem {
				id := n.ID
				title := n.Title
				if title == "" {
					title = string(id)
				}
				return paletteItem{key: id, title: title, detail: string(id), label: "Go to " + title + " (" + string(id) + ")",
					accept: func() { e.revealNode(id) }}
			})
		}
		return
	}
	for i, t := range e.NodeCatalog {
		ok := containsFold(t.Name, q)
		for _, k := range t.Keywords {
			ok = ok || containsFold(k, q)
		}
		if !ok {
			continue
		}
		add(func() paletteItem {
			return paletteItem{key: i, title: t.Name, label: "Add " + t.Name, accept: func() { e.quickAdd(t) }}
		})
	}
	return
}

// revealNode 是搜尋結果的動作：關閉面板、選取並置中。
func (e *Editor) revealNode(id ID) {
	n := e.Graph.Node(id)
	if n == nil {
		return
	}
	e.ClosePalette()
	if !n.NoSelect { // 與點擊一致：不改變目前的選取
		e.SelectNode(id)
	}
	e.Transition(e.SearchDuration).CenterOnNode(id)
}

// quickAdd 依範本新增節點：一筆 ChangeAddNode，新增後選取它。失敗時面板留著並顯示訊息。
func (e *Editor) quickAdd(t NodeTemplate) {
	if e.ReadOnly {
		e.ClosePalette()
		return
	}
	at := e.palette.at
	var n *Node
	if t.New != nil {
		n = t.New()
	}
	if n != nil && n.ID == "" {
		n.ID = e.nextNodeID()
	}
	if n == nil || e.Graph.Node(n.ID) != nil {
		e.palette.failed = "Couldn't add " + t.Name
		e.invalidate()
		return
	}
	delete(e.meas, n.ID) // 同 ID 舊節點的量測值不沿用
	var x, y float32
	if at != nil {
		x, y = at[0], at[1]
	} else {
		w, h := e.NodeSize(n)
		x, y = e.ScreenToGraph(e.size[0]/2, e.size[1]/2)
		x, y = x-w/2, y-h/2
	}
	if s := e.SnapGrid; s > 0 {
		x, y = float32(math.Round(float64(x/s)))*s, float32(math.Round(float64(y/s)))*s
	}
	clear(e.missing)
	n.X, n.Y = 0, 0
	px, py := e.abs(n) // 父節點的絕對位置（沒有父節點時為 0）
	n.X, n.Y = e.clampMove(n, x-px, y-py)
	ch := Change{Kind: ChangeAddNode, Node: n, Index: len(e.Graph.Nodes)}
	e.Graph.Apply(ch)
	e.ClosePalette()
	e.notify(ch, true)
	e.SelectNode(n.ID)
}

// nextNodeID 產生未被使用的節點 ID（"n1"、"n2"…）。
func (e *Editor) nextNodeID() ID {
	for i := len(e.Graph.Nodes) + 1; ; i++ {
		id := ID(fmt.Sprintf("n%d", i))
		if e.Graph.Node(id) == nil {
			return id
		}
	}
}

// paletteKey 是面板內 widget 狀態的 key。
type paletteKey int

// paletteView 建立開啟中的面板。
func (e *Editor) paletteView(c *ui.Context) {
	e.restoreFocus(c)
	if e.palette.mode == paletteQuickAdd && e.ReadOnly {
		e.ClosePalette()
		e.restoreFocus(c)
	}
	if e.palette.mode == paletteClosed {
		return
	}
	st := e.Style
	serial := e.palette.serial
	name, hint := "Search nodes", "Search by title or ID"
	if e.palette.mode == paletteQuickAdd {
		name, hint = "Add node", "Search node types"
	}
	width := float32(paletteWidth)
	listHeight := float32(paletteListHeight)
	if e.size[0] > 0 {
		width = max(min(width, e.size[0]-2*panelMargin), 120)
		listHeight = max(min(listHeight, e.size[1]-100), 56)
	}
	c.Key(paletteKey(serial))
	var panel ui.Element
	panel = e.Panel(c, e.PalettePosition, func() {
		in := ui.TextInput(c, &e.palette.query).Label(name).Placeholder(hint).
			Background(st.Background).Border(1, st.NodeBorder).TextColor(st.HeaderText).PlaceholderColor(st.PortLabel)
		// 只記錄按鍵，等本次 build 套用完文字輸入、清單更新後才動作。
		in.HandleInput(func(ev ui.InputEvent) bool {
			if ev.Kind != ui.InputKeyDown || ev.Mods != 0 {
				return false
			}
			switch ev.Key {
			case ui.KeyUp:
				e.palette.move--
			case ui.KeyDown:
				e.palette.move++
			case ui.KeyEnter:
				e.palette.enter = e.palette.enter || !ev.Repeat
			case ui.KeyEscape:
				e.ClosePalette()
			default:
				return false
			}
			return true
		})
		if e.palette.focus {
			e.palette.focus = false
			in.Focus()
		}
		in.Changed() // 先套用文字輸入，再過濾
		e.paletteList(c, listHeight)
	})
	panel.KeepFocus() // 點清單不搶走輸入框的焦點
	panel.Width(width).Padding(6).Gap(4).Radius(8).Background(st.NodeBackground).Border(1, st.NodeBorder).
		Shadow(0, 6, 20, 0, st.NodeShadow)
	if e.palette.mode == paletteClosed || e.palette.serial != serial {
		e.restoreFocus(c)
		c.Invalidate()
		return
	}
	// 使用者把焦點移到別處（點畫布、其他 widget、Tab）：關閉，不搶回焦點。
	if panel.FocusWithin() {
		e.palette.held = true
	} else if e.palette.held {
		e.palette = paletteState{serial: serial}
		c.Invalidate()
	}
}

// paletteList 過濾、套用按鍵並建立清單。
func (e *Editor) paletteList(c *ui.Context, height float32) {
	p := &e.palette
	if p.mode == paletteClosed {
		return
	}
	if p.query != p.last {
		p.last, p.sel, p.reveal, p.failed = p.query, 0, true, ""
	}
	limit := e.PaletteMaxResults
	if limit <= 0 {
		limit = paletteMaxResults
	}
	items, total := e.paletteItems(limit)
	n := len(items)
	if p.move != 0 && n > 0 {
		p.sel = ((p.sel+p.move)%n + n) % n // 頭尾相接
		p.reveal, p.failed = true, ""
	}
	p.move = 0
	p.sel = max(min(p.sel, n-1), 0)
	if p.enter {
		p.enter = false
		if n > 0 {
			serial := p.serial
			items[p.sel].accept()
			if p.mode == paletteClosed || p.serial != serial {
				return
			}
		}
	}
	st := e.Style
	if n == 0 {
		ui.Text(c, "No results").FontSize(12).TextColor(st.PortLabel).Padding(5, 8)
		return
	}
	serial := p.serial
	var chosen func()
	ui.Scroll(c).FillWidth().MaxHeight(height).Children(func() {
		for i, it := range items {
			c.Key(it.key)
			row := ui.Row(c).FillWidth().Height(28).Shrink(0).PaddingX(8).Gap(8).Radius(4).AlignItems(ui.Center).
				Role(ui.RoleOption).Checked(i == p.sel).Label(it.label)
			if i == p.sel {
				row.Background(ui.RGBA(st.Port.R, st.Port.G, st.Port.B, 0.28))
				if p.reveal {
					row.ScrollIntoView()
				}
			} else if row.Hovered() {
				row.Background(ui.RGBA(st.Port.R, st.Port.G, st.Port.B, 0.12))
			}
			if row.Clicked() {
				chosen = it.accept
			}
			row.Children(func() {
				ui.Text(c, it.title).FontSize(12.5).TextColor(st.HeaderText).MaxLines(1)
				ui.Box(c).Grow(1)
				if it.detail != "" {
					ui.Text(c, it.detail).FontSize(11).TextColor(st.PortLabel).MaxLines(1)
				}
			})
		}
	})
	p.reveal = false
	if total > n {
		ui.Text(c, fmt.Sprintf("%d more — keep typing", total-n)).FontSize(11).TextColor(st.PortLabel).Padding(2, 8)
	}
	if p.failed != "" {
		ui.Text(c, p.failed).FontSize(11).TextColor(st.EdgeSelected).Padding(2, 8)
	}
	if chosen != nil && p.serial == serial {
		chosen()
	}
}
