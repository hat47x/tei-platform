// Package presenceexpectations holds the hand-written acceptance cases for the
// required-if rule, the way withinexpectations holds them for the within rule.
// The Go evaluator and the C generator both read this table, so a disagreement
// between the two paths shows up as a table entry one of them cannot meet.
//
// The answers are written from the rule's meaning: the rule says Attribute
// holds a value whenever Compared does. It constrains presence, not the value,
// so any value of Attribute satisfies it.
package presenceexpectations

// Case is one record and the answer the rule gives for it.
type Case struct {
	Name string
	// Trigger and Required are the states of the two attributes: "present",
	// "null", or "?" for a value that was not read. Trigger is the attribute
	// whose presence makes Required required.
	//
	// The words are the ones the evaluator's own test uses, so the shared
	// table reads the same in both places.
	Trigger  string
	Required string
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
		required = "sales.order_line.discount_reason"
		trigger  = "sales.order_line.discount"
	)
	return []Case{
		{Name: "the trigger has a value and so does the required attribute",
			Trigger: "present", Required: "present", WantResult: "satisfied"},
		{Name: "the trigger has a value and the required attribute does not",
			Trigger: "present", Required: "NULL", WantResult: "not-satisfied"},
		{Name: "the trigger has no value, so the rule says nothing",
			Trigger: "NULL", Required: "NULL", WantResult: "satisfied"},
		{Name: "the trigger has no value and the required attribute does",
			Trigger: "NULL", Required: "present", WantResult: "satisfied"},
		{Name: "neither was read",
			Trigger: "?", Required: "?", WantUndecided: "value-not-fetched", WantAbout: trigger},
		{Name: "the trigger was not read and the required attribute has a value",
			Trigger: "?", Required: "present", WantResult: "satisfied"},
		{Name: "the trigger was not read and the required attribute has no value",
			Trigger: "?", Required: "NULL", WantUndecided: "value-not-fetched", WantAbout: trigger},
		{Name: "the trigger has a value and the required attribute was not read",
			Trigger: "present", Required: "?", WantUndecided: "value-not-fetched", WantAbout: required},
		{Name: "the trigger has no value and the required attribute was not read",
			Trigger: "NULL", Required: "?", WantResult: "satisfied"},
	}
}
