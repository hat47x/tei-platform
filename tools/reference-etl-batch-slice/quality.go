package etlbatchslice

import (
	"fmt"
	"math/big"
	"sort"

	"tei/internal/core"
	"tei/internal/semantic"
	"tei/internal/semantic/validationeval"
)

// QualityResult is the answer of the declared quality gate for one run.
//
// The rules are the `validation ... positive` declarations the Workspace
// already owns: this package reads them, it does not re-declare them. Every
// answer uses validationeval's own words — satisfied and not-satisfied — and
// answers the evaluator could not give stay undecided with their reason, so a
// reader compares one vocabulary instead of two.
type QualityResult struct {
	// Rules lists the declared positive rules this run evaluated, in
	// declaration order.
	Rules []QualityRule `json:"rules"`
	// Rows carries one answer per evaluated row, ordered by row number.
	Rows []QualityRow `json:"rows"`
	// Unchecked names what this gate cannot decide, so a green result is not
	// read as "the data is valid".
	Unchecked []string `json:"unchecked"`
}

// QualityRelationResult is the relation-scope half of the quality gate: one
// answer per declared relation-unique rule the read could judge, and the
// rules it could not, named in Unchecked rather than half-decided.
type QualityRelationResult struct {
	Rules     []QualityRelationRule `json:"rules"`
	Unchecked []string              `json:"unchecked"`
}

// QualityRule is one declared rule and what the run answered about it.
type QualityRule struct {
	ID        string `json:"id"`
	Attribute string `json:"attribute"`
	// Satisfied / NotSatisfied / Undecided count the rows. The three counts
	// never add up to a fourth claim: undecided rows stay undecided (no
	// partial-to-complete rounding, N-10).
	Satisfied    int `json:"satisfied"`
	NotSatisfied int `json:"notSatisfied"`
	Undecided    int `json:"undecided"`
}

// QualityRelationRule is one declared relation-unique rule and the run's
// answer about the whole relation. It is a relation-scope answer — one per
// rule per run — and lives beside, never inside, the row-scope answers: a
// decision about the relation is not a decision about one row.
type QualityRelationRule struct {
	ID        string `json:"id"`
	Relation  string `json:"relation"`
	Attribute string `json:"attribute"`
	// State is validationeval's own word: "satisfied", "not-satisfied", or
	// "undecided". An undecided state carries its reason in Undecided, in
	// the evaluator's own vocabulary.
	State     string `json:"state"`
	Undecided string `json:"undecided,omitempty"`
	// ObservedKeys counts the key observations the rule was judged over,
	// including the rows the read excluded. It is the width of the relation
	// this answer speaks about.
	ObservedKeys int `json:"observedKeys"`
}

// QualityRow is one row's declared-rule answer. Codes name which rule did not
// hold, or which rule the run could not decide, without quoting the value: a
// rejected row's value never leaves the reader (design §W1).
type QualityRow struct {
	Row int `json:"row"`
	// Satisfied is true when every declared rule of this run held for this
	// row. A row with a not-satisfied or undecided rule is not satisfied,
	// and Codes says which.
	Satisfied bool     `json:"satisfied"`
	Codes     []string `json:"codes,omitempty"`
}

// ErrUnknownQualityRule reports a rule reference that no namespace of the
// loaded World declares. It is a configuration failure, not a data result: the
// run is refused rather than evaluated with fewer rules, because evaluating
// fewer rules than declared would quietly lower the gate.
type ErrUnknownQualityRule struct {
	ID string
}

func (e *ErrUnknownQualityRule) Error() string {
	return fmt.Sprintf("unknown quality rule %q: no namespace of the Workspace declares it", e.ID)
}

// RuleIDsOf returns the canonical IDs of the declared positive validations
// that target attributes of the given Data, in declaration order.
//
// Only `positive` rules are selected: they are the row-scope rules this slice
// can decide from one row's cells. relation-unique and the other relation-scope
// kinds need a relation reading this TSV slice does not have, so they stay
// unclaimed rather than half-decided.
func RuleIDsOf(world namespaceSource, data *semantic.Data) []string {
	if data == nil {
		return nil
	}
	var ids []string
	for _, ns := range world.Namespaces() {
		for _, rule := range ns.Validations {
			if rule.Kind != semantic.ValidationPositive {
				continue
			}
			for _, attribute := range data.Attributes {
				if rule.Attribute == attribute.ID {
					ids = append(ids, string(rule.ID))
					break
				}
			}
		}
	}
	return ids
}

