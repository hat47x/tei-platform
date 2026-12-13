package opsmanual

import (
	"sort"
	"strings"
	"testing"

	"tei/internal/semantic"
)

// The governance seam. The fixture is an exception-operations manual that
// declares no TEI application: the approvals, exceptions and controls are
// records of the regulation-governance model, and the decision tables that
// answer "does the exception cover this case" are the declared subjects.

const (
	governmentManualRoot  = "../../testdata/operations-manual/governance-exception"
	governanceSpace       = "../../examples/regulation-governance"
	referenceWorkspaceGov = "../../reference/workspace"
)

func loadGovernanceFixture(t *testing.T) (Reading, Design, GovernanceFacts) {
	t.Helper()
	reading, err := Read(governmentManualRoot, DefaultOptions())
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	design, err := DesignFromWorkspace(referenceWorkspaceGov)
	if err != nil {
		t.Fatalf("DesignFromWorkspace: %v", err)
	}
	governance, err := GovernanceFromWorkspace(governanceSpace)
	if err != nil {
		t.Fatalf("GovernanceFromWorkspace: %v", err)
	}
	return reading, design, governance
}

func governanceCheckKeys(checks []Check) []string {
	out := make([]string, 0, len(checks))
	for _, check := range checks {
		out = append(out, string(check.Direction)+"|"+check.Code+"|"+check.Subject)
	}
	sort.Strings(out)
	return out
}

func TestGovernanceFromWorkspaceReadsDecisionTablesAndRules(t *testing.T) {
	_, _, governance := loadGovernanceFixture(t)
	if governance.WorldFingerprint == "" || governance.SourceIndexFingerprint == "" || governance.ModelRevision == "" {
		t.Fatalf("governance facts carry no fingerprints: %+v", governance)
	}
	decisionIDs := map[string]string{}
	for _, decision := range governance.Decisions {
		decisionIDs[decision.ID] = decision.File
	}
	for _, want := range []string{"governance.exception_coverage", "governance.regulation_applies", "governance.change_reverify"} {
		if _, ok := decisionIDs[want]; !ok {
			t.Fatalf("decision table %q was not read: %+v", want, governance.Decisions)
		}
	}
	if decisionIDs["governance.exception_coverage"] == "" {
		t.Fatalf("decision table states no Source: %+v", governance.Decisions)
	}
	validations := map[string]bool{}
	for _, validation := range governance.Validations {
		validations[validation] = true
	}
	for _, want := range []string{"governance.exception.valid_to_is_stated", "governance.exception.requester_differs_from_approver"} {
		if !validations[want] {
			t.Fatalf("validation %q was not read: %+v", want, governance.Validations)
		}
	}
}

func TestGovernanceSeamReportsDecisionsRulesAndGaps(t *testing.T) {
	reading, design, governance := loadGovernanceFixture(t)
	report := Compare(reading, design.WithGovernance(governance))

	if report.Governance == nil || len(report.Governance.Decisions) != len(governance.Decisions) {
		t.Fatalf("report governance = %+v", report.Governance)
	}
	want := []string{
		"design-to-manual|governance-decision-gap|governance.regulation_applies",
		"manual-to-design|manual-without-application|governance-exception-operations",
		"manual-to-design|unresolved-decision|governance.exception_covers",
		"manual-to-design|unresolved-rule|governance.exception.valid_until",
	}
	if got := governanceCheckKeys(report.Checks); len(got) != len(want) {
		t.Fatalf("checks = %v, want %v", got, want)
	} else {
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("checks = %v, want %v", got, want)
			}
		}
	}
	// The manual names exception_coverage and change_reverify; only the
	// applicability decision is left without a procedure.
	gaps := map[string]bool{}
	for _, check := range report.Checks {
		if check.Code == CheckGovernanceDecisionGap {
			gaps[check.Subject] = true
		}
	}
	for _, named := range []string{"governance.exception_coverage", "governance.change_reverify"} {
		if gaps[named] {
			t.Fatalf("a decision the manual names was reported as a gap: %s", named)
		}
	}
}

func TestGovernanceSeamProposesControlStepsWithoutDeclaringThem(t *testing.T) {
	reading, design, governance := loadGovernanceFixture(t)
	report := Compare(reading, design.WithGovernance(governance))

	controlCandidates := 0
	undesigned := 0
	for _, candidate := range report.Candidates {
		switch candidate.Kind {
		case CandidateUndeclaredControlStep:
			controlCandidates++
			if !strings.Contains(candidate.Proposal, "governance Workspace was read") {
				t.Fatalf("control candidate does not state that the governance Workspace was read: %+v", candidate)
			}
		case CandidateUndesignedAction:
			undesigned++
		}
	}
	if controlCandidates != 2 {
		t.Fatalf("control candidates = %d, want 2 (approval and exception steps): %+v", controlCandidates, report.Candidates)
	}
	if undesigned != 1 {
		t.Fatalf("undesigned candidates = %d, want 1 (the manual archive step): %+v", undesigned, report.Candidates)
	}
}

