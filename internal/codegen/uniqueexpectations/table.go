// Package uniqueexpectations holds the hand-written acceptance cases for the
// relation-unique rule, the way withinexpectations holds them for the within
// rule. The Go evaluator and the C generator both read this table, so a
// disagreement between the two paths shows up as a table entry one of them
// cannot meet.
//
// The answers are written from the rule's meaning: no two rows of the relation
// share a key. Two present keys that are equal settle the rule as not
// satisfied whatever else is unknown. Without such a pair, the rule is
// satisfied only if every row was read, at most one row holds no value, and no
// key is unread beside another row.
package uniqueexpectations

// Case is one relation reading and the answer the rule gives for it.
type Case struct {
	Name string
	// Rows are the keys of the relation, in read order. Each entry is the key
	// text ("1", "2", ...), "NULL" for a row that holds no value, or "?" for a
	// key that was not read.
	Rows []string
	// Partial says whether the reader read only a part of the rows.
	Partial bool
	// WantResult is "satisfied", "not-satisfied" or "" when undecided.
	WantResult string
	// WantUndecided is the reason.
	WantUndecided string
}

// Cases returns the authored cases in the order the evaluator's test lists
// them, with the same answers.
func Cases() []Case {
	return []Case{
		{Name: "all rows read, all keys differ", Rows: []string{"1", "2", "3"}, WantResult: "satisfied"},
		{Name: "no rows", Rows: nil, WantResult: "satisfied"},
		{Name: "one empty row among keys", Rows: []string{"1", "NULL", "2"}, WantResult: "satisfied"},
		{Name: "a duplicate that was seen", Rows: []string{"1", "2", "1"}, WantResult: "not-satisfied"},
		{Name: "a duplicate seen in a part", Rows: []string{"1", "1"}, Partial: true, WantResult: "not-satisfied"},
		{Name: "a duplicate seen beside unread and empty rows", Rows: []string{"1", "?", "NULL", "NULL", "1"}, Partial: true, WantResult: "not-satisfied"},
		{Name: "a key that was not read", Rows: []string{"1", "?"}, WantUndecided: "relation-key-not-fetched"},
		{Name: "only a part of the rows", Rows: []string{"1", "2"}, Partial: true, WantUndecided: "relation-partially-read"},
		{Name: "no rows in the part that was read", Rows: nil, Partial: true, WantUndecided: "relation-partially-read"},
		{Name: "two empty rows", Rows: []string{"NULL", "1", "NULL"}, WantUndecided: "relation-key-null"},
		{Name: "the only row has an unread key", Rows: []string{"?"}, WantResult: "satisfied"},
		{Name: "the only row read has an unread key", Rows: []string{"?"}, Partial: true, WantUndecided: "relation-partially-read"},
		{Name: "unread key before partial", Rows: []string{"1", "?"}, Partial: true, WantUndecided: "relation-key-not-fetched"},
		{Name: "unread key before empty rows", Rows: []string{"NULL", "NULL", "?"}, WantUndecided: "relation-key-not-fetched"},
		{Name: "partial before empty rows", Rows: []string{"NULL", "NULL"}, Partial: true, WantUndecided: "relation-partially-read"},
	}
}
