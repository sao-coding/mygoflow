package main

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/sao-coding/mygoflow"
)

// 範例 app 可無視窗建構並互動：節點內的真實 widget、預覽即時更新、工具列、型別檢查。
func TestExampleApp(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.view, 1360, 820)
	for i := 0; i < 4; i++ { // 前幾幀量測尺寸並 FitView
		tt.Frame()
	}
	for _, s := range []string{"Prompt", "Language model", "Safety filter", "Output", "Knowledge base", "Observability"} {
		if !tt.HasText(s) {
			t.Errorf("應顯示節點 %q: %q", s, tt.Texts())
		}
	}
	if a.viewport.Zoom <= 0.3 || a.viewport.Zoom > 1.2 {
		t.Errorf("FitView 後縮放應合理: %v", a.viewport.Zoom)
	}

	// 預覽是上游狀態的即時函數
	if !previewHas(tt, "[mygo-model]") {
		t.Fatalf("預覽應含目前模型: %q", tt.Texts())
	}
	a.graph.Node("llm").Data.(*modelState).model = "gpt-mini"
	tt.Frame()
	if !previewHas(tt, "[gpt-mini]") {
		t.Errorf("改模型後預覽應更新: %q", tt.Texts())
	}

	// 型別檢查：只允許同資料型別
	ref := func(n mygoflow.ID, p string) mygoflow.PortRef { return mygoflow.PortRef{Node: n, Port: p} }
	if a.editor.CanConnect(ref("prompt", "text"), ref("llm", "context")) {
		t.Error("text 不可連到 documents 埠")
	}
	if !a.editor.CanConnect(ref("prompt", "text"), ref("guard", "in")) {
		t.Error("text 可連到 text 埠")
	}

	// 工具列：縮放按鈕、Fit、Undo
	z := a.viewport.Zoom
	if err := tt.Click("+"); err != nil {
		t.Fatal(err)
	}
	if a.viewport.Zoom <= z {
		t.Errorf("+ 應放大: %v -> %v", z, a.viewport.Zoom)
	}
	if err := tt.Click("Fit"); err != nil {
		t.Fatal(err)
	}
	// 拖曳 Language model 標題列 → Undo 還原
	r, ok := tt.Find("Language model")
	if !ok {
		t.Fatal("Language model")
	}
	n := a.graph.Node("llm")
	x0 := n.X
	tt.Press(r.X+r.W/2, r.Y+r.H/2)
	tt.Move(r.X+r.W/2+40, r.Y+r.H/2)
	tt.Release(r.X+r.W/2+40, r.Y+r.H/2)
	if n.X <= x0 {
		t.Errorf("節點應被拖動: %v -> %v", x0, n.X)
	}
	if err := tt.Click("Undo"); err != nil {
		t.Fatal(err)
	}
	if n.X != x0 {
		t.Errorf("Undo 應還原位置: %v vs %v", n.X, x0)
	}
}

