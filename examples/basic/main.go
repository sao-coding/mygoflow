// 示範：只使用 mygoflow的公開 API，做一個「AI 工作流程」編輯器。
// 執行：go tool mygo dev
//
// 操作：
//   - 拖曳空白處 pan；滾輪/觸控板捲動 pan；Ctrl+滾輪或觸控板 pinch 縮放
//   - 拖標題列移動節點（Shift/Ctrl 點擊多選、Shift+拖曳空白處框選、群組拖曳）
//   - 從任一埠拖曳連線；先選取一條邊，再拖它端點的埠即可改接，放在空白處則刪除
//   - Delete/Backspace 刪除選取；Ctrl+Z / Ctrl+Y / Ctrl+Shift+Z undo/redo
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
	hdrInput   = ui.RGB(67, 92, 214)   // 節點類別 → 標題列顏色
	hdrData    = ui.RGB(180, 112, 12)  //
	hdrModel   = ui.RGB(124, 70, 230)  //
	hdrSafety  = ui.RGB(190, 62, 96)   //
	hdrOutput  = ui.RGB(15, 150, 110)  //
	hdrOps     = ui.RGB(82, 94, 114)   //
	subtle     = ui.RGB(150, 158, 175) // 次要文字
	accent     = ui.RGB(129, 140, 248) // 選取、預覽、minimap 視口框
)

// 各節點的狀態：使用者自己持有，函式庫不碰（Node.Data）。
type promptState struct {
	text string
	tone string
}
type retrieverState struct {
	source string
	topK   float64
	rerank bool
}
type modelState struct {
	model  string
	temp   float64
	tokens float64
	stream bool
}
type guardState struct {
	pii       bool
	threshold float64
}
type loggerState struct {
	enabled bool
	level   string
}
type outputState struct{}

type app struct {
	graph    mygoflow.Graph
	viewport mygoflow.Viewport
	editor   *mygoflow.Editor
	history  mygoflow.History
	theme    *ui.Theme
	snap     bool
	fitted   [2]float32 // 上次自動 Fit 時的畫布大小
	autoFit  bool       // 使用者還沒碰過視口：視窗大小改變時自動重新 Fit
	fitting  bool
	frames   int
}

func port(id, label string, col ui.Color) mygoflow.Port {
	return mygoflow.Port{ID: id, Label: label, Color: col}
}

func newApp() *app {
	a := &app{}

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

	const w = 252 // 節點寬度固定、高度自動貼合內容
	node := func(id mygoflow.ID, title string, hdr ui.Color, x, y float32, data any, in, out []mygoflow.Port) {
		a.graph.AddNode(&mygoflow.Node{ID: id, Title: title, Color: hdr, X: x, Y: y, W: w, Inputs: in, Outputs: out, Data: data})
	}
	node("prompt", "Prompt", hdrInput, 0, 40, &promptState{"Summarize the latest release notes", "Concise"},
		nil, []mygoflow.Port{port("text", "text", colText)})
	node("retriever", "Knowledge base", hdrData, 0, 270, &retrieverState{"Docs", 5, true},
		nil, []mygoflow.Port{port("docs", "documents", colDocs)})
	node("llm", "Language model", hdrModel, 332, 90, &modelState{"mygo-model", 0.7, 1024, true},
		[]mygoflow.Port{port("prompt", "prompt", colText), port("context", "context", colDocs)},
		[]mygoflow.Port{port("text", "response", colText), port("metrics", "metrics", colMetrics)})
	node("guard", "Safety filter", hdrSafety, 664, 20, &guardState{true, 0.8},
		[]mygoflow.Port{port("in", "text", colText)}, []mygoflow.Port{port("out", "safe text", colText)})
	node("logger", "Observability", hdrOps, 664, 318, &loggerState{true, "info"},
		[]mygoflow.Port{port("in", "metrics", colMetrics)}, nil)
	node("output", "Output", hdrOutput, 996, 60, &outputState{},
		[]mygoflow.Port{port("in", "text", colText)}, nil)

	ref := func(n mygoflow.ID, p string) mygoflow.PortRef { return mygoflow.PortRef{Node: n, Port: p} }
	edge := func(f mygoflow.PortRef, t mygoflow.PortRef, label string) {
		a.graph.AddEdge(&mygoflow.Edge{From: f, To: t, Arrow: mygoflow.ArrowEnd, Label: label})
	}
	edge(ref("prompt", "text"), ref("llm", "prompt"), "")
	edge(ref("retriever", "docs"), ref("llm", "context"), "top-5") // 標籤隨 Knowledge base 的設定更新
	edge(ref("llm", "text"), ref("guard", "in"), "")
	edge(ref("guard", "out"), ref("output", "in"), "")
	edge(ref("llm", "metrics"), ref("logger", "in"), "")

	e := mygoflow.NewEditor(&a.graph, &a.viewport)
	e.History = &a.history
	e.Minimap = true
	e.Style.Selection, e.Style.EdgeSelected, e.Style.MinimapView = accent, accent, accent
	e.MinimapSize = [2]float32{190, 124}
	e.InitEdge = func(ed *mygoflow.Edge) { ed.Arrow = mygoflow.ArrowEnd } // 新連線預設帶箭頭
	e.CanConnect = func(from, to mygoflow.PortRef) bool {                 // 只允許同資料型別的埠相連
		return portColor(&a.graph, from, true) == portColor(&a.graph, to, false)
	}
	e.Content = a.content
	a.autoFit = true
	e.OnViewportChange = func(mygoflow.Viewport) {
		if !a.fitting {
			a.autoFit = false // 使用者自己 pan/zoom 後就不再自動 Fit
		}
	}
	a.editor = e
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

func switchRow(c *ui.Context, label string, on *bool) {
	ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
		ui.Text(c, label).FontSize(12)
		ui.Box(c).Grow(1)
		ui.Switch(c, on)
	})
}