func TestGovernanceSeamCitationStatesWhichReadDeclaredTheSubject(t *testing.T) {
	reading, design, governance := loadGovernanceFixture(t)
	report := Compare(reading, design.WithGovernance(governance))
	context := BuildContext(reading, design.WithGovernance(governance))

	if len(context.Manuals) != 1 {
		t.Fatalf("manuals = %d", len(context.Manuals))
	}
	steps := map[string]StepContext{}
	for _, procedure := range context.Manuals[0].Procedures {
		for _, step := range procedure.Steps {
			steps[step.StepID] = step
		}
	}
	coverage := steps["decide-coverage"]
	if !coverage.Citation.Declared || coverage.Citation.Kind != "decision" ||
		coverage.Citation.DeclaredIn != "governance" || coverage.Citation.SourceFile == "" {
		t.Fatalf("decide-coverage citation = %+v", coverage.Citation)
	}
	validTo := steps["confirm-valid-to"]
	if !validTo.Citation.Declared || validTo.Citation.DeclaredIn != "governance" {
		t.Fatalf("confirm-valid-to citation = %+v", validTo.Citation)
	}
	approval := steps["approve-exception"]
	if approval.Citation.Declared || !strings.Contains(approval.Citation.Detail, "records") {
		t.Fatalf("approve-exception citation = %+v", approval.Citation)
	}
	notDerived := map[string]bool{}
	for _, fact := range context.NotDerived {
		notDerived[fact.Code] = true
	}
	if !notDerived["governance-execution-not-observed"] || notDerived["governance-not-read"] {
		t.Fatalf("notDerived codes = %+v", context.NotDerived)
	}

	// Without the governance read the same comparison must say the decision
	// tables were not read, not that they do not exist.
	without := Compare(reading, design)
	for _, check := range without.Checks {
		if check.Code == CheckGovernanceDecisionGap {
			t.Fatalf("a decision gap was reported although the governance Workspace was not read: %+v", check)
		}
	}
	unresolved := 0
	for _, check := range without.Checks {
		if check.Code == CheckUnresolvedDecision {
			unresolved++
		}
	}
	if unresolved != 3 {
		t.Fatalf("unresolved decision checks without governance read = %d, want 3: %+v", unresolved, without.Checks)
	}
	withoutContext := BuildContext(reading, design)
	notRead := false
	for _, fact := range withoutContext.NotDerived {
		if fact.Code == "governance-not-read" {
			notRead = true
		}
	}
	if !notRead {
		t.Fatalf("context does not state governance-not-read: %+v", withoutContext.NotDerived)
	}
	_ = report
}

// TestGovernanceNotReadCodesDistinguishTheirFields fixes the output contract
// (independent review 2026-12-10, P0-2): the two fields carry different codes
// and the documentation must not conflate them.
//
//   - consistency.notEvaluated[] carries code "governance-workspace-not-read"
//     (the comparison could not resolve governance references).
//   - context.notDerived[] carries code "governance-not-read" (the grounds
//     carry no governance facts).
//
// When the governance Workspace was read, neither code appears.
func TestGovernanceNotReadCodesDistinguishTheirFields(t *testing.T) {
	reading, design, governance := loadGovernanceFixture(t)

	without := Compare(reading, design)
	contextWithout := BuildContext(reading, design)
	inConsistency, inContext := false, false
	for _, fact := range without.NotEvaluated {
		if fact.Code == "governance-workspace-not-read" {
			inConsistency = true
		}
		if fact.Code == "governance-not-read" {
			t.Fatalf("consistency.notEvaluated must carry governance-workspace-not-read, not governance-not-read: %+v", fact)
		}
	}
	for _, fact := range contextWithout.NotDerived {
		if fact.Code == "governance-not-read" {
			inContext = true
		}
		if fact.Code == "governance-workspace-not-read" {
			t.Fatalf("context.notDerived must carry governance-not-read, not governance-workspace-not-read: %+v", fact)
		}
	}
	if !inConsistency || !inContext {
		t.Fatalf("the not-read state was not stated (consistency=%v context=%v)", inConsistency, inContext)
	}

	with := Compare(reading, design.WithGovernance(governance))
	contextWith := BuildContext(reading, design.WithGovernance(governance))
	for _, fact := range with.NotEvaluated {
		if fact.Code == "governance-workspace-not-read" || fact.Code == "governance-not-read" {
			t.Fatalf("the governance Workspace was read, so a not-read code appeared in consistency.notEvaluated: %+v", fact)
		}
	}
	for _, fact := range contextWith.NotDerived {
		if fact.Code == "governance-workspace-not-read" || fact.Code == "governance-not-read" {
			t.Fatalf("the governance Workspace was read, so a not-read code appeared in context.notDerived: %+v", fact)
		}
	}
}

