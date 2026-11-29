// Example: a database ER diagram built with mygoflow.
//
// Each table is a node (a custom node type, "table") and each column is a row. A foreign key is an
// edge from the FK row to the referenced PK row, drawn as a rounded orthogonal path (EdgeSmoothStep)
// with crow's-foot cardinality markers at both ends. Ports are anchored to rows (Port.Y) and are
// declared once per row with SideBoth: the library picks the left or right side per edge from the
// relative position of the two tables (with hysteresis), so edges flip sides when you drag a table
// and still land on the right row. employees.manager_id is a self-referencing foreign key.
// The diagram is read-only (Editor.ReadOnly): tables can be moved and selected, and pan/zoom work.
//
// Run: go tool mygo dev
package main

import (
	"fmt"
	"log"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/sao-coding/mygoflow"
)

var (
	subtle  = ui.RGB(150, 158, 175)
	accent  = ui.RGB(129, 140, 248)
	pkCol   = ui.RGB(251, 191, 36)
	fkCol   = ui.RGB(96, 165, 250)
	nullCol = ui.RGB(251, 146, 60)
)

const (
	headerH = 36 // height of the table header (the library does not know it: ports are anchored with Port.Y)
	rowH    = 26
	nodeW   = 236
)

type column struct {
	name, typ string
	pk, fk    bool
	nullable  bool
	ref       string // table referenced by a FK (its PK is always "id")
}

type table struct {
	name string
	col  ui.Color
	cols []column
}

func tables() []*table {
	return []*table{
		{"users", ui.RGB(99, 120, 240), []column{
			{"id", "bigint", true, false, false, ""},
			{"email", "varchar(255)", false, false, false, ""},
			{"name", "varchar(100)", false, false, false, ""},
			{"created_at", "timestamp", false, false, false, ""},
			{"deleted_at", "timestamp", false, false, true, ""},
		}},
		{"orders", ui.RGB(34, 197, 140), []column{
			{"id", "bigint", true, false, false, ""},
			{"user_id", "bigint", false, true, false, "users"},
			{"status", "varchar(20)", false, false, false, ""},
			{"total", "decimal(10,2)", false, false, false, ""},
			{"placed_at", "timestamp", false, false, false, ""},
		}},
		{"order_items", ui.RGB(34, 170, 204), []column{
			{"id", "bigint", true, false, false, ""},
			{"order_id", "bigint", false, true, false, "orders"},
			{"product_id", "bigint", false, true, false, "products"},
			{"quantity", "int", false, false, false, ""},
			{"unit_price", "decimal(10,2)", false, false, false, ""},
		}},
		{"employees", ui.RGB(232, 121, 249), []column{
			{"id", "bigint", true, false, false, ""},
			{"name", "varchar(100)", false, false, false, ""},
			{"department", "varchar(60)", false, false, false, ""},
			{"manager_id", "bigint", false, true, true, "employees"}, // self-reference
		}},
		{"reviews", ui.RGB(244, 114, 150), []column{
			{"id", "bigint", true, false, false, ""},
			{"user_id", "bigint", false, true, false, "users"},
			{"product_id", "bigint", false, true, false, "products"},
			{"rating", "smallint", false, false, false, ""},
			{"body", "text", false, false, true, ""},
		}},
		{"products", ui.RGB(245, 158, 11), []column{
			{"id", "bigint", true, false, false, ""},
			{"category_id", "int", false, true, false, "categories"},
			{"name", "varchar(160)", false, false, false, ""},
			{"price", "decimal(10,2)", false, false, false, ""},
			{"stock", "int", false, false, false, ""},
			{"description", "text", false, false, true, ""},
		}},
		{"categories", ui.RGB(168, 120, 250), []column{
			{"id", "int", true, false, false, ""},
			{"name", "varchar(80)", false, false, false, ""},
			{"slug", "varchar(80)", false, false, false, ""},
		}},
	}
}

// rowY is the vertical center of column i, measured from the top of the node: header + i rows + half a row.
func rowY(i int) float32 { return headerH + float32(i)*rowH + rowH/2 }

type app struct {
	graph    mygoflow.Graph
	viewport mygoflow.Viewport
	editor   *mygoflow.Editor
	theme    *ui.Theme

	fitted  [2]float32
	autoFit bool
	fitting bool
	frames  int
}

