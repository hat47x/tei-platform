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
// Coverage and the operator's statement about a partially read relation become
// a Decision. It is exported so a caller that already holds those facts (the
// product read path, or a test written from the design's table) uses the same
// composition the evaluator uses, instead of writing a second one.
//
// partialWrite is the operator's statement about what a witness among the rows
// read is worth. The zero value states nothing, which is the only behaviour
// there was before the statement existed.
func DecideRowScoped(rule semantic.Validation, coverage Coverage, partialWrite PartialWrite, answer Tri, rowReason *Undecided) (Decision, error) {
	return decideRowScoped(rule, coverage, partialWrite, answer, rowReason)
}

// PartialWrite is what a row-scoped operator states about a relation that was
// only partly read.
//
// The two statements are the two quantifiers. A rule over a relation's rows is
// either "every row holds" or "some row holds", and a read that did not return
// every row can still settle each of them, but by a different answer:
//
//   - `every row holds`: one row that refutes it settles it, because a
//     counterexample that was seen is a counterexample whatever else is
//     unknown. Unknown rows can only add counterexamples, never remove one.
//     The rest of the rule (no counterexample found) is not settled, because
//     an unread row may still hold one.
//   - `some row holds`: one row that satisfies it settles it, for the mirror
//     reason: a witness that was seen is a witness whatever else is unknown,
//     and unknown rows can only add witnesses, never remove one. The rest of
//     the rule (no witness found) is not settled, because an unread row may
//     still hold one.
//
// Stating both is a contradiction: it would say that either a refutation or a
// witness among the rows read settles the rule, so a read that found neither
// would be settled by nothing. The two statements are therefore exclusive, and
// a declaration that states both is refused where it is read.
type PartialWrite int

const (
	// PartialWriteNone states nothing about a partly read relation. A
	// refutation or a witness among the rows read does not settle the rule;
	// only reading every row does.
	PartialWriteNone PartialWrite = iota
	// PartialWriteRefutation is `refutes on some rows`: a witnessed
	// counterexample settles the rule as not satisfied.
	PartialWriteRefutation
	// PartialWriteWitness is `confirms on some rows`: a witnessed row that
	// satisfies the rule settles it as satisfied.
	PartialWriteWitness
)

// String names the statement the way an author writes it.
func (p PartialWrite) String() string {
	switch p {
	case PartialWriteRefutation:
		return "refutes on some rows"
	case PartialWriteWitness:
		return "confirms on some rows"
	default:
		return "no partial-read statement"
	}
}

// Valid reports whether the value is one of the three statements. A value
// outside them is a programming error rather than a fourth policy.
func (p PartialWrite) Valid() bool {
	return p == PartialWriteNone || p == PartialWriteRefutation || p == PartialWriteWitness
}

// partialWriteOf reads the partial-read policy a declared operator states. A
// contract built without going through the declaration reader can state both
// statements, which is a contradiction rather than a policy; it is refused here
// so the contradiction never becomes a decision.
func partialWriteOf(contract semantic.Operator) (PartialWrite, error) {
	switch contract.PartialWrite() {
	case semantic.PartialWriteNone:
		return PartialWriteNone, nil
	case semantic.PartialWriteRefutation:
		return PartialWriteRefutation, nil
	case semantic.PartialWriteWitness:
		return PartialWriteWitness, nil
	default:
		return PartialWriteNone, fmt.Errorf(
			"operator %s states both \"refutes on some rows\" and \"confirms on some rows\"; the two statements are duals and a rule cannot be settled by both a refutation and a witness",
			contract.ID)
	}
}

// decideRowScoped writes one row-scoped operator answer, the read Coverage and
// the operator's partial-read statement into one Decision.
//
// The order matters and is the same order the no-overlap rule already uses:
// a reason inside the rows (a value that is absent, or was not read) is
// reported before the coverage, because reading more rows cannot settle it.
//
// A certain answer that settles the rule is a decision whatever the coverage,
// but only when the operator states the matching partial-read policy; otherwise
// a partly read relation is undecided. Which certain answer settles the rule
// is the quantifier: for `every row holds` it is the refutation (TriNo), and
// for `some row holds` it is the witness (TriYes). That is the duality
// ∃x.P ≡ ¬∀x.¬P read on the answers: negating the rule swaps the two certain
// answers, so the policy that settles one settles the other.
//
// A certain answer is also a decision when another row holds no value:
// section 6 says a counterexample that was seen settles the rule "whatever else
// is unknown", and the same argument holds for a witness — nothing an absent
// row could add would undo it. Only an answer that claims the other outcome has
// to account for every row, so a reason inside the rows is dropped for the
// answer that settles the rule and reported for the rest.
func decideRowScoped(rule semantic.Validation, coverage Coverage, partialWrite PartialWrite, answer Tri, rowReason *Undecided) (Decision, error) {
	if coverage != CoverageComplete && coverage != CoveragePartial {
		return Decision{}, fmt.Errorf("semantic validation %s: the reader reports relation %s with the unknown coverage %q", rule.ID, rule.Relation, coverage)
	}
	if !partialWrite.Valid() {
		return Decision{}, fmt.Errorf("semantic validation %s: the operator states the unknown partial-read policy %d", rule.ID, int(partialWrite))
	}
	// settling is the certain answer that settles this rule whatever else was
	// not read: a refutation for `every row holds`, a witness for
	// `some row holds`. Result the rule settles to, and the other certain
	// answer, follow from it.
	var settling Tri
	switch partialWrite {
	case PartialWriteRefutation:
		settling = TriNo
	case PartialWriteWitness:
		settling = TriYes
	}
	switch answer {
	case TriMaybe:
		if rowReason != nil {
			return Decision{Undecided: rowReason}, nil
		}
		return undecided(UndecidedValueNotFetched, rule.Relation, rule.Attribute)
	case TriYes, TriNo:
		if answer != settling && rowReason != nil {
			// Claiming the other outcome needs every row: a row that holds no
			// value or was not read might settle the rule the other way.
			return Decision{Undecided: rowReason}, nil
		}
	default:
		return Decision{}, fmt.Errorf("semantic validation %s: the operator answered %d, which is not a row-scoped answer", rule.ID, int(answer))
	}
	if answer == settling && partialWrite != PartialWriteNone {
		// The statement makes the certain answer decisive even when rows
		// were not read.
		if answer == TriNo {
			return decided(ResultNotSatisfied)
		}
		return decided(ResultSatisfied)
	}
	if coverage == CoverageComplete {
		if answer == TriNo {
			return decided(ResultNotSatisfied)
		}
		return decided(ResultSatisfied)
	}
	return undecided(UndecidedRelationPartiallyRead, rule.Relation, rule.Attribute)
}
