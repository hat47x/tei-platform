package semantic

import (
	"fmt"

	"tei/internal/core"
)

// RuleInputRead describes an operator input in signature order. An input
// reads Attribute or supplies Literal, never both. OfEachRow describes the
// declared demand and does not attest that any relation was actually read.
type RuleInputRead struct {
	Name      string           `json:"name"`
	Attribute core.CanonicalID `json:"attribute,omitempty"`
	Literal   string           `json:"literal,omitempty"`
	IsLiteral bool             `json:"isLiteral,omitempty"`
	OfEachRow bool             `json:"ofEachRow,omitempty"`
	AbsentAs  string           `json:"absentAs,omitempty"`
}

// RuleDirectReads is a read-only projection of what one Validation declares.
// It is not a dependency closure: Query/SQL/Provider internals, hidden
// filters, dynamic reads, Source revisions, coverage and authority are not
// proven by this value. A caller must use the existing Source Index to locate
// the Rule; this projection does not invent input-specific source spans.
type RuleDirectReads struct {
	Rule      core.CanonicalID `json:"rule"`
	Kind      ValidationKind   `json:"kind"`
	Attribute core.CanonicalID `json:"attribute"`
	Compared  core.CanonicalID `json:"compared,omitempty"`
	GroupBy   core.CanonicalID `json:"groupBy,omitempty"`
	Relation  core.CanonicalID `json:"relation,omitempty"`
	Operator  core.CanonicalID `json:"operator,omitempty"`
	Inputs    []RuleInputRead  `json:"inputs,omitempty"`
}

// ProjectRuleDirectReads reports direct references without reading data or
// evaluating the rule. The caller supplies all operator declarations in the
// selected, validated World. Missing or ambiguous declarations are refused.
// The operator signature, not assignment order, determines input order.
//
// A literal is recognized using its declared input type before a CanonicalID
// is considered. This matters for truth literals ("true"/"false"), which also
// happen to be legal single-segment canonical names. The caller must still
// validate attribute existence and Scope before using this to plan a read.
func ProjectRuleDirectReads(rule Validation, declared []Operator) (RuleDirectReads, error) {
	if rule.ID == "" || !rule.Kind.Valid() || rule.Attribute == "" {
		return RuleDirectReads{}, fmt.Errorf("rule has no valid identity, kind or subject attribute")
	}
	out := RuleDirectReads{
		Rule: rule.ID, Kind: rule.Kind, Attribute: rule.Attribute,
		Compared: rule.Compared, GroupBy: rule.GroupBy,
		Relation: rule.Relation, Operator: rule.Operator,
	}
	if rule.Kind != ValidationOperator {
		if rule.Operator != "" || len(rule.Inputs) != 0 {
			return RuleDirectReads{}, fmt.Errorf("non-operator rule %s carries operator input bindings", rule.ID)
		}
		return out, nil
	}
	if rule.Operator == "" {
		return RuleDirectReads{}, fmt.Errorf("operator rule %s names no operator", rule.ID)
	}
	var contract *Operator
	for i := range declared {
		if declared[i].ID != rule.Operator {
			continue
		}
		if contract != nil {
			return RuleDirectReads{}, fmt.Errorf("operator %s has duplicate declarations", rule.Operator)
		}
		contract = &declared[i]
	}
	if contract == nil {
		return RuleDirectReads{}, fmt.Errorf("operator rule %s uses undeclared operator %s", rule.ID, rule.Operator)
	}
	inputs := contract.Inputs
	if len(inputs) == 0 {
		// The legacy single-input declaration has an implicit value name.
		name := contract.InputName
		if name == "" {
			name = "value"
		}
		inputs = []OperatorInputDeclaration{{Name: name, Type: contract.Input, AbsentAs: contract.AbsentAs}}
	}
	if len(inputs) == 0 || !inputs[0].Type.Valid() {
		return RuleDirectReads{}, fmt.Errorf("operator %s has no readable first input", contract.ID)
	}
	declaredNames := make(map[string]bool, len(inputs))
	for _, input := range inputs {
		name := input.Name
		if name == "" {
			name = "value"
		}
		if declaredNames[name] {
			return RuleDirectReads{}, fmt.Errorf("operator %s declares input %q twice", contract.ID, name)
		}
		declaredNames[name] = true
	}
	assignments := make(map[string]ValidationInputAssignment, len(rule.Inputs))
	for _, assignment := range rule.Inputs {
		if assignment.Name == "" {
			return RuleDirectReads{}, fmt.Errorf("rule %s has an unnamed operator assignment", rule.ID)
		}
		if !declaredNames[assignment.Name] {
			return RuleDirectReads{}, fmt.Errorf("rule %s assigns undeclared operator input %q", rule.ID, assignment.Name)
		}
		if _, exists := assignments[assignment.Name]; exists {
			return RuleDirectReads{}, fmt.Errorf("rule %s assigns operator input %q twice", rule.ID, assignment.Name)
		}
		assignments[assignment.Name] = assignment
	}
	out.Inputs = make([]RuleInputRead, 0, len(inputs))
	for i, input := range inputs {
		name := input.Name
		if name == "" {
			name = "value"
		}
		if !input.Type.Valid() {
			return RuleDirectReads{}, fmt.Errorf("operator %s input %q has unknown type %q", contract.ID, name, input.Type)
		}
		reading := RuleInputRead{Name: name, OfEachRow: input.OfEachRow}
		if i == 0 {
			if _, duplicate := assignments[name]; duplicate {
				return RuleDirectReads{}, fmt.Errorf("rule %s assigns the subject input %q a second time", rule.ID, name)
			}
			reading.Attribute = rule.Attribute
			reading.AbsentAs = input.AbsentAs
		} else {
			assignment, found := assignments[name]
			if !found {
				return RuleDirectReads{}, fmt.Errorf("rule %s has no assignment for operator input %q", rule.ID, name)
			}
			reading.AbsentAs = assignment.AbsentAs
			if _, err := ParseOperatorInputValue(input.Type, assignment.Value); err == nil {
				reading.Literal = assignment.Value
				reading.IsLiteral = true
			} else if attribute, idErr := core.ParseCanonicalID(assignment.Value); idErr == nil {
				reading.Attribute = attribute
			} else {
				return RuleDirectReads{}, fmt.Errorf("rule %s input %q is neither a %s literal nor a canonical attribute reference: %q", rule.ID, name, input.Type, assignment.Value)
			}
			delete(assignments, name)
		}
		out.Inputs = append(out.Inputs, reading)
	}
	for name := range assignments {
		return RuleDirectReads{}, fmt.Errorf("rule %s assigns undeclared operator input %q", rule.ID, name)
	}
	return out, nil
}
