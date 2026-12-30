package dslsurface

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/semantic"
	"tei/internal/workspace"
)

func copyFile(t *testing.T, src, dst string) {
	t.Helper()
	b, err := os.ReadFile(src)
	if err != nil {
		t.Fatalf("read %s: %v", src, err)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(dst, b, 0o644); err != nil {
		t.Fatalf("write %s: %v", dst, err)
	}
}

func loadProductNamespace(t *testing.T, root, namespace string) *semantic.Namespace {
	t.Helper()
	result, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("product loader refused %s: %v", root, err)
	}
	for i := range result.World.Semantics {
		if string(result.World.Semantics[i].ID) == namespace {
			return &result.World.Semantics[i]
		}
	}
	t.Fatalf("product loader produced no %s namespace", namespace)
	return nil
}

// The projection is a write path: the same candidates this surface lowered are
// written as a tei.authoring/v1 Markdown source and read back by the product
// Workspace Loader. The comparison is the whole namespace, not only the rules
// this surface wrote.
func TestProjectedSourceIsReadByTheProductLoader(t *testing.T) {
	fixture := filepath.Join("..", "..", "testdata", "model-test-cases", "workspace")
	sourcePath := filepath.Join(fixture, "semantic", "cases", "rules.tei.md")
	b, err := os.ReadFile(sourcePath)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	w, err := LowerMarkdown(sourcePath, string(b))
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	projected, err := ProjectMarkdown(w)
	if err != nil {
		t.Fatalf("project: %v", err)
	}

	temp := t.TempDir()
	copyFile(t, filepath.Join(fixture, "tei.workspace.yaml"), filepath.Join(temp, "tei.workspace.yaml"))
	copyFile(t, filepath.Join(fixture, "semantic", "cases", "order.tei"), filepath.Join(temp, "semantic", "cases", "order.tei"))
	if err := os.WriteFile(filepath.Join(temp, "semantic", "cases", "projected.tei.md"), []byte("# projected\n\n```tei\n"+projected+"```\n"), 0o644); err != nil {
		t.Fatalf("write projected: %v", err)
	}

	original := loadProductNamespace(t, fixture, "cases")
	projectedNS := loadProductNamespace(t, temp, "cases")

	a, _ := json.Marshal(struct {
		Operators   []semantic.Operator   `json:"operators"`
		Validations []semantic.Validation `json:"validations"`
	}{original.Operators, original.Validations})
	c, _ := json.Marshal(struct {
		Operators   []semantic.Operator   `json:"operators"`
		Validations []semantic.Validation `json:"validations"`
	}{projectedNS.Operators, projectedNS.Validations})
	if string(a) != string(c) {
		t.Fatalf("projected namespace differs from the original:\n original: %s\n projected: %s", a, c)
	}
}

// The same projection must be readable by our own reader without changing the
// operators or validations it declares.
func TestProjectionRoundTripsThroughOurReader(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.validation.dsl"))
	md, err := ProjectMarkdown(w)
	if err != nil {
		t.Fatalf("project: %v", err)
	}
	forms, err := ReadMarkdown("# projected\n\n```tei\n" + md + "```\n")
	if err != nil {
		t.Fatalf("read projected: %v", err)
	}
	again, err := Lower(forms)
	if err != nil {
		t.Fatalf("lower projected: %v", err)
	}
	a, _ := json.Marshal(struct {
		Operators   []semantic.Operator   `json:"operators"`
		Validations []semantic.Validation `json:"validations"`
	}{w.Namespace.Operators, w.Namespace.Validations})
	b, _ := json.Marshal(struct {
		Operators   []semantic.Operator   `json:"operators"`
		Validations []semantic.Validation `json:"validations"`
	}{again.Namespace.Operators, again.Namespace.Validations})
	if string(a) != string(b) {
		t.Fatalf("round trip changed the declarations:\n before: %s\n after: %s", a, b)
	}
}

// A grouped rule has no product surface to write to, so it is refused rather
// than written as something the product would read differently.
func TestProjectionRefusesGroupedRule(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "groups.demo.dsl"))
	_, err := ProjectMarkdown(w)
	if err == nil || !strings.Contains(err.Error(), "E_PROJECT_GROUPED") {
		t.Fatalf("err = %v", err)
	}
}
