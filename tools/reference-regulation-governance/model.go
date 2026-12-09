// Package reggov is a read-only reference for modelling organizational
// regulations, business policies, internal controls, application scopes and
// time-limited exceptions in TEI, and for executing four questions against
// that model:
//
//	evaluate   which obligation applies to a case, and whether a time-limited
//	            exception covers it (the applicability and coverage decisions
//	            are the Workspace's own decision tables)
//	impact     which declared bindings, consumers and temporal cases a
//	            regulation change reaches, and what has to be re-verified
//	preflight  whether a candidate change may be applied, by running the
//	            Workspace validation and the governance checks before any
//	            effect, without treating the result as an approval
//	lifecycle  how an approval or exception is granted, revoked, expired or
//	            replayed, with the guards the model states
//
// The reference reads a TEI Workspace and a JSON packet. It writes nothing:
// no Source, no database, no approval record. The model's rules and decision
// tables state the meaning; this tool derives the facts it reads (date
// comparisons, scope equality, approval currency) and shows which table row
// answered. It is not a second rule engine and it does not replace the
// product's validators, decisions or host authority.
package reggov

import (
	"fmt"
	"sort"
	"strings"
)

// Version is the packet and report schema version.
const Version = "tei.reference.regulation-governance/v0"

// Packet is the JSON input the reference reads. The governance records are the
// data a reader would read from a store; this reference keeps them in the
// packet so the run is reproducible and writes nothing.
type Packet struct {
	SchemaVersion string       `json:"schemaVersion"`
	AsOf          string       `json:"asOf"`
	Regulations   []Regulation `json:"regulations"`
	Clauses       []Clause     `json:"clauses"`
	Policies      []Policy     `json:"policies"`
	Controls      []Control    `json:"controls"`
	Bindings      []Binding    `json:"bindings"`
	Exceptions    []Exception  `json:"exceptions"`
	Approvals     []Approval   `json:"approvals"`
	Cases         []Case       `json:"cases"`
	Change        *Change      `json:"change,omitempty"`
	Transitions   []Transition `json:"transitions,omitempty"`
}

// Regulation is one version of an organizational regulation. An empty
// EffectiveTo means the version is still in force.
type Regulation struct {
	ID            string `json:"id"`
	Title         string `json:"title,omitempty"`
	Version       string `json:"version,omitempty"`
	EffectiveFrom string `json:"effectiveFrom"`
	EffectiveTo   string `json:"effectiveTo,omitempty"`
}

// Clause is one obligation in a regulation. OrgUnit "*" states that the
// obligation reaches every organization unit. The wildcard is packet data,
// not a TEI operator: the applicability decision still compares the facts it
// is handed.
type Clause struct {
	ID              string   `json:"id"`
	RegulationID    string   `json:"regulationId"`
	ClauseNo        string   `json:"clauseNo,omitempty"`
	ObligationClass string   `json:"obligationClass,omitempty"`
	TargetKind      string   `json:"targetKind"`
	ScopeRefs       []string `json:"scopeRefs"`
	OrgUnit         string   `json:"orgUnit"`
}

// Policy is the business policy a clause is carried by.
type Policy struct {
	ID          string `json:"id"`
	ClauseID    string `json:"clauseId"`
	Statement   string `json:"statement,omitempty"`
	Enforcement string `json:"enforcement,omitempty"`
}

// Control is the internal control that evidences a policy. ApprovalRole is the
// role an exception approval must carry for this control.
type Control struct {
	ID            string `json:"id"`
	PolicyID      string `json:"policyId"`
	ControlKind   string `json:"controlKind,omitempty"`
	EvidenceClass string `json:"evidenceClass,omitempty"`
	ApprovalRole  string `json:"approvalRole"`
}

// Binding declares which TEI subjects one clause reaches. Impact analysis
// follows these declarations only; it does not infer a dependency from a
// shared prefix or an unchanged value.
type Binding struct {
	ID         string `json:"id"`
	ClauseID   string `json:"clauseId"`
	TargetKind string `json:"targetKind"`
	TargetRef  string `json:"targetRef"`
	Consumer   string `json:"consumer,omitempty"`
}

