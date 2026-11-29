# API reference

Package `github.com/sao-coding/mygoflow`. Built against MyGo v0.10.0.

Example: [`examples/basic`](../examples/basic).

## Concepts

You own the `Graph` and `Viewport`; both are plain data you can serialize or modify. Transient state (selection, drag, connection preview, measured sizes) lives inside the `Editor`.

The `Editor` mutates your `Graph` and `Viewport` in place, then calls the matching `On*` callback. Changes you make yourself (`Graph.AddNode`, `Graph.AddEdge`, assigning fields) fire no callbacks and are not recorded in history.

`OnChange(Change)` is the complete, reversible stream of edits. It fires for committed user actions (one drag = one change) and for anything applied through `Undo`, `Redo` or `ApplyChange`. Use it to sync a backend, drive your own undo, or collaborate. `History` is the built-in, optional implementation on top of it.

## Data types

```go
type ID string

type Port struct {
    ID, Label string // non-empty Label switches the node to row layout
    Color     color  // zero = Style.Port
}

type PortRef struct {
    Node ID
    Port string
}

type Node struct {
    ID     ID
    Title  string
    X, Y   float32 // graph coordinates
    W, H   float32 // 0 = fit content on that axis; >0 = fixed (either axis alone is fine)
    Inputs, Outputs []Port
    Color  color   // header color; zero = Style.Header
    Data   any     // yours
}

type Edge struct {
    ID       ID
    From, To PortRef // From = output port, To = input port
    Label    string
    Arrow    ArrowKind // ArrowNone, ArrowEnd, ArrowStart, ArrowBoth
    Color    color     // zero = source port's Color, then Style.Edge
}

type Graph struct {
    Nodes []*Node
    Edges []*Edge
}

type Viewport struct {
    PanX, PanY, Zoom float32 // screen = graph * Zoom + Pan
}

type Selection struct {
    Nodes, Edges []ID // methods: HasNode, HasEdge, Empty
}
```

`Graph` methods: `Node(id)`, `Edge(id)`, `AddNode(*Node)`, `AddEdge(*Edge)`, `NextEdgeID()`, `Apply(Change)`.

## Editor

```go
func NewEditor(g *Graph, vp *Viewport) *Editor
func (e *Editor) View(c *ui.Context) // call every frame; fills its parent
```

### Behavior

| Field | Meaning |
|---|---|
| `Content func(c, n)` | Renders the body of a node. Any `ui` widget works. |
| `History *History` | Enables undo/redo shortcuts. |
| `CanConnect` | Connection validator. |
| `InitEdge func(*Edge)` | Sets defaults (label, arrow) on new connections. |
| `MinZoom`, `MaxZoom`, `ZoomSpeed` | Zoom limits and wheel sensitivity. |
| `SnapGrid` | Snap node positions to this many graph units; 0 = off. |
| `PortSnap`, `HitTolerance` | Connection snap radius and edge hit tolerance, in screen px. |
| `DisableCull`, `DisableGrid` | Turn off viewport culling / background grid. |

### Layout and appearance

| Field | Default / note |
|---|---|
| `Style` | Colors: `Header`, `Port`, `Edge`, `Grid`, `NodeBorder`, `NodeShadow`, `MinimapBorder`, `EdgeLabel`, `EdgeLabelBackground`, `PortLabel`. A transparent border/shadow turns it off. |
| `NodeRadius`, `EdgeWidth` | 10, 2 |
| `HeaderHeight`, `PortRadius` | Node header height, port dot radius. |
| `PortRowHeight`, `PortLabelSize` | 22, 12 (row layout when any port has a label) |
| `EdgeLabelSize`, `EdgeLabelMinZoom` | 12, 0.4 (labels are hidden below this zoom) |
| `ArrowSize` | 10 graph units; scales with zoom |
| `DefaultWidth`, `DefaultHeight`, `MinNodeWidth` | Size used before a node has been measured, and its lower bound |
| `GridDots` | Dot grid (default) or line grid |
| `GridCache` | Optional cached grid image; off by default |
| `Minimap`, `MinimapSize`, `MinimapCache` | Minimap in the bottom-right corner |

### Callbacks

| Callback | Fires |
|---|---|
| `OnNodeMoved` | On every drag step |
| `OnConnect(e)` | A new edge was made |
| `OnEdgeRemoved`, `OnNodeRemoved` | After deletion |
| `OnEdgeReconnected(e, old)` | An edge endpoint was moved to another port |
| `OnEdgeDropped(e) (remove bool)` | A reconnect drag was released on empty space. Unset or `true` deletes the edge; `false` restores it. |
| `OnSelectionChange` | Selection changed |
| `OnViewportChange` | Pan or zoom changed |
| `OnChange(Change)` | Any committed, reversible change |

Undo and redo fire only `OnChange`, not the interaction callbacks.

