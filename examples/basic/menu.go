package main

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"github.com/sao-coding/mygoflow"
)

// 右鍵選單與「拉線到空白處新增節點」。選單內容全部是使用者程式碼；函式庫只負責何時、何處顯示。

const nodeW = 232 // 節點寬度固定、高度自動貼合內容

// nodeKind 是選單可新增的節點種類。
type nodeKind struct {
	title   string
	cat     category
	data    func() any
	in, out []mygoflow.Port
}

var nodeKinds = []nodeKind{
	{"Prompt", catInput, func() any { return &promptState{"", "Concise", "English", ""} },
		nil, []mygoflow.Port{port("text", "text", colText)}},
	{"Knowledge base", catData, func() any { return &retrieverState{"Docs", 5, true, 0.35, 512} },
		nil, []mygoflow.Port{port("docs", "documents", colDocs)}},
	{"Safety filter", catSafety, func() any { return &guardState{true, 0.8, "Redact", ""} },
		[]mygoflow.Port{port("in", "text", colText)}, []mygoflow.Port{port("out", "safe text", colText)}},
	{"Observability", catOps, func() any { return &loggerState{true, "info", "stdout", 0.25} },
		[]mygoflow.Port{port("in", "metrics", colMetrics)}, nil},
	{"Output", catOutput, func() any { return &outputState{"Markdown"} },
		[]mygoflow.Port{port("in", "text", colText)}, nil},
}

// newNode 建立（尚未加入圖中的）節點。
func (a *app) newNode(k nodeKind, x, y float32) *mygoflow.Node {
	var id mygoflow.ID
	for i := 1; ; i++ {
		if id = mygoflow.ID(fmt.Sprintf("n%d", i)); a.meta[id].name == "" {
			break
		}
	}
	a.meta[id] = k.cat // 刪除後仍保留，undo 才畫得出類別
	return &mygoflow.Node{ID: id, Type: "ai", Title: k.title, Color: k.cat.col, X: x, Y: y, W: nodeW,
		Inputs: append([]mygoflow.Port(nil), k.in...), Outputs: append([]mygoflow.Port(nil), k.out...), Data: k.data()}
}

func (a *app) nodeMenu(m *ui.Menu, n *mygoflow.Node, _, _ float32) {
	if m.Item("Delete node").Chosen() {
		a.editor.SelectNode(n.ID)
		a.editor.DeleteSelection()
	}
}

func (a *app) edgeMenu(m *ui.Menu, ed *mygoflow.Edge, _, _ float32) {
	if m.Item("Animated").Checked(ed.Animated).Chosen() {
		a.editor.SetEdgeAnimated(ed.ID, !ed.Animated)
	}
	if m.Item("Delete edge").Chosen() {
		a.editor.SelectEdge(ed.ID)
		a.editor.DeleteSelection()
	}
}

func (a *app) paneMenu(m *ui.Menu, gx, gy float32) {
	m.Submenu("Add node", func(m *ui.Menu) {
		for _, k := range nodeKinds {
			if m.Item(k.title).Chosen() {
				c := mygoflow.Change{Kind: mygoflow.ChangeAddNode, Node: a.newNode(k, gx, gy), Index: len(a.graph.Nodes)}
				a.editor.ApplyChange(c)
				a.history.Push(c) // ApplyChange 不進 History
				a.editor.SelectNode(c.Node.ID)
			}
		}
	})
	if m.Item("Fit view").Chosen() {
		a.editor.FitView(48)
	}
}

// connectMenu 列出能接上被拖曳的埠的節點種類（同資料型別）。
func (a *app) connectMenu(m *ui.Menu, from mygoflow.PortRef, out bool, gx, gy float32) {
	col := portColor(&a.graph, from, out)
	for _, k := range nodeKinds {
		ports, x := k.in, gx
		if !out { // 從輸入埠拉出：新節點放在放開處左側
			ports, x = k.out, gx-nodeW
		}
		for _, p := range ports {
			if p.Color != col {
				continue
			}
			if m.Item("Add " + k.title).Chosen() {
				n := a.newNode(k, x, gy)
				if _, err := a.editor.AddConnectedNode(n, p.ID, from, out); err == nil {
					a.editor.SelectNode(n.ID)
				}
			}
			break
		}
	}
}
