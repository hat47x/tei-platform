package reggov

import (
	"fmt"
	"sort"
	"strings"
)

// Lifecycle outcomes.
const (
	OutcomeApplied   = "applied"
	OutcomeUnchanged = "unchanged"
	OutcomeDenied    = "denied"
)

// Exception states, derived from the records at the packet's as-of date.
const (
	StateActive     = "active"
	StateExpired    = "expired"
	StateRevoked    = "revoked"
	StateUnapproved = "unapproved"
	StateFuture     = "future"
	StateUndecided  = "undecided"
)

// Approval states, derived from the records at the packet's as-of date.
const (
	ApprovalCurrent = "current"
	ApprovalRevoked = "revoked"
	ApprovalFuture  = "future"
	ApprovalUndated = "undated"
)

// LifecycleReport is the lifecycle mode's answer. It reports the transitions
// the reference would apply and the state the records would have; it writes
// nothing (Writes is always false).
type LifecycleReport struct {
	Mode       string             `json:"mode"`
	AsOf       string             `json:"asOf"`
	Writes     bool               `json:"writes"`
	Operations []TransitionResult `json:"operations"`
	Exceptions []ExceptionState   `json:"exceptions"`
	Approvals  []ApprovalState    `json:"approvals"`
	Counts     LifecycleCounts    `json:"counts"`
}

// TransitionResult is one requested operation and what the guards allowed.
type TransitionResult struct {
	OperationID string `json:"operationId"`
	Action      string `json:"action"`
	SubjectRef  string `json:"subjectRef"`
	Outcome     string `json:"outcome"`
	Code        string `json:"code"`
	Message     string `json:"message,omitempty"`
	Wrote       bool   `json:"wrote"`
}

// ExceptionState is one exception record's derived state at the as-of date.
type ExceptionState struct {
	ID           string `json:"id"`
	ClauseID     string `json:"clauseId,omitempty"`
	ScopeRef     string `json:"scopeRef,omitempty"`
	ValidFrom    string `json:"validFrom,omitempty"`
	ValidTo      string `json:"validTo,omitempty"`
	ApprovedOn   string `json:"approvedOn,omitempty"`
	ApprovedBy   string `json:"approvedBy,omitempty"`
	ApproverRole string `json:"approverRole,omitempty"`
	RequestedBy  string `json:"requestedBy,omitempty"`
	RevokedOn    string `json:"revokedOn,omitempty"`
	State        string `json:"state"`
	Reason       string `json:"reason,omitempty"`
}

// ApprovalState is one approval record's derived state at the as-of date.
type ApprovalState struct {
	ID           string `json:"id"`
	SubjectRef   string `json:"subjectRef,omitempty"`
	Approver     string `json:"approver,omitempty"`
	ApproverRole string `json:"approverRole,omitempty"`
	ApprovedOn   string `json:"approvedOn,omitempty"`
	RevokedOn    string `json:"revokedOn,omitempty"`
	State        string `json:"state"`
}

// LifecycleCounts counts transition outcomes.
type LifecycleCounts struct {
	Applied   int `json:"applied"`
	Unchanged int `json:"unchanged"`
	Denied    int `json:"denied"`
	Active    int `json:"activeExceptions"`
	Expired   int `json:"expiredExceptions"`
	Revoked   int `json:"revokedExceptions"`
}

