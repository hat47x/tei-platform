package reggov

import (
	"fmt"

	"tei/internal/workspace"
)

// Evaluation statuses. A case's answer is exactly one of these; an unknown is
// kept apart from both "covered" and "required", because a reader who cannot be
// told the difference might treat a missing value as an exemption.
const (
	StatusCoveredByException = "covered-by-exception"
	StatusControlRequired    = "control-required"
	StatusNotApplicable      = "not-applicable"
	StatusUndecided          = "undecided"
)

// Fact is one fact this reference derived from the packet. It is three-valued
// so "no value" and "cannot be read" are not folded into "false".
type Fact struct {
	Value   string   `json:"value"` // "true", "false" or "unknown"
	Reason  string   `json:"reason"`
	Sources []string `json:"sources,omitempty"`
}

// Facts are the derived facts one case was decided from.
type Facts struct {
	Applicability []Fact `json:"applicability"`
	Exception     []Fact `json:"exception"`
}

// CaseResult is one case and the answer the model's decisions gave it.
type CaseResult struct {
	CaseID        string          `json:"caseId"`
	Status        string          `json:"status"`
	Clause        string          `json:"clause"`
	Regulation    string          `json:"regulation,omitempty"`
	Control       string          `json:"control,omitempty"`
	Policy        string          `json:"policy,omitempty"`
	EvidenceClass string          `json:"evidenceClass,omitempty"`
	Exception     string          `json:"exception,omitempty"`
	Applicability DecisionAnswer  `json:"applicabilityDecision"`
	Coverage      *DecisionAnswer `json:"coverageDecision,omitempty"`
	Facts         Facts           `json:"facts"`
	Reasons       []string        `json:"reasons,omitempty"`
}

// EvaluateReport is the evaluate mode's answer.
type EvaluateReport struct {
	Mode   string       `json:"mode"`
	AsOf   string       `json:"asOf"`
	Cases  []CaseResult `json:"cases"`
	Counts StatusCounts `json:"counts"`
}

// StatusCounts counts case statuses, so a reader sees the shape of a batch
// without scanning it.
type StatusCounts struct {
	CoveredByException int `json:"coveredByException"`
	ControlRequired    int `json:"controlRequired"`
	NotApplicable      int `json:"notApplicable"`
	Undecided          int `json:"undecided"`
}

// Evaluate answers, for every case in the packet, which obligation applies and
// whether a time-limited exception covers it. It asks the Workspace's own
// decision tables; it does not decide a coverage itself.
func Evaluate(model *Model, packet Packet) (EvaluateReport, error) {
	report := EvaluateReport{Mode: "evaluate", AsOf: packet.AsOf}
	for _, item := range packet.Cases {
		result, err := evaluateCase(model, packet, item)
		if err != nil {
			return EvaluateReport{}, err
		}
		report.Cases = append(report.Cases, result)
		switch result.Status {
		case StatusCoveredByException:
			report.Counts.CoveredByException++
		case StatusControlRequired:
			report.Counts.ControlRequired++
		case StatusNotApplicable:
			report.Counts.NotApplicable++
		case StatusUndecided:
			report.Counts.Undecided++
		}
	}
	return report, nil
}

