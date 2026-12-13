package dslsurface

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"tei/internal/semantic"
	"tei/internal/workspace"
)

// The product Workspace loader reads the same `tei.authoring/v1` source and
// builds semantic.Namespace candidates from it. This test compares that
// conversion with our lowering, so the parity claim reaches the loader, not
// only the parser.
func TestLoweredRulesMatchTheProductWorkspaceLoader(t *testing.T) {
	root := filepath.Join("..", "..", "testdata", "model-test-cases", "workspace")
	result, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("product loader refused %s: %v", root, err)
	}
	var product *semantic.Namespace
	for i := range result.World.Semantics {
		if string(result.World.Semantics[i].ID) == "cases" {
			product = &result.World.Semantics[i]
		}
	}
	if product == nil {
		t.Fatalf("product loader produced no cases namespace: %+v", result.World.Semantics)
	}

	path := filepath.Join(root, "semantic", "cases", "rules.tei.md")
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	w, err := LowerMarkdown(path, string(b))
	if err != nil {
		t.Fatalf("surface: %v", err)
	}

	// Operators: same ids, inputs, flags.
	if len(w.Namespace.Operators) != len(product.Operators) {
		t.Fatalf("operators: surface %d, product %d", len(w.Namespace.Operators), len(product.Operators))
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

	// Validations: same ids, kinds and inputs. The Workspace also declares one
	// validation in the native .tei grammar (order.tei), which this source does
	// not read; it is the only expected extra.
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
	if len(productVals) != 1 {
		t.Fatalf("unexpected product validations outside this source: %+v", productVals)
	}
	native, ok := productVals["cases.order_line.quantity_positive"]
	if !ok || native.Kind != semantic.ValidationPositive {
		t.Fatalf("the one extra validation is not the native positive rule: %+v", productVals)
	}
}