// Lifecycle decides the approval and exception transitions the packet
// requests. Guards are stated beside the transition: a grant needs an
// approver whose role the control states, a requester who is a different
// person, and a stated end; a revocation cannot precede its approval; a
// replay with the same payload is unchanged, and the same operation id with a
// different payload is refused.
func Lifecycle(packet Packet) (LifecycleReport, error) {
	report := LifecycleReport{Mode: "lifecycle", AsOf: packet.AsOf, Writes: false}
	exceptions := map[string]Exception{}
	order := map[string][]string{}
	for _, exception := range packet.Exceptions {
		exceptions[exception.ID] = exception
		order["exception"] = append(order["exception"], exception.ID)
	}
	approvals := map[string]Approval{}
	for _, approval := range packet.Approvals {
		approvals[approval.ID] = approval
		order["approval"] = append(order["approval"], approval.ID)
	}
	operationDigests := map[string]string{}

	for _, transition := range packet.Transitions {
		result := TransitionResult{
			OperationID: transition.OperationID,
			Action:      transition.Action,
			SubjectRef:  transition.SubjectRef,
		}
		digest := transitionDigest(transition)
		if prior, seen := operationDigests[transition.OperationID]; seen {
			if prior == digest {
				result.Outcome = OutcomeUnchanged
				result.Code = "REPLAY_IDENTICAL"
				result.Message = "the same operation is replayed with the same payload; no record changes again"
			} else {
				result.Outcome = OutcomeDenied
				result.Code = "REPLAY_CONFLICT"
				result.Message = "the operation id was already used with a different payload; the operation is not applied again"
			}
			report.Operations = append(report.Operations, result)
			if result.Outcome == OutcomeUnchanged {
				report.Counts.Unchanged++
			} else {
				report.Counts.Denied++
			}
			continue
		}
		operationDigests[transition.OperationID] = digest

		switch transition.Action {
		case "grant":
			if _, exists := exceptions[transition.SubjectRef]; exists {
				result.Outcome = OutcomeDenied
				result.Code = "SUBJECT_ALREADY_EXISTS"
				result.Message = fmt.Sprintf("exception %s already exists; a new grant needs a new identity", transition.SubjectRef)
				break
			}
			if transition.At == "" || !LooksLikeDate(transition.At) {
				result.Outcome = OutcomeDenied
				result.Code = "AT_MISSING"
				result.Message = "the transition states no date it is decided at"
				break
			}
			if code, message := lifecycleGrantGuard(packet, transition); code != "" {
				result.Outcome = OutcomeDenied
				result.Code = code
				result.Message = message
				break
			}
			exception := Exception{
				ID:           transition.SubjectRef,
				ClauseID:     transition.ClauseID,
				ScopeRef:     transition.ScopeRef,
				ValidFrom:    transition.ValidFrom,
				ValidTo:      transition.ValidTo,
				ApprovedOn:   transition.At,
				RequestedBy:  transition.RequestedBy,
				ApprovedBy:   transition.Approver,
				ApproverRole: transition.ApproverRole,
			}
			exceptions[exception.ID] = exception
			order["exception"] = append(order["exception"], exception.ID)
			approvalID := "approval:" + exception.ID
			approvals[approvalID] = Approval{
				ID:           approvalID,
				SubjectRef:   exception.ID,
				Approver:     transition.Approver,
				ApproverRole: transition.ApproverRole,
				ApprovedOn:   transition.At,
			}
			order["approval"] = append(order["approval"], approvalID)
			result.Outcome = OutcomeApplied
			result.Code = "EXCEPTION_GRANTED"
			result.Message = fmt.Sprintf("exception %s is granted with approval %s; the exception and the approval are created together", exception.ID, approvalID)
			result.Wrote = true
		case "revoke":
			exception, exists := exceptions[transition.SubjectRef]
			if !exists {
				result.Outcome = OutcomeDenied
				result.Code = "SUBJECT_UNKNOWN"
				result.Message = fmt.Sprintf("exception %s does not exist", transition.SubjectRef)
				break
			}
			if transition.At == "" || !LooksLikeDate(transition.At) {
				result.Outcome = OutcomeDenied
				result.Code = "AT_MISSING"
				result.Message = "the transition states no date it is decided at"
				break
			}
			if exception.RevokedOn != "" {
				if exception.RevokedOn == transition.At {
					result.Outcome = OutcomeUnchanged
					result.Code = "ALREADY_REVOKED"
					result.Message = fmt.Sprintf("exception %s is already revoked on %s", exception.ID, exception.RevokedOn)
				} else {
					result.Outcome = OutcomeDenied
					result.Code = "ALREADY_REVOKED_ON"
					result.Message = fmt.Sprintf("exception %s is already revoked on %s; a revocation is not replaced", exception.ID, exception.RevokedOn)
				}
				break
			}
			if exception.ApprovedOn != "" && transition.At < exception.ApprovedOn {
				result.Outcome = OutcomeDenied
				result.Code = "REVOCATION_BEFORE_APPROVAL"
				result.Message = fmt.Sprintf("the revocation date %s precedes the approval %s", transition.At, exception.ApprovedOn)
				break
			}
			if code, message := lifecycleApproverGuard(packet, exception.ClauseID, transition.ApproverRole, transition.Approver, transition.RequestedBy); code != "" {
				result.Outcome = OutcomeDenied
				result.Code = code
				result.Message = message
				break
			}
			exception.RevokedOn = transition.At
			exceptions[exception.ID] = exception
			for approvalID, approval := range approvals {
				if approval.SubjectRef != exception.ID {
					continue
				}
				approval.RevokedOn = transition.At
				approvals[approvalID] = approval
			}
			result.Outcome = OutcomeApplied
			result.Code = "EXCEPTION_REVOKED"
			result.Message = fmt.Sprintf("exception %s is revoked on %s; the approval record is revoked with it", exception.ID, transition.At)
			result.Wrote = true
		case "extend":
			result.Outcome = OutcomeDenied
			result.Code = "EXTENSION_REQUIRES_NEW_APPROVAL"
			result.Message = "an exception is extended by granting a new exception with a new approval; extending the old period would lengthen an exemption without approval"
		case "expire":
			exception, exists := exceptions[transition.SubjectRef]
			if !exists {
				result.Outcome = OutcomeDenied
				result.Code = "SUBJECT_UNKNOWN"
				result.Message = fmt.Sprintf("exception %s does not exist", transition.SubjectRef)
				break
			}
			state, reason := exceptionState(exception, packet.AsOf)
			result.Outcome = OutcomeUnchanged
			result.Code = "EXPIRY_DERIVED"
			result.Message = fmt.Sprintf("exception %s is %s: %s; expiry is derived from its record, not written", exception.ID, state, reason)
		default:
			result.Outcome = OutcomeDenied
			result.Code = "ACTION_UNKNOWN"
			result.Message = fmt.Sprintf("action %q is not grant, revoke, extend or expire", transition.Action)
		}
		report.Operations = append(report.Operations, result)
		switch result.Outcome {
		case OutcomeApplied:
			report.Counts.Applied++
		case OutcomeUnchanged:
			report.Counts.Unchanged++
		case OutcomeDenied:
			report.Counts.Denied++
		}
	}

	exceptionIDs := map[string]bool{}
	for _, id := range order["exception"] {
		if exceptionIDs[id] {
			continue
		}
		exceptionIDs[id] = true
		exception := exceptions[id]
		state, reason := exceptionState(exception, packet.AsOf)
		report.Exceptions = append(report.Exceptions, ExceptionState{
			ID: exception.ID, ClauseID: exception.ClauseID, ScopeRef: exception.ScopeRef,
			ValidFrom: exception.ValidFrom, ValidTo: exception.ValidTo,
			ApprovedOn: exception.ApprovedOn, ApprovedBy: exception.ApprovedBy,
			ApproverRole: exception.ApproverRole, RequestedBy: exception.RequestedBy,
			RevokedOn: exception.RevokedOn, State: state, Reason: reason,
		})
		switch state {
		case StateActive:
			report.Counts.Active++
		case StateExpired:
			report.Counts.Expired++
		case StateRevoked:
			report.Counts.Revoked++
		}
	}
	approvalIDs := map[string]bool{}
	for _, id := range order["approval"] {
		if approvalIDs[id] {
			continue
		}
		approvalIDs[id] = true
		approval := approvals[id]
		state := approvalState(approval, packet.AsOf)
		report.Approvals = append(report.Approvals, ApprovalState{
			ID: approval.ID, SubjectRef: approval.SubjectRef, Approver: approval.Approver,
			ApproverRole: approval.ApproverRole, ApprovedOn: approval.ApprovedOn,
			RevokedOn: approval.RevokedOn, State: state,
		})
	}
	sort.SliceStable(report.Exceptions, func(i, j int) bool { return report.Exceptions[i].ID < report.Exceptions[j].ID })
	sort.SliceStable(report.Approvals, func(i, j int) bool { return report.Approvals[i].ID < report.Approvals[j].ID })
	return report, nil
}

