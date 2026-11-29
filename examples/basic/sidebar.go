package main

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"github.com/sao-coding/mygoflow"
)

// sidebar 是右側的 inspector：固定寬度，內容依選取而定。全部是使用者程式碼——
// 函式庫只提供 Editor.Selection() 與 Editor 的編輯方法（SetEdgeLabel、DeleteSelection…）。
func (a *app) sidebar(c *ui.Context, th *ui.Theme) {
	ui.Column(c).Width(sidebarW).FillHeight().Background(th.Surface).Children(func() {
		ui.Row(c).FillWidth().Padding(10, 14).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "Inspector").FontSize(13).Bold()
			ui.Box(c).Grow(1)
			ui.Text(c, a.selectionKind()).FontSize(11).TextColor(subtle)
		})
		ui.Divider(c)
		ui.Scroll(c).FillWidth().Grow(1).Children(func() {
			ui.Column(c).FillWidth().Padding(14).Gap(12).Children(func() { a.inspectorBody(c) })
		})
	})
}

func (a *app) selectionKind() string {
	s := a.editor.Selection()
	switch {
	case len(s.Nodes) == 1 && len(s.Edges) == 0:
		return "Node"
	case len(s.Nodes) == 0 && len(s.Edges) == 1:
		return "Edge"
	case s.Empty():
		return "Workflow"
	}
	return "Selection"
}

func (a *app) inspectorBody(c *ui.Context) {
	s := a.editor.Selection()
	switch {
	case len(s.Nodes) == 1 && len(s.Edges) == 0:
		if n := a.graph.Node(s.Nodes[0]); n != nil {
			a.nodeInspector(c, n)
			return
		}
	case len(s.Nodes) == 0 && len(s.Edges) == 1:
		if ed := a.graph.Edge(s.Edges[0]); ed != nil {
			a.edgeInspector(c, ed)
			return
		}
	case !s.Empty():
		a.multiInspector(c, s)
		return
	}
	a.graphInspector(c)
}

func dot(c *ui.Context, col ui.Color) { ui.Box(c).Size(8, 8).Radius(4).Background(col) }

func heading(c *ui.Context, s string) {
	ui.Text(c, s).FontSize(11).Bold().TextColor(subtle)
}

func muted(c *ui.Context, s string) *ui.Element {
	e := ui.Text(c, s).FontSize(11).TextColor(subtle).Wrap()
	return &e
}

// graphInspector：沒有選取時顯示整張圖的摘要與節點清單（點一下即選取）。
func (a *app) graphInspector(c *ui.Context) {
	ui.Text(c, fmt.Sprintf("%d nodes, %d edges", len(a.graph.Nodes), len(a.graph.Edges))).FontSize(14).Bold()
	muted(c, "Click a node or edge to inspect and edit its settings")
	ui.Divider(c)
	heading(c, "NODES")
	for _, n := range a.graph.Nodes {
		cat := a.meta[n.ID]
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			dot(c, cat.col)
			if ui.Button(c, n.Title).Grow(1).Clicked() {
				a.editor.SelectNode(n.ID)
			}
		})
	}
}

// multiInspector：多選摘要。
func (a *app) multiInspector(c *ui.Context, s mygoflow.Selection) {
	text := fmt.Sprintf("%d nodes selected", len(s.Nodes))
	if len(s.Edges) > 0 {
		text += fmt.Sprintf(", %d edges", len(s.Edges))
	}
	ui.Text(c, text).FontSize(14).Bold()
	muted(c, "Drag the header of any selected node to move them together. Delete removes the selection; Shift/Ctrl+click adds or removes a node.")
	ui.Divider(c)
	heading(c, "SELECTED")
	for _, id := range s.Nodes {
		if n := a.graph.Node(id); n != nil {
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
				dot(c, a.meta[id].col)
				ui.Text(c, n.Title).FontSize(12)
				ui.Box(c).Grow(1)
				ui.Text(c, a.meta[id].name).FontSize(11).TextColor(subtle)
			})
		}
	}
	ui.Divider(c)
	if ui.Button(c, "Delete selection").FillWidth().Clicked() {
		a.editor.DeleteSelection()
	}
}

