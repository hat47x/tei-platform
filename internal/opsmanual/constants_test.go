package opsmanual

import "testing"

// TestPublishedVocabularyIsStable names every string the package publishes. The
// values are part of the read model contract (a caller matches them), so a
// change to one of these spellings is a contract change and must be made
// deliberately rather than silently.
func TestPublishedVocabularyIsStable(t *testing.T) {
	versions := map[string]string{
		"reading":       ReadingSchemaVersion,
		"consistency":   ReportSchemaVersion,
		"context":       ContextSchemaVersion,
		"step fence":    StepFenceLanguage,
		"manual suffix": ManualFileSuffix,
	}
	wantVersions := map[string]string{
		"reading":       "tei.operations.ops-manual-reading/v0",
		"consistency":   "tei.operations.ops-manual-consistency/v0",
		"context":       "tei.operations.ops-manual-context/v0",
		"step fence":    "tei-ops-step",
		"manual suffix": ".ops.md",
	}
	for name, want := range wantVersions {
		if versions[name] != want {
			t.Fatalf("%s = %q, want %q", name, versions[name], want)
		}
	}
	if DefaultMaxFileBytes <= 0 || DefaultMaxFiles <= 0 {
		t.Fatalf("default bounds = %d/%d", DefaultMaxFileBytes, DefaultMaxFiles)
	}

	directions := []Direction{DirectionManualToDesign, DirectionDesignToManual}
	if string(DirectionManualToDesign) != "manual-to-design" || string(DirectionDesignToManual) != "design-to-manual" {
		t.Fatalf("directions = %q/%q", DirectionManualToDesign, DirectionDesignToManual)
	}
	if len(directions) != 2 {
		t.Fatalf("directions = %v", directions)
	}

	codes := []string{
		CheckUnresolvedOperation,
		CheckUnresolvedQuery,
		CheckUnresolvedRule,
		CheckUnresolvedProseReference,
		CheckUnresolvedDecision,
		CheckExpectationNotDeclared,
		CheckUnknownApplication,
		CheckManualWithoutApplication,
		CheckManualGap,
		CheckGovernanceDecisionGap,
		CheckGovernanceComparisonUnestablished,
		CheckUnresolvedReport,
		CheckReportComparisonUnestablished,
		CheckReportWithoutTemplate,
		CheckReportIssueProcedureGap,
		CheckUnknownRecordKind,
		CheckRecoveryWithoutFailure,
		CheckFailureProcedureGap,
	}
	for _, code := range codes {
		if code == "" {
			t.Fatalf("a check code is empty: %v", codes)
		}
	}

	candidates := []string{CandidateUndeclaredCondition, CandidateUndesignedAction, CandidateUndeclaredControlStep}
	if len(candidates) != 3 || candidates[0] == "" || candidates[1] == "" || candidates[2] == "" {
		t.Fatalf("candidate kinds = %v", candidates)
	}

	kinds := []ActionKind{
		ActionOperation, ActionQuery, ActionRule, ActionDecision,
		ActionApproval, ActionException, ActionControl,
		ActionManual, ActionScreen, ActionUI, ActionJob,
		ActionReportIssue, ActionReportReissue, ActionReportCorrect,
		ActionFail, ActionRecover,
	}
	if len(kinds) != 16 {
		t.Fatalf("action kinds = %v", kinds)
	}
	for _, kind := range kinds {
		if kind == "" {
			t.Fatalf("an action kind is empty: %v", kinds)
		}
	}
	for _, kind := range []ActionKind{ActionApproval, ActionException, ActionControl} {
		if !kind.isGovernancePractice() {
			t.Fatalf("%q is not read as governance practice", kind)
		}
	}
	for _, kind := range []ActionKind{ActionOperation, ActionQuery, ActionRule, ActionDecision, ActionReportIssue, ActionReportReissue, ActionReportCorrect, ActionFail, ActionRecover} {
		if !kind.isTEISubject() {
			t.Fatalf("%q is not read as a TEI subject", kind)
		}
	}
}
