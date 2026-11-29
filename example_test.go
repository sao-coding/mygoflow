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
