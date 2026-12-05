package validationread_test

import (
	"math/big"
	"testing"

	"tei/internal/driver/validationread"
	"tei/internal/semantic"
	"tei/internal/semantic/validationeval"
)

// The partial-read policy has two duals, and only one of them was decided over
// the rows a database produced.
//
// `refutes on some rows` says a seen counterexample settles the rule whatever
// else was not read; `confirms on some rows` says a seen witness does. They are
// duals (decision section 15.2): for `every row holds` the settling answer is the
// refutation (TriNo) and for `some row holds` it is the witness (TriYes), so the
// policy that settles one settles the other.
//
// The universal side is decided over those rows in the test beside this one.
// The existential side was decided only in synthetic tests, so the claim that the
// two are duals was never observed on the same rows.
//
// The rows are the same membership rows:
//
//	D1: allocation '1', '0.5', '0', null
//
// The operator below asks the existential question directly: does some row hold
// an allocation above the limit? With the limit 1, no row does (the largest
// read value is 1, which is not above 1), so the answer is TriNo. With the
// limit 0, the rows '1' and '0.5' are above it, so a witness was read and the
// answer is TriYes.
//
// The expectations are decided from the seeded rows, not from the run.
//
// **Which database this reaches.** `membershipExecutor` is the SQLite path (see
// sqlite_path_test.go), so this test decides the question over rows a real
// SQLite database returned, not over PostgreSQL rows. The PostgreSQL path has
// its own file and its own answer for the same rows; the dual claim is observed
// on both, separately, rather than on one and assumed for the other.
func allocationSomeAbove(limit *big.Rat) validationeval.OperatorImplementation {
	return validationeval.OperatorImplementation{
		Operator: "organization.some_above_limit",
		Input:    semantic.OperatorInputNumber,
		NumberRows: func(rows map[string][]validationeval.NumberReading) (validationeval.Tri, error) {
			// The existential fold starts from TriNo: a relation with no rows
			// has no witness. A row that holds no value or was not read leaves
			// the answer unknown unless a witness was already seen.
			answer := validationeval.TriNo
			for _, row := range rows["value"] {
				switch row.State {
				case validationeval.ValuePresent:
					if row.Value.Cmp(limit) > 0 {
						answer = validationeval.TriYes
					}
				default:
					if answer != validationeval.TriYes {
						answer = validationeval.TriMaybe
					}
				}
			}
			return answer, nil
		},
	}
}

// someRowsRule states the existential rule over the rows of the membership
// relation, with the witness statement.
func someRowsRule() (semantic.Validation, semantic.Operator) {
	contract := semantic.Operator{
		ID:    "organization.some_above_limit",
		Input: semantic.OperatorInputNumber,
		Inputs: []semantic.OperatorInputDeclaration{
			{Name: "value", Type: semantic.OperatorInputNumber, OfEachRow: true},
		},
		ConfirmsOnSomeRows: true,
	}
	rule := semantic.Validation{
		ID:        "organization.membership.some_allocation_above",
		Symbol:    "some_allocation_above",
		Kind:      semantic.ValidationOperator,
		Attribute: allocation,
		Relation:  membersID,
		Operator:  "organization.some_above_limit",
	}
	return rule, contract
}

// someRelationAnswer asks the existential rule through the product dispatch.
func someRelationAnswer(t *testing.T, detail *validationread.Detail, limit *big.Rat) string {
	t.Helper()
	rule, contract := someRowsRule()
	decisions, err := detail.Decide(rule, validationeval.Operators{
		Declared:        []semantic.Operator{contract},
		Implementations: []validationeval.OperatorImplementation{allocationSomeAbove(limit)},
	})
	if err != nil {
		t.Fatalf("%s: %v", rule.ID, err)
	}
	if decisions.Relation == nil || decisions.Rows != nil {
		t.Fatalf("%s: the answer is not the relation's: %+v", rule.ID, decisions)
	}
	if decisions.Relation.Undecided != nil {
		return "undecided: " + string(decisions.Relation.Undecided.Reason)
	}
	return string(decisions.Relation.Result)
}

// A witness that was read settles the rule whatever else was not read, and the
// same rows without a witness cannot be settled by a partly read relation.
func TestAnExistentialRowRuleIsDecidedFromRowsUnderPartialRead(t *testing.T) {
	executor := membershipExecutor(t)

	// The first page of D1: the rows '1', '0.5', '0' and null, but the read
	// reports that it may not have every row.
	page := readMembers(t, executor, "members_first_page", "D1", validationeval.CoveragePartial)

	// With the limit 0, the rows '1' and '0.5' are above it, so a witness was
	// read. The witness statement makes that decisive even though the read was
	// partial.
	if got := someRelationAnswer(t, page, big.NewRat(0, 1)); got != "satisfied" {
		t.Fatalf("first page with a witness and the statement: got %q, want satisfied", got)
	}

	// With the limit 1, no row is above it. A partly read relation cannot say
	// that no row anywhere is above it, so the answer is undecided for the
	// coverage, not not-satisfied.
	if got := someRelationAnswer(t, page, big.NewRat(1, 1)); got != "undecided: relation-partially-read" {
		t.Fatalf("first page without a witness: got %q, want undecided relation-partially-read", got)
	}

	// The whole relation was read, so the absence of a witness could be settled
	// — but one of its rows holds no allocation. Claiming "no row is above the
	// limit" has to account for every row, and the null row might have been one
	// (section 6: only the answer that settles the rule may ignore a reason
	// inside the rows). So the answer keeps that row's own reason.
	all := readMembers(t, executor, "members", "D1", validationeval.CoverageComplete)
	if got := someRelationAnswer(t, all, big.NewRat(1, 1)); got != "undecided: value-null" {
		t.Fatalf("the whole relation with no witness and a null row: got %q, want the null to keep its own reason", got)
	}

	// D2 holds '1', '1': every row was read and none holds a value, so the
	// absence of a witness is settled as not-satisfied.
	d2 := readMembers(t, executor, "members", "D2", validationeval.CoverageComplete)
	if got := someRelationAnswer(t, d2, big.NewRat(1, 1)); got != "not-satisfied" {
		t.Fatalf("the whole relation with no witness and no null: got %q, want not-satisfied", got)
	}
}
