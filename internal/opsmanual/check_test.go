package opsmanual

import (
	"sort"
	"strings"
	"testing"
)

const (
	fixtureRoot    = "../../testdata/operations-manual/order-entry"
	referenceSpace = "../../reference/workspace"
)

func loadFixture(t *testing.T) (Reading, Design) {
	t.Helper()
	reading, err := Read(fixtureRoot, DefaultOptions())
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	design, err := DesignFromWorkspace(referenceSpace)
	if err != nil {
		t.Fatalf("DesignFromWorkspace: %v", err)
	}
	return reading, design
}

// checkKeys renders checks as direction|code|subject so a test states the
// observations it expects without depending on message text.
func checkKeys(checks []Check) []string {
	out := make([]string, 0, len(checks))
	for _, check := range checks {
		out = append(out, string(check.Direction)+"|"+check.Code+"|"+check.Subject)
	}
	sort.Strings(out)
	return out
}

func TestCheckReportsBothDirections(t *testing.T) {
	reading, design := loadFixture(t)
	report := Compare(reading, design)

	// The manual-to-design direction is fixed by the fixture and must be exact:
	// five references, each with one code.
	wantManualToDesign := []string{
		"manual-to-design|expectation-not-declared|order_entry.update.sales.order",
		"manual-to-design|unresolved-operation|order_entry.submit.sales.order",
		"manual-to-design|unresolved-prose-reference|sales.order.cancel",
		"manual-to-design|unresolved-query|order_entry.recent_order",
		"manual-to-design|unresolved-rule|sales.order_line.line_nuber_positive",
	}
	// The design-to-manual direction depends on the shared reference Workspace,
	// which other work keeps growing. The fixture names four of the eight
	// order-entry operations, so those four must be gaps; every other derived
	// operation of that application must also be reported, and none of the
	// operations the fixture does name may be reported as a gap.
	covered := map[string]bool{
		"order_entry.create.sales.order": true,
		"order_entry.read.sales.order":   true,
		"order_entry.list.sales.order":   true,
		"order_entry.update.sales.order": true,
	}
	mustBeGaps := []string{
		"order_entry.create.sales.order_line",
		"order_entry.list.sales.order_line",
		"order_entry.read.sales.order_line",
		"order_entry.update.sales.order_line",
	}
	manualToDesign := map[string]bool{}
	gaps := map[string]bool{}
	failureGaps := 0
	for _, check := range report.Checks {
		if check.Direction == DirectionManualToDesign {
			manualToDesign[string(check.Direction)+"|"+check.Code+"|"+check.Subject] = true
			continue
		}
		if check.Direction != DirectionDesignToManual {
			t.Fatalf("unexpected design-to-manual check: %+v", check)
		}
		if check.Code == CheckFailureProcedureGap {
			// The order-entry fixture states no failure or recovery steps, so
			// every effect operation of the shared reference Workspace is a
			// candidate for adding one. The relation is what this test fixes;
			// the subjects follow the shared Workspace.
			failureGaps++
			continue
		}
		if check.Code != CheckManualGap {
			t.Fatalf("unexpected design-to-manual check: %+v", check)
		}
		if covered[check.Subject] {
			t.Fatalf("an operation the fixture names was reported as a gap: %s", check.Subject)
		}
		if !strings.HasPrefix(check.Subject, "order_entry.") {
			t.Fatalf("gap of a manual is outside its application: %s", check.Subject)
		}
		gaps[check.Subject] = true
	}
	for _, want := range wantManualToDesign {
		if !manualToDesign[want] {
			t.Fatalf("manual-to-design checks do not contain %q: %v", want, checkKeys(report.Checks))
		}
	}
	if len(manualToDesign) != len(wantManualToDesign) {
		t.Fatalf("manual-to-design checks = %d, want %d: %v", len(manualToDesign), len(wantManualToDesign), checkKeys(report.Checks))
	}
	for _, want := range mustBeGaps {
		if !gaps[want] {
			t.Fatalf("order_line gap %q is missing: %v", want, checkKeys(report.Checks))
		}
	}
	if len(gaps) < len(mustBeGaps) {
		t.Fatalf("design-to-manual gaps = %v, want at least %v", gaps, mustBeGaps)
	}
	if failureGaps == 0 {
		t.Fatalf("the fixture states no failure step, so effect operations must be reported as failure-procedure gaps")
	}
	if report.SchemaVersion != ReportSchemaVersion || report.Effect != "read-only" {
		t.Fatalf("report identity = %q/%q", report.SchemaVersion, report.Effect)
	}
	if report.ManualRevision != reading.Revision {
		t.Fatalf("manual revision = %q, want %q", report.ManualRevision, reading.Revision)
	}
	if len(reading.Manuals[0].ProseMentions) != 2 {
		t.Fatalf("prose mentions = %+v", reading.Manuals[0].ProseMentions)
	}
	if reading.Manuals[0].ProseMentions[0].Reference != "order_entry.recent_orders" ||
		reading.Manuals[0].ProseMentions[1].Reference != "sales.order.cancel" {
		t.Fatalf("prose mentions = %+v", reading.Manuals[0].ProseMentions)
	}
	applications := map[string]bool{}
	for _, application := range report.Design.Applications {
		applications[application] = true
	}
	if !applications["order_entry"] || len(report.Design.Applications) < 2 {
		t.Fatalf("design applications = %v", report.Design.Applications)
	}
	for _, value := range []string{report.Design.WorldFingerprint, report.Design.SourceIndexFingerprint, report.Design.ModelRevision} {
		if value == "" {
			t.Fatalf("design fact is empty: %+v", report.Design)
		}
	}
}

