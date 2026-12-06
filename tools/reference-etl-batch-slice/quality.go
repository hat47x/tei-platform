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