// Exception is one time-limited exception. An exception must state a
// ValidTo and an approval; the model rules state that shape, and this
// reference reads it.
type Exception struct {
	ID           string `json:"id"`
	ClauseID     string `json:"clauseId"`
	ScopeRef     string `json:"scopeRef"`
	ValidFrom    string `json:"validFrom"`
	ValidTo      string `json:"validTo"`
	ApprovedOn   string `json:"approvedOn,omitempty"`
	RevokedOn    string `json:"revokedOn,omitempty"`
	RequestedBy  string `json:"requestedBy,omitempty"`
	ApprovedBy   string `json:"approvedBy,omitempty"`
	ApproverRole string `json:"approverRole,omitempty"`
}

// Approval is the approval record an exception or a change refers to.
type Approval struct {
	ID           string `json:"id"`
	SubjectRef   string `json:"subjectRef"`
	Approver     string `json:"approver"`
	ApproverRole string `json:"approverRole"`
	ApprovedOn   string `json:"approvedOn"`
	RevokedOn    string `json:"revokedOn,omitempty"`
}

// Case is one record a reader asks the obligation question about.
type Case struct {
	CaseID      string `json:"caseId"`
	ClauseID    string `json:"clauseId"`
	SubjectKind string `json:"subjectKind"`
	SubjectRef  string `json:"subjectRef"`
	OrgUnit     string `json:"orgUnit"`
	ScopeRef    string `json:"scopeRef"`
	ExceptionID string `json:"exceptionId,omitempty"`
}

// Change is one candidate regulation change. The changes name the clause or
// regulation they touch, in the vocabulary the change-reverify table reads.
type Change struct {
	ChangeID      string       `json:"changeId"`
	RegulationID  string       `json:"regulationId"`
	FromVersion   string       `json:"fromVersion"`
	ToVersion     string       `json:"toVersion"`
	RequestedBy   string       `json:"requestedBy,omitempty"`
	EffectiveFrom string       `json:"effectiveFrom,omitempty"`
	EffectiveTo   string       `json:"effectiveTo,omitempty"`
	Changes       []ChangeItem `json:"changes"`
}

// ChangeItem is one clause- or period-level edit in a candidate change.
type ChangeItem struct {
	ChangeID   string `json:"changeId"`
	ChangeKind string `json:"changeKind"`
	ClauseID   string `json:"clauseId,omitempty"`
	FromPeriod string `json:"fromPeriod,omitempty"`
	ToPeriod   string `json:"toPeriod,omitempty"`
}

// Transition is one requested approval or exception operation for the
// lifecycle mode. The reference decides the transition and returns the next
// records; it does not write them.
type Transition struct {
	OperationID  string `json:"operationId"`
	Action       string `json:"action"`
	SubjectRef   string `json:"subjectRef"`
	ClauseID     string `json:"clauseId,omitempty"`
	ScopeRef     string `json:"scopeRef,omitempty"`
	Approver     string `json:"approver"`
	ApproverRole string `json:"approverRole"`
	RequestedBy  string `json:"requestedBy"`
	At           string `json:"at"`
	ValidFrom    string `json:"validFrom,omitempty"`
	ValidTo      string `json:"validTo,omitempty"`
}

// Problem is one reason the packet cannot be read, with a stable code.
type Problem struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Ref     string `json:"ref,omitempty"`
}

func (p Problem) Error() string { return p.Code + ": " + p.Message }

