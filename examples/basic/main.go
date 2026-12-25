// 示範：只使用 mygoflow 的公開 API，做一個「AI 工作流程」編輯器，右側有檢視/編輯設定的 inspector 側欄。
// 執行：go tool mygo dev
//
// 操作：
//   - 拖曳空白處 pan；滾輪/觸控板捲動 pan；Ctrl+滾輪或觸控板 pinch 縮放
//   - 拖標題列移動節點（Shift/Ctrl 點擊多選、Shift+拖曳空白處框選、群組拖曳）
//   - 從任一埠拖曳連線；先選取一條邊，再拖它端點的埠即可改接，放在空白處則刪除
//   - Delete/Backspace 刪除選取；Ctrl+Z / Ctrl+Y / Ctrl+Shift+Z undo/redo
//   - 在節點、邊或空白處按右鍵開啟選單；把連線拖到空白處放開可新增並接上節點
//   - 選取節點或邊後，右側側欄顯示並即時編輯它的設定（與節點內的控制項共用同一份使用者狀態）
package main

import (
	"fmt"
	"log"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/sao-coding/mygoflow"
)

// 資料型別 → 埠與邊的顏色。
var (
	colText    = ui.RGB(96, 165, 250)  // text
	colDocs    = ui.RGB(251, 191, 36)  // documents
	colMetrics = ui.RGB(52, 211, 153)  // metrics
	subtle     = ui.RGB(150, 158, 175) // 次要文字
	accent     = ui.RGB(129, 140, 248) // 選取、預覽、minimap 視口框
)

// 節點類別 → 標題列顏色。
type category struct {
	name string
	col  ui.Color
}

var (
	catInput  = category{"Input", ui.RGB(67, 92, 214)}
	catData   = category{"Data", ui.RGB(180, 112, 12)}
	catModel  = category{"Model", ui.RGB(124, 70, 230)}
	catSafety = category{"Safety", ui.RGB(190, 62, 96)}
	catOutput = category{"Output", ui.RGB(15, 150, 110)}
	catOps    = category{"Operations", ui.RGB(82, 94, 114)}
)

// typeName 把埠的資料型別顏色轉成名稱（側欄顯示邊的型別用）。
func typeName(c ui.Color) string {
	switch c {
	case colText:
		return "text"
	case colDocs:
		return "documents"
	case colMetrics:
		return "metrics"
	}
	return "any"
}

// 各節點的狀態：使用者自己持有，函式庫不碰（Node.Data）。節點內只放最常用的控制項，其餘在側欄。
type promptState struct {
	text, tone, lang string
	system           string
}
type retrieverState struct {
	source   string
	topK     float64
	rerank   bool
	minScore float64
	chunk    float64
}
type modelState struct {
	model  string
	temp   float64
	tokens float64
	stream bool
	topP   float64
	system string
	stop   string
}
type guardState struct {
	pii       bool
	threshold float64
	mode      string
	blocklist string
}
type loggerState struct {
	enabled bool
	level   string
	sink    string
	sample  float64
}
type outputState struct{ format string }

type app struct {
	graph    mygoflow.Graph
	viewport mygoflow.Viewport
	editor   *mygoflow.Editor
	history  mygoflow.History
	theme    *ui.Theme
	snap     bool
	edgeType string // toolbar dropdown: the editor-wide default path type
	meta     map[mygoflow.ID]category

	fitted  [2]float32 // 上次自動 Fit 時的畫布大小
	autoFit bool       // 使用者還沒碰過視口：視窗大小改變時自動重新 Fit
	fitting bool
	frames  int

	edgeBuf   string      // 側欄中邊標籤輸入框的緩衝
	edgeBufID mygoflow.ID // 緩衝對應的邊
}

const sidebarW = 300

func port(id, label string, col ui.Color) mygoflow.Port {
	return mygoflow.Port{ID: id, Label: label, Color: col}
}