// namespaceSource is this package's own minimal view of ir.World: the
// namespaces that carry declared validations. Declaring the view here keeps
// the quality gate testable without building a whole World.
type namespaceSource interface {
	Namespaces() []semantic.Namespace
}

// qualitySource adapts one read Row to the evaluator's legacy Source contract:
// Number answers the declared attribute's cell as a big.Rat. A cell the row
// does not carry, or holds without a parseable decimal, is an error to the
// evaluator — the undecided path — and is never read as zero (N-01).
type qualitySource struct {
	row        Row
	attributes map[core.CanonicalID]string // canonical attribute ID -> cell symbol
}

func (s qualitySource) Number(attribute core.CanonicalID) (*big.Rat, error) {
	symbol, ok := s.attributes[attribute]
	if !ok {
		return nil, fmt.Errorf("attribute %s is not part of this Data", attribute)
	}
	cell := s.row.Cell(symbol)
	if !cell.Present {
		return nil, fmt.Errorf("attribute %s holds no value in row %d", attribute, s.row.Row)
	}
	value, ok := parseDecimal(cell.Raw)
	if !ok {
		return nil, fmt.Errorf("attribute %s is not a decimal in row %d", attribute, s.row.Row)
	}
	return value, nil
}

func (s qualitySource) RelationKeys(relation, attribute core.CanonicalID) ([]string, error) {
	return nil, fmt.Errorf("relation %s is not readable from one row", relation)
}

// relationSource adapts the read's key observations to the evaluator's
// stateful contract for one relation-unique rule. The observations were kept
// before the read excluded any row, so a duplicate the read refused still
// enters the rule's answer: a relation speaks about every row it carried, and
// a row dropped from Rows did not stop being a row of the relation.
type relationSource struct {
	observations []KeyObservation
	attribute    core.CanonicalID
	// coverage is the read's own statement about whether these rows are all
	// the rows: a read that did not reach its end cannot vouch for the whole
	// relation, and the evaluator turns that into an undecided answer rather
	// than a satisfied one.
	coverage validationeval.Coverage
}

func (s relationSource) ReadNumber(attribute core.CanonicalID) (validationeval.NumberReading, error) {
	return validationeval.NumberReading{}, fmt.Errorf("relation-unique %s does not read a number", s.attribute)
}

func (s relationSource) ReadRelationKeys(relation, attribute core.CanonicalID) (validationeval.RelationReading, error) {
	if attribute != s.attribute {
		return validationeval.RelationReading{}, fmt.Errorf("the rule reads %s, but this source observed %s", attribute, s.attribute)
	}
	keys := make([]validationeval.KeyReading, 0, len(s.observations))
	for _, observation := range s.observations {
		if !observation.HasCells {
			// The row's cells were never built (field-count mismatch), so
			// nobody read its value: that is not-fetched, not null.
			keys = append(keys, validationeval.KeyReading{State: validationeval.ValueNotFetched})
			continue
		}
		if !observation.Present {
			keys = append(keys, validationeval.KeyReading{State: validationeval.ValueNull})
			continue
		}
		keys = append(keys, validationeval.KeyReading{State: validationeval.ValuePresent, Key: observation.Value})
	}
	return validationeval.RelationReading{Coverage: s.coverage, Keys: keys}, nil
}