func evaluateCase(model *Model, packet Packet, item Case) (CaseResult, error) {
	result := CaseResult{CaseID: item.CaseID, Clause: item.ClauseID}
	clause, ok := lookupClause(packet.Clauses, item.ClauseID)
	if !ok {
		return undecided(result, "clause-not-in-packet",
			fmt.Sprintf("clause %s is not in the packet", item.ClauseID)), nil
	}
	scopeFact := clauseScopeFact(clause, item)
	regulation, regulationFact := regulationFor(packet, clause, packet.AsOf)
	result.Regulation = regulation.ID
	applicability := []Fact{scopeFact, orgUnitFact(clause, item), regulationFact}
	if scopeFact.Value == "unknown" {
		return undecidedFacts(result, applicability, nil, "applicability-fact-unknown", scopeFact.Reason), nil
	}

	// A decision is asked only with a full record. If a fact cannot be read, the
	// reference reports undecided and does not hand a guessed value to the table.
	for _, fact := range applicability {
		if fact.Value == "unknown" {
			return undecidedFacts(result, applicability, nil, "applicability-fact-unknown", fact.Reason), nil
		}
	}
	applicabilityRecord := map[string]workspace.DecisionInputValue{
		"subject_kind_matches": TruthValue(applicability[0].Value == "true"),
		"org_unit_matches":     TruthValue(applicability[1].Value == "true"),
		"regulation_in_period": TruthValue(applicability[2].Value == "true"),
	}
	answer, _, err := model.Decide(RequiredTables[0], applicabilityRecord)
	if err != nil {
		return CaseResult{}, err
	}
	result.Applicability = answer
	result.Facts.Applicability = applicability
	if answer.Outcome != string(workspace.DecisionMatched) {
		return undecidedFacts(result, applicability, nil,
			"applicability-decision-"+answer.Outcome,
			fmt.Sprintf("the applicability decision did not answer (outcome %s)", answer.Outcome)), nil
	}
	switch answer.Answer {
	case "applies":
		// the obligation is live: ask the coverage question
	case "not-applies":
		result.Status = StatusNotApplicable
		result.Reasons = append(result.Reasons, "the applicability decision answered not-applies (row "+fmt.Sprint(answer.Row)+")")
		return result, nil
	default:
		return undecidedFacts(result, applicability, nil,
			"applicability-answer-unexpected",
			fmt.Sprintf("the applicability decision answered %q, which this reference does not know", answer.Answer)), nil
	}

	policy, control := controlFor(packet, clause)
	if control.ID != "" {
		result.Control = control.ID
		result.Policy = policy.ID
		result.EvidenceClass = control.EvidenceClass
	} else {
		result.Reasons = append(result.Reasons, "no control is declared for this clause; the required evidence class is unknown")
	}

	exceptionFacts := exceptionFactsFor(packet, item, control, packet.AsOf)
	result.Exception = item.ExceptionID
	for _, fact := range exceptionFacts {
		if fact.Value == "unknown" {
			return undecidedFacts(result, applicability, exceptionFacts, "exception-fact-unknown", fact.Reason), nil
		}
	}
	coverageRecord := map[string]workspace.DecisionInputValue{
		"exception_granted":       TruthValue(exceptionFacts[0].Value == "true"),
		"exception_in_period":     TruthValue(exceptionFacts[1].Value == "true"),
		"exception_scope_matches": TruthValue(exceptionFacts[2].Value == "true"),
	}
	coverage, _, err := model.Decide(RequiredTables[1], coverageRecord)
	if err != nil {
		return CaseResult{}, err
	}
	result.Coverage = &coverage
	result.Facts = Facts{Applicability: applicability, Exception: exceptionFacts}
	if coverage.Outcome != string(workspace.DecisionMatched) {
		return undecidedFacts(result, applicability, exceptionFacts,
			"coverage-decision-"+coverage.Outcome,
			fmt.Sprintf("the coverage decision did not answer (outcome %s)", coverage.Outcome)), nil
	}
	switch coverage.Answer {
	case "exception-covers":
		result.Status = StatusCoveredByException
	case "control-required":
		result.Status = StatusControlRequired
	default:
		return undecidedFacts(result, applicability, exceptionFacts,
			"coverage-answer-unexpected",
			fmt.Sprintf("the coverage decision answered %q, which this reference does not know", coverage.Answer)), nil
	}
	for _, fact := range append(applicability, exceptionFacts...) {
		if fact.Reason != "" {
			result.Reasons = append(result.Reasons, fact.Reason)
		}
	}
	return result, nil
}

