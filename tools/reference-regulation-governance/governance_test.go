package reggov

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"tei/internal/workspace"
)

const (
	exampleWorkspace = "../../examples/regulation-governance"
	samplePacket     = "testdata/packet.json"
	sampleLifecycle  = "testdata/lifecycle.json"
)

func loadSamplePacket(t *testing.T) Packet {
	t.Helper()
	packet, err := readTestPacket(samplePacket)
	if err != nil {
		t.Fatal(err)
	}
	return packet
}

func readTestPacket(path string) (Packet, error) {
	encoded, err := os.ReadFile(path)
	if err != nil {
		return Packet{}, err
	}
	var packet Packet
	if err := json.Unmarshal(encoded, &packet); err != nil {
		return Packet{}, err
	}
	return packet, nil
}

// decisionRecordFromAny builds a decision record for the tests from a plain
// map, so the expectations read as the values a record holds.
func decisionRecordFromAny(values map[string]interface{}) map[string]workspace.DecisionInputValue {
	record := map[string]workspace.DecisionInputValue{}
	for name, value := range values {
		switch typed := value.(type) {
		case bool:
			record[name] = TruthValue(typed)
		case string:
			record[name] = TextValue(typed)
		}
	}
	return record
}

func loadModel(t *testing.T) *Model {
	t.Helper()
	model, err := LoadModel(exampleWorkspace)
	if err != nil {
		t.Fatalf("the example Workspace did not load: %v", err)
	}
	return model
}

// The example Workspace is a real TEI model: the product loads it, states the
// three decision tables the reference executes, and states every governance
// rule the reference expects.
func TestExampleWorkspaceStatesTheModelTheReferenceExecutes(t *testing.T) {
	model := loadModel(t)
	if missing := model.MissingRules(); len(missing) > 0 {
		t.Fatalf("the example Workspace does not state governance rules: %v", missing)
	}
	for _, operator := range RequiredTables {
		answer, _, err := model.Decide(operator, map[string]workspace.DecisionInputValue{})
		if err != nil {
			t.Fatalf("decision table %s is not executable: %v", operator, err)
		}
		if answer.Outcome != string(workspace.DecisionUndecided) {
			t.Fatalf("decision table %s answered %q to an empty record; want undecided", operator, answer.Outcome)
		}
	}
	source, err := ValidateSources(exampleWorkspace)
	if err != nil {
		t.Fatal(err)
	}
	if !source.OK {
		t.Fatalf("the product validator refused the example Workspace: %v", source.Errors)
	}
	if source.Incomplete {
		t.Fatal("the product validator could not cover every source of the example Workspace")
	}
	// Two decision tables read truths only and write every combination, so the
	// validator proves them. The third reads a text, whose domain it cannot
	// prove. It states that as an advisory; a workspace that made this a denial
	// would be claiming a proof it does not have.
	if len(source.Warnings) != 1 || !strings.Contains(source.Warnings[0], "change-reverify.tei.md") {
		t.Fatalf("the validator stated %d advisories; want one, for the table over a text: %v", len(source.Warnings), source.Warnings)
	}
	for _, warning := range source.Warnings {
		if warning == "" {
			t.Fatal("empty advisory")
		}
	}
}

