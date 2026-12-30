package dslsurface

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"tei/internal/syntax"
)

func lowerFiles(t *testing.T, paths ...string) *Workspace {
	t.Helper()
	var forms []Form
	for _, path := range paths {
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		f, err := Read(b)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		forms = append(forms, f...)
	}
	w, err := Lower(forms)
	if err != nil {
		t.Fatalf("lower: %v", err)
	}
	return w
}

func lowerSource(t *testing.T, src string) (*Workspace, error) {
	t.Helper()
	forms, err := Read([]byte(src))
	if err != nil {
		return nil, err
	}
	return Lower(forms)
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("json: %v", err)
	}
	return string(b)
}

func canonical(t *testing.T, w *Workspace) string {
	t.Helper()
	b, err := w.CanonicalJSON()
	if err != nil {
		t.Fatalf("canonical json: %v", err)
	}
	return b
}

func productNamespace(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	ns, err := syntax.NewParser(string(b)).ParseSemanticFile()
	if err != nil {
		t.Fatalf("product parser refused %s: %v", path, err)
	}
	out, err := json.Marshal(ns)
	if err != nil {
		t.Fatalf("json: %v", err)
	}
	return string(out)
}

// The first integration claim is narrow: the same declarations, written on the
// new surface, lower to the same candidate types that the product parser
// already produces for the existing *.tei fixtures. The test compares the
// candidate slices, not acceptance: neither parser decides meaning.
func TestLowerMatchesProductParserForOrderFixture(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.order.dsl"))
	var got struct {
		Types []any `json:"types"`
		Data  []any `json:"data"`
	}
	if err := json.Unmarshal([]byte(mustJSON(t, w.Namespace)), &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	var want struct {
		Types []any `json:"types"`
		Data  []any `json:"data"`
	}
	if err := json.Unmarshal([]byte(productNamespace(t, filepath.Join("..", "workspace", "semantic", "sales", "order.tei"))), &want); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	if mustJSON(t, got.Types) != mustJSON(t, want.Types) {
		t.Fatalf("types differ:\n got: %s\nwant: %s", mustJSON(t, got.Types), mustJSON(t, want.Types))
	}
	if mustJSON(t, got.Data) != mustJSON(t, want.Data) {
		t.Fatalf("data differ:\n got: %s\nwant: %s", mustJSON(t, got.Data), mustJSON(t, want.Data))
	}
}

func TestLowerMatchesProductParserForValidationFixture(t *testing.T) {
	w := lowerFiles(t,
		filepath.Join("fixtures", "sales.order.dsl"),
		filepath.Join("fixtures", "sales.validation.dsl"),
	)
	var got struct {
		Validations []any `json:"validations"`
	}
	if err := json.Unmarshal([]byte(mustJSON(t, w.Namespace)), &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	var want struct {
		Validations []any `json:"validations"`
	}
	if err := json.Unmarshal([]byte(productNamespace(t, filepath.Join("..", "workspace", "semantic", "sales", "validation.tei"))), &want); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if mustJSON(t, got.Validations) != mustJSON(t, want.Validations) {
		t.Fatalf("validations differ:\n got: %s\nwant: %s", mustJSON(t, got.Validations), mustJSON(t, want.Validations))
	}
}

func TestLowerIsIndependentOfDeclarationOrder(t *testing.T) {
	a := `namespace sales
data OrderLine
  attribute quantity std.decimal
rule sales.order_line.quantity_positive
  attribute sales.order_line.quantity
  is positive
`
	b := `namespace sales
rule sales.order_line.quantity_positive
  attribute sales.order_line.quantity
  is positive
data OrderLine
  attribute quantity std.decimal
`
	wa, err := lowerSource(t, a)
	if err != nil {
		t.Fatalf("lower a: %v", err)
	}
	wb, err := lowerSource(t, b)
	if err != nil {
		t.Fatalf("lower b: %v", err)
	}
	if canonical(t, wa) != canonical(t, wb) {
		t.Fatalf("canonical output depends on declaration order:\n%s\n%s", canonical(t, wa), canonical(t, wb))
	}
}

func TestLowerRecordsRolesFromOneCarrier(t *testing.T) {
	w := lowerFiles(t, filepath.Join("fixtures", "sales.demo.dsl"))
	roles := map[string][]string{}
	for _, r := range w.Roles {
		roles[r.Subject] = append(roles[r.Subject], r.Role)
	}
	checks := []struct {
		subject string
		roles   []string
	}{
		{"sales.order_line", []string{RoleData, "rule-subject"}},
		{"sales.order", []string{RoleData}},
		{"sales.order.lines", []string{RoleRelation}},
		{"sales.non_negative", []string{RoleOperator}},
		{"sales.order_line.quantity_positive", []string{RoleRule}},
	}
	for _, c := range checks {
		got := roles[c.subject]
		if len(got) == 0 {
			t.Fatalf("%s has no role binding", c.subject)
		}
		for _, want := range c.roles {
			found := false
			for _, g := range got {
				if g == want {
					found = true
				}
			}
			if !found {
				t.Fatalf("%s has roles %v, want %s", c.subject, got, want)
			}
		}
	}
}
