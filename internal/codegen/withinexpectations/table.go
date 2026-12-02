// Package withinexpectations holds the authored order-line acceptance cases.
package withinexpectations

// Case is one authored input and its expected decision or error.
type Case struct {
	Name          string
	Rule          string
	Value         string
	HighState     string
	HighText      string
	HighAttempt   string // An empty attempt is unknown.
	ValueAttempt  string
	WantResult    string
	WantUndecided string
	WantError     string // An expected error substring.
}

// Cases returns a fresh copy of the cases in authored order.
func Cases() []Case {
	const (
		mapped = "sales.order_line.quantity_within_limit"
		strict = "sales.order_line.quantity_within_limit_strict"
	)
	return []Case{
		{Name: "inclusive low", Rule: mapped, Value: "0", HighState: "present", HighText: "2.5", HighAttempt: "a", ValueAttempt: "a", WantResult: "satisfied"},
		{Name: "inclusive high", Rule: mapped, Value: "2.5", HighState: "present", HighText: "2.5", HighAttempt: "a", ValueAttempt: "a", WantResult: "satisfied"},
		{Name: "just above high", Rule: mapped, Value: "2.5000000000000000001", HighState: "present", HighText: "2.5", HighAttempt: "a", ValueAttempt: "a", WantResult: "not-satisfied"},
		{Name: "below low", Rule: mapped, Value: "-1", HighState: "present", HighText: "2.5", HighAttempt: "a", ValueAttempt: "a", WantResult: "not-satisfied"},
		{Name: "mapped null includes zero", Rule: mapped, Value: "0", HighState: "null", HighAttempt: "a", ValueAttempt: "a", WantResult: "satisfied"},
		{Name: "mapped null excludes positive", Rule: mapped, Value: "0.1", HighState: "null", HighAttempt: "a", ValueAttempt: "a", WantResult: "not-satisfied"},
		{Name: "null without a rule mapping", Rule: strict, Value: "0", HighState: "null", HighAttempt: "a", ValueAttempt: "a", WantUndecided: "value-null"},
		{Name: "unread cannot use the mapping", Rule: mapped, Value: "0", HighState: "not-fetched", HighAttempt: "a", ValueAttempt: "a", WantUndecided: "value-not-fetched"},
		{Name: "reversed bounds", Rule: mapped, Value: "0", HighState: "present", HighText: "-1", HighAttempt: "a", ValueAttempt: "a", WantError: "the range specification is wrong"},
		{Name: "read attempt unavailable", Rule: mapped, Value: "0", HighState: "present", HighText: "2.5", ValueAttempt: "a", WantUndecided: "read-attempt-unknown"},
		{Name: "mixed read attempts", Rule: mapped, Value: "0", HighState: "present", HighText: "2.5", HighAttempt: "b", ValueAttempt: "a", WantError: "cannot mix read attempts"},
	}
}
