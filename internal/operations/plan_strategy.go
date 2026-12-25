package operations

// The strategy fields of a plan (resume, concurrency, autonomy) are copied from
// the declaration. A plan may omit any of them, and the runner still behaves a
// definite way: an omitted resume never resumes, an omitted concurrency is not
// checked across runs, and an omitted autonomy does not stop on an unmet
// precondition (which is the attended behaviour). Reporting an empty field would
// leave a reader to guess which of those the mechanism does, so an omitted
// declaration is rendered as its own word with a reason that names the
// behaviour.
//
// This is a projection of the runner's rule, not a second rule: the values are
// what internal/runlog.DecideFor and internal/execution.dispositionFor already
// do with the declaration, written down for a reader.

const (
	// planStrategyNotDeclared is the word for a strategy the plan does not
	// state. It is not an empty string: absence is a declaration of its own
	// here, and it has a definite effect.
	planStrategyNotDeclared = "not-declared"
)

// resumeValue renders the declared resume strategy, or not-declared.
func resumeValue(resume string) string {
	if resume == "" {
		return planStrategyNotDeclared
	}
	return resume
}

// resumeReason names what the runner does with the declaration.
func resumeReason(resume string) string {
	switch resume {
	case "checkpoint":
		return "a run that is not finished resumes from the record's finished steps; a finished run is still refused"
	case "none":
		return "a run that is not finished is refused, and repeating it needs a different business key"
	default:
		return "no resume strategy is declared, and the runner does not resume a plan that declares no checkpoint: an unfinished run is refused"
	}
}

// concurrencyValue renders the declared concurrency strategy, or not-declared.
func concurrencyValue(concurrency string) string {
	if concurrency == "" {
		return planStrategyNotDeclared
	}
	return concurrency
}

// concurrencyReason names what the runner does with the declaration.
func concurrencyReason(concurrency string) string {
	switch concurrency {
	case "singleton":
		return "a run is refused while another run of the same plan is unfinished, when the runner is given a source that can list the plan's runs"
	case "per-key":
		return "no check across runs applies: runs with different business keys are independent, which is what the runner does with this declaration"
	default:
		return "no concurrency strategy is declared, and the runner checks nothing across runs of this plan"
	}
}

// autonomyValue renders the declared autonomy, or not-declared.
func autonomyValue(autonomy string) string {
	if autonomy == "" {
		return planStrategyNotDeclared
	}
	return autonomy
}

// autonomyReason names what the runner does with the declaration.
func autonomyReason(autonomy string) string {
	switch autonomy {
	case "unattended":
		return "an unmet stop condition stops the run before the step; nobody is present to handle it"
	case "attended":
		return "an unmet stop condition does not stop the run: a person is present to handle the operation's refusal"
	default:
		return "no autonomy is declared, and the runner behaves as an attended run: it does not stop on an unmet stop condition, because nobody declared that the plan may run unattended"
	}
}
