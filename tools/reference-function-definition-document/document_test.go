package funcdoc

import (
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/ir"
	"tei/internal/semantic"
	"tei/internal/workspace"
)

func world() ir.World {
	return ir.World{
		Semantics: []semantic.Namespace{{ID: "s",
			Data:        []semantic.Data{{ID: "s.order", Symbol: "Order"}},
			Validations: []semantic.Validation{{ID: "s.positive"}},
			Capabilities: []semantic.Capability{{
				ID: "s.place", Symbol: "place",
				Inputs:   []semantic.Parameter{{Name: "order", Type: "s.order"}},
				Output:   "s.order",
				Outcomes: []semantic.Outcome{{Name: "placed", Payload: "s.order"}},
				Effect:   &semantic.DataEffect{Kind: semantic.DataEffectCreate, Data: "s.order"},
			}},
		}},
		Applications: []application.Application{
			{ID: "app.empty"},
			{ID: "app.main", SemanticUses: []core.CanonicalID{"s"}, Validations: []core.CanonicalID{"s.positive", "s.ghost"},
				Patterns: []application.Pattern{
					{ID: "app.main.browse", Kind: application.PatternBrowse, Data: "s.order"},
					{ID: "app.main.place", Kind: application.PatternCommand, Capability: "s.place"},
					{ID: "app.main.broken", Kind: application.PatternCommand, Capability: "s.gone"},
					{ID: "app.main.ghost", Kind: application.PatternBrowse, Data: "s.nowhere"},
				}},
		},
	}
}

func TestRendersDeclaredContentWithCapabilityDetails(t *testing.T) {
	doc, err := Render(world())
	if err != nil {
		t.Fatal(err)
	}
	md := doc.Markdown
	for _, want := range []string{
		"## `app.main`", "| `app.main.browse` | browse |", "### Capability `s.place`",
		"入力: `order`: `s.order`", "業務上の結末 `placed`", "宣言された効果: create（`s.order`）",
		"評価する検証（宣言順）: `s.positive`、`s.ghost`（未解決）",
	} {
		if !strings.Contains(md, want) {
			t.Fatalf("missing %q in:\n%s", want, md)
		}
	}
	if !strings.Contains(md, "Patternは宣言されていません") {
		t.Fatal("Application without Pattern not stated")
	}
}

func TestUnresolvedReferencesAreListedNotHidden(t *testing.T) {
	doc, _ := Render(world())
	got := strings.Join(doc.Unresolved, "\n")
	for _, want := range []string{"s.ghost", "s.gone", "s.nowhere"} {
		if !strings.Contains(got, want) {
			t.Fatalf("unresolved %q missing: %v", want, doc.Unresolved)
		}
	}
	if !strings.Contains(doc.Markdown, "## 未解決の事項") {
		t.Fatal("section missing")
	}
}

func TestStatesLimitsAndIsRepeatable(t *testing.T) {
	a, _ := Render(world())
	b, _ := Render(world())
	if a.Digest != b.Digest || a.Markdown != b.Markdown {
		t.Fatal("not repeatable")
	}
	for _, want := range []string{"編集しても、意味の正本には反映されません", "実際の副作用の観測ではありません", a.StructureRevision} {
		if !strings.Contains(a.Markdown, want) {
			t.Fatalf("missing %q", want)
		}
	}
}

func TestOrderOfApplicationsDoesNotChangeTheBody(t *testing.T) {
	w := world()
	a, _ := Render(w)
	w.Applications[0], w.Applications[1] = w.Applications[1], w.Applications[0]
	b, _ := Render(w)
	body := func(d Document) string { return strings.ReplaceAll(d.Markdown, d.StructureRevision, "") }
	if body(a) != body(b) {
		t.Fatal("body depends on input order")
	}
}

func TestMarkdownWorkspaceRulesAreDocumentedWithoutApplication(t *testing.T) {
	root := filepath.Join("..", "..", "internal", "workspace", "testdata", "tei-md-rule")
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.World.Applications) != 0 {
		t.Fatal("fixture must have no Application")
	}
	doc, err := Render(loaded.World)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"Application: 0件",
		"Applicationからの参照や実行を保証するものではありません",
		"### 規則 `sales.order_line.quantity_positive`",
		"対象属性: `sales.order_line.quantity`",
		"属性型: `std.decimal`",
		"値が 0 より大きい場合に適合、0 以下の場合に不適合",
		"値が null または未取得の場合: 未決",
		"### 規則 `sales.order.lines.line_number_unique`",
		"関連: `sales.order.lines`",
		"判定条件: この文書では未展開",
	} {
		if !strings.Contains(doc.Markdown, want) {
			t.Fatalf("missing %q in:\n%s", want, doc.Markdown)
		}
	}
	if strings.Contains(doc.Markdown, "sales.order_line.unit_price_positive") {
		t.Fatal("quotation became a rule definition")
	}
	// In particular, an unsupported relation rule must not inherit the
	// positive rule's condition just because both read a numeric attribute.
	if strings.Count(doc.Markdown, "値が 0 より大きい場合に適合") != 1 {
		t.Fatal("positive condition must describe exactly one rule")
	}
}
