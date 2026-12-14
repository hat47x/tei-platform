package reggov

import (
	"fmt"
	"sort"
	"strings"

	"tei/internal/workspace"
)

// Preflight verdicts. "pass" means the checks this reference ran found no
// denial; it is not an approval, and the report states that in IsApproval.
const (
	VerdictPass      = "pass"
	VerdictDeny      = "deny"
	VerdictUndecided = "undecided"
)

// Check severities.
const (
	SeverityDeny     = "deny"
	SeverityUnknown  = "unknown"
	SeverityAdvisory = "advisory"
)

// PreflightReport is the preflight mode's answer. It is a dry run: it writes
// nothing, and IsApproval is always false.
type PreflightReport struct {
	Mode        string           `json:"mode"`
	ChangeID    string           `json:"changeId"`
	Verdict     string           `json:"verdict"`
	IsApproval  bool             `json:"isApproval"`
	Checks      []Check          `json:"checks"`
	Source      SourceValidation `json:"sourceValidation"`
	NextActions []string         `json:"nextActions,omitempty"`
	Counts      PreflightCounts  `json:"counts"`
}

// Check is one preflight finding with a stable code and the subject it is
// about.
type Check struct {
	Code     string `json:"code"`
	Severity string `json:"severity"`
	Subject  string `json:"subject,omitempty"`
	Message  string `json:"message"`
}

// PreflightCounts counts findings by severity.
type PreflightCounts struct {
	Deny     int `json:"deny"`
	Unknown  int `json:"unknown"`
	Advisory int `json:"advisory"`
}

