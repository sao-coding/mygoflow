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
- 视口控制，可带动画（`FitViewNodes`、`CenterOnNode`、`SetCenter`、`FitBounds`）、平移范围限制、节点工具栏
- 节点搜索与快速新增（quick-add）面板，支持键盘与鼠标；快捷键或按钮由 app 自行绑定
- 画布上的浮层面板（Panel，可放任意 widget）与内置控制栏（缩放、FitView、锁定）
- 节点内可放真实 widget（Button、TextInput…）；节点尺寸可自动贴合内容或固定
- 边上可放真实 widget（`Editor.EdgeContent`），例如路径中点的删除或插入按钮
- 边路径类型（贝塞尔、直线、折线、圆角折线）、拖拽连线（含反向）、连线验证、边改接、边选中、自引用
- 虚线与动画边、边标签、箭头与 ER 基数标记（一／多／零或一／零或多）、端口标签
- 端口可放在节点上下左右四边（上下缘适合纵向流程），可固定在内容的某一行，并自动选边（左右或四边）
- 干净的默认节点卡片（深色／浅色）、`NodeStyle` 样式（编辑器与逐节点）、自定义节点类型（`Editor.NodeTypes`，整张卡片自己画）
- 子流程：子节点以父节点为原点定位、支持嵌套、`ExtentParent` 限制范围、整组删除与撤销
- 节点缩放：角落与边缘把手、最小尺寸、可 undo/redo
- 全局节点范围限制，以及逐节点的 `NoDrag` / `NoSelect` / `NoDelete`
- 多选（Shift/Ctrl 点击、框选）、群组拖拽、Delete 删除
- 可逆的 `Change` 变更流（`OnChange`）和可选的 `History`（undo/redo）
- 网格吸附、minimap、背景网格、视口裁剪（可处理数千节点）

完整 API：[docs/API.md](docs/API.md)。

## 示例

两个示例都与库在同一个 Go module 中，因此可直接在各自目录内使用 `go tool mygo`。

### 带 inspector 侧栏的 AI 工作流编辑器 — [`examples/basic`](examples/basic)

![AI 工作流编辑器](docs/screenshot.png)

```sh
cd examples/basic
go tool mygo dev
```

Prompt → 知识库 → 语言模型 → 安全过滤 → 输出。节点保持紧凑，只放最常用的控件（Select、Slider、Switch、TextInput）；完整设置在右侧固定宽度的 **inspector 侧栏**（标题、类别、所有字段，编辑实时作用在同一份状态）。多选显示摘要、无选中显示整张图摘要、选中边则显示起点/终点、类型、标签和箭头。输出节点的预览实时反映上游设置。端口和边按数据类型着色（且只能连接相同类型），节点标题栏按类别着色；工具栏有 Undo/Redo、缩放百分比、Fit、Snap。

### 数据库 ER 图 — [`examples/erd`](examples/erd)

![ER 图](docs/erd.png)

```sh
cd examples/erd
go tool mygo dev
```

6 张数据表，每张一个节点、每个字段一行（PK/FK 徽章、类型、可为 NULL 标记）。外键是从 FK 那一行连到被引用 PK 那一行的边，标签 `1:N`，箭头指向被引用的表。端口固定在各行（`Port.Y`），并按两表相对位置自动选左或右侧（`Port.Side`），所以拖动数据表时边会换边、仍精准落在正确的行。图为只读（`Editor.ReadOnly`）。

## 开发

```sh
go build ./... && go vet ./... && go test ./...
```

测试使用 headless `ui.Tester`，无需打开窗口。

## 许可证

[MIT](LICENSE)。
