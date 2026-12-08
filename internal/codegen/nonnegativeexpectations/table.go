// Package nonnegativeexpectations holds the hand-written acceptance cases for
// the non-negative rule, the way withinexpectations holds them for the within
// rule. The Go evaluator and the C generator both read this table, so a
// disagreement between the two paths shows up as a table entry one of them
// cannot meet.
//
// The answers are written from the meaning the operator contract states: a
// non-negative value is one whose sign is not negative, so zero satisfies and
// any negative value does not. This is the boundary the positive rule does
// not share — a positive rule refuses zero.
package nonnegativeexpectations

// Case is one reading and the answer the rule gives for it.
type Case struct {
	Name string
	// Value is the decimal text the reader reports, or one of the states:
	// "NULL" for a value that is not there, "?" for a value that was not
	// read.
	Value string
	// WantResult is "satisfied", "not-satisfied" or "" when undecided.
	WantResult string
	// WantUndecided is the reason.
	WantUndecided string
}

// Cases returns the authored cases, with the contract's three examples first.
func Cases() []Case {
	return []Case{
		// The operator contract's three examples, in the order written.
		{Name: "the contract example 300", Value: "300", WantResult: "satisfied"},
		{Name: "the contract example 0", Value: "0", WantResult: "satisfied"},
		{Name: "the contract example -0.01", Value: "-0.01", WantResult: "not-satisfied"},
		// The boundary the positive rule does not share.
		{Name: "zero is not refused", Value: "0.00", WantResult: "satisfied"},
		{Name: "one below zero", Value: "-1", WantResult: "not-satisfied"},
		{Name: "a small negative fraction", Value: "-0.001", WantResult: "not-satisfied"},
		{Name: "a large positive value", Value: "12345.6789", WantResult: "satisfied"},
		// The readings the rule cannot decide from.
		{Name: "a value that is not there", Value: "NULL", WantUndecided: "value-null"},
		{Name: "a value that was not read", Value: "?", WantUndecided: "value-not-fetched"},
	}
}
