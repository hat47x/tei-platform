package semantic

import (
	"fmt"
	"strings"

	"tei/internal/core"
)

// RuleInputRead describes one input of a rule's declared operator, in
// signature order. An input reads Attribute or supplies Literal, never both.
// Type is taken from the resolved Operator declaration. OfEachRow describes
// the declared read demand, not a completed Read.
type RuleInputRead struct {
	Name      string           `json:"name"`
	Type      OperatorInput    `json:"type"`
	Attribute core.CanonicalID `json:"attribute,omitempty"`
	Literal   string           `json:"literal,omitempty"`
	IsLiteral bool             `json:"isLiteral,omitempty"`
	OfEachRow bool             `json:"ofEachRow,omitempty"`
	AbsentAs  string           `json:"absentAs,omitempty"`
	IfPresent bool             `json:"ifPresent,omitempty"`
}

// RuleDirectReads is a read-only projection of the references a single
// semantic Validation declares. It is NOT a dependency closure: it neither
// inspects SQL/Query/Provider implementations nor qualifies their physical
// reads, Source revisions, coverage, snapshots or execution authority.
//
// Callers resolve the Rule ID against the existing Source Index to display
// its authored position. Input-specific source spans are not established by
// this projection and must not be fabricated.
type RuleDirectReads struct {
	Rule      core.CanonicalID `json:"rule"`
	Kind      ValidationKind   `json:"kind"`
	Attribute core.CanonicalID `json:"attribute"`
	Compared  core.CanonicalID `json:"compared,omitempty"`
	// IfPresent and OpenEnded retain the rule's declared absent-value semantics.
	// They do not qualify whether the input data was read completely.
	IfPresent bool             `json:"ifPresent,omitempty"`
	GroupBy   core.CanonicalID `json:"groupBy,omitempty"`
	OpenEnded bool             `json:"openEnded,omitempty"`
	Relation  core.CanonicalID `json:"relation,omitempty"`
	Operator  core.CanonicalID `json:"operator,omitempty"`
	// RefutesOnSomeRows is the operator's declared partial-read witness policy,
	// not evidence that any counterexample was actually observed.
	RefutesOnSomeRows bool            `json:"refutesOnSomeRows,omitempty"`
	Inputs            []RuleInputRead `json:"inputs,omitempty"`
}

// AttributeReference returns the qualified attribute an assignment names.
// It preserves the distinction from dotted decimal and quoted text literals.
// This establishes neither signature binding nor a declared target.
func (a ValidationInputAssignment) AttributeReference() core.CanonicalID {
	if !strings.Contains(a.Value, ".") {
		return ""
	}
	attribute, err := core.ParseCanonicalID(a.Value)
	if err != nil {
		return ""
	}
	return attribute
}

// ProjectRuleDirectReads projects the direct references of a validated rule.
// The caller supplies the complete set of declared operator contracts from
// the selected World; missing and ambiguous declarations are errors, not an
// empty read set. The projection neither evaluates the rule nor reads data.
//
// Named assignments are resolved against the operator signature instead of
// assumed to be in authoring order. Canonical attribute references are
// distinguished from constants by the same ParseCanonicalID contract used
// by semantic validation. A malformed/unresolved World must be validated
// before using this projection to plan any actual read.
func ProjectRuleDirectReads(rule Validation, declared []Operator) (RuleDirectReads, error) {
	if rule.ID == "" || !rule.Kind.Valid() || rule.Attribute == "" {
		return RuleDirectReads{}, fmt.Errorf("rule has no valid identity, kind or subject attribute")
	}
	out := RuleDirectReads{
		Rule: rule.ID, Kind: rule.Kind, Attribute: rule.Attribute,
		Compared: rule.Compared, IfPresent: rule.IfPresent,
		GroupBy: rule.GroupBy, OpenEnded: rule.OpenEnded,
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
	if err := CheckConditionalInput(rule, *contract); err != nil {
		return RuleDirectReads{}, err
	}
	out.RefutesOnSomeRows = contract.RefutesOnSomeRows
	inputs := contract.Inputs
	if len(inputs) == 0 {
		// Legacy one-input contracts have the same implicit input name as
		// validationeval's single-input reader.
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
		reading := RuleInputRead{Name: name, Type: input.Type, OfEachRow: input.OfEachRow}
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
			reading.IfPresent = assignment.IfPresent
			reading.Attribute = assignment.AttributeReference()
			if reading.Attribute == "" {
				if input.Type == OperatorInputPresence {
					// Presence has its own two literal words: its value
					// parser intentionally rejects both.
					if !IsOperatorCasePresenceWord(assignment.Value) {
						return RuleDirectReads{}, fmt.Errorf("rule %s input %q is not a presence literal or qualified attribute: %q", rule.ID, name, assignment.Value)
					}
				} else if _, err := ParseOperatorInputValue(input.Type, assignment.Value); err != nil {
					return RuleDirectReads{}, fmt.Errorf("rule %s input %q is not a valid %s literal or qualified attribute: %q: %w", rule.ID, name, input.Type, assignment.Value, err)
				}
				reading.Literal = assignment.Value
				reading.IsLiteral = true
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
