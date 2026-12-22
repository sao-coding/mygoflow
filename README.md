# mygoflow

**English** | [繁體中文](README.zh-TW.md) | [简体中文](README.zh-CN.md)

![mygoflow example: an AI workflow editor](docs/screenshot.png)

A **node editor** library for [MyGo](https://github.com/egoist/mygo), the GPU-drawn native UI toolkit (no webview). Think React Flow: a pannable, zoomable canvas, nodes that can hold any widget, bezier edges, and drag-to-connect.

> **Status: experimental (v0.x).** Developed and tested against MyGo **v0.10.0** only; MyGo itself is 0.x, so its API may change. Verified on Windows with the headless `ui.Tester` and real mouse input. Real trackpad gestures, macOS and Linux have not been tested. See "Known limitations" in [docs/API.md](docs/API.md).

## Install

```sh
go get github.com/sao-coding/mygoflow
```

```go
import "github.com/sao-coding/mygoflow"
```

Requires Go 1.27.4+ and MyGo v0.10.0 (`github.com/egoist/mygo`). No cgo, no webview.

## Quick start

You own the state (`Graph`, `Viewport`). The `Editor` mutates it in place and reports through callbacks and reversible `Change` values. The snippet below is compile-checked by [`example_test.go`](example_test.go).

```go
graph := &mygoflow.Graph{}
graph.AddNode(&mygoflow.Node{ID: "a", Title: "A", X: 40, Y: 60, Outputs: []mygoflow.Port{{ID: "out"}}})
graph.AddNode(&mygoflow.Node{ID: "b", Title: "B", X: 360, Y: 120, Inputs: []mygoflow.Port{{ID: "in"}}})
graph.AddEdge(&mygoflow.Edge{From: mygoflow.PortRef{Node: "a", Port: "out"}, To: mygoflow.PortRef{Node: "b", Port: "in"}, Arrow: mygoflow.ArrowEnd})
viewport := &mygoflow.Viewport{}

editor := mygoflow.NewEditor(graph, viewport)
editor.History = &mygoflow.History{} // optional: Ctrl+Z / Ctrl+Y
editor.Content = func(c *ui.Context, n *mygoflow.Node) {
	ui.Text(c, "any ui widget can go inside a node")
}
editor.OnConnect = func(e *mygoflow.Edge) { /* sync to your store */ }

// Call once per frame inside your window's view function:
content := ui.View(func(c *ui.Context) { editor.View(c) })
```

## Features

- Pan (drag, scroll), zoom (pinch, Ctrl+wheel; cursor-anchored, clamped), `FitView`
- Viewport control with optional animation (`FitViewNodes`, `CenterOnNode`, `SetCenter`, `FitBounds`), a translate extent, and a node toolbar
- Panels for your own widgets on the canvas, and built-in controls (zoom, fit view, lock)
- Node search and a quick-add palette (keyboard and mouse), opened by your own shortcut or button
- Real widgets inside nodes (Button, TextInput, ...); node size auto-fits its content or is fixed
- Real widgets on edges (`Editor.EdgeContent`), such as a delete or insert button at the path midpoint
- Edge path types (bezier, straight, step, smooth step), drag-to-connect (including reverse), connection validation, edge reconnecting, edge selection, self-references
- Dashed and animated edges, edge labels, arrowheads and ER cardinality markers (one / many / zero-or-one / zero-or-many), port labels
- Ports on any of the four node edges (top/bottom for vertical layouts), anchored to rows of your content, with automatic side selection (left/right or all four)
- Clean default node cards (dark and light styles), a `NodeStyle` for per-editor and per-node styling, and custom node types (`Editor.NodeTypes`) where you draw the whole card
- Sub flows: child nodes with parent-relative positions, nesting, `ExtentParent`, delete and undo of whole groups
- Node resizing with corner and edge handles, minimum size, undo/redo
- A global node extent, and per-node `NoDrag` / `NoSelect` / `NoDelete`
- Multi-select (Shift/Ctrl+click, box select), group drag, Delete
- Reversible `Change` stream (`OnChange`) and an optional `History` (undo/redo)
- Snap-to-grid, minimap, background grid, viewport culling (thousands of nodes)

### Node search and quick-add

Neither has a default shortcut; bind your own in the view function:

```go
editor.NodeCatalog = []mygoflow.NodeTemplate{
	{Name: "HTTP request", Keywords: []string{"fetch", "api"}, New: func() *mygoflow.Node {
		return &mygoflow.Node{Title: "HTTP request"} // an empty ID is generated
	}},
}

content := ui.View(func(c *ui.Context) {
	c.OnShortcut(ui.Cmd, ui.KeyK, editor.OpenNodeSearch) // Ctrl+K, Cmd+K on macOS
	c.OnShortcut(ui.Cmd|ui.Shift, ui.KeyA, func() { editor.OpenQuickAdd() })
	editor.View(c)
})
```

Full reference: [docs/API.md](docs/API.md).

## Examples

Both examples live in the same Go module as the library, so `go tool mygo` works from inside each directory.

### AI workflow editor with an inspector sidebar — [`examples/basic`](examples/basic)

![AI workflow editor](docs/screenshot.png)

```sh
cd examples/basic
go tool mygo dev
```

Prompt → Knowledge base → Language model → Safety filter → Output. Nodes stay compact and hold only the most-used controls (Select, Slider, Switch, TextInput); the full settings live in a fixed-width **inspector** on the right (title, category, every field, and live edits to the same state). Multi-select shows a summary, an empty selection shows the graph summary, and a selected edge shows its endpoints, type, label and arrow. The output node's preview reflects upstream settings live. Ports and edges are colored by data type (and only same-type ports can connect); node headers are colored by category. The toolbar has Undo/Redo, zoom percentage, Fit and Snap.

### Database ER diagram — [`examples/erd`](examples/erd)

![ER diagram](docs/erd.png)

```sh
cd examples/erd
go tool mygo dev
```

Six tables, one node each and one row per column (PK/FK badges, type, nullable marker). Foreign keys are edges from the FK row to the referenced PK row, labelled `1:N`, with arrows toward the referenced table. Ports are anchored to rows (`Port.Y`) and pick the left or right side from the tables' relative positions (`Port.Side`), so edges flip sides and still land on the right row when you drag a table. The diagram is read-only (`Editor.ReadOnly`).

## Development

```sh
go build ./... && go vet ./... && go test ./...
```

Tests use the headless `ui.Tester`; no window is opened.

## License

[MIT](LICENSE).
