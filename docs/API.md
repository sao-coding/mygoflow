# API reference

Package `github.com/sao-coding/mygoflow`. Built against MyGo v0.10.0.

Examples: [`examples/basic`](../examples/basic) (AI workflow editor with an inspector sidebar) and [`examples/erd`](../examples/erd) (database ER diagram).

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
    Side      PortSide // SideAuto (inputs left, outputs right), SideLeft, SideRight, SideBoth (left or right per edge), SideTop, SideBottom, SideAll (any of the four per edge)
    Y         float32  // left/right edges, > 0: anchor the port Y graph units below the node top (e.g. a table column row)
    X         float32  // top/bottom edges, > 0: anchor the port X graph units right of the node's left edge
    Hidden    bool     // no dot, not draggable, but edges still attach at its position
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
    Color  color   // category color: a dot in the plain header, the bar in HeaderColored
    Type   string  // selects a custom renderer from Editor.NodeTypes; empty = built-in card
    Style  *NodeStyle // per-node override of Editor.NodeStyle (only the fields you set)
    Data   any     // yours
    ParentID ID     // non-empty: a child node; X, Y are relative to the parent's top-left
    Extent   Extent // ExtentNone (default) or ExtentParent: keep inside the parent
    Resizable bool  // show resize handles when selected (or Editor.NodesResizable)
    MinWidth, MinHeight float32 // resize lower bound; 0 = Editor.ResizeMinWidth/Height
    NoDrag, NoSelect, NoDelete bool // interaction limits; zero = allowed
}