func TestGovernanceVersionIdentitiesTravelWithContext(t *testing.T) {
	reading, design, governance := loadGovernanceFixture(t)
	report := Compare(reading, design.WithGovernance(governance))
	context := BuildContext(reading, design.WithGovernance(governance))
	if report.ManualRevision != reading.Revision || context.ManualRevision != reading.Revision ||
		report.GovernanceVersionCoverage != semantic.CoverageComplete || context.GovernanceVersionCoverage != semantic.CoverageComplete ||
		context.Governance == nil || context.Governance.WorldFingerprint != governance.WorldFingerprint ||
		context.Governance.SourceIndexFingerprint != governance.SourceIndexFingerprint || context.Governance.ModelRevision != governance.ModelRevision {
		t.Fatalf("version facts lost: report=%+v context=%+v", report.Governance, context.Governance)
	}
	changed := governance
	changed.ModelRevision = "sha256:changed-regulation-model"
	next := BuildContext(reading, design.WithGovernance(changed))
	if next.ManualRevision != context.ManualRevision || next.Governance.ModelRevision != changed.ModelRevision ||
		context.Governance.ModelRevision != governance.ModelRevision {
		t.Fatal("the old context was overwritten or the changed governance revision was lost")
	}
	for _, facts := range [][]NotDerived{context.NotDerived, next.NotDerived} {
		found := false
		for _, fact := range facts {
			found = found || fact.Code == "governance-clause-records-not-read"
		}
		if !found {
			t.Fatal("version identity was mistaken for clause evidence")
		}
	}
}

func TestGovernanceMissingVersionDoesNotEstablishCitationsOrGaps(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*Reading, *GovernanceFacts)
	}{
		{"manual revision", func(r *Reading, _ *GovernanceFacts) { r.Revision = "" }},
		{"world fingerprint", func(_ *Reading, g *GovernanceFacts) { g.WorldFingerprint = "" }},
		{"source index fingerprint", func(_ *Reading, g *GovernanceFacts) { g.SourceIndexFingerprint = "" }},
		{"model revision", func(_ *Reading, g *GovernanceFacts) { g.ModelRevision = "" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reading, design, governance := loadGovernanceFixture(t)
			tc.change(&reading, &governance)
			design = design.WithGovernance(governance)
			report := Compare(reading, design)
			context := BuildContext(reading, design)
			if report.GovernanceVersionCoverage != semantic.CoverageUnestablished ||
				context.GovernanceVersionCoverage != semantic.CoverageUnestablished {
				t.Fatal("a missing identity was treated as established")
			}
			want := map[string]string{
				"confirm-valid-to": "governance.exception.valid_to_is_stated",
				"confirm-approver": "governance.exception.requester_differs_from_approver",
				"decide-coverage":  "governance.exception_coverage",
				"decide-change":    "governance.change_reverify",
				"typo-decision":    "governance.exception_covers",
			}
			seen := map[string]Check{}
			for _, check := range report.Checks {
				if check.Code == CheckGovernanceDecisionGap {
					t.Fatalf("unestablished inventory reported a gap: %+v", check)
				}
				if check.Code != CheckGovernanceComparisonUnestablished {
					continue
				}
				target, ok := want[check.StepID]
				if _, duplicate := seen[check.StepID]; duplicate || !ok || target != check.Subject ||
					check.ComparisonCoverage != semantic.CoverageUnestablished || check.Line <= 0 {
					t.Fatalf("unexpected comparison: %+v", check)
				}
				seen[check.StepID] = check
			}
			if len(seen) != len(want) || len(context.Manuals) != 1 {
				t.Fatalf("missing comparison or context: %+v", seen)
			}
			citations := 0
			for _, procedure := range context.Manuals[0].Procedures {
				for _, step := range procedure.Steps {
					check, ok := seen[step.StepID]
					if !ok {
						continue
					}
					c := step.Citation
					if c.Declared || c.ComparisonCoverage != semantic.CoverageUnestablished ||
						c.SourceFile != "" || c.DeclaredIn != "" || c.Subject != check.Subject ||
						c.Detail != check.Detail || step.Line != check.Line {
						t.Fatalf("comparison and citation disagree: %+v / %+v", check, c)
					}
					citations++
				}
			}
			if citations != len(want) {
				t.Fatalf("citations = %d, want %d", citations, len(want))
			}
		})
	}
}

