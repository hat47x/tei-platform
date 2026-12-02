package gamedomain

import (
	"fmt"
	"math/big"

	"tei/internal/core"
	"tei/internal/ir"
	"tei/internal/semantic"
	"tei/internal/semantic/validationeval"
	"tei/internal/workspace"
)

// Workspace is one loaded TEI Workspace, together with the rules the probe
// asks. Loading is the product's own Load: the probe adds no reader of its own.
type Workspace struct {
	loaded workspace.Result
	rules  []semantic.Validation
}

// LoadWorkspace loads root with the product loader and keeps the declared
// rules. A workspace that fails to load is an error, never an empty workspace:
// "nothing to check" and "could not read" are different answers.
func LoadWorkspace(root string) (Workspace, error) {
	loaded, err := workspace.Load(root)
	if err != nil {
		return Workspace{}, fmt.Errorf("workspace %s did not load: %w", root, err)
	}
	// Load returns source errors as its error. What remains to check here is
	// that the Workspace states rules at all, because a Workspace with none
	// answers no question this probe asks and would pass silently.
	var rules []semantic.Validation
	for _, namespace := range loaded.World.Semantics {
		for _, rule := range namespace.Validations {
			rules = append(rules, rule)
		}
	}
	if len(rules) == 0 {
		return Workspace{}, fmt.Errorf("workspace %s declares no validation", root)
	}
	return Workspace{loaded: loaded, rules: rules}, nil
}

// RuleIDs returns the Canonical IDs of the declared rules, in namespace then
// declaration order.
func (w Workspace) RuleIDs() []core.CanonicalID {
	ids := make([]core.CanonicalID, 0, len(w.rules))
	for _, rule := range w.rules {
		ids = append(ids, rule.ID)
	}
	return ids
}

// Rule returns one declared rule by ID.
func (w Workspace) Rule(id string) (semantic.Validation, bool) {
	for _, rule := range w.rules {
		if string(rule.ID) == id {
			return rule, true
		}
	}
	return semantic.Validation{}, false
}

// World is the loaded World, for a caller that reads the declarations.
func (w Workspace) World() ir.World { return w.loaded.World }

// DataExists reports whether the workspace declares one Data.
func (w Workspace) DataExists(data string) bool {
	for _, namespace := range w.loaded.World.Semantics {
		for _, item := range namespace.Data {
			if string(item.ID) == data {
				return true
			}
		}
	}
	return false
}

// AttributeIDs returns the Canonical IDs of the attributes of one Data.
func (w Workspace) AttributeIDs(data string) ([]core.CanonicalID, bool) {
	for _, namespace := range w.loaded.World.Semantics {
		for _, item := range namespace.Data {
			if string(item.ID) != data {
				continue
			}
			ids := make([]core.CanonicalID, 0, len(item.Attributes))
			for _, attribute := range item.Attributes {
				ids = append(ids, attribute.ID)
			}
			return ids, true
		}
	}
	return nil, false
}

// Record is one record of one Data, with the values an engine export supplied.
// A nil value is a value the record holds no value for. A key that is absent
// from the map is a value nobody read. The two are different states and the
// probe keeps them apart, because the evaluator decides differently on them.
//
// Numbers and texts are separate maps because the DSL declares the type of each
// attribute: a mode name is a text and cannot be read out of the number map
// without inventing a reading the declaration does not have.
type Record struct {
	Data    string
	Values  map[string]*big.Rat
	TextVal map[string]*string
}

// Decision is the product evaluator's answer for one rule and one record.
type Decision struct {
	Rule      string
	Result    validationeval.Result
	Undecided *validationeval.Undecided
}

// Decided reports whether the rule was decided, as opposed to left undecided.
func (d Decision) Decided() bool { return d.Result != "" }

// Decide asks one declared rule about one record through the product
// evaluator. The rule is the Workspace's, and the evaluator is the product's;
// the probe supplies only the adapter from its record to the reading boundary.
//
// The implementation is resolved the way the product resolves it: the rule's
// operator must have exactly one selected implementation, and a missing one is
// an error rather than a satisfied rule.
func (w Workspace) Decide(ruleID string, record Record, operatorImplementation string) (Decision, error) {
	rule, ok := w.Rule(ruleID)
	if !ok {
		return Decision{}, fmt.Errorf("the workspace declares no rule %q", ruleID)
	}
	if record.Data != "" && !w.DataExists(record.Data) {
		return Decision{}, fmt.Errorf("the workspace declares no Data %q", record.Data)
	}
	operators := validationeval.Operators{}
	if rule.Kind == semantic.ValidationOperator {
		if operatorImplementation == "" {
			return Decision{}, fmt.Errorf("rule %q is decided by operator %s, and no implementation was named",
				ruleID, rule.Operator)
		}
		declared, ok := operatorDeclaration(w.loaded.World, rule.Operator)
		if !ok {
			return Decision{}, fmt.Errorf("rule %q names operator %s, which the workspace does not declare",
				ruleID, rule.Operator)
		}
		implementations, err := validationeval.ResolveImplementations(
			[]validationeval.ImplementationSelection{{Operator: rule.Operator, Implementation: operatorImplementation}},
			validationeval.BuiltinImplementations(), nil)
		if err != nil {
			return Decision{}, fmt.Errorf("rule %q: %w", ruleID, err)
		}
		operators = validationeval.Operators{Declared: []semantic.Operator{declared}, Implementations: implementations}
	}
	decision, err := validationeval.Decide(rule, &recordSource{record: record}, operators)
	if err != nil {
		return Decision{}, fmt.Errorf("rule %q was not evaluated: %w", ruleID, err)
	}
	return Decision{Rule: ruleID, Result: decision.Result, Undecided: decision.Undecided}, nil
}