func newApp() *app {
	a := &app{}
	th := ui.DarkTheme()
	th.Background = ui.RGB(15, 17, 22)
	th.Surface = ui.RGB(28, 32, 41)
	th.SurfaceHover = ui.RGB(36, 41, 52)
	th.SurfacePressed = ui.RGB(44, 50, 63)
	th.Border = ui.RGB(52, 58, 72)
	th.Accent = accent
	th.InactiveAccent = accent
	th.Radius = 7
	th.Spacing = 3
	th.FontSize = 12.5
	a.theme = th

	ts := tables()
	byName := map[string]*table{}
	for _, t := range ts {
		byName[t.name] = t
	}
	pos := map[string][2]float32{
		"users": {0, 0}, "orders": {340, 0}, "order_items": {680, 0}, "employees": {1020, 0},
		"reviews": {0, 340}, "products": {340, 340}, "categories": {680, 340},
	}
	for _, t := range ts {
		n := &mygoflow.Node{ID: mygoflow.ID(t.name), Type: "table", Title: t.name, Color: t.col,
			X: pos[t.name][0], Y: pos[t.name][1], W: nodeW, Data: t}
		for i, c := range t.cols {
			if c.pk { // referenced primary key: one input port on this row
				n.Inputs = append(n.Inputs, mygoflow.Port{ID: c.name, Side: mygoflow.SideBoth, Y: rowY(i), Color: t.col, Hidden: true})
			}
			if c.fk { // foreign key: one output port on this row, colored like the referenced table
				n.Outputs = append(n.Outputs, mygoflow.Port{ID: c.name, Side: mygoflow.SideBoth, Y: rowY(i), Color: byName[c.ref].col, Hidden: true})
			}
		}
		a.graph.AddNode(n)
	}
	for _, t := range ts {
		for _, c := range t.cols {
			if !c.fk {
				continue
			}
			parent := mygoflow.MarkerOne
			if c.nullable {
				parent = mygoflow.MarkerZeroOrOne // optional parent
			}
			a.graph.AddEdge(&mygoflow.Edge{
				ID:          mygoflow.ID("fk_" + t.name + "_" + c.name),
				From:        mygoflow.PortRef{Node: mygoflow.ID(t.name), Port: c.name},
				To:          mygoflow.PortRef{Node: mygoflow.ID(c.ref), Port: "id"},
				StartMarker: mygoflow.MarkerMany, // many rows reference ...
				EndMarker:   parent,              // ... one parent row
			})
		}
	}

	e := mygoflow.NewEditor(&a.graph, &a.viewport)
	e.ReadOnly = true
	e.EdgeType = mygoflow.EdgeSmoothStep
	e.CornerRadius = 10
	e.EdgeWidth = 1.5
	e.PortRadius = 3.5 // ports are Hidden (no dots): the cardinality markers touch the card edge directly
	e.ArrowSize = 9
	e.Minimap = true
	e.MinimapSize = [2]float32{170, 100}
	e.NodeStyle = mygoflow.NodeStyle{Radius: 8, Header: mygoflow.HeaderNone}
	e.NodeTypes = map[string]mygoflow.NodeRenderer{"table": a.tableCard}
	a.autoFit = true
	e.OnViewportChange = func(mygoflow.Viewport) {
		if !a.fitting {
			a.autoFit = false
		}
	}
	a.editor = e
	e.SelectNode("orders") // start with a table selected (crisp outline, no glow)
	return a
}