// The decision tables are the model's meaning. These assertions are drawn from
// the tables as authored, not from the reference's fact derivation: an expiry
// is not a coverage, a not-applies is not a control requirement, and a change
// kind the table does not name has no answer.
func TestTheExampleDecisionTablesAnswerAsAuthorized(t *testing.T) {
	model := loadModel(t)
	cases := []struct {
		table   string
		record  map[string]interface{}
		outcome string
		row     int
		answer  string
	}{
		{"governance.regulation_applies", map[string]interface{}{
			"subject_kind_matches": true, "org_unit_matches": true, "regulation_in_period": true,
		}, "matched", 1, "applies"},
		{"governance.regulation_applies", map[string]interface{}{
			"subject_kind_matches": true, "org_unit_matches": false, "regulation_in_period": true,
		}, "matched", 3, "not-applies"},
		{"governance.exception_coverage", map[string]interface{}{
			"exception_granted": true, "exception_in_period": true, "exception_scope_matches": true,
		}, "matched", 1, "exception-covers"},
		{"governance.exception_coverage", map[string]interface{}{
			"exception_granted": true, "exception_in_period": false, "exception_scope_matches": true,
		}, "matched", 3, "control-required"},
		{"governance.exception_coverage", map[string]interface{}{
			"exception_granted": false, "exception_in_period": true, "exception_scope_matches": true,
		}, "matched", 5, "control-required"},
		{"governance.change_reverify", map[string]interface{}{
			"change_kind": "effective-period",
		}, "matched", 3, "reverify-temporal-cases"},
		{"governance.change_reverify", map[string]interface{}{
			"change_kind": "kind-the-model-does-not-state",
		}, "no-match", 0, ""},
	}
	for _, testCase := range cases {
		decision, _, err := model.Decide(testCase.table, decisionRecordFromAny(testCase.record))
		if err != nil {
			t.Fatalf("%s: %v", testCase.table, err)
		}
		if decision.Outcome != testCase.outcome {
			t.Errorf("%s(%v): outcome %s; want %s", testCase.table, testCase.record, decision.Outcome, testCase.outcome)
		}
		if testCase.outcome == "matched" && (decision.Row != testCase.row || decision.Answer != testCase.answer) {
			t.Errorf("%s(%v): row %d answer %q; want row %d answer %q",
				testCase.table, testCase.record, decision.Row, decision.Answer, testCase.row, testCase.answer)
		}
	}
}

// The evaluate answer is compared with expectations written from the packet and
// the model's tables, not copied from the run.
func TestEvaluateAnswersTheObligationAndTheTimeLimitedException(t *testing.T) {
	model := loadModel(t)
	packet := loadSamplePacket(t)
	report, err := Evaluate(model, packet)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"CASE-001": StatusControlRequired,    // exception EXC-2026-014 ended on 2026-06-30
		"CASE-002": StatusCoveredByException, // exception EXC-2026-030 covers 2026-12-09
		"CASE-003": StatusControlRequired,    // requested and approved by the same person
		"CASE-004": StatusControlRequired,    // no exception named
		"CASE-005": StatusControlRequired,    // every org unit; no exception
		"CASE-006": StatusNotApplicable,      // clause reaches warehouse, not logistics
		"CASE-007": StatusNotApplicable,      // clause does not name sales.order.cancel
		"CASE-008": StatusControlRequired,    // exception scope is warehouse.pick
		"CASE-009": StatusUndecided,          // exception states no end
		"CASE-010": StatusControlRequired,    // approver role sales-clerk is not sales-manager
		"CASE-011": StatusControlRequired,    // exception revoked on 2026-11-01
		"CASE-012": StatusNotApplicable,      // regulation REG-OLD-01 ended on 2025-12-31
	}
	if len(report.Cases) != len(want) {
		t.Fatalf("evaluated %d cases; want %d", len(report.Cases), len(want))
	}
	for _, result := range report.Cases {
		expected, known := want[result.CaseID]
		if !known {
			t.Fatalf("unexpected case %s", result.CaseID)
		}
		if result.Status != expected {
			t.Errorf("%s: status %s; want %s (reasons: %v)", result.CaseID, result.Status, expected, result.Reasons)
		}
	}
	if report.Counts != (StatusCounts{CoveredByException: 1, ControlRequired: 7, NotApplicable: 3, Undecided: 1}) {
		t.Errorf("counts %+v; want covered 1, control 7, not-applicable 3, undecided 1", report.Counts)
	}
	// The row the model's table answered is kept: an expiry is still reported
	// as the control-required row, not folded into an exemption.
	byID := map[string]CaseResult{}
	for _, result := range report.Cases {
		byID[result.CaseID] = result
	}
	if got := byID["CASE-001"].Coverage; got == nil || got.Row != 3 || got.Answer != "control-required" {
		t.Errorf("CASE-001 coverage decision %+v; want row 3 control-required", got)
	}
	if got := byID["CASE-002"].Coverage; got == nil || got.Row != 1 || got.Answer != "exception-covers" {
		t.Errorf("CASE-002 coverage decision %+v; want row 1 exception-covers", got)
	}
	if got := byID["CASE-009"].Coverage; got != nil {
		t.Errorf("CASE-009 asked the coverage table with an unstated exception end: %+v", got)
	}
}