// Preflight runs the read-only checks before a candidate change is applied.
// It runs the product's Workspace validation (not a second source validator),
// checks the model contract, the candidate change's shape, the governance
// records' shape and the approval's authority and currentness. A denial means
// the reference found a reason not to proceed; an unknown means the reference
// could not tell, which is not a pass.
func Preflight(model *Model, packet Packet, change Change) (PreflightReport, error) {
	report := PreflightReport{Mode: "preflight", ChangeID: change.ChangeID}
	actionSet := map[string]bool{}
	add := func(check Check) {
		report.Checks = append(report.Checks, check)
		switch check.Severity {
		case SeverityDeny:
			report.Counts.Deny++
		case SeverityUnknown:
			report.Counts.Unknown++
		default:
			report.Counts.Advisory++
		}
	}
	problem := func(code, subject, message string) {
		add(Check{Code: code, Severity: SeverityDeny, Subject: subject, Message: message})
	}
	unknown := func(code, subject, message string) {
		add(Check{Code: code, Severity: SeverityUnknown, Subject: subject, Message: message})
	}
	advisory := func(code, subject, message string) {
		add(Check{Code: code, Severity: SeverityAdvisory, Subject: subject, Message: message})
	}

	// 1. The model itself is validated by the product's validator.
	validation, err := ValidateSources(model.Root)
	if err != nil {
		return PreflightReport{}, err
	}
	report.Source = validation
	if !validation.OK {
		problem("MODEL_VALIDATION_FAILED", "workspace", strings.Join(validation.Errors, " | "))
	}
	if validation.Incomplete {
		unknown("MODEL_VALIDATION_INCOMPLETE", "workspace", "the validator could not cover every source; a pass cannot be claimed")
	}
	for _, warning := range validation.Warnings {
		advisory("MODEL_ADVISORY", "workspace", warning)
	}
	if missing := model.MissingRules(); len(missing) > 0 {
		problem("MODEL_RULE_MISSING", "workspace", "the model does not state the governance rules: "+strings.Join(missing, ", "))
	}

	// 2. The candidate change's shape and classification.
	if change.ChangeID == "" {
		problem("CHANGE_ID_MISSING", "change", "the change states no changeId")
	}
	if len(change.Changes) == 0 {
		problem("CHANGE_ITEMS_MISSING", "change", "the change states no change item")
	}
	if change.FromVersion != "" && change.ToVersion != "" {
		if compareVersions(change.FromVersion, change.ToVersion) >= 0 {
			problem("CHANGE_VERSION_NOT_NEWER", "change",
				fmt.Sprintf("toVersion %s is not newer than fromVersion %s", change.ToVersion, change.FromVersion))
		}
	} else {
		unknown("CHANGE_VERSION_UNSTATED", "change", "the change does not state both versions; whether the candidate is a new version is unknown")
	}
	for _, date := range []string{change.EffectiveFrom, change.EffectiveTo} {
		if date != "" && !LooksLikeDate(date) {
			problem("CHANGE_EFFECTIVE_DATE_INVALID", "change", fmt.Sprintf("effective date %q is not YYYY-MM-DD", date))
		}
	}
	if change.EffectiveFrom != "" && change.EffectiveTo != "" && change.EffectiveFrom > change.EffectiveTo {
		problem("CHANGE_PERIOD_INVALID", "change", "effectiveFrom is after effectiveTo")
	}
	// This reference treats a candidate regulation change as prospective. A
	// retroactive effective date is an owner decision this reference does not
	// take, so it denies rather than back-dating silently.
	if change.EffectiveFrom != "" && LooksLikeDate(change.EffectiveFrom) && change.EffectiveFrom < packet.AsOf {
		problem("RETROACTIVE_EFFECTIVE_DATE", "change",
			fmt.Sprintf("effectiveFrom %s is before the as-of date %s; a retroactive change needs an owner decision this reference does not take.",
				change.EffectiveFrom, packet.AsOf))
	}
	if change.RegulationID != "" {
		if _, ok := lookupRegulation(packet.Regulations, change.RegulationID); !ok {
			problem("CHANGE_REGULATION_UNKNOWN", "change", fmt.Sprintf("regulation %s is not in the packet", change.RegulationID))
		}
	} else {
		problem("CHANGE_REGULATION_MISSING", "change", "the change names no regulation")
	}

	changedClauses := map[string]bool{}
	for _, item := range change.Changes {
		if item.ChangeID == "" {
			problem("CHANGE_ITEM_ID_MISSING", "change", "a change item states no changeId")
		}
		if item.ChangeKind == "" {
			problem("CHANGE_KIND_MISSING", "change", fmt.Sprintf("change %s states no changeKind; the model cannot classify it", item.ChangeID))
		} else {
			answer, _, err := model.Decide(RequiredTables[2], map[string]workspace.DecisionInputValue{
				"change_kind": TextValue(item.ChangeKind),
			})
			if err != nil {
				return PreflightReport{}, err
			}
			if answer.Outcome != string(workspace.DecisionMatched) {
				unknown("CHANGE_KIND_UNCLASSIFIED", item.ChangeID,
					fmt.Sprintf("the model's change-reverify decision does not answer kind %q (outcome %s); its re-verification scope is unknown",
						item.ChangeKind, answer.Outcome))
			}
		}
		if item.ClauseID != "" {
			if !clauseExists(packet, item.ClauseID) {
				problem("CHANGE_CLAUSE_UNKNOWN", item.ChangeID, fmt.Sprintf("clause %s is not in the packet", item.ClauseID))
			} else {
				changedClauses[item.ClauseID] = true
			}
		} else if change.RegulationID != "" {
			// A regulation-wide change reaches every clause of its regulation.
			for _, clause := range packet.Clauses {
				if clause.RegulationID == change.RegulationID {
					changedClauses[clause.ID] = true
				}
			}
		}
		if item.FromPeriod != "" || item.ToPeriod != "" {
			if _, _, err := parsePeriod(item.FromPeriod); err != nil {
				problem("CHANGE_PERIOD_INVALID", item.ChangeID, err.Error())
			}
			if _, _, err := parsePeriod(item.ToPeriod); err != nil {
				problem("CHANGE_PERIOD_INVALID", item.ChangeID, err.Error())
			}
		}
	}

	// 3. The governance records the packet holds have to satisfy the record
	// shape the model states. These are the reference's reading of the declared
	// constraints, checked before the change is applied.
	exceptionsByClause := map[string]bool{}
	for _, exception := range packet.Exceptions {
		subject := "exception:" + exception.ID
		if exception.ValidTo == "" {
			problem("EXCEPTION_UNBOUNDED", subject, "the exception states no valid-to date; a time-limited exception must state its end")
		}
		if exception.ApprovedOn == "" {
			problem("EXCEPTION_APPROVAL_UNDATED", subject, "the exception states no approval date")
		}
		if exception.ApprovedBy == "" {
			problem("EXCEPTION_APPROVAL_UNNAMED", subject, "the exception states no approver")
		}
		if exception.RequestedBy == "" {
			problem("EXCEPTION_REQUESTER_UNNAMED", subject, "the exception states no requester")
		}
		if exception.ValidFrom != "" && exception.ValidTo != "" && exception.ValidFrom > exception.ValidTo {
			problem("EXCEPTION_PERIOD_INVALID", subject, "the exception starts after it ends")
		}
		if exception.ApprovedOn != "" && exception.ValidFrom != "" && exception.ApprovedOn > exception.ValidFrom {
			problem("EXCEPTION_APPROVED_AFTER_START", subject,
				fmt.Sprintf("the exception is approved on %s, after its start %s", exception.ApprovedOn, exception.ValidFrom))
		}
		if exception.RevokedOn != "" && exception.ApprovedOn != "" && exception.RevokedOn < exception.ApprovedOn {
			problem("EXCEPTION_REVOKED_BEFORE_APPROVAL", subject,
				fmt.Sprintf("the exception is revoked on %s, before its approval %s", exception.RevokedOn, exception.ApprovedOn))
		}
		if exception.RequestedBy != "" && exception.ApprovedBy != "" && exception.RequestedBy == exception.ApprovedBy {
			problem("SOD_VIOLATION", subject,
				fmt.Sprintf("the exception was requested and approved by the same person %s", exception.ApprovedBy))
		}
		if exception.ClauseID == "" {
			unknown("EXCEPTION_CLAUSE_UNSTATED", subject, "the exception names no clause; whether it is in force under a regulation is unknown")
		} else {
			exceptionsByClause[exception.ClauseID] = true
			clause, ok := lookupClause(packet.Clauses, exception.ClauseID)
			if !ok {
				problem("EXCEPTION_CLAUSE_UNKNOWN", subject, fmt.Sprintf("clause %s is not in the packet", exception.ClauseID))
				continue
			}
			regulation, ok := lookupRegulation(packet.Regulations, clause.RegulationID)
			if !ok {
				problem("EXCEPTION_REGULATION_UNKNOWN", subject, fmt.Sprintf("clause %s names a regulation the packet does not hold", exception.ClauseID))
				continue
			}
			switch {
			case regulation.EffectiveFrom == "" || exception.ValidFrom == "":
				unknown("EXCEPTION_REGULATION_PERIOD_UNKNOWN", subject, "the regulation or the exception states no start date; containment is unknown")
			case exception.ValidFrom < regulation.EffectiveFrom:
				problem("EXCEPTION_OUTSIDE_REGULATION", subject,
					fmt.Sprintf("the exception starts on %s, before the regulation starts on %s", exception.ValidFrom, regulation.EffectiveFrom))
			case regulation.EffectiveTo != "" && exception.ValidTo != "" && exception.ValidTo > regulation.EffectiveTo:
				problem("EXCEPTION_OUTSIDE_REGULATION", subject,
					fmt.Sprintf("the exception ends on %s, after the regulation ends on %s", exception.ValidTo, regulation.EffectiveTo))
			}
		}
	}

	// 4. Who may approve the candidate change, and whether a current approval
	// is stated. This reference requires a current approval from the control's
	// role for every candidate change; it does not take approval itself.
	requiredRoles := map[string]bool{}
	for clauseID := range changedClauses {
		clause, ok := lookupClause(packet.Clauses, clauseID)
		if !ok {
			continue
		}
		_, control := controlFor(packet, clause)
		if control.ApprovalRole == "" {
			unknown("CHANGE_APPROVAL_ROLE_UNKNOWN", clauseID,
				fmt.Sprintf("no control states the approval role for clause %s; who may approve is unknown", clauseID))
			continue
		}
		requiredRoles[control.ApprovalRole] = true
	}
	if len(changedClauses) == 0 {
		unknown("CHANGE_CLAUSES_NOT_DETERMINED", "change", "the change does not name the clauses it reaches; the approval role is unknown")
	}
	if change.RequestedBy == "" {
		unknown("CHANGE_REQUESTER_UNKNOWN", "change", "the change states no requester; segregation of duties cannot be checked")
	}
	var approvals []Approval
	for _, approval := range packet.Approvals {
		if approval.SubjectRef == change.ChangeID {
			approvals = append(approvals, approval)
		}
	}
	switch {
	case len(approvals) == 0:
		problem("APPROVAL_REQUIRED", "change",
			fmt.Sprintf("no approval record names change %s; the candidate change is not approved", change.ChangeID))
	case len(approvals) > 1:
		problem("APPROVAL_AMBIGUOUS", "change",
			fmt.Sprintf("%d approval records name change %s; exactly one current approval must be stated", len(approvals), change.ChangeID))
	default:
		approval := approvals[0]
		if len(requiredRoles) > 0 && !requiredRoles[approval.ApproverRole] {
			problem("APPROVAL_ROLE_MISMATCH", "approval:"+approval.ID,
				fmt.Sprintf("approval %s is by role %s; the control requires %s", approval.ID, approval.ApproverRole, strings.Join(sortedSet(requiredRoles), ", ")))
		}
		if change.RequestedBy != "" && approval.Approver == change.RequestedBy {
			problem("SOD_VIOLATION", "approval:"+approval.ID,
				fmt.Sprintf("the change was requested and approved by the same person %s", approval.Approver))
		}
		if approval.ApprovedOn == "" {
			problem("APPROVAL_UNDATED", "approval:"+approval.ID, "the approval states no approval date")
		} else if approval.ApprovedOn > packet.AsOf {
			problem("APPROVAL_FUTURE", "approval:"+approval.ID,
				fmt.Sprintf("the approval is dated %s, after the as-of date %s", approval.ApprovedOn, packet.AsOf))
		} else if approval.RevokedOn != "" && approval.RevokedOn <= packet.AsOf {
			problem("APPROVAL_REVOKED", "approval:"+approval.ID,
				fmt.Sprintf("the approval was revoked on %s, before the as-of date %s", approval.RevokedOn, packet.AsOf))
		}
		if change.EffectiveFrom != "" && approval.ApprovedOn != "" && approval.ApprovedOn > change.EffectiveFrom {
			problem("APPROVAL_AFTER_EFFECTIVE_DATE", "approval:"+approval.ID,
				fmt.Sprintf("the approval date %s is after the effective date %s", approval.ApprovedOn, change.EffectiveFrom))
		}
	}

	// 5. Every target and consumer the change reaches has to resolve in the
	// loaded model. An unresolved reference is unknown, not unaffected.
	subjects := model.DeclaredSubjects()
	for _, binding := range packet.Bindings {
		if !changedClauses[binding.ClauseID] {
			continue
		}
		if _, ok := subjects[binding.TargetRef]; !ok {
			unknown("BINDING_TARGET_UNRESOLVED", "binding:"+binding.ID,
				fmt.Sprintf("binding %s names target %s, which the loaded model does not declare", binding.ID, binding.TargetRef))
			actionSet["resolve-target:"+binding.TargetRef] = true
		}
		if binding.Consumer == "" {
			unknown("BINDING_CONSUMER_UNSTATED", "binding:"+binding.ID,
				fmt.Sprintf("binding %s states no consumer; who must re-verify is unknown", binding.ID))
		} else if _, ok := subjects[binding.Consumer]; !ok {
			unknown("BINDING_CONSUMER_UNRESOLVED", "binding:"+binding.ID,
				fmt.Sprintf("binding %s names consumer %s, which the loaded model does not declare", binding.ID, binding.Consumer))
			actionSet["resolve-consumer:"+binding.Consumer] = true
		}
	}
	_ = exceptionsByClause

	// 6. The verdict is a reading of the findings, never an approval.
	report.IsApproval = false
	switch {
	case report.Counts.Deny > 0:
		report.Verdict = VerdictDeny
	case report.Counts.Unknown > 0:
		report.Verdict = VerdictUndecided
	default:
		report.Verdict = VerdictPass
	}
	for _, check := range report.Checks {
		if check.Severity == SeverityDeny {
			actionSet["resolve-finding:"+check.Code] = true
		}
	}
	report.NextActions = sortedSet(actionSet)
	sort.SliceStable(report.Checks, func(i, j int) bool {
		left, right := severityRank(report.Checks[i].Severity), severityRank(report.Checks[j].Severity)
		if left != right {
			return left < right
		}
		if report.Checks[i].Code != report.Checks[j].Code {
			return report.Checks[i].Code < report.Checks[j].Code
		}
		return report.Checks[i].Subject < report.Checks[j].Subject
	})
	return report, nil
}

func severityRank(severity string) int {
	switch severity {
	case SeverityDeny:
		return 0
	case SeverityUnknown:
		return 1
	default:
		return 2
	}
}

func sortedSet(values map[string]bool) []string {
	out := make([]string, 0, len(values))
	for value := range values {
		out = append(out, value)
	}
	sort.Strings(out)
	return out
}

// compareVersions compares two version labels written as decimal integers, or
// as strings when either is not a whole number. It is an order on labels, not
// a semantic version comparison.
func compareVersions(left, right string) int {
	leftNumber, leftErr := parseWholeNumber(left)
	rightNumber, rightErr := parseWholeNumber(right)
	if leftErr == nil && rightErr == nil {
		switch {
		case leftNumber < rightNumber:
			return -1
		case leftNumber > rightNumber:
			return 1
		default:
			return 0
		}
	}
	return strings.Compare(left, right)
}

func parseWholeNumber(text string) (int64, error) {
	if text == "" {
		return 0, fmt.Errorf("empty")
	}
	var value int64
	for _, character := range text {
		if character < '0' || character > '9' {
			return 0, fmt.Errorf("not a whole number")
		}
		value = value*10 + int64(character-'0')
	}
	return value, nil
}
