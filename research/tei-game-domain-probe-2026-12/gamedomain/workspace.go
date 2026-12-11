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
	// Relations holds, per relation Canonical ID, the rows of that relation.
	// A nil slice is a relation nobody read; an empty non-nil slice is a
	// relation that was read and has no rows. The two answer differently, so
	// the probe keeps them apart.
	Relations map[string][]Record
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
	rows, read := s.relationRows(relation)
	if !read {
		// A relation the record does not hold was not read. The probe does not
		// read it as an empty relation.
		return validationeval.RelationReading{}, fmt.Errorf(
			"the record holds no rows for relation %s; the probe does not read it as empty", relation)
	}
	_ = attribute
	reading := validationeval.RelationReading{Coverage: validationeval.CoverageComplete, Keys: make([]validationeval.KeyReading, 0, len(rows))}
	for index, row := range rows {
		if row.Values == nil && row.TextVal == nil {
			return validationeval.RelationReading{}, fmt.Errorf(
				"row %d of relation %s holds nothing to key", index, relation)
		}
		reading.Keys = append(reading.Keys, validationeval.KeyReading{State: validationeval.ValuePresent, Key: fmt.Sprintf("%s#%d", relation, index)})
	}
	return reading, nil
}

// ReadRelationNumbers reads one number attribute over every row of a relation.
//
// A row that holds no value for the attribute answers ValueNull, a row that
// holds a value answers ValuePresent, and a row nobody filled answers
// ValueNotFetched. The coverage is complete because the export states every
// row the probe was given; whether the engine exported every row it has is a
// different question the export cannot answer, and the probe does not claim it.
func (s *recordSource) ReadRelationNumbers(relation, attribute core.CanonicalID) (validationeval.NumberRowsReading, error) {
	rows, read := s.relationRows(relation)
	if !read {
		return validationeval.NumberRowsReading{}, fmt.Errorf(
			"the record holds no rows for relation %s; the probe does not read it as empty", relation)
	}
	out := validationeval.NumberRowsReading{Coverage: validationeval.CoverageComplete, Rows: make([]validationeval.NumberReading, 0, len(rows))}
	for _, row := range rows {
		value, ok := row.Values[string(attribute)]
		if !ok {
			out.Rows = append(out.Rows, validationeval.NumberReading{State: validationeval.ValueNotFetched})
			continue
		}
		if value == nil {
			out.Rows = append(out.Rows, validationeval.NumberReading{State: validationeval.ValueNull})
			continue
		}
		out.Rows = append(out.Rows, validationeval.NumberReading{State: validationeval.ValuePresent, Value: new(big.Rat).Set(value)})
	}
	return out, nil
}

// ReadRelationPresence answers whether every row of a relation holds a value
// for one attribute. It is the row form of ReadPresence and reports the same
// three states a single record reports.
func (s *recordSource) ReadRelationPresence(relation, attribute core.CanonicalID) (validationeval.PresenceRowsReading, error) {
	rows, read := s.relationRows(relation)
	if !read {
		return validationeval.PresenceRowsReading{}, fmt.Errorf(
			"the record holds no rows for relation %s; the probe does not read it as empty", relation)
	}
	out := validationeval.PresenceRowsReading{Coverage: validationeval.CoverageComplete, Rows: make([]validationeval.PresenceReading, 0, len(rows))}
	for _, row := range rows {
		out.Rows = append(out.Rows, presenceOf(row, string(attribute)))
	}
	return out, nil
}

// relationRows returns the rows of one relation, and whether the record holds
// that relation at all.
//
// A key that is absent from the map, and a key whose slice is nil, are both "not
// read": a caller that builds a Record and leaves the relation out has not told
// the probe the relation is empty, and reading that as empty would answer
// "every row holds a value" about no rows at all. An empty non-nil slice is a
// relation that was read and has no rows, which is a different state.
func (s *recordSource) relationRows(relation core.CanonicalID) ([]Record, bool) {
	rows, present := s.record.Relations[string(relation)]
	if !present || rows == nil {
		return nil, false
	}
	return rows, true
}
func presenceOf(row Record, attribute string) validationeval.PresenceReading {
	if value, read := row.Values[attribute]; read {
		if value == nil {
			return validationeval.PresenceReading{State: validationeval.ValueNull}
		}
		return validationeval.PresenceReading{State: validationeval.ValuePresent}
	}
	if value, read := row.TextVal[attribute]; read {
		if value == nil {
			return validationeval.PresenceReading{State: validationeval.ValueNull}
		}
		return validationeval.PresenceReading{State: validationeval.ValuePresent}
	}
	return validationeval.PresenceReading{State: validationeval.ValueNotFetched}
}

// ReadPresence answers from the same values the number reading uses: a record
// that holds a value is present, a record that holds none is null, and an
// attribute nobody read is not fetched. The mapping is the probe's and is
// stated here so a reader can see it is not the product's.
func (s *recordSource) ReadPresence(attribute core.CanonicalID) (validationeval.PresenceReading, error) {
	if value, read := s.record.Values[string(attribute)]; read {
		if value == nil {
			return validationeval.PresenceReading{State: validationeval.ValueNull}, nil
		}
		return validationeval.PresenceReading{State: validationeval.ValuePresent}, nil
	}
	// The row form (presenceOf) treats a text value as a value; the single
	// record form did not, so a presence rule about a text attribute stayed
	// undecided on records whose text the probe read. The two forms answer
	// the same question and now read the same channels.
	if value, read := s.record.TextVal[string(attribute)]; read {
		if value == nil {
			return validationeval.PresenceReading{State: validationeval.ValueNull}, nil
		}
		return validationeval.PresenceReading{State: validationeval.ValuePresent}, nil
	}
	return validationeval.PresenceReading{State: validationeval.ValueNotFetched}, nil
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

// ReadText answers a rule that reads one attribute as a text. It reads the
// TextVal map only: a value the record holds in the number map is not a text,
// and reading it as one would decide a text rule from a number the declaration
// never said was a text.
func (s *recordSource) ReadText(attribute core.CanonicalID) (validationeval.TextReading, error) {
	value, read := s.record.TextVal[string(attribute)]
	if !read {
		return validationeval.TextReading{State: validationeval.ValueNotFetched}, nil
	}
	if value == nil {
		return validationeval.TextReading{State: validationeval.ValueNull}, nil
	}
	return validationeval.TextReading{State: validationeval.ValuePresent, Value: *value}, nil
}

var (
	_ validationeval.StatefulSource            = (*recordSource)(nil)
	_ validationeval.StatefulPresenceSource    = (*recordSource)(nil)
	_ validationeval.StatefulAnySource         = (*recordSource)(nil)
	_ validationeval.StatefulTextSource        = (*recordSource)(nil)
	_ validationeval.StatefulRowNumberSource   = (*recordSource)(nil)
	_ validationeval.StatefulPresenceRowSource = (*recordSource)(nil)
)
