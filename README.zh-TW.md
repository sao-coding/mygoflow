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
- 視口控制，可帶動畫（`FitViewNodes`、`CenterOnNode`、`SetCenter`、`FitBounds`）、平移範圍限制、節點工具列
- 節點搜尋與快速新增（quick-add）面板，支援鍵盤與滑鼠；快捷鍵或按鈕由 app 自行綁定
- 畫布上的浮層面板（Panel，可放任意 widget）與內建控制列（縮放、FitView、鎖定）
- 節點內可放真實 widget（Button、TextInput…）；節點尺寸可自動貼合內容或固定
- 邊上可放真實 widget（`Editor.EdgeContent`），例如路徑中點的刪除或插入按鈕
- 邊路徑型態（貝茲、直線、折線、圓角折線）、拖曳連線（含反向）、連線驗證、邊改接、邊選取、自我參照
- 虛線與動畫邊、邊標籤、箭頭與 ER 基數記號（一／多／零或一／零或多）、埠標籤
- 埠可放在節點上下左右四邊（上下緣適合縱向流程），可釘在內容的某一列，並自動選邊（左右或四邊）
- 乾淨的預設節點卡片（深色／淺色）、`NodeStyle` 樣式（編輯器與逐節點）、自訂節點類型（`Editor.NodeTypes`，整張卡片自己畫）
- 子流程：子節點以父節點為原點定位、支援巢狀、`ExtentParent` 限制範圍、整組刪除與復原
- 節點縮放：角落與邊緣把手、最小尺寸、可 undo/redo
- 全域節點範圍限制，以及逐節點的 `NoDrag` / `NoSelect` / `NoDelete`
- 多選（Shift/Ctrl 點擊、框選）、群組拖曳、Delete 刪除
- 可逆的 `Change` 變更串流（`OnChange`）與選用的 `History`（undo/redo）
- 對齊格線、minimap、背景格線、視口裁剪（可處理數千節點）

完整 API：[docs/API.md](docs/API.md)。

## 範例

兩個範例都與函式庫在同一個 Go module，所以可直接在各自的目錄內使用 `go tool mygo`。

### 含 inspector 側欄的 AI 工作流程編輯器 — [`examples/basic`](examples/basic)

![AI 工作流程編輯器](docs/screenshot.png)

```sh
cd examples/basic
go tool mygo dev
```

Prompt → 知識庫 → 語言模型 → 安全過濾 → 輸出。節點保持緊湊、只放最常用的控制項（Select、Slider、Switch、TextInput）；完整設定在右側固定寬度的 **inspector 側欄**（標題、類別、所有欄位，編輯即時作用在同一份狀態）。多選顯示摘要、無選取顯示整張圖摘要、選取邊則顯示來源/目標、型別、標籤與箭頭。輸出節點的預覽即時反映上游設定。埠與邊依資料型別著色（且只能連相同型別），節點標題列依類別著色；工具列有 Undo/Redo、縮放百分比、Fit、Snap。

### 資料庫 ER 圖 — [`examples/erd`](examples/erd)

![ER 圖](docs/erd.png)

```sh
cd examples/erd
go tool mygo dev
```

6 張資料表，每張一個節點、每個欄位一列（PK/FK 徽章、型別、可為 NULL 標記）。外鍵是從 FK 那一列連到被參照 PK 那一列的邊，標籤 `1:N`，箭頭指向被參照的表。埠固定在各列（`Port.Y`），並依兩表相對位置自動選左或右側（`Port.Side`），所以拖動資料表時邊會換邊、仍精準落在正確的列。圖為唯讀（`Editor.ReadOnly`）。

## 開發

```sh
go build ./... && go vet ./... && go test ./...
```

測試使用 headless `ui.Tester`，不需開啟視窗。

## 授權

[MIT](LICENSE)。