// clauseScopeFact reads whether the clause reaches the case's subject. A
// clause states the subject kind and the subject references it reaches; a
// record of another kind or reference is decided not to be reached, and a
// clause that states no reference at all is unknown. This reference does not
// infer a reach from a binding: bindings name the TEI subjects a change
// reaches, which is a different relation from "this clause governs this
// operation".
func clauseScopeFact(clause Clause, item Case) Fact {
	switch {
	case clause.TargetKind == "":
		return Fact{Value: "unknown", Reason: fmt.Sprintf("clause %s states no target kind", clause.ID)}
	case len(clause.ScopeRefs) == 0:
		return Fact{Value: "unknown", Reason: fmt.Sprintf("clause %s states no target references", clause.ID)}
	case item.SubjectKind == "" || item.SubjectRef == "":
		return Fact{Value: "unknown", Reason: fmt.Sprintf("case %s states no target kind or reference", item.CaseID)}
	case clause.TargetKind != item.SubjectKind:
		return Fact{Value: "false", Reason: fmt.Sprintf("clause %s reaches %s targets, not %s", clause.ID, clause.TargetKind, item.SubjectKind)}
	}
	for _, reference := range clause.ScopeRefs {
		if reference == item.SubjectRef {
			return Fact{Value: "true", Reason: fmt.Sprintf("clause %s reaches %s %s", clause.ID, clause.TargetKind, item.SubjectRef)}
		}
	}
	return Fact{Value: "false", Reason: fmt.Sprintf("clause %s does not name %s %s among its targets", clause.ID, item.SubjectKind, item.SubjectRef)}
}

// orgUnitFact reads whether the clause reaches the case organization unit.
func orgUnitFact(clause Clause, item Case) Fact {
	switch {
	case clause.OrgUnit == "":
		return Fact{Value: "unknown", Reason: fmt.Sprintf("clause %s states no org unit", clause.ID)}
	case clause.OrgUnit == "*":
		return Fact{Value: "true", Reason: fmt.Sprintf("clause %s reaches every org unit", clause.ID)}
	case item.OrgUnit == "":
		return Fact{Value: "unknown", Reason: fmt.Sprintf("case %s states no org unit", item.CaseID)}
	case clause.OrgUnit == item.OrgUnit:
		return Fact{Value: "true", Reason: fmt.Sprintf("clause %s reaches org unit %s", clause.ID, item.OrgUnit)}
	default:
		return Fact{Value: "false", Reason: fmt.Sprintf("clause %s reaches org unit %s, not %s", clause.ID, clause.OrgUnit, item.OrgUnit)}
	}
}

// regulationFor reads the regulation the clause belongs to and whether the
// as-of date falls in its effective period. An empty effective_to is an open
// period: the model rule reads it as in force, and this reference reads the
// same way.
func regulationFor(packet Packet, clause Clause, asOf string) (Regulation, Fact) {
	regulation, ok := lookupRegulation(packet.Regulations, clause.RegulationID)
	if !ok {
		return Regulation{}, Fact{Value: "unknown", Reason: fmt.Sprintf("clause %s names regulation %s, which the packet does not hold", clause.ID, clause.RegulationID)}
	}
	switch {
	case regulation.EffectiveFrom == "":
		return regulation, Fact{Value: "unknown", Reason: fmt.Sprintf("regulation %s states no effective-from date", regulation.ID)}
	case asOf < regulation.EffectiveFrom:
		return regulation, Fact{Value: "false", Reason: fmt.Sprintf("regulation %s starts on %s, after the as-of date %s", regulation.ID, regulation.EffectiveFrom, asOf)}
	case regulation.EffectiveTo == "":
		return regulation, Fact{Value: "true", Reason: fmt.Sprintf("regulation %s is in force from %s with no stated end", regulation.ID, regulation.EffectiveFrom)}
	case asOf > regulation.EffectiveTo:
		return regulation, Fact{Value: "false", Reason: fmt.Sprintf("regulation %s ends on %s, before the as-of date %s", regulation.ID, regulation.EffectiveTo, asOf)}
	default:
		return regulation, Fact{Value: "true", Reason: fmt.Sprintf("regulation %s is in force on %s (%s..%s)", regulation.ID, asOf, regulation.EffectiveFrom, regulation.EffectiveTo)}
	}
}

