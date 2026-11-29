# mygoflow

[English](README.md) | **繁體中文** | [简体中文](README.zh-CN.md)

![mygoflow 範例：AI 工作流程編輯器](docs/screenshot.png)

[MyGo](https://github.com/egoist/mygo) 原生 UI（GPU 自繪、無 webview）的**節點編輯器**函式庫，概念類似 React Flow：可平移、縮放的畫布，可放入任意 widget 的節點，貝茲曲線邊與拖曳連線。

> **狀態：實驗性（v0.x）。** 目前只針對 MyGo **v0.10.0** 開發與測試，MyGo 本身也是 0.x，API 可能變動。已在 Windows 上以 headless `ui.Tester` 與真實滑鼠操作驗證；觸控板手勢、macOS、Linux 尚未實測。詳見 [docs/API.md](docs/API.md) 的「已知限制」。

## 安裝

```sh
go get github.com/sao-coding/mygoflow
```

```go
import "github.com/sao-coding/mygoflow"
```

需要 Go 1.27.4 以上與 MyGo v0.10.0（`github.com/egoist/mygo`）。無 cgo、無 webview。

## 快速開始

狀態（`Graph`、`Viewport`）由你持有，`Editor` 會就地修改，並透過回呼與可逆的 `Change` 通知你。以下程式碼由 [`example_test.go`](example_test.go) 做編譯檢查。

```go
graph := &mygoflow.Graph{}
graph.AddNode(&mygoflow.Node{ID: "a", Title: "A", X: 40, Y: 60, Outputs: []mygoflow.Port{{ID: "out"}}})
graph.AddNode(&mygoflow.Node{ID: "b", Title: "B", X: 360, Y: 120, Inputs: []mygoflow.Port{{ID: "in"}}})
graph.AddEdge(&mygoflow.Edge{From: mygoflow.PortRef{Node: "a", Port: "out"}, To: mygoflow.PortRef{Node: "b", Port: "in"}, Arrow: mygoflow.ArrowEnd})
viewport := &mygoflow.Viewport{}

editor := mygoflow.NewEditor(graph, viewport)
editor.History = &mygoflow.History{} // 選用：Ctrl+Z / Ctrl+Y
editor.Content = func(c *ui.Context, n *mygoflow.Node) {
	ui.Text(c, "節點裡可以放任何 ui widget")
}
editor.OnConnect = func(e *mygoflow.Edge) { /* 同步到你的儲存層 */ }

// 在視窗的 view 函式裡每幀呼叫一次：
content := ui.View(func(c *ui.Context) { editor.View(c) })
```

## 功能

- 平移（拖曳、捲動）、縮放（pinch、Ctrl+滾輪；以游標為錨點、有上下限）、`FitView`
- 節點內可放真實 widget（Button、TextInput…）；節點尺寸可自動貼合內容或固定
- 貝茲曲線邊、拖曳連線（含反向）、連線驗證、邊改接、邊選取
- 邊標籤、箭頭、埠標籤
- 多選（Shift/Ctrl 點擊、框選）、群組拖曳、Delete 刪除
- 可逆的 `Change` 變更串流（`OnChange`）與選用的 `History`（undo/redo）
- 對齊格線、minimap、背景格線、視口裁剪（可處理數千節點）

完整 API：[docs/API.md](docs/API.md)。

## 執行範例

```sh
cd examples/basic
go tool mygo dev
```

範例與函式庫在同一個 Go module，所以可直接在 `examples/basic` 內使用 `go tool mygo`。

範例是「AI 工作流程」編輯器（Prompt → 知識庫 → 語言模型 → 安全過濾 → 輸出）：節點內是真實的 Select、Slider、Switch、TextInput，輸出節點的預覽會即時反映上游設定。埠與邊依資料型別著色（且只能連相同型別），節點標題列依類別著色；工具列有 Undo/Redo、縮放百分比、Fit、Snap。

## 開發

```sh
go build ./... && go vet ./... && go test ./...
```

測試使用 headless `ui.Tester`，不需開啟視窗。

## 授權

[MIT](LICENSE)。
