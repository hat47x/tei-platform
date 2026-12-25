package dslsurface

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"testing"

	"tei/internal/semantic"
)

// A DSL source that declares types, data and relations can be projected into a
// product Workspace as two files: the native `.tei` grammar carries Type and
// Data, the authoring Markdown carries nothing but operators and rules. The
// product Loader then returns the same candidate slices this surface lowered.
// The one-concept fixture also projects into a product Workspace and decides
// there from the same typed rows.
func TestOneConceptFixtureProjectsIntoAProductWorkspace(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "one-concept.dsl"))
	native, err := ProjectNativeTEI(w)
	if err != nil {
		t.Fatalf("native: %v", err)
	}
	rules, err := ProjectMarkdown(w)
	if err != nil {
		t.Fatalf("rules: %v", err)
	}
	temp := t.TempDir()
	manifest := "workspace: p04_one_concept\nformatVersion: 1\nsources:\n  - semantic\n\nlanguages:\n  - tei.authoring/v1\n\nimplementations:\n  - operator: demo.qty_positive\n    use: tei.number.non-negative\n"
	if err := os.WriteFile(filepath.Join(temp, "tei.workspace.yaml"), []byte(manifest), 0o644); err != nil {
		t.Fatalf("manifest: %v", err)
	}
	dir := filepath.Join(temp, "semantic", "demo")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "definitions.tei"), []byte(native), 0o644); err != nil {
		t.Fatalf("native: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "rules.tei.md"), []byte("# rules\n\n```tei\n"+rules+"```\n"), 0o644); err != nil {
		t.Fatalf("rules: %v", err)
	}
	loaded, err := LoadWorkspace(temp, "demo")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if len(loaded.Namespace.Types) != 1 || len(loaded.Namespace.Data) != 2 || len(loaded.Rules) != 1 {
		t.Fatalf("loaded types=%d data=%d rules=%d", len(loaded.Namespace.Types), len(loaded.Namespace.Data), len(loaded.Rules))
	}
	rows, err := LoadRowsFile(filepath.Join("fixtures", "one-concept.rows.json"))
	if err != nil {
		t.Fatalf("rows: %v", err)
	}
	got, err := loaded.Decide("demo.pair.qty_positive", rows)
	if err != nil || got.State != StateSatisfied {
		t.Fatalf("decide: %+v %v", got, err)
	}
}

// The checked-in workspace fixture is the projection the CLI reads; this test
// keeps it loadable and decidable without regenerating it on the fly.
func TestOneConceptWorkspaceFixtureDecidesSatisfied(t *testing.T) {
	w, err := LoadWorkspace(filepath.Join("fixtures", "workspace-one-concept"), "demo")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	rows, err := LoadRowsFile(filepath.Join("fixtures", "one-concept.rows.json"))
	if err != nil {
		t.Fatalf("rows: %v", err)
	}
	got, err := w.Decide("demo.pair.qty_positive", rows)
	if err != nil || got.State != StateSatisfied {
		t.Fatalf("decide: %+v %v", got, err)
	}
}

func TestFullDslSourceProjectsIntoAProductWorkspace(t *testing.T) {
	w := lowerFiles(t,
		filepath.Join("fixtures", "sales.order.dsl"),
		filepath.Join("fixtures", "sales.validation.dsl"),
	)
	native, err := ProjectNativeTEI(w)
	if err != nil {
		t.Fatalf("project native: %v", err)
	}
	authoring, err := ProjectMarkdown(w)
	if err != nil {
		t.Fatalf("project markdown: %v", err)
	}

	temp := t.TempDir()
	manifest := "workspace: p04_projection\nformatVersion: 1\nsources:\n  - semantic\n\nlanguages:\n  - tei.authoring/v1\n"
	if err := os.WriteFile(filepath.Join(temp, "tei.workspace.yaml"), []byte(manifest), 0o644); err != nil {
		t.Fatalf("manifest: %v", err)
	}
	dir := filepath.Join(temp, "semantic", "sales")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "definitions.tei"), []byte("# projected types and data\n\n"+native), 0o644); err != nil {
		t.Fatalf("native: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "rules.tei.md"), []byte("# projected rules\n\n```tei\n"+authoring+"```\n"), 0o644); err != nil {
		t.Fatalf("authoring: %v", err)
	}

	product := loadProductNamespace(t, temp, "sales")

	a, _ := json.Marshal(normalizeProjection(projection{w.Namespace.Types, w.Namespace.Data, w.Namespace.Operators, w.Namespace.Validations}))
	b, _ := json.Marshal(normalizeProjection(projection{product.Types, product.Data, product.Operators, product.Validations}))
	if string(a) != string(b) {
		t.Fatalf("projected product namespace differs:\n surface: %s\n product: %s", a, b)
	}
}

// projection is the candidate slice set compared by the test above.
type projection struct {
	Types       []semantic.Type       `json:"types"`
	Data        []semantic.Data       `json:"data"`
	Operators   []semantic.Operator   `json:"operators"`
	Validations []semantic.Validation `json:"validations"`
}

// normalizeProjection orders declarations by identity, because the product
// Loader sorts some slices and this surface keeps source order. The order is a
// presentation choice; the declarations are compared as sets by ID.
func normalizeProjection(p projection) projection {
	out := projection{
		Types:       append([]semantic.Type(nil), p.Types...),
		Data:        append([]semantic.Data(nil), p.Data...),
		Operators:   append([]semantic.Operator(nil), p.Operators...),
		Validations: append([]semantic.Validation(nil), p.Validations...),
	}
	sort.Slice(out.Types, func(i, j int) bool { return out.Types[i].ID < out.Types[j].ID })
	sort.Slice(out.Operators, func(i, j int) bool { return out.Operators[i].ID < out.Operators[j].ID })
	sort.Slice(out.Validations, func(i, j int) bool { return out.Validations[i].ID < out.Validations[j].ID })
	sort.Slice(out.Data, func(i, j int) bool { return out.Data[i].ID < out.Data[j].ID })
	for i := range out.Data {
		data := &out.Data[i]
		data.Attributes = append([]semantic.Attribute(nil), data.Attributes...)
		data.Relations = append([]semantic.Relation(nil), data.Relations...)
		sort.Slice(data.Attributes, func(a, b int) bool { return data.Attributes[a].ID < data.Attributes[b].ID })
		sort.Slice(data.Relations, func(a, b int) bool { return data.Relations[a].ID < data.Relations[b].ID })
	}
	return out
}