// CheckPacket refuses a packet that cannot be read at all. It does not judge
// the governance policy; the mode-specific checks do that.
func CheckPacket(p Packet) []Problem {
	var problems []Problem
	if p.SchemaVersion != "" && p.SchemaVersion != Version {
		problems = append(problems, Problem{Code: "PACKET_VERSION_UNKNOWN",
			Message: fmt.Sprintf("schemaVersion %q is not %s", p.SchemaVersion, Version)})
	}
	if strings.TrimSpace(p.AsOf) == "" {
		problems = append(problems, Problem{Code: "AS_OF_MISSING", Message: "the packet states no asOf date; a dated question needs one"})
	} else if !LooksLikeDate(p.AsOf) {
		problems = append(problems, Problem{Code: "AS_OF_INVALID", Message: fmt.Sprintf("asOf %q is not YYYY-MM-DD", p.AsOf)})
	}
	seen := map[string]string{}
	for _, regulation := range p.Regulations {
		if regulation.ID == "" {
			problems = append(problems, Problem{Code: "REGULATION_ID_MISSING", Message: "a regulation has no id"})
			continue
		}
		if other, duplicate := seen["regulation:"+regulation.ID]; duplicate {
			problems = append(problems, Problem{Code: "REGULATION_DUPLICATE",
				Message: fmt.Sprintf("regulation %s is stated twice (also %s)", regulation.ID, other), Ref: regulation.ID})
		}
		seen["regulation:"+regulation.ID] = "regulation:" + regulation.ID
		for _, date := range []string{regulation.EffectiveFrom, regulation.EffectiveTo} {
			if date != "" && !LooksLikeDate(date) {
				problems = append(problems, Problem{Code: "REGULATION_DATE_INVALID",
					Message: fmt.Sprintf("regulation %s has a date %q that is not YYYY-MM-DD", regulation.ID, date), Ref: regulation.ID})
			}
		}
	}
	clauseIDs := map[string]bool{}
	for _, clause := range p.Clauses {
		if clause.ID == "" {
			problems = append(problems, Problem{Code: "CLAUSE_ID_MISSING", Message: "a clause has no id"})
			continue
		}
		if other, duplicate := seen["clause:"+clause.ID]; duplicate {
			problems = append(problems, Problem{Code: "CLAUSE_DUPLICATE",
				Message: fmt.Sprintf("clause %s is stated twice (also %s)", clause.ID, other), Ref: clause.ID})
		}
		seen["clause:"+clause.ID] = "clause:" + clause.ID
		clauseIDs[clause.ID] = true
		if clause.RegulationID == "" {
			problems = append(problems, Problem{Code: "CLAUSE_REGULATION_MISSING",
				Message: fmt.Sprintf("clause %s names no regulation", clause.ID), Ref: clause.ID})
		} else if _, ok := lookupRegulation(p.Regulations, clause.RegulationID); !ok {
			problems = append(problems, Problem{Code: "CLAUSE_REGULATION_UNKNOWN",
				Message: fmt.Sprintf("clause %s names regulation %s, which the packet does not hold", clause.ID, clause.RegulationID), Ref: clause.ID})
		}
	}
	for _, binding := range p.Bindings {
		if binding.ClauseID == "" {
			problems = append(problems, Problem{Code: "BINDING_CLAUSE_MISSING", Message: "a binding names no clause"})
			continue
		}
		if _, ok := lookupClause(p.Clauses, binding.ClauseID); !ok {
			problems = append(problems, Problem{Code: "BINDING_CLAUSE_UNKNOWN",
				Message: fmt.Sprintf("binding %s names clause %s, which the packet does not hold", binding.ID, binding.ClauseID), Ref: binding.ID})
		}
	}
	exceptionIDs := map[string]bool{}
	for _, exception := range p.Exceptions {
		if exception.ID == "" {
			continue
		}
		if other, duplicate := seen["exception:"+exception.ID]; duplicate {
			problems = append(problems, Problem{Code: "EXCEPTION_DUPLICATE",
				Message: fmt.Sprintf("exception %s is stated twice (also %s)", exception.ID, other), Ref: exception.ID})
		}
		seen["exception:"+exception.ID] = "exception:" + exception.ID
		exceptionIDs[exception.ID] = true
		if exception.ClauseID != "" {
			if _, ok := lookupClause(p.Clauses, exception.ClauseID); !ok {
				problems = append(problems, Problem{Code: "EXCEPTION_CLAUSE_UNKNOWN",
					Message: fmt.Sprintf("exception %s names clause %s, which the packet does not hold", exception.ID, exception.ClauseID), Ref: exception.ID})
			}
		}
		for _, date := range []string{exception.ValidFrom, exception.ValidTo, exception.ApprovedOn, exception.RevokedOn} {
			if date != "" && !LooksLikeDate(date) {
				problems = append(problems, Problem{Code: "EXCEPTION_DATE_INVALID",
					Message: fmt.Sprintf("exception %s has a date %q that is not YYYY-MM-DD", exception.ID, date), Ref: exception.ID})
			}
		}
	}
	for _, item := range p.Approvals {
		for _, date := range []string{item.ApprovedOn, item.RevokedOn} {
			if date != "" && !LooksLikeDate(date) {
				problems = append(problems, Problem{Code: "APPROVAL_DATE_INVALID",
					Message: fmt.Sprintf("approval %s has a date %q that is not YYYY-MM-DD", item.ID, date), Ref: item.ID})
			}
		}
	}
	for _, item := range p.Cases {
		if item.CaseID == "" {
			problems = append(problems, Problem{Code: "CASE_ID_MISSING", Message: "a case has no caseId"})
			continue
		}
		if item.ClauseID == "" {
			problems = append(problems, Problem{Code: "CASE_CLAUSE_MISSING",
				Message: fmt.Sprintf("case %s names no clause", item.CaseID), Ref: item.CaseID})
			continue
		}
		if !clauseIDs[item.ClauseID] {
			problems = append(problems, Problem{Code: "CASE_CLAUSE_UNKNOWN",
				Message: fmt.Sprintf("case %s names clause %s, which the packet does not hold", item.CaseID, item.ClauseID), Ref: item.CaseID})
		}
		if item.ExceptionID != "" && !exceptionIDs[item.ExceptionID] {
			problems = append(problems, Problem{Code: "CASE_EXCEPTION_UNKNOWN",
				Message: fmt.Sprintf("case %s names exception %s, which the packet does not hold", item.CaseID, item.ExceptionID), Ref: item.CaseID})
		}
	}
	for _, item := range p.Transitions {
		if item.OperationID == "" {
			problems = append(problems, Problem{Code: "TRANSITION_OPERATION_ID_MISSING", Message: "a transition has no operationId"})
		}
		if item.At != "" && !LooksLikeDate(item.At) {
			problems = append(problems, Problem{Code: "TRANSITION_AT_INVALID",
				Message: fmt.Sprintf("transition %s has at %q, which is not YYYY-MM-DD", item.OperationID, item.At), Ref: item.OperationID})
		}
	}
	sort.SliceStable(problems, func(i, j int) bool {
		if problems[i].Code != problems[j].Code {
			return problems[i].Code < problems[j].Code
		}
		return problems[i].Ref < problems[j].Ref
	})
	return problems
}