// Quality evaluates the declared positive rules over the read rows.
//
// A rule the caller names that the Workspace does not declare, or that targets
// an attribute this Data does not carry, is refused with ErrUnknownQualityRule
// before any row is evaluated. Rows the read already refused or could not
// decide are not evaluated again: their outcome is already the read's, and
// counting them twice would turn one problem into two.
func Quality(world namespaceSource, data *semantic.Data, ruleIDs []string, reading Reading) (QualityResult, error) {
	declared := map[string]semantic.Validation{}
	for _, ns := range world.Namespaces() {
		for _, rule := range ns.Validations {
			if rule.Kind == semantic.ValidationPositive {
				declared[string(rule.ID)] = rule
			}
		}
	}
	rules := make([]semantic.Validation, 0, len(ruleIDs))
	for _, id := range ruleIDs {
		rule, ok := declared[id]
		if !ok {
			return QualityResult{}, &ErrUnknownQualityRule{ID: id}
		}
		rules = append(rules, rule)
	}
	// A rule whose attribute is not on this Data cannot be decided from these
	// rows. It is refused here, before the per-row loop, so one rule's
	// misconfiguration does not half-apply. A nil Data carries no attribute, so
	// every rule named against it is refused the same way.
	attributeSymbols := map[core.CanonicalID]string{}
	attributes := []semantic.Attribute(nil)
	if data != nil {
		attributes = data.Attributes
	}
	for _, rule := range rules {
		for _, attribute := range attributes {
			if attribute.ID == rule.Attribute {
				attributeSymbols[rule.Attribute] = attribute.Symbol
				break
			}
		}
		if _, ok := attributeSymbols[rule.Attribute]; !ok {
			return QualityResult{}, &ErrUnknownQualityRule{ID: string(rule.ID)}
		}
	}

	result := QualityResult{
		Rules: make([]QualityRule, 0, len(rules)),
		Rows:  []QualityRow{},
		Unchecked: []string{
			// The gate decides the declared positive rules of one read. It
			// does not decide the relation-scope kinds, whether the input is
			// the whole business population (design §18.1's Input Closure),
			// or anything the Workspace did not declare.
			"relation-scope-rules", "input-not-closed",
		},
	}
	byRule := map[string]*QualityRule{}
	for _, rule := range rules {
		result.Rules = append(result.Rules, QualityRule{ID: string(rule.ID), Attribute: string(rule.Attribute)})
		byRule[string(rule.ID)] = &result.Rules[len(result.Rules)-1]
	}

	// answerState is the per-rule answer of one row. A decided rule carries a
	// Result; an undecided one carries its reason, in the evaluator's words.
	type answerState struct {
		decided   bool
		result    validationeval.Result
		undecided string
	}
	seenRows := map[int]bool{}
	for _, row := range reading.Rows {
		if seenRows[row.Row] {
			// The read never yields two rows with one number, but a caller
			// that feeds a hand-built Reading must not get a silently merged
			// answer.
			return QualityResult{}, fmt.Errorf("the reading carries row %d twice", row.Row)
		}
		seenRows[row.Row] = true
		answers := make(map[string]answerState, len(rules))
		rowSatisfied := true
		for _, rule := range rules {
			decision, err := validationeval.Evaluate(rule, qualitySource{
				row:        row,
				attributes: attributeSymbols,
			})
			if err != nil {
				// A rule that cannot be evaluated (absent cell, unparsable
				// value) is undecided, not failed: the difference between
				// "the rule did not hold" and "the run could not tell" is
				// the whole point of the three-valued answer (N-01).
				answers[string(rule.ID)] = answerState{undecided: err.Error()}
				rowSatisfied = false
				continue
			}
			answers[string(rule.ID)] = answerState{decided: true, result: decision}
			if decision != validationeval.ResultSatisfied {
				rowSatisfied = false
			}
		}
		answer := QualityRow{Row: row.Row, Satisfied: rowSatisfied}
		for ruleID, state := range answers {
			switch {
			case state.decided && state.result == validationeval.ResultSatisfied:
				byRule[ruleID].Satisfied++
			case state.decided:
				byRule[ruleID].NotSatisfied++
				answer.Codes = append(answer.Codes, "quality:"+ruleID+":not-satisfied")
			default:
				byRule[ruleID].Undecided++
				answer.Codes = append(answer.Codes, "quality:"+ruleID+":undecided:"+state.undecided)
			}
		}
		answer.Codes = unique(answer.Codes)
		result.Rows = append(result.Rows, answer)
	}
	// The rows are appended in read order; sort by number for the same
	// byte-stable ordering the rest of the run records.
	sort.SliceStable(result.Rows, func(i, j int) bool { return result.Rows[i].Row < result.Rows[j].Row })
	return result, nil
}