// Impact follows the bindings the packet declares. An unresolved target or
// consumer is unknown; an unchanged value is not a reason to call a binding
// unaffected.
func TestImpactFollowsDeclaredBindingsAndKeepsUnknowns(t *testing.T) {
	model := loadModel(t)
	packet := loadSamplePacket(t)
	if packet.Change == nil {
		t.Fatal("the sample packet states no change")
	}
	report, err := Impact(model, packet, *packet.Change)
	if err != nil {
		t.Fatal(err)
	}
	if report.Counts.Changes != 2 || report.Counts.AffectedBindings != 3 {
		t.Errorf("counts %+v; want 2 changes and 3 affected bindings", report.Counts)
	}
	if report.Counts.UnresolvedTargets != 1 {
		t.Errorf("unresolved targets %d; want 1 (sales.order_entry is not declared)", report.Counts.UnresolvedTargets)
	}
	if report.Counts.TemporalFlips != 9 {
		t.Errorf("temporal flips %d; want 9 (the nine cases under CLAUSE-SALES-3.2 leave the period)", report.Counts.TemporalFlips)
	}
	wantActions := []string{
		"resolve-target:sales.order_entry",
		"reverify-consumers-and-examples",
		"reverify-temporal-cases",
		"review-temporal-decisions",
	}
	if len(report.Actions) != len(wantActions) {
		t.Fatalf("actions %v; want %v", report.Actions, wantActions)
	}
	for index, action := range wantActions {
		if report.Actions[index] != action {
			t.Fatalf("actions %v; want %v", report.Actions, wantActions)
		}
	}
	for _, binding := range report.Bindings {
		switch binding.BindingID {
		case "BIND-01":
			if !binding.TargetResolved || !binding.ConsumerResolved {
				t.Errorf("BIND-01 resolved target=%v consumer=%v; both are declared", binding.TargetResolved, binding.ConsumerResolved)
			}
		case "BIND-03":
			if binding.TargetResolved {
				t.Errorf("BIND-03 target resolved; sales.order_entry is not declared")
			}
		}
	}
	if len(report.TemporalFlips) > 0 {
		first := report.TemporalFlips[0]
		if first.Before != "in-period" || first.After != "out-of-period" {
			t.Errorf("first temporal flip %+v; want in-period -> out-of-period", first)
		}
	}
}

func TestPreflightDeniesUnboundedExceptionSoDViolationAndUnapprovedChange(t *testing.T) {
	model := loadModel(t)
	packet := loadSamplePacket(t)
	if packet.Change == nil {
		t.Fatal("the sample packet states no change")
	}
	report, err := Preflight(model, packet, *packet.Change)
	if err != nil {
		t.Fatal(err)
	}
	if report.Verdict != VerdictDeny {
		t.Fatalf("verdict %s; want deny", report.Verdict)
	}
	if report.IsApproval {
		t.Fatal("preflight reported itself as an approval")
	}
	wantDeny := []string{"APPROVAL_REQUIRED", "EXCEPTION_UNBOUNDED", "SOD_VIOLATION"}
	for _, code := range wantDeny {
		found := false
		for _, check := range report.Checks {
			if check.Code == code && check.Severity == SeverityDeny {
				found = true
			}
		}
		if !found {
			t.Errorf("no denial %s in %+v", code, report.Checks)
		}
	}
	// An unresolved binding is unknown, not a pass.
	for _, check := range report.Checks {
		if check.Code == "BINDING_TARGET_UNRESOLVED" && check.Severity != SeverityUnknown {
			t.Errorf("BINDING_TARGET_UNRESOLVED severity %s; want unknown", check.Severity)
		}
	}
}

// A candidate that satisfies the model and the governance checks passes the
// checks; the report still states that it is not an approval.
func TestPreflightPassesACleanCandidateWithoutBecomingAnApproval(t *testing.T) {
	model := loadModel(t)
	packet := cleanCandidatePacket(t)
	report, err := Preflight(model, packet, *packet.Change)
	if err != nil {
		t.Fatal(err)
	}
	if report.Verdict != VerdictPass {
		t.Fatalf("verdict %s; want pass (checks: %+v)", report.Verdict, report.Checks)
	}
	if report.IsApproval {
		t.Fatal("preflight reported itself as an approval")
	}
	if report.Counts.Deny != 0 || report.Counts.Unknown != 0 {
		t.Fatalf("clean candidate has deny %d unknown %d: %+v", report.Counts.Deny, report.Counts.Unknown, report.Checks)
	}
	// The validator's unproved-domain advisory is reported, not hidden, and it
	// does not become a denial.
	if report.Counts.Advisory != 1 {
		t.Fatalf("advisories %d; want the one decision-domain advisory", report.Counts.Advisory)
	}
}

