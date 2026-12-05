// Package opstimeline answers "what do the operations journals say about this
// identifier, and what do they not say" without adding a fifth journal.
//
// The reader in timeline.go merges the four journals TEI already writes. This
// file adds the second half of the standard mechanism: a recovery diagnosis,
// which reads those journals and states, for one identifier, what the recorded
// facts establish, what they leave open, and what an operator may do next.
//
// # Why the diagnosis is separate from the events
//
// "There is an event for this rule and it failed" is a fact. "The effect is
// unknown, so look the result up before resending" is a judgement, and the two
// must not be the same field. A reader that only ever sees the judgement cannot
// check the facts it rests on; a reader that only ever sees the facts has to
// re-derive the judgement by hand, differently each time.
//
// # What it refuses to say
//
// The diagnosis never states that an operation succeeded. A succeeded effect
// that was not observed is unknown, not done; a run that never wrote a completed
// record is unfinished, not finished. It also never treats a business rejection
// as an incident: a refused check is how the system is supposed to behave, and
// reporting it as a failure makes an operator chase correct behaviour.
package opstimeline

import (
	"encoding/json"
	"fmt"
	"sort"

	"tei/internal/command"
	"tei/internal/effectlog"
	"tei/internal/failure"
	"tei/internal/runlog"
)

// State is the operational state the recorded facts support for one identifier.
//
// The states are a closed set, and each one names a different next action. They
// are not severity levels: "unknown" is not worse than "failed", it is a
// different problem (you do not know whether work landed) with a different
// remedy (look the result up, then decide).
type State string

const (
	// StateNoEvidence means the journals that were read hold no record of this
	// identifier. It is not the same as "nothing happened": Gaps on the
	// Diagnosis names the journals that could not be read.
	StateNoEvidence State = "no-evidence"
	// StateCompleted means a record established that the operation finished: the
	// run log recorded a completed attempt, or the operation log recorded a
	// business outcome. Which record it was is in the findings, because the two
	// are different facts and saying "the run log" for both would misattribute
	// the evidence.
	//
	// An operation whose executor applied operations the declaration does not
	// describe is not completed, even when it returned a business outcome: the
	// record itself names the change beyond the declared scope, and an operator
	// has to know it before treating the operation as clean.
	StateCompleted State = "completed"
	// StateFailed means a recorded attempt failed. Side effects may or may not
	// have landed, so it carries the same lookup-first advice as unknown unless
	// the record itself says the effect was observed.
	StateFailed State = "failed"
	// StateBlocked means the run log recorded that a precondition was not met.
	// Nothing was attempted.
	StateBlocked State = "blocked"
	// StateUnknown means an effect attempt reported success that no independent
	// read confirmed. The caller must look the result up before resending.
	StateUnknown State = "unknown"
	// StateRefused means the access journal recorded a refusal. The refusal is
	// the system working: it is reported as a decision, not as an incident.
	StateRefused State = "refused"
)

// NextAction is what an operator may do next. It is derived from State and from
// the recorded retry contract, never from severity.
type NextAction string

const (
	// ActionLookupTheResult means an effect may have landed. Find out what was
	// applied before deciding anything: resending may duplicate the part that
	// succeeded, and abandoning loses the part that landed.
	ActionLookupTheResult NextAction = "lookup-the-result"
	// ActionInvestigate means nothing was attempted, or the record says which
	// precondition failed. Read the finding and fix the cause.
	ActionInvestigate NextAction = "investigate-the-precondition"
	// ActionNothing was recorded for the identifier. Widen the journals that
	// were read before concluding anything.
	ActionWidenTheSearch NextAction = "widen-the-search"
	// ActionNone means the recorded work finished; no operational step follows.
	ActionNone NextAction = "none"
	// ActionRespectTheRefusal means the refusal is the answer. Change the
	// request, the grant, or the reason, rather than retrying the same one.
	ActionRespectTheRefusal NextAction = "respect-the-refusal"
)