func transitionDigest(transition Transition) string {
	return strings.Join([]string{
		transition.Action, transition.SubjectRef, transition.ClauseID, transition.ScopeRef,
		transition.Approver, transition.ApproverRole, transition.RequestedBy, transition.At,
		transition.ValidFrom, transition.ValidTo,
	}, "|")
}

// lifecycleGrantGuard checks the guards a grant needs before the exception and
// the approval are created. It returns a code and message, or empty when the
// grant may proceed.
func lifecycleGrantGuard(packet Packet, transition Transition) (string, string) {
	if !LooksLikeDate(transition.ValidFrom) {
		return "EXCEPTION_START_UNSTATED", "a granted exception states no start date"
	}
	if !LooksLikeDate(transition.ValidTo) {
		return "EXCEPTION_UNBOUNDED", "a granted exception must state its end; an unstated end is not read as open-ended"
	}
	if transition.ValidFrom > transition.ValidTo {
		return "EXCEPTION_PERIOD_INVALID", fmt.Sprintf("the exception starts on %s, after its end %s", transition.ValidFrom, transition.ValidTo)
	}
	if transition.At > transition.ValidTo {
		return "APPROVAL_AFTER_PERIOD_END", fmt.Sprintf("the approval date %s is after the exception end %s", transition.At, transition.ValidTo)
	}
	return lifecycleApproverGuard(packet, transition.ClauseID, transition.ApproverRole, transition.Approver, transition.RequestedBy)
}