func TestCheckProposesSpecificationCandidatesWithoutAssertingThem(t *testing.T) {
	reading, design := loadFixture(t)
	report := Compare(reading, design)

	wantConditions := []string{
		"candidate-condition-order-entry-operations-cancel",
		"candidate-condition-order-entry-operations-cancel-after-close",
		"candidate-condition-order-entry-operations-read-order",
		"candidate-condition-order-entry-operations-receive",
	}
	var gotConditions []string
	var gotActions []string
	for _, candidate := range report.Candidates {
		switch candidate.Kind {
		case CandidateUndeclaredCondition:
			gotConditions = append(gotConditions, candidate.ID)
		case CandidateUndesignedAction:
			gotActions = append(gotActions, candidate.ID)
		}
		if candidate.Proposal == "" {
			t.Fatalf("candidate states no proposal: %+v", candidate)
		}
	}
	sort.Strings(gotConditions)
	if len(gotConditions) != len(wantConditions) {
		t.Fatalf("condition candidates = %v, want %v", gotConditions, wantConditions)
	}
	for i := range wantConditions {
		if gotConditions[i] != wantConditions[i] {
			t.Fatalf("condition candidates = %v, want %v", gotConditions, wantConditions)
		}
	}
	if len(gotActions) != 1 || gotActions[0] != "candidate-action-order-entry-operations-print-slip" {
		t.Fatalf("action candidates = %v", gotActions)
	}
}

func TestCheckGeneratesParsedScenarioProposals(t *testing.T) {
	reading, design := loadFixture(t)
	report := Compare(reading, design)

	if len(report.GeneratedScenarios) != 1 {
		t.Fatalf("generated scenarios = %d, want 1", len(report.GeneratedScenarios))
	}
	scenario := report.GeneratedScenarios[0]
	if scenario.Application != "order_entry" || scenario.ScenarioID != "ops-manual-order_entry" {
		t.Fatalf("scenario identity = %q/%q", scenario.Application, scenario.ScenarioID)
	}
	if !scenario.Parsed {
		t.Fatalf("generated scenario was not parsed: %q", scenario.ParseError)
	}
	wantSteps := []struct {
		stepID  string
		pattern string
		kind    string
		data    string
		query   string
	}{
		{"order-entry-operations-browse-orders", "order_entry.recent_orders", "browse", "sales.order", "order_entry.recent_orders"},
		{"order-entry-operations-list-orders", "order_entry.recent_orders", "browse", "sales.order", "order_entry.recent_orders"},
		{"order-entry-operations-read-order", "order_entry.order_record", "record", "sales.order", ""},
	}
	if len(scenario.Steps) != len(wantSteps) {
		t.Fatalf("generated steps = %+v", scenario.Steps)
	}
	for i, want := range wantSteps {
		step := scenario.Steps[i]
		if step.ScenarioStepID != want.stepID || step.Pattern != want.pattern ||
			step.ExpectKind != want.kind || step.ExpectData != want.data || step.ExpectQuery != want.query {
			t.Fatalf("generated step %d = %+v, want %+v", i, step, want)
		}
		if step.ManualID != "order-entry-operations" {
			t.Fatalf("generated step %d cites manual %q", i, step.ManualID)
		}
	}
	if !strings.Contains(scenario.Markdown, "# sourced from order-entry-operations/read-order") {
		t.Fatalf("generated markdown carries no provenance: %q", scenario.Markdown)
	}
	if !strings.Contains(scenario.Markdown, "# sourced from order-entry-operations/browse-orders") {
		t.Fatalf("generated markdown carries no provenance for the query step: %q", scenario.Markdown)
	}
	if !contains(report.NotGenerated, "order-entry-operations", "receive", "operation-kind-not-pattern-capable") {
		t.Fatalf("receive was not stated as not generated: %+v", report.NotGenerated)
	}
	if !contains(report.NotGenerated, "order-entry-operations", "submit-order", "unresolved-operation") {
		t.Fatalf("submit-order was not stated as not generated: %+v", report.NotGenerated)
	}
	if !contains(report.NotGenerated, "order-entry-operations", "typo-query", "no-browse-pattern-for-query") {
		t.Fatalf("typo-query was not stated as not generated: %+v", report.NotGenerated)
	}
	if !contains(report.NotGenerated, "order-entry-operations", "cancel-after-close", "expectation-is-not-a-pattern-observation") {
		t.Fatalf("cancel-after-close was not stated as not generated: %+v", report.NotGenerated)
	}
	if !contains(report.NotGenerated, "order-entry-operations", "check-quantity", "action-kind-not-pattern-capable") {
		t.Fatalf("check-quantity was not stated as not generated: %+v", report.NotGenerated)
	}
}