// Finding is one fact the diagnosis rests on, attributed to the journal and line
// that carries it, so each conclusion can be opened and checked.
type Finding struct {
	Source   Source `json:"source"`
	Line     int    `json:"line"`
	Claim    string `json:"claim"`
	Retry    string `json:"retry,omitempty"`
	Observed string `json:"observed,omitempty"`
}

// Diagnosis is the answer for one identifier.
type Diagnosis struct {
	Correlation Correlation `json:"correlation"`
	State       State       `json:"state"`
	Next        NextAction  `json:"next"`
	// Why states the rule that produced State and Next, in one sentence, so a
	// reader can disagree with the rule instead of guessing at it.
	Why string `json:"why"`
	// Also names every other state the recorded facts support. These journals
	// carry no time, so a diagnosis that reported only the winning state would
	// look like the records agree when they do not; an operator who reads only
	// State would then act on one record and miss the other.
	Also []State `json:"also,omitempty"`
	// Findings are the recorded facts the state rests on, in timeline order.
	Findings []Finding `json:"findings"`
	// Gaps are the journals that could not be read. They are copied into the
	// diagnosis because a state derived from a partial read is a partial answer,
	// and a caller that reads only the diagnosis must still see that.
	Gaps []string `json:"gaps,omitempty"`
}

// Diagnose states what the recorded facts establish for one identifier and what
// they leave open.
func (t Timeline) Diagnose(kind CorrelationKind, value string) Diagnosis {
	diagnosis := Diagnosis{
		Correlation: Correlation{Kind: kind, Value: value},
		Gaps:        append([]string(nil), t.Gaps...),
		Findings:    []Finding{},
	}
	events := t.Find(kind, value)
	if len(events) == 0 {
		diagnosis.State = StateNoEvidence
		diagnosis.Next = ActionWidenTheSearch
		diagnosis.Why = "the journals that were read hold no record of this identifier, and an empty answer is only as complete as the journals that were read"
		return diagnosis
	}
	// The precedence below is a rule about what an operator must act on first,
	// not about which record is more recent: these journals carry no time, so
	// "latest" is not available. A possible effect that was not observed wins,
	// because it is the only state in which acting without looking can duplicate
	// or lose work.
	unknownEffect := false
	failed := false
	blocked := false
	completed := false
	refused := false
	for _, event := range events {
		switch event.Source {
		case SourceEffectJournal:
			finding, isUnknown, isFailed := effectFinding(event)
			diagnosis.Findings = append(diagnosis.Findings, finding)
			unknownEffect = unknownEffect || isUnknown
			failed = failed || isFailed
		case SourceRunLog:
			finding, status := runFinding(event)
			diagnosis.Findings = append(diagnosis.Findings, finding)
			switch status {
			case runlog.Completed:
				completed = true
			case runlog.Failed:
				failed = true
			case runlog.Blocked:
				blocked = true
			}
		case SourceAccessJournal:
			finding, allowed := accessFinding(event)
			diagnosis.Findings = append(diagnosis.Findings, finding)
			refused = refused || !allowed
		case SourceIssueLog:
			diagnosis.Findings = append(diagnosis.Findings, issueFinding(event))
		case SourceOperationLog:
			finding, state := operationFinding(event)
			diagnosis.Findings = append(diagnosis.Findings, finding)
			switch state {
			case StateUnknown:
				unknownEffect = true
			case StateFailed:
				failed = true
			case StateCompleted:
				completed = true
			}
		}
	}
	switch {
	case unknownEffect:
		diagnosis.State = StateUnknown
		diagnosis.Next = ActionLookupTheResult
		diagnosis.Why = "an effect attempt reported success that no independent observation confirmed, so whether it landed is not established by these records"
	case failed:
		diagnosis.State = StateFailed
		diagnosis.Next = ActionLookupTheResult
		diagnosis.Why = "a recorded attempt failed, and a failure does not say whether its side effects landed"
	case blocked:
		diagnosis.State = StateBlocked
		diagnosis.Next = ActionInvestigate
		diagnosis.Why = "a recorded attempt stopped before running because a precondition was not met"
	case refused:
		diagnosis.State = StateRefused
		diagnosis.Next = ActionRespectTheRefusal
		diagnosis.Why = "the access journal recorded a refusal, which is the system enforcing a declared boundary rather than an incident"
	case completed:
		diagnosis.State = StateCompleted
		diagnosis.Next = ActionNone
		diagnosis.Why = "a record established that the operation finished, and no record of a possible unobserved effect remains open"
	default:
		diagnosis.State = StateNoEvidence
		diagnosis.Next = ActionWidenTheSearch
		diagnosis.Why = "the records that carry this identifier establish none of the states this diagnosis reports"
	}
	// The journals carry no time, so a record that supports another state is not
	// ordered against the state that won. Reporting the others keeps a reader
	// from treating the winning state as the only fact.
	for _, other := range []struct {
		supported bool
		state     State
	}{
		{unknownEffect, StateUnknown},
		{failed, StateFailed},
		{blocked, StateBlocked},
		{refused, StateRefused},
		{completed, StateCompleted},
	} {
		if other.supported && other.state != diagnosis.State {
			diagnosis.Also = append(diagnosis.Also, other.state)
		}
	}
	return diagnosis
}