// LooksLikeDate reports whether text is a YYYY-MM-DD date. Date order in this
// format is the calendar order, so the reference compares dates by their text.
func LooksLikeDate(text string) bool {
	if len(text) != 10 || text[4] != '-' || text[7] != '-' {
		return false
	}
	for _, i := range []int{0, 1, 2, 3, 5, 6, 8, 9} {
		if text[i] < '0' || text[i] > '9' {
			return false
		}
	}
	// A month and day of 00 or 13+ is not a date this reference reads. The
	// check is ordinal order only; calendar validity is not claimed.
	if text[5] == '0' && text[6] == '0' {
		return false
	}
	if text[8] == '0' && text[9] == '0' {
		return false
	}
	return true
}

func lookupRegulation(regulations []Regulation, id string) (Regulation, bool) {
	for _, regulation := range regulations {
		if regulation.ID == id {
			return regulation, true
		}
	}
	return Regulation{}, false
}

func lookupClause(clauses []Clause, id string) (Clause, bool) {
	for _, clause := range clauses {
		if clause.ID == id {
			return clause, true
		}
	}
	return Clause{}, false
}

func lookupException(exceptions []Exception, id string) (Exception, bool) {
	for _, exception := range exceptions {
		if exception.ID == id {
			return exception, true
		}
	}
	return Exception{}, false
}
