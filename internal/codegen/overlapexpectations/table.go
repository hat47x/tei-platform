// Package overlapexpectations holds the hand-written acceptance cases for the
// no-overlap rule, the way withinexpectations holds them for the within rule.
// The Go evaluator and the C generator both read this table, so a disagreement
// between the two paths shows up as a table entry one of them cannot meet.
//
// The answers are written from the rule's meaning: the periods of the rows of
// a relation do not overlap. A period is the days from its first day to its
// last day, both included. Two periods overlap when they share a day.
package overlapexpectations

// Case is one relation reading and the answer the rule gives for it.
type Case struct {
	Name string
	// Rows are the periods of the relation, in read order. Each entry is
	// "start,end,group" with a date for present, "NULL" for a value that is
	// not there, or "?" for a value that was not read. Group is empty when
	// the rule does not group.
	Rows []string
	// Partial says whether the reader read only a part of the rows.
	Partial bool
	// OpenEnded says whether the rule declares a period without a last day
	// as one that never ends.
	OpenEnded bool
	// Grouped says whether the rule compares only rows of one group.
	Grouped bool
	// WantResult is "satisfied", "not-satisfied" or "" when undecided.
	WantResult string
	// WantUndecided is the reason, and WantAbout the attribute or relation
	// it names.
	WantUndecided string
	WantAbout     string
}

// Cases returns the authored cases in the order the evaluator's test lists
// them, with the same answers.
func Cases() []Case {
	const (
		starts = "organization.membership.starts_on"
		ends   = "organization.membership.ends_on"
		person = "organization.membership.person"
	)
	return []Case{
		{Name: "a person moves to another post the next day", Rows: []string{"2026-04-01,2026-04-02,p1", "2026-04-03,2026-04-04,p1"}, Grouped: true, WantResult: "satisfied"},
		{Name: "two people at the same time", Rows: []string{"2026-04-01,2026-04-04,p1", "2026-04-02,2026-04-03,p2"}, Grouped: true, WantResult: "satisfied"},
		{Name: "one person twice at the same time", Rows: []string{"2026-04-01,2026-04-04,p1", "2026-04-02,2026-04-03,p1"}, Grouped: true, WantResult: "not-satisfied"},
		{Name: "the last day and the first day are the same day", Rows: []string{"2026-04-01,2026-04-02,p1", "2026-04-02,2026-04-03,p1"}, Grouped: true, WantResult: "not-satisfied"},
		{Name: "prices of one item, no grouping", Rows: []string{"2026-04-01,2026-04-02,", "2026-04-03,NULL,"}, OpenEnded: true, WantResult: "satisfied"},
		{Name: "two open periods of one person", Rows: []string{"2026-04-01,NULL,p1", "2026-04-05,NULL,p1"}, OpenEnded: true, Grouped: true, WantResult: "not-satisfied"},
		{Name: "an overlap seen in a part", Rows: []string{"2026-04-01,2026-04-04,p1", "2026-04-02,2026-04-03,p1"}, Partial: true, Grouped: true, WantResult: "not-satisfied"},
		{Name: "an overlap seen beside an unread row", Rows: []string{"2026-04-01,2026-04-04,p1", "?,?,?", "2026-04-02,2026-04-03,p1"}, Grouped: true, WantResult: "not-satisfied"},
		{Name: "only a part, nothing seen", Rows: []string{"2026-04-01,2026-04-02,p1"}, Partial: true, Grouped: true, WantUndecided: "relation-partially-read", WantAbout: starts},
		{Name: "an end that was not read", Rows: []string{"2026-04-01,?,p1"}, Grouped: true, WantUndecided: "value-not-fetched", WantAbout: ends},
		{Name: "an end that was not read, or open, alone", Rows: []string{"2026-04-01,?,p1"}, OpenEnded: true, Grouped: true, WantResult: "satisfied"},
		{Name: "an end that was not read, or open, beside a later row", Rows: []string{"2026-04-01,?,p1", "2026-04-03,2026-04-04,p1"}, OpenEnded: true, Grouped: true, WantUndecided: "value-not-fetched", WantAbout: ends},
		{Name: "an end that was not read, or open, beside another person", Rows: []string{"2026-04-01,?,p1", "2026-04-03,2026-04-04,p2"}, OpenEnded: true, Grouped: true, WantResult: "satisfied"},
		{Name: "a start that was not read", Rows: []string{"?,2026-04-02,p1", "2026-04-05,2026-04-06,p1"}, Grouped: true, WantUndecided: "value-not-fetched", WantAbout: starts},
		{Name: "no end, and the rule does not call it open", Rows: []string{"2026-04-01,NULL,p1"}, Grouped: true, WantUndecided: "value-null", WantAbout: ends},
		{Name: "no start", Rows: []string{"NULL,2026-04-02,p1"}, OpenEnded: true, Grouped: true, WantUndecided: "value-null", WantAbout: starts},
		{Name: "a person not read, at the same time as another row", Rows: []string{"2026-04-01,2026-04-04,?", "2026-04-02,2026-04-03,p1"}, Grouped: true, WantUndecided: "relation-key-not-fetched", WantAbout: person},
		{Name: "a person not read, at another time", Rows: []string{"2026-04-01,2026-04-02,?", "2026-04-03,2026-04-04,p1"}, Grouped: true, WantResult: "satisfied"},
		{Name: "two rows without a person at the same time", Rows: []string{"2026-04-01,2026-04-04,NULL", "2026-04-02,2026-04-03,NULL"}, Grouped: true, WantUndecided: "relation-key-null", WantAbout: person},
		{Name: "a row without a person beside a row with one", Rows: []string{"2026-04-01,2026-04-04,NULL", "2026-04-02,2026-04-03,p1"}, Grouped: true, WantResult: "satisfied"},
		{Name: "unread before partial", Rows: []string{"2026-04-01,?,p1"}, Partial: true, Grouped: true, WantUndecided: "value-not-fetched", WantAbout: ends},
		{Name: "partial before empty", Rows: []string{"2026-04-01,NULL,p1"}, Partial: true, Grouped: true, WantUndecided: "relation-partially-read", WantAbout: starts},
	}
}