// effectFinding reads one effect record. Success without an independent
// observation is the unknown state: the capability's success code is not an
// observation.
func effectFinding(event Event) (Finding, bool, bool) {
	var record effectlog.Record
	if err := json.Unmarshal(event.Raw, &record); err != nil {
		return Finding{Source: event.Source, Line: event.Line, Claim: "the effect record could not be read"}, false, false
	}
	observed := "unobserved"
	if record.Observed {
		observed = "observed"
	}
	finding := Finding{
		Source:   event.Source,
		Line:     event.Line,
		Claim:    fmt.Sprintf("effect %s at stage %s via %s: succeeded=%t", record.RuleID, record.Stage, record.Capability, record.Succeeded),
		Observed: observed,
	}
	if record.Detail != "" {
		finding.Claim += " (" + record.Detail + ")"
	}
	return finding, record.Succeeded && !record.Observed, !record.Succeeded
}

// runFinding reads one run record. It reports the status as recorded and names
// the retry contract the record implies, which is also what failure.IsRetryable
// answers for the same meaning.
func runFinding(event Event) (Finding, runlog.Status) {
	var record runlog.Record
	if err := json.Unmarshal(event.Raw, &record); err != nil {
		return Finding{Source: event.Source, Line: event.Line, Claim: "the run record could not be read"}, ""
	}
	finding := Finding{
		Source: event.Source,
		Line:   event.Line,
		Claim:  fmt.Sprintf("run %s attempt %d: %s", record.PlanID, record.Attempt, record.Status),
	}
	switch record.Status {
	case runlog.Completed, runlog.Blocked:
		finding.Retry = string(failure.NotRetryable)
	case runlog.Failed:
		finding.Retry = string(failure.LookupFirst)
	default:
		// A running attempt has no retry contract yet: whether it may be
		// resumed is decided by the plan's checkpoint declaration, which the
		// record does not carry.
		finding.Retry = ""
	}
	return finding, record.Status
}

// accessFinding reads one access check. A refusal is a decision, and the finding
// says so rather than dressing it as a failure.
func accessFinding(event Event) (Finding, bool) {
	var decision struct {
		Capability string   `json:"capability"`
		Allowed    bool     `json:"allowed"`
		Missing    []string `json:"missing"`
	}
	if err := json.Unmarshal(event.Raw, &decision); err != nil {
		return Finding{Source: event.Source, Line: event.Line, Claim: "the access record could not be read"}, true
	}
	claim := fmt.Sprintf("access check for %s: allowed=%t", decision.Capability, decision.Allowed)
	if len(decision.Missing) > 0 {
		claim += " (missing: " + joinSorted(decision.Missing) + ")"
	}
	return Finding{Source: event.Source, Line: event.Line, Claim: claim}, decision.Allowed
}