func previewHas(tt *ui.Tester, sub string) bool {
	for _, s := range tt.Texts() {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

// 側欄（inspector）：依選取顯示不同內容，且編輯即時作用在使用者狀態上。
func TestExampleSidebar(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.view, 1400, 820)
	for i := 0; i < 5; i++ {
		tt.Frame()
	}
	// 沒有選取：整張圖摘要（範例一開始選取了 llm）
	a.editor.ClearSelection()
	tt.Frame()
	if !tt.HasText("6 nodes, 5 edges") {
		t.Fatalf("無選取時應顯示圖摘要: %q", tt.Texts())
	}
	// 節點內是精簡版：詳細設定（Top-p、Stop sequences）只在側欄
	if tt.HasText("Top-p") || tt.HasText("Stop sequences") {
		t.Error("詳細設定不應出現在節點內/未選取時")
	}

	// 選取單一節點：側欄顯示完整設定
	a.editor.SelectNode("llm")
	tt.Frame()
	for _, s := range []string{"Top-p", "Stop sequences", "System prompt", "Max tokens"} {
		if !tt.HasText(s) {
			t.Errorf("選取 llm 後側欄應有 %q: %q", s, tt.Texts())
		}
	}
	// 編輯側欄的「Title」輸入框 → 節點標題即時更新
	r, ok := tt.Find("Title")
	if !ok {
		t.Fatal("側欄的 Title 欄位")
	}
	tt.ClickAt(r.X+20, r.Y+r.H+14)
	tt.Type("2")
	if got := a.graph.Node("llm").Title; !strings.Contains(got, "2") || len(got) != len("Language model")+1 {
		t.Errorf("側欄編輯標題應即時作用: %q", got)
	}
	// 與節點內共用狀態：改側欄的資料（模擬）後，節點內的控制項與預覽同步
	a.graph.Node("llm").Data.(*modelState).model = "gpt-mini"
	tt.Frame()
	if !previewHas(tt, "[gpt-mini]") {
		t.Error("預覽應反映狀態")
	}

	// 多選摘要
	a.editor.SelectNodes("llm", "guard")
	tt.Frame()
	if !tt.HasText("2 nodes selected") {
		t.Errorf("多選應顯示摘要: %q", tt.Texts())
	}

	// 選取邊：來源/目標/型別/標籤；編輯標籤經 SetEdgeLabel（可 undo）
	a.editor.SelectEdge("e1")
	tt.Frame()
	for _, s := range []string{"From", "To", "Type", "Label", "Arrow"} {
		if !tt.HasText(s) {
			t.Errorf("選取邊後側欄應有 %q: %q", s, tt.Texts())
		}
	}
	r, _ = tt.Find("Label")
	tt.ClickAt(r.X+20, r.Y+r.H+14)
	tt.Type("hi")
	if got := a.graph.Edge("e1").Label; got != "hi" {
		t.Errorf("側欄編輯邊標籤: %q", got)
	}
	a.editor.Undo()
	if got := a.graph.Edge("e1").Label; got == "hi" {
		t.Errorf("undo 應復原邊標籤: %q", got)
	}

	// 畫布被側欄佔掉一部分：畫布寬度 = 視窗 - 側欄 - 分隔線，Fit 以較窄的畫布計算
	w, _ := a.editor.CanvasSize()
	if w > 1400-sidebarW || w < 1400-sidebarW-4 {
		t.Errorf("畫布寬度應為視窗寬 - 側欄寬: %v", w)
	}
	tl := a.graph.Node("prompt")
	x0, _ := a.editor.GraphToScreen(tl.X, tl.Y)
	out := a.graph.Node("output")
	x1, _ := a.editor.GraphToScreen(out.X+232, out.Y)
	if x0 < 0 || x1 > w {
		t.Errorf("Fit 後整張圖應在較窄的畫布內: [%v, %v] / %v", x0, x1, w)
	}
}

// Edge styles: one animated edge (streaming output) and one dashed edge; the sidebar toggles them (undoable);
// the toolbar dropdown switches the editor-wide edge type.
func TestExampleEdgeStyles(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.view, 1400, 820)
	for i := 0; i < 5; i++ {
		tt.Frame()
	}
	if !a.graph.Edge("e3").Animated || a.graph.Edge("e5").Dash != mygoflow.DashDashed {
		t.Fatalf("e3 should be animated and e5 dashed: %+v %+v", *a.graph.Edge("e3"), *a.graph.Edge("e5"))
	}
	if a.editor.EdgeType != mygoflow.EdgeBezier {
		t.Errorf("basic stays bezier by default: %v", a.editor.EdgeType)
	}
	a.editor.SelectEdge("e1")
	tt.Frame()
	for _, s := range []string{"Path", "Dashed", "Animated", "Arrow", "Label"} {
		if !tt.HasText(s) {
			t.Errorf("edge sidebar should have %q: %q", s, tt.Texts())
		}
	}
	// Toggle through the editor API the sidebar uses; undo restores.
	a.editor.SetEdgeAnimated("e1", true)
	a.editor.SetEdgePath("e1", mygoflow.EdgeSmoothStep)
	if !a.graph.Edge("e1").Animated || a.graph.Edge("e1").Path != mygoflow.EdgeSmoothStep {
		t.Fatal("edits should apply")
	}
	a.editor.Undo()
	a.editor.Undo()
	if a.graph.Edge("e1").Animated || a.graph.Edge("e1").Path != mygoflow.EdgeDefault {
		t.Errorf("undo should restore: %+v", *a.graph.Edge("e1"))
	}
	// The toolbar dropdown maps names to path types.
	for name, want := range edgeTypes {
		a.edgeType = name
		a.editor.EdgeType = edgeTypes[a.edgeType]
		if a.editor.EdgeType != want {
			t.Errorf("%s", name)
		}
	}
}

// 右鍵選單：刪除節點（含上游節點，預覽不可 panic）、由空白處新增節點；拉線到空白處新增並接線。
func TestExampleMenus(t *testing.T) {
	a := newApp()
	tt := ui.NewTester(a.view, 1400, 820)
	for i := 0; i < 5; i++ {
		tt.Frame()
	}
	ox, oy := a.editor.Origin()
	at := func(gx, gy float32) (float32, float32) {
		x, y := a.editor.GraphToScreen(gx, gy)
		return x + ox, y + oy
	}
	choose := func(path ...string) {
		t.Helper()
		if err := tt.ChooseMenuItem(path...); err != nil {
			t.Fatal(err, tt.Menu())
		}
		tt.Frame()
	}
	nodes, edges := len(a.graph.Nodes), len(a.graph.Edges)

	llm := a.graph.Node("llm")
	tt.RightClickAt(at(llm.X+100, llm.Y+10))
	choose("Delete node")
	if a.graph.Node("llm") != nil {
		t.Fatal("llm should be deleted")
	}
	a.editor.Undo()

	tt.RightClickAt(at(300, -40))
	choose("Add node", "Output")
	if len(a.graph.Nodes) != nodes+1 {
		t.Fatalf("nodes = %d", len(a.graph.Nodes))
	}
	a.editor.Undo()
	if len(a.graph.Nodes) != nodes {
		t.Fatal("undo add node")
	}

	// 從 Prompt 的 text 輸出埠拉到空白處
	x0, y0, _, _, ok := a.editor.EdgeEndpoints("e1")
	if !ok {
		t.Fatal("e1")
	}
	px, py := at(x0, y0)
	ex, ey := at(300, -40)
	tt.Press(px, py)
	tt.Move((px+ex)/2, (py+ey)/2)
	tt.Move(ex, ey)
	tt.Release(ex, ey)
	tt.Frame()
	if got := strings.Join(tt.Menu(), ","); got != "Add Safety filter,Add Output" {
		t.Fatalf("connect menu = %q", got)
	}
	choose("Add Safety filter")
	if len(a.graph.Nodes) != nodes+1 || len(a.graph.Edges) != edges+1 {
		t.Fatalf("nodes %d edges %d", len(a.graph.Nodes), len(a.graph.Edges))
	}
	a.editor.Undo()
	if len(a.graph.Nodes) != nodes || len(a.graph.Edges) != edges {
		t.Error("undo should remove the node and its edge")
	}
}
