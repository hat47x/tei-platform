package dslsurface

import "fmt"

// ProjectabilityBoundaries reports rules and declarations that the reference
// accepts but the product rule-authoring surface refuses. It is an observation,
// not a change of meaning: evaluation keeps the reference semantics, and the
// Owner decides (D5/D6 in the acceptance brief) whether the reference should
// adopt the product rule or keep the difference as an explicit boundary.
//
// Two differences are reported:
//   - a rule whose operator states `refutes on some rows` or `confirms on some
//     rows` while the operator reads no column over all rows (the product
//     refuses such a operator: "a refutation is about the rows a rule reads");
//   - an operator or type declared outside the source namespace (the product
//     requires a declaration id to belong to the declared namespace; the
//     reference only enforces the rule for data declarations).
func ProjectabilityBoundaries(w *Workspace) []Diagnostic {
	var diags []Diagnostic
	ns := string(w.Namespace.ID)
	if ns == "" {
		return diags
	}

	for _, op := range w.Operators {
		if namespaceOf(string(op.ID)) != ns {
			diags = append(diags, Diagnostic{
				Code:    "E_PRODUCT_NAMESPACE",
				Message: fmt.Sprintf("operator %s is declared outside the source namespace %q; the product rule-authoring surface requires a declaration id to belong to the declared namespace", op.ID, ns),
			})
		}
		if (op.RefutesOnSomeRows || op.ConfirmsOnSomeRows) && !operatorHasEachRowInput(op) {
			verb := "refutes"
			if op.ConfirmsOnSomeRows {
				verb = "confirms"
			}
			diags = append(diags, Diagnostic{
				Code:    "E_PRODUCT_RULE_ROW_FLAG",
				Message: fmt.Sprintf("operator %s states %s on some rows but reads no column over all rows; the product refuses a refutation that is not about the rows a rule reads", op.ID, verb),
			})
		}
	}
	for _, typ := range w.Namespace.Types {
		if namespaceOf(string(typ.ID)) != ns {
			diags = append(diags, Diagnostic{
				Code:    "E_PRODUCT_NAMESPACE",
				Message: fmt.Sprintf("type %s is declared outside the source namespace %q; the product rule-authoring surface requires a declaration id to belong to the declared namespace", typ.ID, ns),
			})
		}
	}
	return diags
}