// lifecycleApproverGuard checks that the approver is a different person with
// the role the control states, and that the clause's control is declared.
func lifecycleApproverGuard(packet Packet, clauseID, approverRole, approver, requestedBy string) (string, string) {
	if clauseID == "" {
		return "EXCEPTION_CLAUSE_UNSTATED", "the transition names no clause"
	}
	clause, ok := lookupClause(packet.Clauses, clauseID)
	if !ok {
		return "CLAUSE_UNKNOWN", fmt.Sprintf("clause %s is not in the packet", clauseID)
	}
	if approver == "" {
		return "APPROVER_UNSTATED", "the transition states no approver"
	}
	if requestedBy == "" {
		return "REQUESTER_UNSTATED", "the transition states no requester; segregation of duties cannot be checked"
	}
	if approver == requestedBy {
		return "SOD_VIOLATION", fmt.Sprintf("the operation was requested and approved by the same person %s", approver)
	}
	if approverRole == "" {
		return "APPROVER_ROLE_UNSTATED", "the transition states no approver role; authority cannot be checked"
	}
	_, control := controlFor(packet, clause)
	switch {
	case control.ID == "":
		return "APPROVAL_ROLE_UNKNOWN", fmt.Sprintf("no control is declared for clause %s; the approver role cannot be checked", clauseID)
	case control.ApprovalRole == "":
		return "APPROVAL_ROLE_UNKNOWN", fmt.Sprintf("control %s states no approval role", control.ID)
	case control.ApprovalRole != approverRole:
		return "APPROVER_ROLE_MISMATCH", fmt.Sprintf("approver role %s does not match the control %s role %s", approverRole, control.ID, control.ApprovalRole)
	}
	return "", ""
}

// exceptionState derives one exception's state at the as-of date. The state is
// derived from the record; it is not a stored status field.
func exceptionState(exception Exception, asOf string) (string, string) {
	switch {
	case exception.RevokedOn != "":
		return StateRevoked, fmt.Sprintf("revoked on %s", exception.RevokedOn)
	case exception.ApprovedOn == "":
		return StateUnapproved, "no approval date is recorded"
	case exception.ValidFrom == "" || exception.ValidTo == "":
		return StateUndecided, "the exception period is not fully stated"
	case asOf < exception.ValidFrom:
		return StateFuture, fmt.Sprintf("starts on %s, after the as-of date %s", exception.ValidFrom, asOf)
	case asOf > exception.ValidTo:
		return StateExpired, fmt.Sprintf("ended on %s, before the as-of date %s", exception.ValidTo, asOf)
	default:
		return StateActive, fmt.Sprintf("covers %s (%s..%s)", asOf, exception.ValidFrom, exception.ValidTo)
	}
}

func approvalState(approval Approval, asOf string) string {
	switch {
	case approval.RevokedOn != "" && approval.RevokedOn <= asOf:
		return ApprovalRevoked
	case approval.ApprovedOn == "":
		return ApprovalUndated
	case approval.ApprovedOn > asOf:
		return ApprovalFuture
	default:
		return ApprovalCurrent
	}
}