// nodeInspector：標題、類別，以及完整設定（與節點內的控制項共用同一份狀態，編輯即時生效）。
func (a *app) nodeInspector(c *ui.Context, n *mygoflow.Node) {
	cat := a.meta[n.ID]
	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
		dot(c, cat.col)
		ui.Text(c, cat.name).FontSize(12).Bold()
		ui.Box(c).Grow(1)
		ui.Text(c, string(n.ID)).FontSize(11).TextColor(subtle)
	})
	textRow(c, "Title", &n.Title, "Node title")
	ui.Divider(c)
	heading(c, "SETTINGS")
	switch s := n.Data.(type) {
	case *promptState:
		areaRow(c, "System prompt", &s.system)
		textRow(c, "Instruction", &s.text, "What should the model do?")
		selectRow(c, "Tone", &s.tone, "Concise", "Friendly", "Formal")
		selectRow(c, "Language", &s.lang, "English", "Chinese (Traditional)", "Japanese")
	case *retrieverState:
		selectRow(c, "Source", &s.source, "Docs", "Wiki", "Web")
		slider(c, "Top-k", "%.0f", &s.topK, 1, 10)
		slider(c, "Min score", "%.2f", &s.minScore, 0, 1)
		slider(c, "Chunk size", "%.0f", &s.chunk, 128, 2048)
		switchRow(c, "Rerank results", &s.rerank)
	case *modelState:
		selectRow(c, "Model", &s.model, "mygo-model", "claude-haiku", "gpt-mini")
		slider(c, "Temperature", "%.2f", &s.temp, 0, 2)
		slider(c, "Top-p", "%.2f", &s.topP, 0, 1)
		slider(c, "Max tokens", "%.0f", &s.tokens, 256, 4096)
		areaRow(c, "System prompt", &s.system)
		textRow(c, "Stop sequences", &s.stop, "e.g. ###")
		switchRow(c, "Stream response", &s.stream)
	case *guardState:
		switchRow(c, "Redact PII", &s.pii)
		selectRow(c, "Mode", &s.mode, "Redact", "Block", "Flag")
		slider(c, "Threshold", "%.2f", &s.threshold, 0, 1)
		textRow(c, "Blocklist", &s.blocklist, "comma separated")
	case *loggerState:
		switchRow(c, "Write logs", &s.enabled)
		selectRow(c, "Level", &s.level, "debug", "info", "warn")
		selectRow(c, "Sink", &s.sink, "stdout", "file", "remote")
		slider(c, "Sampling", "%.2f", &s.sample, 0, 1)
	case *outputState:
		selectRow(c, "Format", &s.format, "Markdown", "Plain", "JSON")
		reply, m := a.reply()
		field(c, "Preview", "", func() {
			ui.Box(c).FillWidth().Padding(8).Radius(6).Background(c.Theme().Background).Children(func() {
				ui.Text(c, reply).FontSize(12).Wrap()
			})
		})
		field(c, "Token budget", fmt.Sprintf("%d / 4096", int(m.tokens)), func() {
			ui.Progress(c, m.tokens/4096).TextColor(colMetrics).FillWidth()
		})
	}
	ui.Divider(c)
	if ui.Button(c, "Delete node").FillWidth().Clicked() {
		a.editor.DeleteSelection()
	}
}

var arrowNames = []string{"None", "End", "Start", "Both"}

// edgeInspector：邊的來源/目標埠、資料型別、標籤與箭頭（標籤/箭頭經 SetEdgeLabel/SetEdgeArrow，可 undo）。
func (a *app) edgeInspector(c *ui.Context, ed *mygoflow.Edge) {
	if a.edgeBufID != ed.ID { // 換了一條邊：把緩衝同步成它的標籤
		a.edgeBufID, a.edgeBuf = ed.ID, ed.Label
	}
	endpoint := func(r mygoflow.PortRef, out bool) string {
		n := a.graph.Node(r.Node)
		if n == nil {
			return string(r.Node)
		}
		ports := n.Inputs
		if out {
			ports = n.Outputs
		}
		for _, p := range ports {
			if p.ID == r.Port {
				return n.Title + " · " + p.Label
			}
		}
		return n.Title
	}
	col := portColor(&a.graph, ed.From, true)
	row := func(label, value string, c0 *ui.Color) {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, label).FontSize(11).TextColor(subtle).Width(44)
			if c0 != nil {
				dot(c, *c0)
			}
			ui.Text(c, value).FontSize(12)
		})
	}
	row("From", endpoint(ed.From, true), nil)
	row("To", endpoint(ed.To, false), nil)
	row("Type", typeName(col), &col)
	ui.Divider(c)
	heading(c, "APPEARANCE")
	field(c, "Label", "", func() {
		if ui.TextInput(c, &a.edgeBuf).Placeholder("e.g. top-k").FillWidth().Changed() {
			a.editor.SetEdgeLabel(ed.ID, a.edgeBuf)
		}
	})
	arrow := arrowNames[ed.Arrow]
	field(c, "Arrow", "", func() {
		if ui.Select(c, &arrow, arrowNames).FillWidth().Changed() {
			for i, n := range arrowNames {
				if n == arrow {
					a.editor.SetEdgeArrow(ed.ID, mygoflow.ArrowKind(i))
				}
			}
		}
	})
	pathNames := append([]string{"Default"}, edgeTypeNames...) // index == int(EdgeType): Default, Bezier, Straight, Step, Smooth step
	pathSel := pathNames[ed.Path]
	field(c, "Path", "", func() {
		if ui.Select(c, &pathSel, pathNames).FillWidth().Changed() {
			for i, n := range pathNames {
				if n == pathSel {
					a.editor.SetEdgePath(ed.ID, mygoflow.EdgeType(i))
				}
			}
		}
	})
	dashed, animated := ed.Dash != [2]float32{}, ed.Animated
	if switchRow(c, "Dashed", &dashed) {
		dash := [2]float32{}
		if dashed {
			dash = mygoflow.DashDashed
		}
		a.editor.SetEdgeDash(ed.ID, dash) // undoable
	}
	if switchRow(c, "Animated", &animated) {
		a.editor.SetEdgeAnimated(ed.ID, animated) // undoable
	}
	ui.Divider(c)
	if ui.Button(c, "Delete edge").FillWidth().Clicked() {
		a.editor.DeleteSelection()
	}
}