### Methods

- Selection: `Selection()`, `SelectNode`, `SelectEdge`, `SelectNodes`, `ToggleNode`, `ToggleEdge`, `ClearSelection`, `DeleteSelection`
- History: `Undo()`, `Redo()`, `ApplyChange(c)`
- Edge editing: `SetEdgeLabel(id, s)`, `SetEdgeArrow(id, k)` (both reversible and recorded)
- Viewport: `FitView(pad)`, `ZoomBy(factor)` (anchored at canvas center), `CanvasSize()`
- Geometry: `NodeSize(n)`, `ScreenToGraph`, `GraphToScreen`, `Origin()`, `BuiltNodes()`

`ScreenToGraph` and `GraphToScreen` use canvas-local coordinates. `Origin()` is the canvas's top-left in window coordinates; add it to convert.

## Changes and history

```go
type Change struct {
    Kind  ChangeKind
    Moves []Move
    Edge, Old Edge
    Node  *Node
    Index int
    Batch []Change
}
func (c Change) Inverse() Change
```

`Kind` is one of `ChangeMove`, `AddEdge`, `RemoveEdge`, `AddNode`, `RemoveNode`, `Reconnect`, `ChangeEditEdge`, `Batch`.

Deleting a selection is committed as a single `Batch` (edges first, then nodes). Each removal records its original index, so undo restores the original order. `Change.Edge` is a full snapshot, so undoing an edge deletion keeps its label, arrow and color.

`History{Limit int}` offers `Push`, `CanUndo`, `CanRedo`, `Clear`. A new action clears the redo stack.

## Interaction

| Action | Input |
|---|---|
| Pan | Drag empty canvas; scroll (without Ctrl), including over nodes |
| Zoom | Pinch; Ctrl+scroll. Anchored at the cursor, clamped to `MinZoom`/`MaxZoom` |
| Move node | Drag the header. All selected nodes move together; `SnapGrid` snaps the dragged node |
| Select | Click. Shift/Ctrl+click toggles. Shift+drag on empty space box-selects (Shift+Ctrl adds). A plain click collapses to a single selection |
| Connect | Drag from any port, output to input or input to output. Releasing within `PortSnap/Zoom` of a port of the opposite kind connects |
| Reconnect | Select an edge (its endpoints show ring handles), then drag an endpoint to another port. Releasing on empty space calls `OnEdgeDropped` |
| Delete | Delete / Backspace. Removes selected nodes with their edges |
| Undo / redo | Ctrl+Z, Ctrl+Y, Ctrl+Shift+Z (Cmd on macOS). Needs `Editor.History` |
| Minimap | `Minimap = true`. Click or drag to move the viewport center |

Clicking on a node's body focuses the node (so Delete works) without stealing focus from widgets inside it.

## Rendering notes

**Node size.** An axis with `W`/`H` = 0 is measured from the previous frame's layout, so the first frame uses `DefaultWidth/Height` and a size change costs one extra frame. Fixed values skip measurement.

**Port labels.** If any port on a node has a `Label`, the node uses row layout: below the header, row *i* holds input *i* on the left and output *i* on the right, each `PortRowHeight` tall. Labels count toward auto-size. When inputs and outputs differ in number, the extra side stays empty.

**Edges.**
- Edge color falls back to the source port's `Color`, then `Style.Edge`. A selected edge is drawn with a soft glow and thicker stroke, keeping its color.
- Labels sit at the curve midpoint at a fixed screen font size and hide below `EdgeLabelMinZoom`. Clicking the label selects the edge.
- Arrowheads are filled triangles that scale with zoom. The tip touches the port edge and the stroke ends at the arrow base. Curves too short to fit an arrow draw without one. Arrowheads do not affect hit testing.

**Minimap.** The mapped world is the bounding box of the nodes only, so panning does not rescale it. Nodes that have never been drawn use the default size until they are first measured.

## Known limitations

- Not tested: real trackpad pinch, Windows precision-touchpad scrolling, real Ctrl+wheel and Shift+drag (the headless tester cannot inject them), IME candidate windows, macOS, Linux, mobile, and any interaction in a real window (only static rendering has been checked there).
- `ZoomSpeed` (default 0.01) has not been tuned against real wheel steps.
- Edge labels are single-line, cannot be edited in place (use `SetEdgeLabel`), and overlapping labels are not separated. CJK/RTL text has not been tested.
- Only one reconnect handle is shown at a time (single selected edge).
- There is no port type system; use `CanConnect`.
- Edge hit testing is O(edges) per click, with a bounding-box pre-filter. Thousands of edges and real GPU frame times have not been measured.
- The minimap ignores zoom gestures over it.
- `GridCache` looks blurry at fractional pan offsets and on high-DPI displays, so it is off by default.
- MyGo v0.10.0 is 0.x; its API may change.