// tableCard is the custom renderer of the "table" node type: a tinted header (the drag handle) and one row per column.
// The library draws the card background/border/selection outline and the ports; the renderer only fills the inside.
func (a *app) tableCard(c *ui.Context, n *mygoflow.Node, k *mygoflow.Card) {
	t := n.Data.(*table)
	th := c.Theme()
	ui.Column(c).FillWidth().Children(func() {
		head := ui.Row(c).FillWidth().Height(headerH).AlignItems(ui.Center).PaddingX(12).Gap(8).
			Background(ui.RGBA(t.col.R, t.col.G, t.col.B, 0.16)).Radius(8, 8, 0, 0)
		head.DrawOver(func(p *ui.Painter, r ui.Rect) { // accent line along the top edge
			p.Fill(ui.Rect{X: r.X + 8, Y: r.Y, W: r.W - 16, H: 2}, t.col, 1)
		})
		k.Drag(head).Children(func() {
			ui.Text(c, t.name).FontSize(13.5).Bold().TextColor(th.Text)
			ui.Box(c).Grow(1)
			ui.Text(c, fmt.Sprintf("%d columns", len(t.cols))).FontSize(10.5).TextColor(subtle)
		})
		for i, col := range t.cols {
			row := ui.Row(c).FillWidth().Height(rowH).AlignItems(ui.Center).PaddingX(12).Gap(8)
			switch {
			case i == len(t.cols)-1:
				row = row.Background(ui.RGBA(255, 255, 255, 0.022*float32(i%2))).Radius(0, 0, 8, 8)
			case i%2 == 1:
				row = row.Background(ui.RGBA(255, 255, 255, 0.022))
			}
			row.Children(func() {
				badge(c, col)
				name := ui.Text(c, col.name).FontSize(12.5).TextColor(th.Text)
				if col.pk {
					name.Bold()
				}
				ui.Box(c).Grow(1)
				ui.Text(c, col.typ).FontSize(11).TextColor(subtle)
				mark := ""
				if col.nullable {
					mark = "?"
				}
				ui.Text(c, mark).FontSize(12).Bold().TextColor(nullCol).Width(8)
			})
		}
	})
}

// badge is the PK / FK pill (fixed width so column names line up).
func badge(c *ui.Context, col column) {
	slot := ui.Box(c).Width(24).Height(16)
	slot.Children(func() {
		var text string
		var color ui.Color
		switch {
		case col.pk:
			text, color = "PK", pkCol
		case col.fk:
			text, color = "FK", fkCol
		default:
			return
		}
		ui.Row(c).Size(24, 16).Center().Radius(4).Background(ui.RGBA(color.R, color.G, color.B, 0.18)).Children(func() {
			ui.Text(c, text).FontSize(9.5).Bold().TextColor(color)
		})
	})
}

func (a *app) view(c *ui.Context) {
	c.SetTheme(a.theme)
	if w, h := a.editor.CanvasSize(); a.autoFit && [2]float32{w, h} != a.fitted {
		a.frames++
		if w > 0 && a.frames >= 4 {
			a.fitted = [2]float32{w, h}
			a.fitting = true
			a.editor.FitView(48)
			a.fitting = false
		}
		c.Invalidate()
	}
	th := c.Theme()
	ui.Column(c).Fill().Children(func() {
		a.toolbar(c, th)
		ui.Divider(c)
		ui.Box(c).FillWidth().Grow(1).Children(func() { a.editor.View(c) })
	})
}

func legend(c *ui.Context, text string, color ui.Color, what string) {
	ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
		ui.Row(c).Size(24, 16).Center().Radius(4).Background(ui.RGBA(color.R, color.G, color.B, 0.18)).Children(func() {
			ui.Text(c, text).FontSize(9.5).Bold().TextColor(color)
		})
		ui.Text(c, what).FontSize(11).TextColor(subtle)
	})
}

func (a *app) toolbar(c *ui.Context, th *ui.Theme) {
	ui.Row(c).FillWidth().Padding(8, 12).Gap(8).AlignItems(ui.Center).Background(th.Surface).Children(func() {
		ui.Text(c, "mygoflow").FontSize(14).Bold()
		ui.Text(c, fmt.Sprintf("ER diagram · %d tables, %d relations", len(a.graph.Nodes), len(a.graph.Edges))).FontSize(12).TextColor(subtle)
		ui.Box(c).Grow(1)
		legend(c, "PK", pkCol, "primary key")
		legend(c, "FK", fkCol, "foreign key")
		ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "?").FontSize(12).Bold().TextColor(nullCol)
			ui.Text(c, "nullable").FontSize(11).TextColor(subtle)
		})
		ui.Box(c).Width(8)
		if ui.Button(c, "−").Width(30).Clicked() {
			a.editor.ZoomBy(1 / 1.2)
		}
		ui.Textf(c, "%d%%", int(a.viewport.Zoom*100+0.5)).Width(44).TextAlign(ui.Center)
		if ui.Button(c, "+").Width(30).Clicked() {
			a.editor.ZoomBy(1.2)
		}
		if ui.Button(c, "Fit").Clicked() {
			a.editor.FitView(48)
		}
	})
}

func main() {
	a := newApp()
	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title: "mygoflow — ER diagram", Width: 1360, Height: 800,
			Content: ui.View(a.view),
		})
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