func cleanCandidatePacket(t *testing.T) Packet {
	t.Helper()
	packet := loadSamplePacket(t)
	if packet.Change == nil {
		t.Fatal("the sample packet states no change")
	}
	// Keep the records that satisfy the model's record shape.
	var exceptions []Exception
	for _, exception := range packet.Exceptions {
		if exception.ID == "EXC-2026-031" || exception.ID == "EXC-2026-033" {
			continue
		}
		exceptions = append(exceptions, exception)
	}
	packet.Exceptions = exceptions
	// Keep the bindings whose target and consumer the model declares.
	packet.Bindings = []Binding{
		{ID: "BIND-01", ClauseID: "CLAUSE-SALES-3.2", TargetKind: "decision", TargetRef: "governance.exception_coverage", Consumer: "governance.exception"},
		{ID: "BIND-02", ClauseID: "CLAUSE-SALES-3.2", TargetKind: "rule", TargetRef: "governance.exception.requester_differs_from_approver", Consumer: "governance.regulation"},
	}
	packet.Approvals = append(packet.Approvals, Approval{
		ID:           "APR-CHG-2026-1209",
		SubjectRef:   packet.Change.ChangeID,
		Approver:     "suzuki",
		ApproverRole: "sales-manager",
		ApprovedOn:   "2026-11-20",
	})
	return packet
}

func TestLifecycleGuardsReplayRevocationAndExpiry(t *testing.T) {
	packet, err := readTestPacket(sampleLifecycle)
	if err != nil {
		t.Fatal(err)
	}
	report, err := Lifecycle(packet)
	if err != nil {
		t.Fatal(err)
	}
	if report.Writes {
		t.Fatal("lifecycle reported a write")
	}
	want := map[string]struct{ outcome, code string }{
		"OP-GRANT-1|0":  {OutcomeApplied, "EXCEPTION_GRANTED"},
		"OP-GRANT-1|1":  {OutcomeUnchanged, "REPLAY_IDENTICAL"},
		"OP-GRANT-2|2":  {OutcomeDenied, "SOD_VIOLATION"},
		"OP-GRANT-3|3":  {OutcomeDenied, "APPROVER_ROLE_MISMATCH"},
		"OP-GRANT-4|4":  {OutcomeDenied, "EXCEPTION_UNBOUNDED"},
		"OP-REVOKE-1|5": {OutcomeApplied, "EXCEPTION_REVOKED"},
		"OP-REVOKE-2|6": {OutcomeUnchanged, "ALREADY_REVOKED"},
		"OP-EXTEND-1|7": {OutcomeDenied, "EXTENSION_REQUIRES_NEW_APPROVAL"},
		"OP-EXPIRE-1|8": {OutcomeUnchanged, "EXPIRY_DERIVED"},
	}
	if len(report.Operations) != len(want) {
		t.Fatalf("%d operations; want %d", len(report.Operations), len(want))
	}
	for index, operation := range report.Operations {
		key := operation.OperationID + "|" + strconv.Itoa(index)
		expected, known := want[key]
		if !known {
			t.Fatalf("unexpected operation %s", key)
		}
		if operation.Outcome != expected.outcome || operation.Code != expected.code {
			t.Errorf("%s: %s/%s; want %s/%s", operation.OperationID, operation.Outcome, operation.Code, expected.outcome, expected.code)
		}
	}
	if report.Counts != (LifecycleCounts{Applied: 2, Unchanged: 3, Denied: 4, Active: 1, Expired: 1, Revoked: 1}) {
		t.Errorf("counts %+v; want applied 2 unchanged 3 denied 4 active 1 expired 1 revoked 1", report.Counts)
	}
	states := map[string]string{}
	for _, exception := range report.Exceptions {
		states[exception.ID] = exception.State
	}
	if states["EXC-2026-040"] != StateRevoked || states["EXC-2026-045"] != StateExpired || states["EXC-2026-046"] != StateActive {
		t.Fatalf("exception states %v; want revoked, expired, active", states)
	}
	approvalStates := map[string]string{}
	for _, approval := range report.Approvals {
		approvalStates[approval.ID] = approval.State
	}
	if approvalStates["approval:EXC-2026-040"] != ApprovalRevoked {
		t.Errorf("the granted exception's approval state %q; want revoked with the exception", approvalStates["approval:EXC-2026-040"])
	}
}

