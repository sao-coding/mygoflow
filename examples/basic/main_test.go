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
	// 邊標籤跟著 top-k
	a.graph.Node("retriever").Data.(*retrieverState).topK = 8
	tt.Frame()
	if l := a.graph.Edge("e2").Label; l != "top-8" {
		t.Errorf("邊標籤應為 top-8: %q", l)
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