func TestGovernanceVersionRefusalAlsoAppliesToProse(t *testing.T) {
	reading, design, governance := loadGovernanceFixture(t)
	// Two governance-only subjects, a primary rule, and a missing subject.
	// Use a synthetic primary rule to keep the contrast independent of changes
	// to the reference Workspace's business examples.
	design.validations["test.primary_rule"] = true
	manual := &reading.Manuals[0]
	manual.ProseMentions = []ProseMention{
		{Reference: "governance.exception.valid_to_is_stated", Kind: "rule", Line: 101},
		{Reference: "governance.exception_coverage", Line: 102},
		{Reference: "test.primary_rule", Kind: "rule", Line: 103},
		{Reference: "test.no_such_rule", Kind: "rule", Line: 104},
	}
	full := BuildContext(reading, design.WithGovernance(governance))
	if len(full.Manuals[0].ProseMentions) != 4 {
		t.Fatal("prose mentions were lost")
	}
	for i, mention := range full.Manuals[0].ProseMentions {
		if mention.Declared != (i < 3) || mention.ComparisonCoverage != "" {
			t.Fatalf("complete version identity, mention %d: %+v", i, mention)
		}
	}

	governance.ModelRevision = ""
	design = design.WithGovernance(governance)
	report := Compare(reading, design)
	context := BuildContext(reading, design)
	checks := map[int]Check{}
	for _, check := range report.Checks {
		if check.StepID == "" && check.Line >= 101 && check.Line <= 104 {
			if _, duplicate := checks[check.Line]; duplicate {
				t.Fatalf("duplicate prose check: %+v", check)
			}
			checks[check.Line] = check
		}
	}
	if len(context.Manuals[0].ProseMentions) != 4 || len(checks) != 3 {
		t.Fatalf("unexpected prose inventory: %+v", checks)
	}
	for i, mention := range context.Manuals[0].ProseMentions {
		check := checks[mention.Line]
		switch i {
		case 0, 1:
			if mention.Declared || mention.ComparisonCoverage != semantic.CoverageUnestablished ||
				check.Code != CheckGovernanceComparisonUnestablished || check.ComparisonCoverage != mention.ComparisonCoverage ||
				check.Subject != mention.Reference || check.Detail != mention.Detail {
				t.Fatalf("unestablished prose comparison differs: %+v / %+v", check, mention)
			}
		case 2:
			if !mention.Declared || mention.ComparisonCoverage != "" || check.Code != "" {
				t.Fatalf("primary rule should not depend on governance identity: %+v / %+v", check, mention)
			}
		case 3:
			if mention.Declared || mention.ComparisonCoverage != "" || check.Code != CheckUnresolvedProseReference {
				t.Fatalf("ordinary missing rule changed meaning: %+v / %+v", check, mention)
			}
		}
	}
}

func TestGovernanceUnreadDecisionRefusalAgreesWithContext(t *testing.T) {
	reading, design, _ := loadGovernanceFixture(t)
	report := Compare(reading, design)
	context := BuildContext(reading, design)
	if report.GovernanceVersionCoverage != semantic.CoverageUnestablished || context.GovernanceVersionCoverage != semantic.CoverageUnestablished {
		t.Fatal("unread governance identity was established")
	}
	checks := map[string]Check{}
	for _, check := range report.Checks {
		if check.Code == CheckUnresolvedDecision {
			checks[check.StepID] = check
		}
	}
	if len(checks) != 3 {
		t.Fatalf("unread decision checks = %+v", checks)
	}
	for _, procedure := range context.Manuals[0].Procedures {
		for _, step := range procedure.Steps {
			check, ok := checks[step.StepID]
			if !ok {
				continue
			}
			c := step.Citation
			if c.Declared || c.ComparisonCoverage != semantic.CoverageUnestablished ||
				c.Subject != check.Subject || c.Detail != check.Detail ||
				c.ComparisonCoverage != check.ComparisonCoverage {
				t.Fatalf("unread decision comparison differs: %+v / %+v", check, c)
			}
			delete(checks, step.StepID)
		}
	}
	if len(checks) != 0 {
		t.Fatalf("unread decision citations missing: %+v", checks)
	}
}