// content 是每個可見節點的內容：依節點狀態型別放不同的真實 widget。
func (a *app) content(c *ui.Context, n *mygoflow.Node) {
	switch s := n.Data.(type) {
	case *promptState:
		field(c, "Instruction", "", func() { ui.TextInput(c, &s.text).FillWidth() })
		field(c, "Tone", "", func() { ui.Select(c, &s.tone, []string{"Concise", "Friendly", "Formal"}).FillWidth() })
	case *retrieverState:
		field(c, "Source", "", func() { ui.Select(c, &s.source, []string{"Docs", "Wiki", "Web"}).FillWidth() })
		field(c, "Top-k", fmt.Sprintf("%d", int(s.topK)), func() { ui.Slider(c, &s.topK, 1, 10).FillWidth() })
		switchRow(c, "Rerank results", &s.rerank)
	case *modelState:
		field(c, "Model", "", func() {
			ui.Select(c, &s.model, []string{"mygo-model", "claude-haiku", "gpt-mini"}).FillWidth()
		})
		field(c, "Temperature", fmt.Sprintf("%.2f", s.temp), func() { ui.Slider(c, &s.temp, 0, 2).FillWidth() })
		field(c, "Max tokens", fmt.Sprintf("%d", int(s.tokens)), func() { ui.Slider(c, &s.tokens, 256, 4096).FillWidth() })
		switchRow(c, "Stream response", &s.stream)
	case *guardState:
		switchRow(c, "Redact PII", &s.pii)
		field(c, "Threshold", fmt.Sprintf("%.2f", s.threshold), func() { ui.Slider(c, &s.threshold, 0, 1).FillWidth() })
	case *loggerState:
		switchRow(c, "Write logs", &s.enabled)
		field(c, "Level", "", func() { ui.Select(c, &s.level, []string{"debug", "info", "warn"}).FillWidth() })
	case *outputState:
		a.output(c)
	}
}

// output 以其他節點的即時狀態算出一段預覽：改上游任何控制項，這裡立刻跟著變。
func (a *app) output(c *ui.Context) {
	p := a.graph.Node("prompt").Data.(*promptState)
	r := a.graph.Node("retriever").Data.(*retrieverState)
	m := a.graph.Node("llm").Data.(*modelState)
	g := a.graph.Node("guard").Data.(*guardState)

	reply := fmt.Sprintf("[%s] Based on %d %s results, here is a %s answer to “%s”.",
		m.model, int(r.topK), strings.ToLower(r.source), strings.ToLower(p.tone), p.text)
	if g.pii {
		reply += " (PII redacted)"
	}
	th := c.Theme()
	ui.Column(c).FillWidth().Gap(8).Children(func() {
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
		field(c, "Token budget", fmt.Sprintf("%d / 4096", int(m.tokens)), func() {
			ui.Progress(c, m.tokens/4096).TextColor(colMetrics).FillWidth()
		})
	})
}

func (a *app) view(c *ui.Context) {
	c.SetTheme(a.theme)
	// 節點尺寸量測完成、畫布大小穩定後把整張圖縮放到剛好填滿；使用者操作視口之前，視窗縮放時也會重新 Fit。
	if w, h := a.editor.CanvasSize(); a.autoFit && [2]float32{w, h} != a.fitted {
		a.frames++
		if w > 0 && a.frames >= 4 { // 前幾幀還在量測畫布與節點尺寸
			a.fitted = [2]float32{w, h}
			a.fitting = true
			a.editor.FitView(56)
			a.fitting = false
		}
		c.Invalidate() // 要求下一幀，直到 Fit 完成（真實視窗只在需要時才出幀）
	}
	// 邊的標籤跟著 Knowledge base 的 top-k 設定（資料由使用者持有，直接改欄位即可）。
	if ed := a.graph.Edge("e2"); ed != nil {
		ed.Label = fmt.Sprintf("top-%d", int(a.graph.Node("retriever").Data.(*retrieverState).topK))
	}

	th := c.Theme()
	ui.Column(c).Fill().Children(func() {
		a.toolbar(c, th)
		ui.Divider(c)
		ui.Box(c).FillWidth().Grow(1).Children(func() { a.editor.View(c) })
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
			a.editor.FitView(56)
		}
		ui.Box(c).Width(8)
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
			Title: "mygoflow — AI workflow", Width: 1360, Height: 820,
			Content: ui.View(a.view),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