func newApp() *app {
	a := &app{meta: map[mygoflow.ID]category{}, edgeType: "Bezier"}

	th := ui.DarkTheme()
	th.Background = ui.RGB(15, 17, 22)
	th.Surface = ui.RGB(28, 32, 41)
	th.SurfaceHover = ui.RGB(36, 41, 52)
	th.SurfacePressed = ui.RGB(44, 50, 63)
	th.Border = ui.RGB(52, 58, 72)
	th.Accent = ui.RGB(129, 140, 248)
	th.InactiveAccent = th.Accent // 視窗失焦時仍保持強調色（開關、滑桿不變灰）
	th.AccentHover = ui.RGB(147, 157, 250)
	th.AccentPressed = ui.RGB(99, 110, 230)
	th.Radius = 7
	th.Spacing = 3
	th.FontSize = 12.5
	a.theme = th

	node := func(id mygoflow.ID, title string, cat category, x, y float32, data any, in, out []mygoflow.Port) {
		a.meta[id] = cat
		a.graph.AddNode(&mygoflow.Node{ID: id, Type: "ai", Title: title, Color: cat.col, X: x, Y: y, W: nodeW, Inputs: in, Outputs: out, Data: data})
	}
	node("prompt", "Prompt", catInput, 0, 60, &promptState{"Summarize the latest release notes", "Concise", "English", "You are a helpful release-notes assistant."},
		nil, []mygoflow.Port{port("text", "text", colText)})
	node("retriever", "Knowledge base", catData, 0, 250, &retrieverState{"Docs", 5, true, 0.35, 512},
		nil, []mygoflow.Port{port("docs", "documents", colDocs)})
	node("llm", "Language model", catModel, 300, 110, &modelState{"mygo-model", 0.7, 1024, true, 0.95, "Answer using only the provided context.", "###"},
		[]mygoflow.Port{port("prompt", "prompt", colText), port("context", "context", colDocs)},
		[]mygoflow.Port{port("text", "response", colText), port("metrics", "metrics", colMetrics)})
	node("guard", "Safety filter", catSafety, 600, 30, &guardState{true, 0.8, "Redact", "ssn, credit card"},
		[]mygoflow.Port{port("in", "text", colText)}, []mygoflow.Port{port("out", "safe text", colText)})
	node("logger", "Observability", catOps, 600, 250, &loggerState{true, "info", "stdout", 0.25},
		[]mygoflow.Port{port("in", "metrics", colMetrics)}, nil)
	node("output", "Output", catOutput, 900, 90, &outputState{"Markdown"},
		[]mygoflow.Port{port("in", "text", colText)}, nil)

	ref := func(n mygoflow.ID, p string) mygoflow.PortRef { return mygoflow.PortRef{Node: n, Port: p} }
	edge := func(f mygoflow.PortRef, t mygoflow.PortRef, label string) {
		a.graph.AddEdge(&mygoflow.Edge{From: f, To: t, Arrow: mygoflow.ArrowEnd, Label: label})
	}
	edge(ref("prompt", "text"), ref("llm", "prompt"), "")
	edge(ref("retriever", "docs"), ref("llm", "context"), "top-k")
	edge(ref("llm", "text"), ref("guard", "in"), "")
	a.graph.Edges[len(a.graph.Edges)-1].Animated = true // streaming output: dashes flow from source to target
	edge(ref("guard", "out"), ref("output", "in"), "")
	edge(ref("llm", "metrics"), ref("logger", "in"), "")
	a.graph.Edges[len(a.graph.Edges)-1].Dash = mygoflow.DashDashed // optional / best-effort data

	e := mygoflow.NewEditor(&a.graph, &a.viewport)
	e.History = &a.history
	e.Minimap = true
	e.HeaderHeight = 44 // the "ai" card draws a taller two-line header
	e.NodeRadius = 10
	e.NodeTypes = map[string]mygoflow.NodeRenderer{"ai": a.aiCard}
	e.Style.Selection, e.Style.EdgeSelected, e.Style.MinimapView = accent, accent, accent
	e.MinimapSize = [2]float32{170, 112}
	e.InitEdge = func(ed *mygoflow.Edge) { ed.Arrow = mygoflow.ArrowEnd } // 新連線預設帶箭頭
	e.CanConnect = func(from, to mygoflow.PortRef) bool {                 // 只允許同資料型別的埠相連
		return portColor(&a.graph, from, true) == portColor(&a.graph, to, false)
	}
	e.Content = a.content
	e.NodeMenu, e.EdgeMenu, e.PaneMenu, e.ConnectMenu = a.nodeMenu, a.edgeMenu, a.paneMenu, a.connectMenu
	a.autoFit = true
	e.OnViewportChange = func(mygoflow.Viewport) {
		if !a.fitting {
			a.autoFit = false // 使用者自己 pan/zoom 後就不再自動 Fit
		}
	}
	a.editor = e
	e.SelectNode("llm") // start with the language model selected so the sidebar shows its settings
	return a
}

// portColor 回傳某個埠的資料型別顏色（拿來當型別檢查）。
func portColor(g *mygoflow.Graph, r mygoflow.PortRef, out bool) ui.Color {
	if n := g.Node(r.Node); n != nil {
		ports := n.Inputs
		if out {
			ports = n.Outputs
		}
		for _, p := range ports {
			if p.ID == r.Port {
				return p.Color
			}
		}
	}
	return ui.Color{}
}

