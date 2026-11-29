# mygoflow

[English](README.md) | [繁體中文](README.zh-TW.md) | **简体中文**

![mygoflow 示例：AI 工作流编辑器](docs/screenshot.png)

[MyGo](https://github.com/egoist/mygo) 原生 UI（GPU 自绘、无 webview）的**节点编辑器**库，概念类似 React Flow：可平移、缩放的画布，可放入任意 widget 的节点，贝塞尔曲线边与拖拽连线。

> **状态：实验性（v0.x）。** 目前只针对 MyGo **v0.10.0** 开发和测试，MyGo 本身也是 0.x，API 可能变动。已在 Windows 上用 headless `ui.Tester` 和真实鼠标操作验证；触控板手势、macOS、Linux 尚未实测。详见 [docs/API.md](docs/API.md) 的“已知限制”。

## 安装

```sh
go get github.com/sao-coding/mygoflow
```

```go
import "github.com/sao-coding/mygoflow"
```

需要 Go 1.27.4 及以上和 MyGo v0.10.0（`github.com/egoist/mygo`）。无 cgo、无 webview。

## 快速开始

状态（`Graph`、`Viewport`）由你持有，`Editor` 会就地修改，并通过回调和可逆的 `Change` 通知你。以下代码由 [`example_test.go`](example_test.go) 做编译检查。

```go
graph := &mygoflow.Graph{}
graph.AddNode(&mygoflow.Node{ID: "a", Title: "A", X: 40, Y: 60, Outputs: []mygoflow.Port{{ID: "out"}}})
graph.AddNode(&mygoflow.Node{ID: "b", Title: "B", X: 360, Y: 120, Inputs: []mygoflow.Port{{ID: "in"}}})
graph.AddEdge(&mygoflow.Edge{From: mygoflow.PortRef{Node: "a", Port: "out"}, To: mygoflow.PortRef{Node: "b", Port: "in"}, Arrow: mygoflow.ArrowEnd})
viewport := &mygoflow.Viewport{}

editor := mygoflow.NewEditor(graph, viewport)
editor.History = &mygoflow.History{} // 可选：Ctrl+Z / Ctrl+Y
editor.Content = func(c *ui.Context, n *mygoflow.Node) {
	ui.Text(c, "节点里可以放任何 ui widget")
}
editor.OnConnect = func(e *mygoflow.Edge) { /* 同步到你的存储层 */ }

// 在窗口的 view 函数里每帧调用一次：
content := ui.View(func(c *ui.Context) { editor.View(c) })
```

## 功能

- 平移（拖拽、滚动）、缩放（pinch、Ctrl+滚轮；以光标为锚点、有上下限）、`FitView`
- 节点内可放真实 widget（Button、TextInput…）；节点尺寸可自动贴合内容或固定
- 贝塞尔曲线边、拖拽连线（含反向）、连线验证、边改接、边选中
- 边标签、箭头、端口标签
- 多选（Shift/Ctrl 点击、框选）、群组拖拽、Delete 删除
- 可逆的 `Change` 变更流（`OnChange`）和可选的 `History`（undo/redo）
- 网格吸附、minimap、背景网格、视口裁剪（可处理数千节点）

完整 API：[docs/API.md](docs/API.md)。

## 运行示例

```sh
cd examples/basic
go tool mygo dev
```

示例与库在同一个 Go module 中，因此可直接在 `examples/basic` 内使用 `go tool mygo`。

示例是“AI 工作流”编辑器（Prompt → 知识库 → 语言模型 → 安全过滤 → 输出）：节点内是真实的 Select、Slider、Switch、TextInput，输出节点的预览会实时反映上游设置。端口和边按数据类型着色（且只能连接相同类型），节点标题栏按类别着色；工具栏有 Undo/Redo、缩放百分比、Fit、Snap。

## 开发

```sh
go build ./... && go vet ./... && go test ./...
```

测试使用 headless `ui.Tester`，无需打开窗口。

## 许可证

[MIT](LICENSE)。
