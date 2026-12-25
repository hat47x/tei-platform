package dslsurface

import "tei/internal/semantic"

// scalarComparison is a display hint for one comparison of present values.
// It does not describe coverage, absence, or decision semantics. Do not
// infer a symbol from an operator name or an implementation ID suffix.
func scalarComparison(rule RuleDecl, op semantic.Operator, implementation string) string {
	if rule.Rule.Kind != semantic.ValidationOperator || rule.ScopeRelation != "" || rule.RelationID != "" ||
		rule.Rule.Relation != "" || rule.GroupBy != "" || rule.Rule.GroupBy != "" ||
		rule.IfPresent || op.RefutesOnSomeRows || op.ConfirmsOnSomeRows ||
		len(op.Inputs) != 2 || len(rule.Inputs) != 2 {
		return ""
	}
	var symbol, bound string
	switch implementation {
	case "tei.number.at-most":
		symbol, bound = " <= ", "limit"
	case "tei.number.at-least":
		symbol, bound = " >= ", "floor"
	default:
		return ""
	}
	// The reference implementation consumes a positional pair. Require the
	// same names and order as the product's named input contract.
	for i, name := range []string{"value", bound} {
		decl, binding := op.Inputs[i], rule.Inputs[i]
		if decl.Name != name || decl.Type != semantic.OperatorInputNumber || decl.OfEachRow || decl.AbsentAs != "" ||
			binding.Name != name || binding.AbsentAs != "" || binding.IfPresent || binding.Ref == "" || binding.Constant != nil {
			return ""
		}
	}
	// The subject and the operator's first input must describe the same
	// attribute. Otherwise the hint would render a different predicate from the
	// rule the evaluator actually receives.
	if rule.Attribute == "" || rule.Rule.Attribute == "" || rule.Inputs[0].Ref != rule.Attribute || rule.Inputs[0].Ref != string(rule.Rule.Attribute) {
		return ""
	}
	// Only attribute references for now: don't round a numeric literal to
	// float64 and display the result as if it were the author's exact value.
	return rule.Inputs[0].Ref + symbol + rule.Inputs[1].Ref
}