// operatorDeclaration finds the declared operator contract in the World.
func operatorDeclaration(world ir.World, operator core.CanonicalID) (semantic.Operator, bool) {
	for _, namespace := range world.Semantics {
		for _, declared := range namespace.Operators {
			if declared.ID == operator {
				return declared, true
			}
		}
	}
	return semantic.Operator{}, false
}

// recordSource answers a rule's reads from one record. It implements the
// product's reading boundaries, so a rule decides from the record's values and
// nothing else.
type recordSource struct {
	record Record
}

func (s *recordSource) ReadNumber(attribute core.CanonicalID) (validationeval.NumberReading, error) {
	value, read := s.record.Values[string(attribute)]
	if !read {
		return validationeval.NumberReading{State: validationeval.ValueNotFetched}, nil
	}
	if value == nil {
		return validationeval.NumberReading{State: validationeval.ValueNull}, nil
	}
	return validationeval.NumberReading{State: validationeval.ValuePresent, Value: new(big.Rat).Set(value)}, nil
}

func (s *recordSource) ReadRelationKeys(relation, attribute core.CanonicalID) (validationeval.RelationReading, error) {
	// The export states the actors of a snapshot, not the keys of a relation,
	// so a rule over a relation is refused rather than read as an empty one.
	return validationeval.RelationReading{}, fmt.Errorf(
		"the export states no keys for relation %s; the probe does not read it as empty", relation)
}

// ReadPresence answers from the same values the number reading uses: a record
// that holds a value is present, a record that holds none is null, and an
// attribute nobody read is not fetched. The mapping is the probe's and is
// stated here so a reader can see it is not the product's.
func (s *recordSource) ReadPresence(attribute core.CanonicalID) (validationeval.PresenceReading, error) {
	value, read := s.record.Values[string(attribute)]
	if !read {
		return validationeval.PresenceReading{State: validationeval.ValueNotFetched}, nil
	}
	if value == nil {
		return validationeval.PresenceReading{State: validationeval.ValueNull}, nil
	}
	return validationeval.PresenceReading{State: validationeval.ValuePresent}, nil
}

// ReadAttempt states that every value of one record came from one read of one
// snapshot. A rule that reads two attributes of the same record reads them
// from the same export entry, so it is decided rather than left undecided for
// want of an attempt (decision section 14.2 B-10).
func (s *recordSource) ReadAttempt(core.CanonicalID) (string, bool) {
	if s.record.Data == "" {
		return "", false
	}
	return "one engine export record of " + s.record.Data, true
}

// ReadAny answers an input declared `any` from whichever of the record's maps
// holds the attribute. The value keeps the type it was read as, which is what
// the evaluator's any-input contract requires: a number and a text are two
// values, not two spellings of one.
func (s *recordSource) ReadAny(attribute core.CanonicalID) (validationeval.AnyReading, error) {
	name := string(attribute)
	if value, read := s.record.TextVal[name]; read {
		if value == nil {
			return validationeval.AnyReading{State: validationeval.ValueNull}, nil
		}
		text := *value
		return validationeval.AnyReading{
			State: validationeval.ValuePresent,
			Value: semantic.AnyValue{Type: semantic.OperatorInputText, Text: &text},
		}, nil
	}
	if value, read := s.record.Values[name]; read {
		if value == nil {
			return validationeval.AnyReading{State: validationeval.ValueNull}, nil
		}
		return validationeval.AnyReading{
			State: validationeval.ValuePresent,
			Value: semantic.AnyValue{Type: semantic.OperatorInputNumber, Number: new(big.Rat).Set(value)},
		}, nil
	}
	return validationeval.AnyReading{State: validationeval.ValueNotFetched}, nil
}

var (
	_ validationeval.StatefulSource         = (*recordSource)(nil)
	_ validationeval.StatefulPresenceSource = (*recordSource)(nil)
	_ validationeval.StatefulAnySource      = (*recordSource)(nil)
)
