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
- Real widgets inside nodes (Button, TextInput, ...); node size auto-fits its content or is fixed
- Bezier edges, drag-to-connect (including reverse), connection validation, edge reconnecting, edge selection
- Edge labels, arrowheads, port labels
- Multi-select (Shift/Ctrl+click, box select), group drag, Delete
- Reversible `Change` stream (`OnChange`) and an optional `History` (undo/redo)
- Snap-to-grid, minimap, background grid, viewport culling (thousands of nodes)

Full reference: [docs/API.md](docs/API.md).

## Run the example

```sh
cd examples/basic
go tool mygo dev
```

The example lives in the same Go module as the library, so `go tool mygo` works from inside `examples/basic`.

It is an "AI workflow" editor (Prompt → Knowledge base → Language model → Safety filter → Output). Nodes contain real Select, Slider, Switch and TextInput widgets, and the output node's preview reflects upstream settings live. Ports and edges are colored by data type (and only same-type ports can connect); node headers are colored by category. The toolbar has Undo/Redo, zoom percentage, Fit and Snap.

## Development

```sh
go build ./... && go vet ./... && go test ./...
```

Tests use the headless `ui.Tester`; no window is opened.

## License

[MIT](LICENSE).