// contains reports whether one NotGenerated entry states the given source and
// reason.
func contains(list []NotGenerated, manualID, stepID, reason string) bool {
	for _, entry := range list {
		if entry.ManualID == manualID && entry.StepID == stepID && entry.Reason == reason {
			return true
		}
	}
	return false
}

func TestContextAnswersOnlyFromDeclaredCitations(t *testing.T) {
	reading, design := loadFixture(t)
	context := BuildContext(reading, design)

	if context.SchemaVersion != ContextSchemaVersion || context.Effect != "read-only" {
		t.Fatalf("context identity = %q/%q", context.SchemaVersion, context.Effect)
	}
	if len(context.Manuals) != 1 {
		t.Fatalf("manuals = %d", len(context.Manuals))
	}
	manual := context.Manuals[0]
	if manual.ManualID != "order-entry-operations" || manual.Application != "order_entry" || manual.Status != "current" {
		t.Fatalf("manual context = %+v", manual)
	}
	if len(manual.Procedures) != 3 {
		t.Fatalf("procedures = %+v", manual.Procedures)
	}
	if len(context.RefusalPolicy) == 0 || len(context.AuthorityLimits) == 0 || len(context.NotDerived) == 0 {
		t.Fatalf("context states no policy: %+v", context)
	}

	steps := map[string]StepContext{}
	for _, procedure := range manual.Procedures {
		for _, step := range procedure.Steps {
			steps[step.StepID] = step
		}
	}
	if len(steps) != 11 {
		t.Fatalf("steps = %d, want 11", len(steps))
	}
	receive := steps["receive"]
	if receive.Citation.Kind != "operation" || !receive.Citation.Declared ||
		receive.Citation.OperationKind != "create" || receive.Citation.Target != "sales.order" {
		t.Fatalf("receive citation = %+v", receive.Citation)
	}
	browse := steps["browse-orders"]
	if browse.Citation.Kind != "query" || !browse.Citation.Declared ||
		browse.Citation.Pattern != "order_entry.recent_orders" || browse.Citation.Data != "sales.order" {
		t.Fatalf("browse citation = %+v", browse.Citation)
	}
	printSlip := steps["print-slip"]
	if printSlip.Citation.Kind != "manual" || printSlip.Citation.Declared {
		t.Fatalf("print-slip citation = %+v", printSlip.Citation)
	}
	if steps["typo-rule"].Citation.Declared {
		t.Fatalf("typo-rule citation is declared: %+v", steps["typo-rule"].Citation)
	}
	if steps["submit-order"].Citation.Declared {
		t.Fatalf("submit-order citation is declared: %+v", steps["submit-order"].Citation)
	}
	if len(manual.ProseMentions) != 2 {
		t.Fatalf("prose references = %+v", manual.ProseMentions)
	}
	declaredProse := 0
	for _, mention := range manual.ProseMentions {
		if mention.Declared {
			declaredProse++
		} else if mention.Detail == "" {
			t.Fatalf("undeclared prose reference states no detail: %+v", mention)
		}
	}
	if declaredProse != 1 {
		t.Fatalf("declared prose references = %d, want 1: %+v", declaredProse, manual.ProseMentions)
	}

	notDerived := map[string]bool{}
	for _, fact := range context.NotDerived {
		notDerived[fact.Code] = true
		if fact.Detail == "" {
			t.Fatalf("notDerived states no detail: %+v", fact)
		}
	}
	for _, code := range []string{"operation-transport-not-derived", "runtime-state-not-observed", "operation-outcomes-not-declared"} {
		if !notDerived[code] {
			t.Fatalf("context does not state %s: %+v", code, context.NotDerived)
		}
	}
}