// field 是「小標籤 + 控制項」的垂直群組：左上次要色標籤、右上目前值。
func field(c *ui.Context, label, value string, control func()) {
	ui.Column(c).FillWidth().Gap(3).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, label).FontSize(11).TextColor(subtle)
			ui.Box(c).Grow(1)
			if value != "" {
				ui.Text(c, value).FontSize(11).TextColor(c.Theme().Text)
			}
		})
		control()
	})
}

func switchRow(c *ui.Context, label string, on *bool) (changed bool) {
	ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
		ui.Text(c, label).FontSize(12)
		ui.Box(c).Grow(1)
		changed = ui.Switch(c, on).Changed()
	})
	return
}

func slider(c *ui.Context, label, format string, v *float64, lo, hi float64) {
	field(c, label, fmt.Sprintf(format, *v), func() { ui.Slider(c, v, lo, hi).FillWidth() })
}

func selectRow(c *ui.Context, label string, v *string, opts ...string) {
	field(c, label, "", func() { ui.Select(c, v, opts).FillWidth() })
}

func textRow(c *ui.Context, label string, v *string, placeholder string) {
	field(c, label, "", func() { ui.TextInput(c, v).Placeholder(placeholder).FillWidth() })
}

func areaRow(c *ui.Context, label string, v *string) {
	field(c, label, "", func() { ui.TextArea(c, v).Lines(2, 4).FillWidth() })
}

// content 是節點內的內容：只放最常用的控制項（緊湊）；完整設定在右側側欄。
func (a *app) content(c *ui.Context, n *mygoflow.Node) {
	switch s := n.Data.(type) {
	case *promptState:
		textRow(c, "Instruction", &s.text, "What should the model do?")
	case *retrieverState:
		selectRow(c, "Source", &s.source, "Docs", "Wiki", "Web")
		slider(c, "Top-k", "%.0f", &s.topK, 1, 10)
	case *modelState:
		selectRow(c, "Model", &s.model, "mygo-model", "claude-haiku", "gpt-mini")
		slider(c, "Temperature", "%.2f", &s.temp, 0, 2)
	case *guardState:
		switchRow(c, "Redact PII", &s.pii)
	case *loggerState:
		switchRow(c, "Write logs", &s.enabled)
	case *outputState:
		a.output(c)
	}
}

// reply 以其他節點的即時狀態算出一段預覽：改上游任何控制項（節點內或側欄），這裡立刻跟著變。
func (a *app) reply() (string, *modelState) {
	pn, rn, mn, gn := a.graph.Node("prompt"), a.graph.Node("retriever"), a.graph.Node("llm"), a.graph.Node("guard")
	if pn == nil || rn == nil || mn == nil || gn == nil { // 上游節點被刪除
		return "Restore the upstream nodes to see a preview.", &modelState{}
	}
	p := pn.Data.(*promptState)
	r := rn.Data.(*retrieverState)
	m := mn.Data.(*modelState)
	g := gn.Data.(*guardState)
	reply := fmt.Sprintf("[%s] Based on %d %s results, here is a %s answer to “%s”.",
		m.model, int(r.topK), strings.ToLower(r.source), strings.ToLower(p.tone), p.text)
	if g.pii {
		reply += " (PII redacted)"
	}
	return reply, m
}

func (a *app) output(c *ui.Context) {
	reply, m := a.reply()
	th := c.Theme()
	ui.Column(c).FillWidth().Gap(6).Children(func() {
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "Preview").FontSize(11).TextColor(subtle)
			ui.Box(c).Grow(1)
			mode := "Batch"
			if m.stream {
				mode = "Streaming"
			}
			ui.Badge(c, mode)
		})
		ui.Box(c).FillWidth().Padding(8).Radius(6).Background(th.Background).Children(func() {
			ui.Text(c, reply).FontSize(12).Wrap().TextColor(th.Text)
		})
	})
}