// controlFor resolves the control and the policy the obligation needs.
func controlFor(packet Packet, clause Clause) (Policy, Control) {
	for _, policy := range packet.Policies {
		if policy.ClauseID != clause.ID {
			continue
		}
		for _, control := range packet.Controls {
			if control.PolicyID == policy.ID {
				return policy, control
			}
		}
		return policy, Control{}
	}
	return Policy{}, Control{}
}

// exceptionFactsFor reads the three facts the coverage decision is asked:
// exception granted, exception in period, exception scope matches. The facts
// are about the exception's own record and the control's approval role; the
// model rules state the record's shape, so a record that breaks those rules is
// also reported as a fact that does not hold, with the reason.
func exceptionFactsFor(packet Packet, item Case, control Control, asOf string) []Fact {
	if item.ExceptionID == "" {
		return []Fact{
			{Value: "false", Reason: "the case names no exception"},
			{Value: "false", Reason: "the case names no exception"},
			{Value: "false", Reason: "the case names no exception"},
		}
	}
	exception, ok := lookupException(packet.Exceptions, item.ExceptionID)
	if !ok {
		return []Fact{
			{Value: "unknown", Reason: fmt.Sprintf("exception %s is not in the packet", item.ExceptionID)},
			{Value: "unknown", Reason: fmt.Sprintf("exception %s is not in the packet", item.ExceptionID)},
			{Value: "unknown", Reason: fmt.Sprintf("exception %s is not in the packet", item.ExceptionID)},
		}
	}
	if exception.ClauseID != "" && exception.ClauseID != item.ClauseID {
		return []Fact{
			{Value: "false", Reason: fmt.Sprintf("exception %s belongs to clause %s, not %s", exception.ID, exception.ClauseID, item.ClauseID)},
			{Value: "false", Reason: fmt.Sprintf("exception %s belongs to another clause", exception.ID)},
			{Value: "false", Reason: fmt.Sprintf("exception %s belongs to another clause", exception.ID)},
		}
	}
	granted := exceptionGranted(exception, control, asOf)
	inPeriod := exceptionInPeriod(exception, asOf)
	scopeMatches := exceptionScopeMatches(exception, item)
	return []Fact{granted, inPeriod, scopeMatches}
}

// exceptionGranted reads whether the exception holds a current approval: an
// approval date, no revocation on or before the as-of date, and the approval
// role the control states (when a control is declared). A revocation dated
// after the as-of date does not take the approval away from that date; a
// same-person request and approval is a segregation-of-duties failure and does
// not grant.
func exceptionGranted(exception Exception, control Control, asOf string) Fact {
	switch {
	case exception.ApprovedOn == "":
		return Fact{Value: "false", Reason: fmt.Sprintf("exception %s states no approval date", exception.ID)}
	case exception.ApprovedBy == "":
		return Fact{Value: "false", Reason: fmt.Sprintf("exception %s states no approver", exception.ID)}
	case exception.RequestedBy == "":
		return Fact{Value: "false", Reason: fmt.Sprintf("exception %s states no requester", exception.ID)}
	case exception.ValidFrom == "":
		return Fact{Value: "unknown", Reason: fmt.Sprintf("exception %s states no start date; the approval order cannot be read", exception.ID)}
	case exception.ApprovedOn > exception.ValidFrom:
		return Fact{Value: "false", Reason: fmt.Sprintf("exception %s was approved on %s, after its start %s", exception.ID, exception.ApprovedOn, exception.ValidFrom)}
	case exception.RevokedOn != "" && exception.RevokedOn < exception.ApprovedOn:
		return Fact{Value: "false", Reason: fmt.Sprintf("exception %s was revoked on %s, before its approval %s", exception.ID, exception.RevokedOn, exception.ApprovedOn)}
	case exception.RevokedOn != "" && exception.RevokedOn <= asOf:
		return Fact{Value: "false", Reason: fmt.Sprintf("exception %s was revoked on %s, on or before the as-of date %s", exception.ID, exception.RevokedOn, asOf)}
	case exception.ApprovedOn > asOf:
		return Fact{Value: "false", Reason: fmt.Sprintf("exception %s was approved on %s, after the as-of date %s", exception.ID, exception.ApprovedOn, asOf)}
	case exception.RequestedBy != "" && exception.ApprovedBy == exception.RequestedBy:
		return Fact{Value: "false", Reason: fmt.Sprintf("exception %s was requested and approved by the same person %s", exception.ID, exception.ApprovedBy)}
	case exception.ApproverRole == "":
		return Fact{Value: "unknown", Reason: fmt.Sprintf("exception %s states no approver role", exception.ID)}
	case control.ApprovalRole != "" && exception.ApproverRole != control.ApprovalRole:
		return Fact{Value: "false", Reason: fmt.Sprintf("exception %s was approved by role %s; control %s requires %s", exception.ID, exception.ApproverRole, control.ID, control.ApprovalRole)}
	}
	return Fact{Value: "true", Reason: fmt.Sprintf("exception %s holds approval %s by %s (%s) on %s", exception.ID, exception.ApprovedOn, exception.ApprovedBy, exception.ApproverRole, exception.ApprovedOn)}
}

