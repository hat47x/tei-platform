package dslsurface

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"tei/internal/semantic"
	"tei/internal/workspace"
)

// checkLoaderParity reads one product Workspace fixture, finds its semantic
// namespace, and compares the product Loader's Operators and Validations with
// this surface's lowering of the same rule-authoring source. Native `.tei`
// declarations are outside this source; extras states which ones are expected.
func checkLoaderParity(t *testing.T, root, namespace, sourceRel string, extras map[string]semantic.ValidationKind) {
	t.Helper()
	result, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("product loader refused %s: %v", root, err)
	}
	var product *semantic.Namespace
	for i := range result.World.Semantics {
		if string(result.World.Semantics[i].ID) == namespace {
			product = &result.World.Semantics[i]
		}
	}
	if product == nil {
		t.Fatalf("product loader produced no %s namespace: %+v", namespace, result.World.Semantics)
	}

	path := filepath.Join(root, sourceRel)
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	w, err := LowerMarkdown(path, string(b))
	if err != nil {
		t.Fatalf("surface: %v", err)
	}

	if len(w.Namespace.Operators) != len(product.Operators) {
		t.Fatalf("%s operators: surface %d, product %d", namespace, len(w.Namespace.Operators), len(product.Operators))
	}
	productOps := map[string]semantic.Operator{}
	for _, op := range product.Operators {
		productOps[string(op.ID)] = op
	}
	for _, op := range w.Namespace.Operators {
		po, ok := productOps[string(op.ID)]
		if !ok {
			t.Fatalf("product loader has no operator %s", op.ID)
		}
		if po.RefutesOnSomeRows != op.RefutesOnSomeRows || po.ConfirmsOnSomeRows != op.ConfirmsOnSomeRows {
			t.Fatalf("%s flags differ: %+v vs %+v", op.ID, po, op)
		}
		if len(po.Inputs) != len(op.Inputs) {
			t.Fatalf("%s inputs: product %d, surface %d", op.ID, len(po.Inputs), len(op.Inputs))
		}
		for i := range op.Inputs {
			if po.Inputs[i] != op.Inputs[i] {
				t.Fatalf("%s input %d differs: product %+v, surface %+v", op.ID, i, po.Inputs[i], op.Inputs[i])
			}
		}
	}

	productVals := map[string]semantic.Validation{}
	for _, v := range product.Validations {
		productVals[string(v.ID)] = v
	}
	for _, v := range w.Namespace.Validations {
		pv, ok := productVals[string(v.ID)]
		if !ok {
			t.Fatalf("product loader has no validation %s", v.ID)
		}
		a, _ := json.Marshal(pv)
		b, _ := json.Marshal(v)
		if string(a) != string(b) {
			t.Fatalf("%s differs:\n product: %s\n surface: %s", v.ID, a, b)
		}
		delete(productVals, string(v.ID))
	}
	if len(productVals) != len(extras) {
		t.Fatalf("unexpected product validations outside this source: %+v", productVals)
	}
	for id, kind := range extras {
		v, ok := productVals[id]
		if !ok || v.Kind != kind {
			t.Fatalf("expected native validation %s (%s), got %+v", id, kind, productVals)
		}
	}
}

// The first fixture also declares one validation in the native .tei grammar.
func TestLoweredRulesMatchTheProductWorkspaceLoader(t *testing.T) {
	checkLoaderParity(t, filepath.Join("..", "..", "testdata", "model-test-cases", "workspace"),
		"cases", filepath.Join("semantic", "cases", "rules.tei.md"),
		map[string]semantic.ValidationKind{"cases.order_line.quantity_positive": semantic.ValidationPositive})
}

// A second domain (probe, money amounts and two constant ranges) compares with
// the same product Loader, with no native validation to exclude.
func TestSecondDomainMatchesTheProductWorkspaceLoader(t *testing.T) {
	checkLoaderParity(t, filepath.Join("..", "..", "testdata", "model-test-cases", "contradiction"),
		"probe", filepath.Join("semantic", "probe", "rules.tei.md"), nil)
}

// The source pairs a rule with an example table. The namespace comparison is
// about the declarations; whether the example can be asked is a separate check.
func TestExampleSourceMatchesTheProductWorkspaceLoader(t *testing.T) {
	checkLoaderParity(t, filepath.Join("..", "..", "testdata", "model-test-cases", "example-unchecked"),
		"cases", filepath.Join("semantic", "cases", "rules.tei.md"), nil)
}
