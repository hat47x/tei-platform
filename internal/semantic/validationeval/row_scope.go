package validationeval

import (
	"fmt"

	"tei/internal/core"
	"tei/internal/semantic"
)

// This file carries the parts of the row-scoped operator design that are
// shared by the evaluator, the readers and the no-overlap rule:
// the three-valued answer, the reading of one input over a relation's rows,
// and the one place where a three-valued answer becomes a Decision.
//
// Decision section 15 fixes the shape. A row-scoped input is read once, for
// all the rows of one relation, so every input of one rule comes from one
// Read Attempt. An implementation is a pure function: it receives the states
// of the rows that were read and answers TriYes, TriNo or TriMaybe; it never
// sees a Source. Whether a partly read relation may still be answered
// not-satisfied is decided by the operator's own `refutes on some rows`
// statement, and that composition happens here and nowhere else.

// Tri is an answer that may depend on something that was not read.
//
// TriYes: the rows that were read state that the rule holds.
// TriNo: the rows that were read contain a counterexample.
// TriMaybe: whether the rows that were read hold the rule depends on a value
// that was not read.
//
// Tri is the three-valued logic of "every completion of what was not read
// agrees" (decision sections 6 and 15.2): an answer is TriYes when the rule
// holds under every completion of the unread part, TriNo when it fails under
// every completion, and TriMaybe when the completions disagree. The operators
// below are that definition's truth tables, and TriAnd, TriOr and TriNot are
// the operations of the three-element Kleene algebra over TriYes, TriNo and
// TriMaybe. They are kept together because a row implementation that combines
// two answers must combine them the way the "every completion agrees" rule
// does, not in a second, locally chosen way.
//
// The two "certain" answers are the truth values and TriMaybe is "not known
// yet". The algebra is the Kleene one rather than a fourth "contradiction"
// value: a rule that is both certainly satisfied and certainly refuted is not
// a third kind of answer, it is an answer that cannot be answered.
type Tri int

const (
	TriNo Tri = iota
	TriYes
	TriMaybe
)

// TriAnd combines two answers that must both hold. One certain counterexample
// settles it; it is certain only when both are certain.
func TriAnd(a, b Tri) Tri {
	switch {
	case a == TriNo || b == TriNo:
		return TriNo
	case a == TriYes && b == TriYes:
		return TriYes
	}
	return TriMaybe
}

// TriOr combines two answers of which at least one must hold. One certain
// answer that holds settles it; it is certain only when both are certain.
//
// It is the dual of TriAnd: TriOr(a, b) is TriNot(TriAnd(TriNot(a),
// TriNot(b))). It is stated in its own terms rather than through TriNot
// because that is the truth table an author checks against the rule's
// meaning.
func TriOr(a, b Tri) Tri {
	switch {
	case a == TriYes || b == TriYes:
		return TriYes
	case a == TriNo && b == TriNo:
		return TriNo
	}
	return TriMaybe
}

// TriNot negates an answer. A counterexample to the negation is a reason for
// the positive answer, so TriYes and TriNo swap and "not known yet" stays
// "not known yet": negating an answer nobody could settle does not settle it.
func TriNot(a Tri) Tri {
	switch a {
	case TriYes:
		return TriNo
	case TriNo:
		return TriYes
	default:
		return TriMaybe
	}
}

// TriFold combines the answers of the rows of one relation under the operator
// that joins them, starting from identity.
//
// The fold is left to right, so every row is visited and the result never
// depends on where in the column a particular row appears (decision section
// 8.1). TriAnd and TriOr are both associative, so the answer does not depend
// on the grouping either.
//
// A row implementation must use this fold rather than carry its own loop: the
// shipped implementations of "every row holds" wrote the head of that loop
// three times, once each with a subtly different rule for keeping TriMaybe.
// The identity for TriAnd is TriYes and for TriOr it is TriNo, so a relation
// with no rows holds "every row holds" and fails "some row holds".
func TriFold(identity Tri, join func(a, b Tri) Tri, answers []Tri) Tri {
	out := identity
	for _, answer := range answers {
		out = join(out, answer)
	}
	return out
}

// NumberRowsReading is the value of one input over the rows of a relation,
// with the state of every row and whether those rows are all the rows.
type NumberRowsReading struct {
	Coverage Coverage
	Rows     []NumberReading
}

// StatefulRowNumberSource is implemented by a reader that can read one
// attribute over every row of a relation. A reader that cannot is refused
// rather than asked row by row: a rule whose input reads all the rows cannot
// be answered from one row.
type StatefulRowNumberSource interface {
	ReadRelationNumbers(relation, attribute core.CanonicalID) (NumberRowsReading, error)
}

// DecideRowScoped is the one place a row-scoped operator answer, the read
// Coverage and the operator's refutation statement become a Decision. It is
// exported so a caller that already holds those three facts (the product read
// path, or a test written from the design's table) uses the same composition
// the evaluator uses, instead of writing a second one.
func DecideRowScoped(rule semantic.Validation, coverage Coverage, refutesOnSomeRows bool, answer Tri, rowReason *Undecided) (Decision, error) {
	return decideRowScoped(rule, coverage, refutesOnSomeRows, answer, rowReason)
}

// decideRowScoped writes one row-scoped operator answer, the read Coverage and
// the operator's refutation statement into one Decision.
//
// The order matters and is the same order the no-overlap rule already uses:
// a reason inside the rows (a value that is absent, or was not read) is
// reported before the coverage, because reading more rows cannot settle it.
// A counterexample that was seen is a decision whatever the coverage, but only
// when the operator says that a counterexample among the rows read is enough;
// otherwise a partially read relation is undecided.
//
// A witnessed counterexample is also a decision when another row holds no
// value: section 6 says a counterexample that was seen settles the rule
// "whatever else is unknown", and nothing an absent row could add would undo
// it. Only an answer that claims the rule holds has to account for every row,
// so a reason inside the rows is dropped for TriYes and reported for the rest.
func decideRowScoped(rule semantic.Validation, coverage Coverage, refutesOnSomeRows bool, answer Tri, rowReason *Undecided) (Decision, error) {
	if coverage != CoverageComplete && coverage != CoveragePartial {
		return Decision{}, fmt.Errorf("semantic validation %s: the reader reports relation %s with the unknown coverage %q", rule.ID, rule.Relation, coverage)
	}
	switch answer {
	case TriMaybe:
		if rowReason != nil {
			return Decision{Undecided: rowReason}, nil
		}
		return undecided(UndecidedValueNotFetched, rule.Relation, rule.Attribute)
	case TriYes:
		// Holding everywhere cannot be claimed while a row that was read
		// holds no value or was not read: that row might break the rule.
		if rowReason != nil {
			return Decision{Undecided: rowReason}, nil
		}
	case TriNo:
		// A counterexample that was seen is settled by itself.
	default:
		return Decision{}, fmt.Errorf("semantic validation %s: the operator answered %d, which is not a row-scoped answer", rule.ID, int(answer))
	}
	switch answer {
	case TriNo:
		if coverage == CoverageComplete || refutesOnSomeRows {
			return decided(ResultNotSatisfied)
		}
		return undecided(UndecidedRelationPartiallyRead, rule.Relation, rule.Attribute)
	default:
		if coverage == CoverageComplete {
			return decided(ResultSatisfied)
		}
		return undecided(UndecidedRelationPartiallyRead, rule.Relation, rule.Attribute)
	}
}