type Edge struct {
    ID       ID
    From, To PortRef // From = output port, To = input port
    Label    string
    Arrow    ArrowKind // ArrowNone, ArrowEnd, ArrowStart, ArrowBoth
    Color    color     // zero = source port's Color, then Style.Edge
    StartMarker, EndMarker MarkerKind // MarkerNone/Arrow/One/Many/ZeroOrOne/ZeroOrMany; zero = derive from Arrow
    Path     EdgeType   // EdgeDefault (= Editor.EdgeType), EdgeBezier, EdgeStraight, EdgeStep, EdgeSmoothStep
    Radius   float32    // corner radius for EdgeSmoothStep; 0 = Editor.CornerRadius
    Dash     [2]float32 // {dash, gap} in screen px; zero = solid
    Animated bool       // dashes flow from source to target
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

`Graph` methods: `Node(id)`, `Edge(id)`, `AddNode(*Node)`, `AddEdge(*Edge)`, `NextEdgeID()`, `Apply(Change)`, `Incomers(id)`, `Outgoers(id)`, `ConnectedEdges(ids)`, `NodePosition(n)` (absolute graph position).

## Editor

```go
func NewEditor(g *Graph, vp *Viewport) *Editor
func (e *Editor) View(c *ui.Context) // call every frame; fills its parent
```

### Behavior

| Field | Meaning |
|---|---|
| `Content func(c, n)` | Renders the body of a node. Any `ui` widget works. |
| `EdgeContent func(c, edge)`, `HasEdgeContent func(edge) bool` | Widgets on edges (see "Edge widgets"). |
| `History *History` | Enables undo/redo shortcuts. |
| `CanConnect` | Connection validator. |
| `InitEdge func(*Edge)` | Sets defaults (label, arrow) on new connections. |
| `MinZoom`, `MaxZoom`, `ZoomSpeed` | Zoom limits and wheel sensitivity. |
| `SnapGrid` | Snap node positions to this many graph units; 0 = off. |
| `PortSnap`, `HitTolerance` | Connection snap radius and edge hit tolerance, in screen px. |
| `DisableCull`, `DisableGrid` | Turn off viewport culling / background grid. |
| `NodesResizable`, `ResizeMinWidth`, `ResizeMinHeight` | Resizing for every node (off) and the default lower bound (80 × 40), see "Resizing". |
| `NodeExtent` | Rectangle in graph coordinates that dragged and resized nodes stay inside; zero = none. |
| `GroupOpacity` | Alpha multiplier of the background of a node that has children (0.35), see "Sub flows". |
| `ElevateNodesOnSelect`, `ElevateEdgesOnSelect` | Render selected nodes / edges on top of unselected ones. |
| `AutoPanOnNodeDrag`, `AutoPanOnConnect` | Auto-pan the viewport when dragging a node or connection near canvas edges (`AutoPanMargin` default 30px, `AutoPanSpeed` default 12px). |

### Layout and appearance

| Field | Default / note |
|---|---|
| `Style` | Colors: `Header`, `Port`, `Edge`, `Grid`, `NodeBorder`, `NodeShadow`, `MinimapBorder`, `EdgeLabel`, `EdgeLabelBackground`, `PortLabel`. A transparent border/shadow turns it off. |
| `NodeRadius`, `EdgeWidth` | 6, 1.75 |
| `NodeStyle`, `NodeTypes` | Default card style (see "Node cards and styling") and the custom renderers by `Node.Type` (see "Custom nodes") |
| `EdgeType`, `CornerRadius` | Default path type (`EdgeBezier`) and the corner radius of `EdgeSmoothStep` (8) |
| `AnimationSpeed`, `AnimationFPS` | Animated-edge flow speed in screen px/s (40) and frame-rate cap (30) |
| `SideHysteresis` | Horizontal center distance (graph units) a `SideBoth` port needs before it changes side (24) |
| `HeaderHeight`, `PortRadius` | Node header height, port dot radius. |
| `BodyPadding`, `BodyGap` | 8, 6. Padding and gap of the content area under the header. Set both to 0 when content rows must be flush with the node edge (so `Port.Y` can be computed exactly). |
| `ReadOnly` | No connect, reconnect or delete; nodes can still be moved and selected, and pan/zoom work. For read-only diagrams. |
| `CanvasSize()` | Last measured canvas size in screen px. Updates when the window or a surrounding sidebar resizes the canvas; re-`FitView` on change. |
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
| `OnNodeDragStart`, `OnNodeDragStop` | When a node drag starts moving / finishes (not fired on plain click or cancel) |
| `OnNodeResize`, `OnNodeResizeStop` | While a resize changes the node / after it is committed (not on cancel) |
| `OnNodeClick`, `OnNodeDoubleClick`, `OnNodeContextMenu` | Left click, double-click, or right-click (`gx, gy`) on a node |
| `OnEdgeClick`, `OnEdgeDoubleClick`, `OnEdgeContextMenu` | Left click, double-click, or right-click (`gx, gy`) on an edge or its label |
| `OnPaneContextMenu` | Right-click (`gx, gy`) on empty canvas space |
| `OnConnectStart`, `OnConnectEnd` | When a new connection drag starts / ends (`ok=false` when released on empty space or invalid target) |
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
- Sub flows: `SetParent(id, parent)` (reversible; `parent` empty detaches)
- Edge removal: `RemoveEdge(id) bool` deletes one edge, records it in `History`, fires `OnEdgeRemoved` and `OnChange`, and returns false when `ReadOnly` or the edge does not exist.
- Edge editing: `SetEdgeLabel`, `SetEdgeArrow`, `SetEdgePath`, `SetEdgeMarkers`, `SetEdgeDash`, `SetEdgeAnimated` (all reversible and recorded). `EdgeEndpoints(id)` returns an edge end points in graph coordinates, after side selection and row anchoring.
- Viewport: `FitView(pad)`, `FitViewNodes(ids, pad)`, `FitBounds(rect, pad)`, `CenterOnNode(id)`, `SetCenter(x, y, zoom)`, `Transition(d)` (animated forms, see "Viewport control"), `ZoomBy(factor)` (anchored at canvas center), `CanvasSize()`
- Palettes: `OpenNodeSearch()`, `OpenQuickAdd()`, `OpenQuickAddAt(x, y)`, `ClosePalette()`, `PaletteOpen()` (see "Node search and quick-add")
- Geometry: `NodeSize(n)`, `NodesBounds(ids)`, `ScreenToGraph`, `GraphToScreen`, `Origin()`, `BuiltNodes()`

`ScreenToGraph` and `GraphToScreen` use canvas-local coordinates. `Origin()` is the canvas's top-left in window coordinates; add it to convert.

## Viewport control

```go
editor.FitView(48)                        // instant
editor.FitViewNodes([]mygoflow.ID{"a"}, 48)
editor.FitBounds(ui.Rect{X: 0, Y: 0, W: 800, H: 600}, 16) // graph coordinates
editor.CenterOnNode("a")                  // keeps the zoom
editor.SetCenter(100, 200, 1.5)           // zoom <= 0 keeps the current zoom

// The same five calls, animated:
editor.Transition(300 * time.Millisecond).FitView(48)
```

All of them do nothing until the canvas has been measured, and clamp the zoom to `MinZoom`/`MaxZoom`. The duration is carried by `Transition` rather than added to the method signatures, so existing code (including `FitView` stored as a `func(float32)` value) keeps compiling.

A transition eases in and out, interpolating the graph point at the canvas center linearly and the zoom logarithmically, and ends exactly on the target. It rebuilds the view and calls `OnViewportChange` on every step, and asks for frames only while it runs. It starts on the first frame after the call. It is cancelled by a user pan or zoom (pressing on empty canvas, scroll, pinch, Ctrl+scroll), minimap input, auto-pan, `ZoomBy`, another viewport call, or a direct write to `Viewport`.

**Translate extent.** `Editor.TranslateExtent` (a `ui.Rect` in graph coordinates; zero width or height = no limit) keeps the visible area inside the rectangle. It applies to every change the editor makes: drag pan, scroll, zoom, minimap, auto-pan, the calls above and each animation step, and again when the canvas size or the extent changes. On an axis where the visible area is larger than the extent, the extent is centered. It does not limit zoom (use `MinZoom`), and a value you write to `Viewport` yourself is left alone until the next of those changes.

## Node toolbar

```go
editor.NodeToolbar = func(c *ui.Context, n *mygoflow.Node) {
    if ui.Button(c, "Delete").Clicked() {
        editor.DeleteSelection()
    }
}
editor.NodeToolbarPosition = mygoflow.ToolbarTop // ToolbarBottom, ToolbarLeft, ToolbarRight
editor.NodeToolbarOffset = 8                     // gap to the node, screen px
```

Shown beside the node when exactly one node is selected. Its widgets keep a constant screen size and follow pan, zoom and dragging. They are laid out in a row. Pressing, dragging or scrolling on the toolbar never reaches the canvas, nodes or edges beneath.

## Panels and controls

`Editor.Overlay` runs on every `View`, above nodes and edges; call `editor.Panel(c, pos, fn)` inside it to put any widgets at a fixed screen position:

```go
editor.Overlay = func(c *ui.Context) {
    editor.Panel(c, mygoflow.PanelTopRight, func() {
        if ui.Button(c, "Save").Clicked() {
            save()
        }
    })
}
```

Positions: `PanelTopLeft`, `PanelTopCenter`, `PanelTopRight`, `PanelBottomLeft`, `PanelBottomCenter`, `PanelBottomRight`, `PanelLeftCenter`, `PanelRightCenter`, 12 px from the edges. `Panel` returns the panel element (a column) so you can style it; it has no look of its own. Pressing, dragging, right-clicking or scrolling on a panel never reaches the canvas, nodes or edges beneath, while the canvas around it works as usual. Panels at the same position overlap. `PanelBottomRight` sits above the minimap when it is on.

As with widgets inside nodes, a button that takes the keyboard focus also takes it from the canvas, so Delete and Undo wait for the next click on the canvas. Call `KeepFocus()` on the panel (or on a button) to leave the focus where it is; do not do that on a panel containing a text field.

**Controls.** `Editor.Controls = true` adds Zoom In, Zoom Out, Fit View and Lock buttons (named "Zoom in", "Zoom out", "Fit view", "Lock" / "Unlock" for screen readers and tooltips). They use `Style` colors, keep the keyboard focus where it is, and the zoom buttons are disabled at `MinZoom` / `MaxZoom`.

| Field | Meaning |
|---|---|
| `ControlsPosition` | A `PanelPosition`; default `PanelBottomLeft` |
| `ControlsHorizontal` | A row instead of a column |
| `ControlsHideZoom`, `ControlsHideFitView`, `ControlsHideLock` | Leave buttons out |
| `ControlsFitPadding` | Padding used by Fit View, default 40 screen px |
| `OnLockChange(locked)` | Called after the user presses Lock / Unlock |

Lock toggles `ReadOnly`: no connecting, reconnecting or deleting, but nodes can still be moved and selected, and pan and zoom keep working.

## Node search and quick-add

Two optional palettes share one component: a text field over a list, drawn as a panel on the canvas. Only one is open at a time; opening one replaces the other. **No shortcut is bound by default**: call these from your own shortcut, button or menu (see the README).

| Method | Effect |
|---|---|
| `OpenNodeSearch()` | Search the nodes of the graph |
| `OpenQuickAdd() bool` | Add from `NodeCatalog`, centered in the viewport (as it is when the entry is chosen) |
| `OpenQuickAddAt(x, y) bool` | The same, with the new node's top-left at graph point `(x, y)` |
| `ClosePalette()` | Close and give the keyboard focus to the canvas |
| `PaletteOpen() bool` | Whether either palette is open |

| Field | Meaning |
|---|---|
| `NodeCatalog` | `[]NodeTemplate{Name, Keywords, New}` |
| `NodeMatcher(n, query)` | Replaces the default node filter |
| `PalettePosition` | A `PanelPosition`, default `PanelTopCenter` |
| `PaletteMaxResults` | Rows listed at most, default 50; the rest are counted ("N more") |
| `SearchDuration` | Animation of the centering, default 250 ms; `<= 0` jumps |

**Keys.** The field has the focus on opening. Up and Down move (wrapping around), Enter chooses, Escape closes, and clicking a row chooses it. Typing, Backspace, Delete and Ctrl+Z act on the text only. The list scrolls and keeps the current row visible; the selection returns to the first row when the query changes.

**Focus.** Choosing an entry, Escape and `ClosePalette` give the focus back to the canvas, so Delete and Undo work at once. Moving the focus elsewhere (pressing the canvas or another widget, Tab) closes the palette and leaves the focus where it went. Pressing, scrolling or pinching on the palette never reaches the canvas.

**Search.** By default a node matches when its `Title` or `ID` contains the query, ignoring case; results follow `Graph.Nodes` order. `NodeMatcher` receives the query with surrounding spaces removed, possibly empty. Nodes have no hidden flag: to keep one out of the results, return false for it from `NodeMatcher`. Off-screen nodes are searched like any other. Choosing a result selects the node and centers it without changing the zoom (child nodes at their absolute position). A `NoSelect` node is listed and centered, but the selection is left as it was, as when it is clicked.

**Quick-add.** Entries match on `Name` or any of `Keywords`, ignoring case. `New` must return a node that is not in the graph yet; its `X` and `Y` are overwritten, and an empty `ID` is generated ("n1", "n2", …). If `New` is nil or returns nil, or the ID is already used, nothing is added and the palette stays open with a message. The position respects `SnapGrid`, `NodeExtent` and, for a node with a `ParentID`, its parent (coordinates are made relative, and `ExtentParent` applies). The addition is one `ChangeAddNode`: one undo step, reported to `OnChange`; the new node is then selected. While `ReadOnly`, quick-add does not open, and an open one closes. It also does not open with an empty catalog.

To open quick-add where the user pointed, pass graph coordinates, for example the ones `OnPaneContextMenu` gives you.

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

`Kind` is one of `ChangeMove`, `AddEdge`, `RemoveEdge`, `AddNode`, `RemoveNode`, `Reconnect`, `ChangeEditEdge`, `Batch`, `Reparent` (field `Parent`; used by `SetParent`), `ChangeResize` (field `Resize`: `ID` and `From`/`To` as `{X, Y, W, H}`, where 0 means auto; `Moves` holds the children shifted with it).

`ChangeMove` stores each node's own `X`, `Y` (relative to its parent for a child node).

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

**Port placement.** By default input *i* sits on the left and output *i* on the right, evenly spaced (or in rows when labeled). `Port.Side` moves a port to another edge, and the edge's bezier leaves/enters along that edge's outward normal, so a left-side output curves out to the left and a bottom port curves downward. `Port.Y` pins a port to a vertical offset from the node top instead of the automatic spacing. Together they anchor a port to a specific row of your content, as in `examples/erd`: set `BodyPadding = BodyGap = 0`, give each row a fixed height `rowH`, and use `Y = HeaderHeight + i*rowH + rowH/2`. Because `Y` is a graph-space number rather than a measured position, edges stay on the right row at every zoom and after moving nodes, and the node still auto-fits its content. A port may be `Hidden`; arrowheads at hidden ports touch the node edge directly. To pick the left or right port by relative node position, change the edge's `From.Port` / `To.Port` and toggle `Hidden` in your view function (the ER example does this every frame; the edge keeps its ID).

**Top and bottom ports.** `SideTop` / `SideBottom` put a port on the top or bottom edge, for top-to-bottom layouts. All ports on one of those edges (inputs first, then outputs) are spaced evenly across the node width; `Port.X` pins one instead, and `Port.Y` is ignored there. A port fixed to the top or bottom takes no part in left/right layout: the remaining left/right ports are spaced, and placed in label rows, as if it did not exist (without such ports the layout is unchanged). Its `Label` is **not drawn** and does not switch the node to row layout; render your own text in the node content if you need one. A `SideAll` port is a left/right port for row and spacing purposes, and also holds a slot on both the top and bottom edges, so switching sides never moves other ports.

**Inspector sidebars.** A sidebar is plain user code: read `Editor.Selection()` each frame, look up nodes in your `Graph`, and edit the same state your `Content` function edits. Edge label/arrow edits should go through `SetEdgeLabel` / `SetEdgeArrow` so they are undoable. See `examples/basic/sidebar.go`.

**Edges.**
- Edge color falls back to the source port's `Color`, then `Style.Edge`. A selected edge is drawn in `Style.EdgeSelected` with a slightly thicker stroke (no glow).
- Labels sit at the curve midpoint at a fixed screen font size and hide below `EdgeLabelMinZoom`. Clicking the label selects the edge.
- Arrowheads are filled triangles that scale with zoom. The tip touches the port edge and the stroke ends at the arrow base. Curves too short to fit an arrow draw without one. Arrowheads do not affect hit testing.

**Minimap.** The mapped world is the bounding box of the nodes only, so panning does not rescale it. Nodes that have never been drawn use the default size until they are first measured.

## Sub flows

A node with `ParentID` is a child of that node: its `X`, `Y` are relative to the parent's top-left corner, and nesting works to any depth. Use `Graph.NodePosition(n)` for the absolute position. A `ParentID` that names no node, or one that would make a cycle (the node is its own ancestor), is ignored: that node is treated as a root, so `X`, `Y` are graph coordinates.

- **Order.** A parent is always drawn below its descendants, whatever the order of `Graph.Nodes`. With `ElevateNodesOnSelect`, a subtree that contains a selected node is raised among its siblings.
- **Look.** A node that has children is a group: its background alpha is multiplied by `Editor.GroupOpacity` (0.35) and it casts no shadow, so edges between its children show through (edges are drawn beneath nodes). Raising `GroupOpacity` to 1, opaque widgets in the group's own content, or an opaque interior drawn by a custom renderer hide them. Edges under a group's body can be clicked. A group does not grow to fit its children, so give it a fixed `W` and `H`.
- **Dragging.** Moving a parent moves its children by construction. When a parent and its descendant are both selected, only the parent is moved, and only it appears in the drag callbacks and the `ChangeMove`. `SnapGrid` snaps the node's own (relative) coordinates.
- **Extent.** `Extent: ExtentParent` keeps a child inside its parent's rectangle while it is dragged or resized. Positions you set yourself are not corrected.
- **Deleting** a parent also deletes its descendants and their edges, as one undoable change.
- `Editor.SetParent(id, parent)` moves a node to another parent without moving it on screen. It returns false for an unknown node, a cycle, or no change.

## Resizing

Set `Node.Resizable`, or `Editor.NodesResizable` for all nodes. A selected node then has four corner handles and draggable edges, sized in screen pixels, with resize cursors. There are none when `ReadOnly`. Where a port and a handle overlap, the port wins.

- Dragging the left or top side moves `X`/`Y`, so the opposite side stays fixed, also at the minimum size.
- Only the dragged axis becomes fixed: an auto-sized axis (`W`/`H` = 0) that you did not drag stays auto, and undo returns a dragged one to auto.
- `SnapGrid` snaps the dragged side, and `ExtentParent` keeps it inside the parent.
- Resizing a parent from the left or top keeps its children where they are on screen (their relative positions are changed in the same `ChangeResize`). A parent cannot be shrunk past a child with `ExtentParent`.
- A drag the system cancels restores the node.

## Limiting interaction

**Node extent.** `Editor.NodeExtent` (a `ui.Rect` in graph coordinates; unused while `W` or `H` is 0) clamps dragging and resizing, using absolute positions for child nodes. A node larger than the rectangle aligns to its top-left. Only the node being moved is checked, not the children that travel with it, and positions you set yourself are not corrected.

**Per-node flags.** All default to false, which allows the action.

| Flag | Effect |
|---|---|
| `NoDrag` | The node cannot be dragged, and pressing it moves nothing, not even the rest of the selection. It is left out of group drags. A child still travels with a moving parent. Resizing is not affected. |
| `NoSelect` | Clicking it leaves the selection unchanged and box select skips it. It can still be dragged (alone, when unselected). `SelectNode` and `SelectNodes` still work. |
| `NoDelete` | `DeleteSelection` keeps it, together with its edges, except edges that are selected or whose other end is deleted. If its parent is deleted it survives with its whole subtree (apart from nodes in it that are selected themselves), re-parented to the nearest surviving ancestor at the same place on screen, in the same undoable change. |

## Edge paths, markers, dashes and animation

**Path types.** `Edge.Path` (or the editor-wide `Editor.EdgeType`) selects `EdgeBezier` (default), `EdgeStraight`, `EdgeStep` (orthogonal) or `EdgeSmoothStep` (orthogonal with rounded corners; `Edge.Radius` / `Editor.CornerRadius`, default 8 graph units, so it scales with zoom like everything else in the graph). Every path is built as a polyline, so arc-length midpoints, tangents, sub-paths, hit testing, markers and dashes behave the same for all types. Orthogonal paths leave and enter perpendicular to the port's side. When both ends are left/right ports, three layouts are used: a Z (target ahead), an S that steps out and around (target behind or too close; a same-row reversal drops below instead of doubling back over itself) and a C (both ends on the same side, including self-references). Segments with zero length or that overlap are removed. When either end is a top or bottom port, the path is the best of a small set of candidates with up to three turns between the two perpendicular stubs: it never doubles back, then prefers not to cross the two end nodes, then fewer turns, then shorter length. Labels sit at the arc-length midpoint. The connection-drag preview uses `Editor.EdgeType`. The minimap shows nodes only, so it does not depend on path types.

**Markers.** `Edge.StartMarker` / `EndMarker` draw an end marker at the source / target end, aligned with the path's tangent there and sized by `Editor.ArrowSize` (graph units, scales with zoom): `MarkerArrow` (filled triangle, the stroke ends at its base), `MarkerOne` (two bars), `MarkerMany` (crow's foot), `MarkerZeroOrOne` (bar and hollow circle) and `MarkerZeroOrMany` (crow's foot and hollow circle). `Edge.Arrow` is kept: an unset marker falls back to it (`ArrowEnd` = `EndMarker: MarkerArrow`). The tip touches the port edge, or the node edge when the port is `Hidden`. Markers never affect hit testing, and are skipped on paths too short to fit them.

**Dashes.** `Edge.Dash = {dash, gap}` in screen pixels (`DashDashed`, `DashDotted` are presets). **The pattern is constant on screen: it does not scale with zoom** (lengths are divided by the zoom before they reach `Path.Dash`, which works in path units). Dashes use butt caps and follow every path type, including rounded corners and self-loops.

**Animation.** `Edge.Animated` flows the dash pattern from the source toward the target at `Editor.AnimationSpeed` screen px/second (default 40; an animated edge without a `Dash` uses `{6, 4}`). It is driven by the frame clock (`Painter.Now`) and requests repaint-only frames with `Painter.AnimationFrameRate(Editor.AnimationFPS)` (default 30) **only while an animated edge is actually drawn**: culled (off-screen) animated edges and graphs without animated edges ask for no frames, so an idle window uses no CPU. In tests, `ui.Tester.Advance` moves the clock and `FramePending` shows whether a frame is requested.

## Edge widgets

`EdgeContent` mounts any widgets at the arc-length midpoint of an edge, for example a delete button or an insert-node "+". `HasEdgeContent` says which edges get one (nil means all of them); the others keep the text pill.

```go
editor.HasEdgeContent = func(e *mygoflow.Edge) bool { return editor.Selection().HasEdge(e.ID) }
editor.EdgeContent = func(c *ui.Context, e *mygoflow.Edge) {
    if ui.Button(c, "×").Clicked() {
        editor.RemoveEdge(e.ID)
    }
}
```

- An edge with a widget draws **no text pill**, even if it has a `Label`; render `e.Label` in your widget if you want it.
- The widget is centered on the midpoint and keeps its screen size at every zoom, like the pill. It follows pan, zoom and node drags, and draws above edges and below nodes (a node covering the midpoint covers the widget). Exception: when either endpoint is a child node, the widget draws above nodes, so the parent group does not block it.
- It is not built when off screen, when the zoom is below `EdgeLabelMinZoom`, or while its edge is being reconnected. Widget state is keyed by the edge ID.
- Inner widgets (buttons and so on) get their clicks without panning the canvas or changing the selection. Clicking a non-interactive part acts like clicking the edge: it selects on release (the pill selects on press), and fires `OnEdgeClick`, `OnEdgeDoubleClick` or, on right click, `OnEdgeContextMenu`. Wheel and pinch over a widget pan and zoom the canvas, so a scroll container inside a widget does not scroll.
- The callback may add or remove edges. To make your own change (such as inserting a node) undoable, apply a `ChangeBatch` with `ApplyChange` and `History.Push` it.

## Automatic side selection and self-references

A port with `Side: SideBoth` is declared once and can attach on either side. For each edge the library picks the side facing the node at the other end: the other node's center is to the right of this node's center → right side, to the left → left side. Dragging a node across the other one flips the side **with hysteresis**: the centers must differ by more than `Editor.SideHysteresis` (default 24 graph units) before the side changes, so the edge does not flicker back and forth near the boundary. The choice is per edge and per end, and Y stays on the port's row.

`SideAll` does the same among all four edges: the axis with the larger gap between the two node rectangles wins (horizontal or vertical), then the direction picks the edge, and both choices use the same `SideHysteresis`. A `SideAll` self-reference attaches on the top edge. The drag preview of a `SideBoth` / `SideAll` port follows the cursor.

An editable editor draws a dot on every candidate side of a `SideBoth` / `SideAll` port (so a connection can start from any of them). A `ReadOnly` editor draws only the sides that edges use.  Hidden ports draw nothing.

An edge whose two ports belong to the same node (for example `employees.manager_id → employees.id`) is drawn as a loop that leaves and re-enters on the same side; it is selectable and supports labels, markers and dashes like any other edge.

## Node cards and styling

The built-in card is a plain card: background, 1px border, small radius (`Editor.NodeRadius`, default 6), a soft shadow, and a minimal header (title and a bottom hairline; `Node.Color` becomes a small category dot). A selected node gets a crisp 1.5px solid outline in `Style.Selection`, with no glow or halo (the width is in screen pixels, so it stays the same at every zoom); a soft glow is opt-in with `NodeStyle.SelectedGlow`. Ports are small dots on the card edge.

`NodeStyle` controls the card. Every zero value means "inherit": `Node.Style` overrides `Editor.NodeStyle`, which overrides `Style` and the built-in defaults.

| Field | Meaning |
|---|---|
| `Background`, `Border`, `BorderWidth`, `Radius` | Card fill, outline color, outline width (default 1), corner radius |
| `Shadow`, `NoShadow` | Shadow color (default `Style.NodeShadow`); `NoShadow` turns it off |
| `Header` | `HeaderPlain` (default), `HeaderColored` (filled bar in `HeaderColor`, then `Node.Color`), `HeaderNone` |
| `TitleColor` | Title text color |
| `Selected`, `SelectedWidth`, `SelectedGlow` | Selection outline color, its width in screen px (default 1.5, constant across zoom) and an opt-in soft glow (default off) |
| `Hover` | Outline color while the pointer is over the card (default: unchanged) |

`mygoflow.DarkStyle()` (default) and `mygoflow.LightStyle()` (white cards on a light grey canvas, close to React Flow's default) return a complete `Style`; assign one to `Editor.Style`. Widgets inside nodes follow your `ui.Theme`, so pair `LightStyle` with `ui.LightTheme()`. The colored-bar header is still available as an opt-in: `editor.NodeStyle.Header = mygoflow.HeaderColored`.

## Custom nodes

`Node.Type` selects a renderer from `Editor.NodeTypes`, like React Flow's `nodeTypes`. The renderer draws the **inside** of the card with your own `ui` elements. The library keeps doing the rest: absolute positioning and zoom, selection and focus (so Delete and Undo work after clicking the card), the card background/border/shadow/selection outline from `NodeStyle` (make it transparent for a fully custom look), ports and edges. You only declare port anchors with `Port.Side` and `Port.Y`.

```go
editor.NodeTypes = map[string]mygoflow.NodeRenderer{
    "table": func(c *ui.Context, n *mygoflow.Node, card *mygoflow.Card) {
        ui.Column(c).FillWidth().Children(func() {
            // The drag handle: pressing it moves the node (the whole selection when several are selected).
            card.Drag(ui.Box(c).FillWidth().Height(36).PaddingX(12)).Children(func() {
                ui.Text(c, n.Title).Bold()
            })
            ui.Row(c).FillWidth().Height(26).PaddingX(12).Children(func() { ui.Text(c, "id") })
            ui.Row(c).FillWidth().Height(26).PaddingX(12).Children(func() { ui.Text(c, "team_id") })
        })
    },
}
// A node uses it with Type: "table"; ports are anchored with Port.Side and Port.Y (measured from the node top).
```

`Card` gives the renderer: `Selected()`, `Drag(el)` (makes `el` a drag handle and returns it; a custom card needs at least one), and helpers that reproduce parts of the built-in card so you can mix them with your own: `Header(c)`, `PortRows(c)`, `Content(c)` / `Body(c, fn)`. A node whose `Type` is empty or unknown uses the built-in card and `Editor.Content`. The snippet above is compile-checked by `ExampleNodeRenderer` in `example_test.go`; `examples/erd` (table cards) and `examples/basic` (the "ai" card) use the same mechanism.

## Known limitations

- Not tested: real trackpad pinch, Windows precision-touchpad scrolling, real Ctrl+wheel and Shift+drag (the headless tester cannot inject them), IME candidate windows, macOS, Linux, mobile, and any interaction in a real window (only static rendering has been checked there).
- `ZoomSpeed` (default 0.01) has not been tuned against real wheel steps.
- Edge labels are single-line, cannot be edited in place (use `SetEdgeLabel`), and overlapping labels are not separated. CJK/RTL text has not been tested.
- Only one reconnect handle is shown at a time (single selected edge).
- Orthogonal routing only considers the two end nodes: step and smooth-step paths can cross other nodes in between (and, between two left/right ports, the end nodes themselves in tight layouts). Self-references between opposite edges (for example bottom to top) run across the node.
- The tip of a marker or arrow can only attach where the path is longer than the marker; very short edges draw none.
- There is no port type system; use `CanConnect`.
- Edge hit testing is O(edges) per click, with a bounding-box pre-filter. Thousands of edges and real GPU frame times have not been measured.
- The minimap ignores zoom gestures over it.
- Search and quick-add use the size of a node before it has been measured (`DefaultWidth` / `DefaultHeight`) for axes left automatic: centering on a node that has never been on screen, or on a newly added auto-sized node, can be off by half the difference.
- The palettes match plain substrings (no fuzzy matching or ranking), and search scans every node while it is open.
- Panels and the node toolbar block presses that start on them; a connection or node drag that starts elsewhere and is released over one still acts on what is beneath.
- `GridCache` looks blurry at fractional pan offsets and on high-DPI displays, so it is off by default.
- MyGo v0.10.0 is 0.x; its API may change.
