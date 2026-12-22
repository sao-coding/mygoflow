package mygoflow_test

import (
	"github.com/egoist/mygo/ui"

	"github.com/sao-coding/mygoflow"
)

// ExampleEditor 是 README 最小用法的編譯檢查版本（沒有 Output 註解，只編譯不執行）。
func ExampleEditor() {
	// 使用者持有狀態：Graph 與 Viewport。
	graph := &mygoflow.Graph{}
	graph.AddNode(&mygoflow.Node{ID: "a", Title: "A", X: 40, Y: 60, Outputs: []mygoflow.Port{{ID: "out"}}})
	graph.AddNode(&mygoflow.Node{ID: "b", Title: "B", X: 360, Y: 120, Inputs: []mygoflow.Port{{ID: "in"}}})
	graph.AddEdge(&mygoflow.Edge{From: mygoflow.PortRef{Node: "a", Port: "out"}, To: mygoflow.PortRef{Node: "b", Port: "in"}, Arrow: mygoflow.ArrowEnd})
	viewport := &mygoflow.Viewport{}

	editor := mygoflow.NewEditor(graph, viewport)
	editor.History = &mygoflow.History{} // 可選：Ctrl+Z / Ctrl+Y
	editor.Content = func(c *ui.Context, n *mygoflow.Node) {
		ui.Text(c, "任意 ui widget 都可以放在節點裡")
	}
	editor.OnConnect = func(e *mygoflow.Edge) { /* 同步到你的儲存層 */ }

	// 在視窗的 view 函式裡每幀呼叫：ui.View(func(c *ui.Context) { editor.View(c) })
	_ = ui.View(func(c *ui.Context) { editor.View(c) })
}

// ExampleNodeRenderer compiles the "Custom nodes" snippet of docs/API.md: a node type whose whole card interior is drawn
// with your own ui elements. The library still handles dragging (through Card.Drag), selection, ports and edges.
func ExampleNodeRenderer() {
	graph := &mygoflow.Graph{}
	graph.AddNode(&mygoflow.Node{
		ID: "t", Type: "table", Title: "users", X: 40, Y: 40, W: 220,
		// Anchor ports to rows of your own layout: SideBoth picks the nearer side per edge, Y is measured from the node top.
		Outputs: []mygoflow.Port{{ID: "team_id", Side: mygoflow.SideBoth, Y: 36 + 26*1 + 13, Hidden: true}},
	})
	editor := mygoflow.NewEditor(graph, &mygoflow.Viewport{})

	// Optional: change the card the library draws around your content (or make it fully transparent).
	editor.NodeStyle = mygoflow.NodeStyle{Radius: 8, Header: mygoflow.HeaderNone}
	editor.NodeStyle.Border = ui.RGB(70, 76, 94)

	editor.NodeTypes = map[string]mygoflow.NodeRenderer{
		"table": func(c *ui.Context, n *mygoflow.Node, card *mygoflow.Card) {
			ui.Column(c).FillWidth().Children(func() {
				// The drag handle: pressing it moves the node (the whole selection when several nodes are selected).
				card.Drag(ui.Box(c).FillWidth().Height(36).PaddingX(12)).Children(func() {
					ui.Text(c, n.Title).Bold()
				})
				ui.Row(c).FillWidth().Height(26).PaddingX(12).Children(func() { ui.Text(c, "id") })
				ui.Row(c).FillWidth().Height(26).PaddingX(12).Children(func() { ui.Text(c, "team_id") })
				if card.Selected() {
					ui.Text(c, "selected")
				}
			})
		},
	}
	_ = ui.View(func(c *ui.Context) { editor.View(c) })
}

// ExampleEditor_OpenNodeSearch compiles the "Node search and quick-add" snippet of the README.
func ExampleEditor_OpenNodeSearch() {
	editor := mygoflow.NewEditor(&mygoflow.Graph{}, &mygoflow.Viewport{})
	editor.NodeCatalog = []mygoflow.NodeTemplate{
		{Name: "HTTP request", Keywords: []string{"fetch", "api"}, New: func() *mygoflow.Node {
			return &mygoflow.Node{Title: "HTTP request"} // an empty ID is generated
		}},
	}
	_ = ui.View(func(c *ui.Context) {
		c.OnShortcut(ui.Cmd, ui.KeyK, editor.OpenNodeSearch) // Ctrl+K, Cmd+K on macOS
		c.OnShortcut(ui.Cmd|ui.Shift, ui.KeyA, func() { editor.OpenQuickAdd() })
		editor.View(c)
	})
}