func (a *app) view(c *ui.Context) {
	c.SetTheme(a.theme)
	// 節點尺寸量測完成、畫布大小穩定後把整張圖縮放到剛好填滿；使用者操作視口之前，視窗縮放時也會重新 Fit。
	// 畫布被側欄佔掉一部分，CanvasSize() 回報的是「畫布本身」的大小，所以 Fit/minimap 自動以較窄的畫布計算。
	if w, h := a.editor.CanvasSize(); a.autoFit && [2]float32{w, h} != a.fitted {
		a.frames++
		if w > 0 && a.frames >= 4 { // 前幾幀還在量測畫布與節點尺寸
			a.fitted = [2]float32{w, h}
			a.fitting = true
			a.editor.FitView(48)
			a.fitting = false
		}
		c.Invalidate() // 要求下一幀，直到 Fit 完成（真實視窗只在需要時才出幀）
	}

	th := c.Theme()
	ui.Column(c).Fill().Children(func() {
		a.toolbar(c, th)
		ui.Divider(c)
		ui.Row(c).FillWidth().Grow(1).Children(func() {
			ui.Box(c).Grow(1).FillHeight().Children(func() { a.editor.View(c) })
			ui.Box(c).Width(1).FillHeight().Background(th.Border)
			a.sidebar(c, th)
		})
	})
}

func (a *app) toolbar(c *ui.Context, th *ui.Theme) {
	ui.Row(c).FillWidth().Padding(8, 12).Gap(6).AlignItems(ui.Center).Background(th.Surface).Children(func() {
		ui.Text(c, "mygoflow").FontSize(14).Bold()
		ui.Text(c, "AI workflow demo").FontSize(12).TextColor(subtle)
		ui.Box(c).Grow(1)
		ui.Text(c, "Shift+drag: box select   Del: delete   Ctrl+Z: undo").FontSize(11).TextColor(subtle)
		ui.Box(c).Width(8)
		if ui.Button(c, "Undo").Clicked() {
			a.editor.Undo()
		}
		if ui.Button(c, "Redo").Clicked() {
			a.editor.Redo()
		}
		ui.Box(c).Width(8)
		if ui.Button(c, "−").Width(30).Clicked() {
			a.editor.ZoomBy(1 / 1.2)
		}
		ui.Textf(c, "%d%%", int(a.viewport.Zoom*100+0.5)).Width(44).TextAlign(ui.Center)
		if ui.Button(c, "+").Width(30).Clicked() {
			a.editor.ZoomBy(1.2)
		}
		if ui.Button(c, "Fit").Clicked() {
			a.editor.FitView(48)
		}
		ui.Box(c).Width(8)
		ui.Text(c, "Edges").FontSize(11).TextColor(subtle)
		if ui.Select(c, &a.edgeType, edgeTypeNames).Width(118).Changed() {
			a.editor.EdgeType = edgeTypes[a.edgeType]
		}
		if ui.Toggle(c, &a.snap, "Snap").Changed() {
			a.editor.SnapGrid = 0
			if a.snap {
				a.editor.SnapGrid = 24
			}
		}
	})
}

func main() {
	a := newApp()
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title: "mygoflow — AI workflow", Width: 1400, Height: 820,
			Content: ui.View(a.view),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}

// aiCard is the custom renderer of the "ai" node type: a two-line header (category icon, title, category) that doubles as
// the drag handle, then the library's labeled port rows and the node's content. The library draws the card background,
// border, shadow and selection outline and the ports; this function only fills the inside.
func (a *app) aiCard(c *ui.Context, n *mygoflow.Node, k *mygoflow.Card) {
	cat := a.meta[n.ID]
	th := c.Theme()
	ui.Column(c).FillWidth().Children(func() {
		head := ui.Row(c).FillWidth().Height(a.editor.HeaderHeight).AlignItems(ui.Center).PaddingX(12).Gap(10)
		head.DrawOver(func(p *ui.Painter, r ui.Rect) {
			p.Fill(ui.Rect{X: r.X, Y: r.Y + r.H - 1, W: r.W, H: 1}, ui.RGBA(255, 255, 255, 0.07), 0)
		})
		k.Drag(head).Children(func() {
			ui.Row(c).Size(28, 28).Center().Radius(8).Background(ui.RGBA(cat.col.R, cat.col.G, cat.col.B, 0.22)).Children(func() {
				ui.Text(c, strings.ToUpper(n.Title[:1])).FontSize(13).Bold().TextColor(cat.col)
			})
			ui.Column(c).Gap(1).Children(func() {
				ui.Text(c, n.Title).FontSize(13).Bold().TextColor(th.Text)
				ui.Text(c, cat.name).FontSize(10.5).TextColor(subtle)
			})
		})
		k.PortRows(c)
		k.Content(c)
	})
}

var edgeTypeNames = []string{"Bezier", "Straight", "Step", "Smooth step"}

var edgeTypes = map[string]mygoflow.EdgeType{
	"Bezier": mygoflow.EdgeBezier, "Straight": mygoflow.EdgeStraight, "Step": mygoflow.EdgeStep, "Smooth step": mygoflow.EdgeSmoothStep,
}