func TestPacketCheckRefusesBrokenInputs(t *testing.T) {
	packet := Packet{
		SchemaVersion: Version,
		AsOf:          "2026-4-1",
		Regulations:   []Regulation{{ID: "REG-1", EffectiveFrom: "2026-04-01"}, {ID: "REG-1", EffectiveFrom: "2026-04-01"}},
		Clauses:       []Clause{{ID: "CLAUSE-1", RegulationID: "REG-9", TargetKind: "operation", ScopeRefs: []string{"op"}, OrgUnit: "sales"}},
		Cases:         []Case{{CaseID: "CASE-1", ClauseID: "CLAUSE-9"}},
	}
	problems := CheckPacket(packet)
	wantCodes := map[string]bool{
		"AS_OF_INVALID":             true,
		"REGULATION_DUPLICATE":      true,
		"CLAUSE_REGULATION_UNKNOWN": true,
		"CASE_CLAUSE_UNKNOWN":       true,
	}
	for code := range wantCodes {
		found := false
		for _, problem := range problems {
			if problem.Code == code {
				found = true
			}
		}
		if !found {
			t.Errorf("no problem %s in %+v", code, problems)
		}
	}
}

func TestLoadModelRefusesAWorkspaceWithoutTheGovernanceTables(t *testing.T) {
	path := filepath.Join("..", "..", "examples", "decision-table")
	_, err := LoadModel(path)
	if err == nil {
		t.Fatal("a Workspace without the governance decision tables loaded")
	}
	if !strings.Contains(err.Error(), "REGULATION_MODEL_CONTRACT_MISSING") {
		t.Fatalf("error %v; want a model-contract refusal", err)
	}
}

// A named approver alone cannot establish segregation of duties.
func TestEvaluateAndPreflightRefuseAnUnstatedRequester(t *testing.T) {
	model := loadModel(t)
	packet := cleanCandidatePacket(t)
	found := false
	for i := range packet.Exceptions {
		if packet.Exceptions[i].ID == "EXC-2026-030" {
			packet.Exceptions[i].RequestedBy = ""
			found = true
		}
	}
	if !found {
		t.Fatal("missing active exception fixture")
	}
	report, err := Evaluate(model, packet)
	if err != nil {
		t.Fatal(err)
	}
	found = false
	for _, result := range report.Cases {
		if result.CaseID == "CASE-002" {
			found = true
			if result.Status != StatusControlRequired || result.Coverage == nil || result.Coverage.Row != 5 {
				t.Fatalf("unstated requester: %+v", result)
			}
		}
	}
	if !found {
		t.Fatal("missing active case")
	}
	preflight, err := Preflight(model, packet, *packet.Change)
	if err != nil {
		t.Fatal(err)
	}
	for _, check := range preflight.Checks {
		if check.Code == "EXCEPTION_REQUESTER_UNNAMED" && check.Severity == SeverityDeny {
			return
		}
	}
	t.Fatalf("unstated requester was not refused: %+v", preflight.Checks)
}

// The two independent period comparisons use conjunction, not a blanket
// missing-boundary guard. These expectations describe the period fact only.
func TestExceptionPeriodRetainsAKnownRefutation(t *testing.T) {
	for _, tc := range []struct {
		name, from, to, asOf, want string
	}{
		{"inside", "2026-04-01", "2026-06-30", "2026-05-01", "true"},
		{"start", "2026-04-01", "2026-06-30", "2026-04-01", "true"},
		{"end", "2026-04-01", "2026-06-30", "2026-06-30", "true"},
		{"before-known-start", "2026-04-01", "", "2026-03-31", "false"},
		{"after-known-end", "", "2026-06-30", "2026-07-01", "false"},
		{"missing-end", "2026-04-01", "", "2026-04-01", "unknown"},
		{"missing-start", "", "2026-06-30", "2026-06-30", "unknown"},
		{"both-missing", "", "", "2026-05-01", "unknown"},
		{"missing-evaluation", "2026-04-01", "2026-06-30", "", "unknown"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := exceptionInPeriod(Exception{ID: "EX-PERIOD", ValidFrom: tc.from, ValidTo: tc.to}, tc.asOf)
			if got.Value != tc.want || got.Reason == "" {
				t.Fatalf("period = %+v, want %s and a reason", got, tc.want)
			}
		})
	}
}
