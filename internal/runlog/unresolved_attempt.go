package runlog

// UnresolvedAttempt returns the attempt that left the operation's effect
// unknown.
//
// The answer is the attempt that actually sent the step, when the record knows
// it. If the record has no entry for the operation, the record's own attempt is
// returned with known=false: a record written before the field existed cannot
// say which attempt sent, and a reader that used the value silently would
// mistake a lookup-only attempt for the sender.
func (r Record) UnresolvedAttempt(operation string) (attempt int, known bool) {
	if r.UnresolvedAttempts != nil {
		if value, ok := r.UnresolvedAttempts[operation]; ok && value > 0 {
			return value, true
		}
	}
	if r.Attempt > 0 {
		return r.Attempt, false
	}
	return 0, false
}

// UnresolvedOperations lists the operations whose effect this record says is
// unknown, in the order they are stored.
func (r Record) UnresolvedOperations() []string {
	return append([]string(nil), r.Unresolved...)
}