// operationFinding reads one reference operation record. The record carries a
// business operation and the effect the executor reported; the state follows the
// same rules the other sources use. A record whose executor could not enumerate
// what it applied is unknown, because "it did not say" is not "it applied
// nothing".
func operationFinding(event Event) (Finding, State) {
	var record command.OperationRecord
	if err := json.Unmarshal(event.Raw, &record); err != nil {
		return Finding{Source: event.Source, Line: event.Line, Claim: "the operation record could not be read"}, ""
	}
	finding := Finding{
		Source: event.Source,
		Line:   event.Line,
		Claim: fmt.Sprintf("%s called %s through %s",
			record.Request.Application, record.Request.Capability, record.Request.Pattern),
	}
	switch {
	case len(record.Differences) > 0:
		// The boundary compared what the declaration describes with what the
		// executor said it applied, and found operations the declaration does not
		// describe. That is not a business outcome: something changed beyond the
		// declared scope, and the record is the only place that says so. Reporting
		// it as completed would hide the very fact an operator needs.
		finding.Observed = "unobserved"
		finding.Claim += fmt.Sprintf(": the executor applied %d operation(s) the declaration does not describe", len(record.Differences))
		for _, difference := range record.Differences {
			finding.Claim += " [" + string(difference.Code) + ": " + difference.Message + "]"
		}
		return finding, StateUnknown
	case record.AppliedUnobserved:
		finding.Observed = "unobserved"
		finding.Claim += ": the executor did not enumerate the operations it applied"
		return finding, StateUnknown
	case record.ReportedEffectMissing:
		finding.Observed = "unobserved"
		finding.Claim += ": the capability declared an effect and the executor reported none"
		return finding, StateUnknown
	case record.Outcome != nil:
		finding.Claim += fmt.Sprintf(": outcome %s", record.Outcome.Name)
		return finding, StateCompleted
	case record.Reported != nil:
		// A reported effect with no business outcome: the execution finished and
		// the effect is recorded, so this is not unknown; it is also not a
		// business failure.
		finding.Claim += ": the executor reported its effect and no business outcome"
		return finding, StateCompleted
	default:
		// The record names the request and nothing else. It establishes that the
		// operation was attempted, not that it finished, and not which effect it
		// had. Calling it completed would report an outcome the record does not
		// contain; calling it unknown would claim a possible effect the record
		// does not describe. It establishes neither, so it is reported as a
		// finding with no state.
		finding.Claim += ": the record carries no outcome, no reported effect, and no applied enumeration, so it establishes neither completion nor an open effect"
		return finding, ""
	}
}

// issueFinding reads one grant issuance.
func issueFinding(event Event) Finding {
	var issued struct {
		RunKey     string `json:"runKey"`
		Issuer     string `json:"issuer"`
		Capability string `json:"capability"`
		Basis      string `json:"basis"`
	}
	if err := json.Unmarshal(event.Raw, &issued); err != nil {
		return Finding{Source: event.Source, Line: event.Line, Claim: "the issuance record could not be read"}
	}
	return Finding{
		Source: event.Source,
		Line:   event.Line,
		Claim:  fmt.Sprintf("%s issued %s for run %s because %s", issued.Issuer, issued.Capability, issued.RunKey, issued.Basis),
	}
}

func joinSorted(values []string) string {
	sorted := append([]string(nil), values...)
	sort.Strings(sorted)
	out := ""
	for index, value := range sorted {
		if index > 0 {
			out += ", "
		}
		out += value
	}
	return out
}