// QualityRelationRules evaluates the declared relation-unique rules that
// resolve to the read Data, over the key observations the read kept before
// excluding any row.
//
// The scope is the one Codex's decision (2026-12-07) fixed for the first
// vertical: a rule whose relation resolves to this Data through
// Data.Relations and whose single attribute the read observed. A rule outside
// that scope (a relation this read does not carry, a composite comparison) is
// reported as unchecked here rather than half-decided — naming what the gate
// did not evaluate is the same discipline as the input's unchecked list.
func QualityRelationRules(world namespaceSource, data *semantic.Data, ruleIDs []string, reading Reading) (QualityRelationResult, error) {
	result := QualityRelationResult{Rules: []QualityRelationRule{}, Unchecked: []string{}}
	if data == nil {
		return result, nil
	}
	declared := map[string]semantic.Validation{}
	for _, ns := range world.Namespaces() {
		for _, rule := range ns.Validations {
			if rule.Kind == semantic.ValidationRelationUnique {
				declared[string(rule.ID)] = rule
			}
		}
	}
	// The relations this Data declares, for resolving a rule's Relation to a
	// target. The read reads the rows of one Data; a rule whose relation does
	// not resolve to a target Data cannot be judged from these rows.
	relationTarget := map[core.CanonicalID]core.CanonicalID{}
	for _, relation := range data.Relations {
		relationTarget[relation.ID] = relation.Target
	}
	for _, id := range ruleIDs {
		rule, ok := declared[id]
		if !ok {
			continue // not a relation-unique rule; the row-scope gate owns it
		}
		// The rule's relation must resolve, and its target must be the Data
		// these rows are rows of: this read reads one Data, so a relation
		// aimed at another Data is outside the scope of one read.
		target, resolves := relationTarget[rule.Relation]
		if !resolves || target != data.ID {
			result.Unchecked = append(result.Unchecked,
				"relation-unique:"+string(rule.ID)+":relation-does-not-resolve-to-this-data")
			continue
		}
		// The attribute must be one the read observed. A rule over an
		// attribute the caller did not ask the read to observe stays
		// unchecked: judging it from nothing would be an invented answer.
		observed := len(reading.KeyObservations) > 0
		var attributeSymbol string
		for _, attribute := range data.Attributes {
			if attribute.ID == rule.Attribute {
				attributeSymbol = attribute.Symbol
				break
			}
		}
		if !observed || attributeSymbol == "" || attributeSymbol != observeSymbolOf(reading) {
			result.Unchecked = append(result.Unchecked,
				"relation-unique:"+string(rule.ID)+":attribute-not-observed-by-this-read")
			continue
		}
		// The coverage the read itself claimed: a read that reached its end
		// vouches for the rows it read; a cut read vouches for less, and the
		// evaluator answers undecided instead of satisfied.
		coverage := validationeval.CoveragePartial
		if reading.Completeness == VComplete {
			coverage = validationeval.CoverageComplete
		}
		decision, err := validationeval.Decide(rule, relationSource{
			observations: reading.KeyObservations,
			attribute:    rule.Attribute,
			coverage:     coverage,
		}, validationeval.Operators{})
		if err != nil {
			return QualityRelationResult{}, fmt.Errorf("evaluate relation-unique %s: %w", rule.ID, err)
		}
		answer := QualityRelationRule{
			ID:           string(rule.ID),
			Relation:     string(rule.Relation),
			Attribute:    string(rule.Attribute),
			ObservedKeys: len(reading.KeyObservations),
		}
		switch {
		case decision.Undecided != nil:
			answer.State = "undecided"
			answer.Undecided = string(decision.Undecided.Reason)
		default:
			answer.State = string(decision.Result)
		}
		result.Rules = append(result.Rules, answer)
	}
	return result, nil
}

// observeSymbolOf returns the attribute symbol the read observed, or empty.
// The read keeps observations for one attribute per Read; the symbol is
// recovered from the first observation's own record only through the option
// that produced it, so it is carried here beside the observations.
func observeSymbolOf(reading Reading) string {
	return reading.ObservedAttribute
}

// RelationUniqueRuleIDs returns the canonical IDs of the declared
// relation-unique validations over the given Data's attributes, in
// declaration order. They are the relation-scope rules this slice may judge
// from one read.
func RelationUniqueRuleIDs(world namespaceSource, data *semantic.Data) []string {
	if data == nil {
		return nil
	}
	attributeIDs := map[core.CanonicalID]bool{}
	for _, attribute := range data.Attributes {
		attributeIDs[attribute.ID] = true
	}
	var ids []string
	for _, ns := range world.Namespaces() {
		for _, rule := range ns.Validations {
			if rule.Kind != semantic.ValidationRelationUnique {
				continue
			}
			if !attributeIDs[rule.Attribute] {
				continue
			}
			ids = append(ids, string(rule.ID))
		}
	}
	return ids
}

// RelationAttributeSymbol returns the cell symbol of the attribute a
// relation-unique rule reads, or empty when the Data does not declare it. The
// read needs the symbol to know which cell to observe.
func RelationAttributeSymbol(world namespaceSource, data *semantic.Data, ruleID string) (string, error) {
	if data == nil {
		return "", nil
	}
	for _, ns := range world.Namespaces() {
		for _, rule := range ns.Validations {
			if string(rule.ID) != ruleID || rule.Kind != semantic.ValidationRelationUnique {
				continue
			}
			for _, attribute := range data.Attributes {
				if attribute.ID == rule.Attribute {
					return attribute.Symbol, nil
				}
			}
			return "", fmt.Errorf("the rule reads attribute %s, which the Data %s does not declare", rule.Attribute, data.ID)
		}
	}
	return "", nil
}
