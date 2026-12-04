// Package dateexpectations holds the hand-written acceptance cases for the
// not-after rule, the way withinexpectations holds them for the within rule.
// The Go evaluator and the C generator both read this table, so a disagreement
// between the two paths shows up as a table entry one of them cannot meet.
//
// The answers are written from the rule's meaning, not from either
// implementation: a period is in order when its start is not after its end, and
// the rule says nothing about a record whose end is absent unless it declares
// `if present`.
package dateexpectations

// Case is one record and the answer the rule gives for it.
type Case struct {
	Name string
	// Start and End are the states of the two dates: a date written
	// YYYY-MM-DD, "" for a null value, or "?" for a value that was not read.
	Start string
	End   string
	// IfPresent says whether the rule speaks only about records whose end
	// has a value.
	IfPresent bool
	// WantResult is "satisfied", "not-satisfied" or "" when undecided.
	WantResult string
	// WantUndecided is the reason, and WantAbout the attribute it names.
	WantUndecided string
	WantAbout     string
}

// Cases returns the authored cases in the order the evaluator's test lists
// them, with the same answers.
func Cases() []Case {
	const (
		startsOn = "organization.membership.starts_on"
		endsOn   = "organization.membership.ends_on"
	)
	return []Case{
		{Name: "the start is before the end", Start: "2026-04-01", End: "2026-09-30", WantResult: "satisfied"},
		{Name: "a period of one day", Start: "2026-04-01", End: "2026-04-01", WantResult: "satisfied"},
		{Name: "the start is after the end", Start: "2026-09-30", End: "2026-04-01", WantResult: "not-satisfied"},
		{Name: "the start is after the end, if present", Start: "2026-09-30", End: "2026-04-01", IfPresent: true, WantResult: "not-satisfied"},
		{Name: "no end, and the rule speaks only of records with one", Start: "2026-04-01", End: "", IfPresent: true, WantResult: "satisfied"},
		{Name: "no end, and the rule does not say so", Start: "2026-04-01", End: "", WantUndecided: "value-null", WantAbout: endsOn},
		{Name: "no start", Start: "", End: "2026-09-30", IfPresent: true, WantUndecided: "value-null", WantAbout: startsOn},
		{Name: "no start and no end, if present", Start: "", End: "", IfPresent: true, WantResult: "satisfied"},
		{Name: "the start was not read and there is no end, if present", Start: "?", End: "", IfPresent: true, WantResult: "satisfied"},
		{Name: "the end was not read", Start: "2026-04-01", End: "?", IfPresent: true, WantUndecided: "value-not-fetched", WantAbout: endsOn},
		{Name: "the start was not read", Start: "?", End: "2026-09-30", WantUndecided: "value-not-fetched", WantAbout: startsOn},
		{Name: "neither was read", Start: "?", End: "?", IfPresent: true, WantUndecided: "value-not-fetched", WantAbout: startsOn},
		{Name: "the end was not read and there is no start", Start: "", End: "?", IfPresent: true, WantUndecided: "value-not-fetched", WantAbout: endsOn},
	}
}