// exceptionInPeriod reads whether the as-of date is inside the exception
// period. Both end days are included. A known boundary outside the
// period refutes the conjunction even if the other boundary is unknown.
// A missing boundary is not an open end and cannot establish membership.
func exceptionInPeriod(exception Exception, asOf string) Fact {
	switch {
	case asOf == "":
		return Fact{Value: "unknown", Reason: "the evaluation date is not stated"}
	case exception.ValidFrom != "" && asOf < exception.ValidFrom:
		return Fact{Value: "false", Reason: fmt.Sprintf("exception %s starts on %s, after the as-of date %s", exception.ID, exception.ValidFrom, asOf)}
	case exception.ValidTo != "" && asOf > exception.ValidTo:
		return Fact{Value: "false", Reason: fmt.Sprintf("exception %s ended on %s, before the as-of date %s", exception.ID, exception.ValidTo, asOf)}
	case exception.ValidFrom == "":
		return Fact{Value: "unknown", Reason: fmt.Sprintf("exception %s states no valid-from date", exception.ID)}
	case exception.ValidTo == "":
		return Fact{Value: "unknown", Reason: fmt.Sprintf("exception %s states no valid-to date; an unstated end is not read as open-ended", exception.ID)}
	default:
		return Fact{Value: "true", Reason: fmt.Sprintf("exception %s covers %s (%s..%s)", exception.ID, asOf, exception.ValidFrom, exception.ValidTo)}
	}
}

// exceptionScopeMatches reads whether the exception names the case's scope.
// Both sides must state a scope: an unstated scope is not a match.
func exceptionScopeMatches(exception Exception, item Case) Fact {
	switch {
	case exception.ScopeRef == "":
		return Fact{Value: "unknown", Reason: fmt.Sprintf("exception %s states no scope", exception.ID)}
	case item.ScopeRef == "":
		return Fact{Value: "unknown", Reason: fmt.Sprintf("case %s states no scope", item.CaseID)}
	case exception.ScopeRef == item.ScopeRef:
		return Fact{Value: "true", Reason: fmt.Sprintf("exception %s covers scope %s", exception.ID, item.ScopeRef)}
	default:
		return Fact{Value: "false", Reason: fmt.Sprintf("exception %s covers scope %s, not %s", exception.ID, exception.ScopeRef, item.ScopeRef)}
	}
}

func undecided(result CaseResult, reason, message string) CaseResult {
	result.Status = StatusUndecided
	result.Reasons = append(result.Reasons, reason+": "+message)
	return result
}

func undecidedFacts(result CaseResult, applicability, exception []Fact, reason, message string) CaseResult {
	result.Status = StatusUndecided
	result.Facts = Facts{Applicability: applicability, Exception: exception}
	if message != "" {
		result.Reasons = append(result.Reasons, reason+": "+message)
	}
	return result
}
