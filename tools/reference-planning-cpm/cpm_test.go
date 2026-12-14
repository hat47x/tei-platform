package planningcpm

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"runtime"
	"testing"
)

// fixtureDir returns the plan fixture directory from the package location, so
// the tests run against the same files the README documents.
func fixtureDir(t *testing.T) string {
	t.Helper()
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("could not locate the test file")
	}
	return filepath.Join(filepath.Dir(thisFile), "..", "..", "plan", "fixtures", "planning-cpm")
}

func mustCompute(t *testing.T, path string, opts Options) (Input, Report) {
	t.Helper()
	input, err := LoadInput(path)
	if err != nil {
		t.Fatalf("load %s: %v", path, err)
	}
	return input, Compute(input, opts)
}

func durationOf(days int) *int {
	return &days
}

func TestBaseFixtureMatchesTheHandComputedSchedule(t *testing.T) {
	dir := fixtureDir(t)
	_, report := mustCompute(t, filepath.Join(dir, "base.json"), Options{})

	expected, err := LoadExpected(filepath.Join(dir, "base-expected.json"))
	if err != nil {
		t.Fatalf("load expected: %v", err)
	}
	comparison := Compare(report, expected)
	if comparison.Status != "ok" {
		t.Fatalf("the base schedule does not match the hand computation: %+v", comparison.Mismatches)
	}

	if report.Completion == nil || *report.Completion != 8 {
		t.Fatalf("completion = %v, want 8", report.Completion)
	}
	byID := map[string]TaskSchedule{}
	for _, row := range report.Tasks {
		byID[row.ID] = row
	}
	if row := byID["B"]; row.Slack != 1 || row.Critical {
		t.Fatalf("task B has slack %d critical=%v, want slack 1 and not critical; the design document fixes the float of B at 1", row.Slack, row.Critical)
	}
	if row := byID["A"]; row.EarliestStart != 0 {
		t.Fatalf("task A starts at %d, want 0; the wbs parent must not move the start", row.EarliestStart)
	}
	if got := renderList(report.CriticalTasks); got != "A, C, D" {
		t.Fatalf("criticalTasks = %q, want A, C, D", got)
	}
}

// TestResourceScenarioAddsTheConstraintInsteadOfCorrectingTheCPM fixes the
// boundary the design document draws: the resource answer is a different
// question. The unconstrained completion stays 8 and the scenario answers 11.
func TestResourceScenarioAddsTheConstraintInsteadOfCorrectingTheCPM(t *testing.T) {
	dir := fixtureDir(t)
	_, report := mustCompute(t, filepath.Join(dir, "resource.json"), Options{})

	expected, err := LoadExpected(filepath.Join(dir, "resource-expected.json"))
	if err != nil {
		t.Fatalf("load expected: %v", err)
	}
	if comparison := Compare(report, expected); comparison.Status != "ok" {
		t.Fatalf("the resource scenario does not match the hand computation: %+v", comparison.Mismatches)
	}
	if report.Completion == nil || *report.Completion != 8 {
		t.Fatalf("unconstrained completion = %v, want 8; the scenario must not overwrite the cpm answer", report.Completion)
	}
	if len(report.Resources) != 1 {
		t.Fatalf("resources = %d, want 1", len(report.Resources))
	}
	scenario := report.Resources[0]
	if scenario.Completion == nil || *scenario.Completion != 11 {
		t.Fatalf("resource completion = %v, want 11", scenario.Completion)
	}
	if got := renderList(scenario.Order); got != "B, C" {
		t.Fatalf("resource order = %q, want B, C (earliest start, then id)", got)
	}

	// The mutant that ignores the resource would answer 8 with no scenario at
	// all; the comparison against the expected file catches both fields.
	withoutResource := resourceInput(t)
	withoutResource.ExclusiveResources = nil
	dropped := Compute(withoutResource, Options{})
	if dropped.Completion == nil || *dropped.Completion != 8 {
		t.Fatalf("mutant completion = %v, want 8", dropped.Completion)
	}
	if len(dropped.Resources) != 0 {
		t.Fatalf("mutant resources = %d, want 0; the dropped constraint must leave no scenario", len(dropped.Resources))
	}
	if comparison := Compare(dropped, expected); comparison.Status != "mismatch" {
		t.Fatalf("a report without the resource scenario must mismatch the expectation, got %s", comparison.Status)
	}
}

// TestCycleIsRejectedAndNamed fixes the rejection shape: no completion, no
// schedule, and a diagnostic whose structured member set is exactly the loop.
// A rejection that carried a completion (even a zero) or that named an
// upstream task outside the loop must fail the comparison.
func TestCycleIsRejectedAndNamed(t *testing.T) {
	dir := fixtureDir(t)
	_, report := mustCompute(t, filepath.Join(dir, "cycle.json"), Options{})

	expected, err := LoadExpected(filepath.Join(dir, "cycle-expected.json"))
	if err != nil {
		t.Fatalf("load expected: %v", err)
	}
	if comparison := Compare(report, expected); comparison.Status != "ok" {
		t.Fatalf("the cycle rejection does not match the hand expectation: %+v", comparison.Mismatches)
	}
	if report.Verdict != VerdictRejected {
		t.Fatalf("verdict = %s, want rejected", report.Verdict)
	}
	if report.Completion != nil {
		t.Fatalf("completion = %d; a cyclic schedule has no completion, not a zero", *report.Completion)
	}
	if len(report.Tasks) != 0 {
		t.Fatalf("tasks = %d, want none", len(report.Tasks))
	}
	if len(report.Diagnostics) != 1 || report.Diagnostics[0].Code != DiagCycleInDependencies {
		t.Fatalf("diagnostics = %+v, want one %s", report.Diagnostics, DiagCycleInDependencies)
	}
	if got := renderList(report.Diagnostics[0].CycleMembers); got != "A, B, D" {
		t.Fatalf("cycle members = %q, want exactly A, B, D", got)
	}
	if got := report.Diagnostics[0].Detail; !bytes.Contains([]byte(got), []byte("A -> B -> D -> A")) {
		t.Fatalf("cycle detail = %q, want it to name the loop A -> B -> D -> A", got)
	}
}

// TestCycleNamingExcludesDownstreamTasks is the counterexample the review
// fixed: with edges B→C, C→B, B→A the loop is B and C only. A sits downstream
// of the loop (B → A) and is what topological processing leaves behind, but it
// is not a member, and the diagnosis must not name it.
func TestCycleNamingExcludesDownstreamTasks(t *testing.T) {
	input := Input{
		SchemaVersion: InputSchema,
		TimeUnit:      "day",
		Tasks: []Task{
			{ID: "A", Duration: durationOf(1)},
			{ID: "B", Duration: durationOf(1)},
			{ID: "C", Duration: durationOf(1)},
		},
		Dependencies: []Dependency{
			{From: "B", To: "C"},
			{From: "C", To: "B"},
			{From: "B", To: "A"},
		},
	}
	report := Compute(input, Options{})
	if report.Verdict != VerdictRejected {
		t.Fatalf("verdict = %s, want rejected", report.Verdict)
	}
	if len(report.Diagnostics) != 1 {
		t.Fatalf("diagnostics = %+v, want one", report.Diagnostics)
	}
	if got := renderList(report.Diagnostics[0].CycleMembers); got != "B, C" {
		t.Fatalf("cycle members = %q, want exactly B, C; A is downstream of the loop and must not be named", got)
	}
	if bytes.Contains([]byte(report.Diagnostics[0].Detail), []byte("A")) {
		t.Fatalf("cycle detail %q names A, which is not on the loop", report.Diagnostics[0].Detail)
	}
}

// TestResourceOrderFollowsIndirectPrecedence is the review's second
// counterexample: Z(0) → X(0) → A(1) with the resource on Z and A only. The
// resource tasks have no direct edge between them and all start at 0, so an
// ID-first tie would add A→Z and close the cycle Z → X → A through the task
// that shares no resource. Precedence between resource tasks is reachability
// over the full graph, so Z runs first and the scenario computes 1.
func TestResourceOrderFollowsIndirectPrecedence(t *testing.T) {
	input := Input{
		SchemaVersion: InputSchema,
		TimeUnit:      "day",
		Tasks: []Task{
			{ID: "Z", Duration: durationOf(0)},
			{ID: "X", Duration: durationOf(0)},
			{ID: "A", Duration: durationOf(1)},
		},
		Dependencies: []Dependency{
			{From: "Z", To: "X"},
			{From: "X", To: "A"},
		},
		ExclusiveResources: []ExclusiveResource{{Name: "rig", Tasks: []string{"A", "Z"}}},
	}
	report := Compute(input, Options{})
	if report.Verdict != VerdictComputed {
		t.Fatalf("verdict = %s, want computed: %+v", report.Verdict, report.Diagnostics)
	}
	if report.Completion == nil || *report.Completion != 1 {
		t.Fatalf("unconstrained completion = %v, want 1", report.Completion)
	}
	if len(report.Resources) != 1 {
		t.Fatalf("resources = %d, want 1", len(report.Resources))
	}
	scenario := report.Resources[0]
	if scenario.Completion == nil || *scenario.Completion != 1 {
		t.Fatalf("resource completion = %v, want 1; a lost completion would hide the schedule", scenario.Completion)
	}
	if got := renderList(scenario.Order); got != "Z, A" {
		t.Fatalf("resource order = %q, want Z, A; A→Z would close the cycle Z → X → A", got)
	}
}

// TestDurationOverflowIsRefusedNotWrapped fixes the boundary the review found:
// A takes the largest representable count and B follows it, so B would finish
// past the range. The reference refuses to return the wrapped value as a
// schedule instead of reporting a computed completion that never existed.
func TestDurationOverflowIsRefusedNotWrapped(t *testing.T) {
	input := Input{
		SchemaVersion: InputSchema,
		TimeUnit:      "day",
		Tasks: []Task{
			{ID: "A", Duration: durationOf(int(^uint(0) >> 1))},
			{ID: "B", Duration: durationOf(1)},
		},
		Dependencies: []Dependency{{From: "A", To: "B"}},
	}
	report := Compute(input, Options{})
	if report.Verdict != VerdictRejected {
		t.Fatalf("verdict = %s, want rejected", report.Verdict)
	}
	if report.Completion != nil {
		t.Fatalf("completion = %d; a wrapped overflow is not a schedule", *report.Completion)
	}
	if len(report.Diagnostics) != 1 || report.Diagnostics[0].Code != DiagDurationOverflow {
		t.Fatalf("diagnostics = %+v, want one %s", report.Diagnostics, DiagDurationOverflow)
	}
}

// TestScenarioOverflowKeepsItsReason fixes the boundary the third review found:
// A takes the largest representable count and B follows it only inside the
// resource scenario, so the unconstrained answer is representable while the
// serialized one is not. The report stays computed for the CPM answer, the
// scenario carries no completion, and the scenario states why — a caller must
// be able to tell the reason, not see a silent gap.
func TestScenarioOverflowKeepsItsReason(t *testing.T) {
	maxDuration := int(^uint(0) >> 1)
	input := Input{
		SchemaVersion: InputSchema,
		TimeUnit:      "day",
		Tasks: []Task{
			{ID: "A", Duration: durationOf(maxDuration)},
			{ID: "B", Duration: durationOf(1)},
		},
		ExclusiveResources: []ExclusiveResource{{Name: "rig", Tasks: []string{"A", "B"}}},
	}
	report := Compute(input, Options{})
	if report.Verdict != VerdictComputed {
		t.Fatalf("verdict = %s, want computed; the unconstrained answer is representable", report.Verdict)
	}
	if report.Completion == nil || *report.Completion != maxDuration {
		t.Fatalf("unconstrained completion = %v, want %d", report.Completion, maxDuration)
	}
	if len(report.Resources) != 1 {
		t.Fatalf("resources = %d, want 1", len(report.Resources))
	}
	scenario := report.Resources[0]
	if scenario.Completion != nil {
		t.Fatalf("scenario completion = %d; the serialized sum is not representable, so the field must be absent", *scenario.Completion)
	}
	if len(scenario.Diagnostics) != 1 || scenario.Diagnostics[0].Code != DiagDurationOverflow {
		t.Fatalf("scenario diagnostics = %+v, want one %s", scenario.Diagnostics, DiagDurationOverflow)
	}
	if got := renderList(scenario.Order); got != "A, B" {
		t.Fatalf("scenario order = %q, want A, B", got)
	}
}

// TestTreatingParentsAsPrecedenceTurnsTheBaseFixtureIntoACycle is the mutant
// proof for the wbs boundary. By default the base fixture computes (verdict
// computed); the mutant that reads the parent link D→A as precedence closes
// the loop A -> B -> D and must be rejected, so the default rule is what keeps
// decomposition and precedence apart.
func TestTreatingParentsAsPrecedenceTurnsTheBaseFixtureIntoACycle(t *testing.T) {
	dir := fixtureDir(t)
	input, _ := mustCompute(t, filepath.Join(dir, "base.json"), Options{})
	defaultReport := Compute(input, Options{})
	if defaultReport.Verdict != VerdictComputed {
		t.Fatalf("default verdict = %s, want computed", defaultReport.Verdict)
	}
	report := Compute(input, Options{TreatParentsAsPrecedence: true})
	if report.Verdict != VerdictRejected {
		t.Fatalf("mutant verdict = %s, want rejected", report.Verdict)
	}
	if report.Completion != nil {
		t.Fatalf("mutant completion = %d, want none", *report.Completion)
	}
	found := false
	for _, diagnostic := range report.Diagnostics {
		if diagnostic.Code == DiagCycleInDependencies {
			found = true
		}
	}
	if !found {
		t.Fatalf("mutant diagnostics = %+v, want %s", report.Diagnostics, DiagCycleInDependencies)
	}
}

// TestResourceOrderStaysFeasibleWhenStartsTie is the review's counterexample:
// Z takes 0, A takes 1, Z precedes A, and both share one resource. Both start
// at 0, so a plain (earliest start, then id) chain would add A→Z against the
// declared Z→A and close a cycle. The stated rule prefers earliest start and
// ID inside the precedence-feasible choices, so Z runs first and the scenario
// computes completion 1.
func TestResourceOrderStaysFeasibleWhenStartsTie(t *testing.T) {
	input := Input{
		SchemaVersion: InputSchema,
		TimeUnit:      "day",
		Tasks: []Task{
			{ID: "Z", Duration: durationOf(0)},
			{ID: "A", Duration: durationOf(1)},
		},
		Dependencies:       []Dependency{{From: "Z", To: "A"}},
		ExclusiveResources: []ExclusiveResource{{Name: "rig", Tasks: []string{"A", "Z"}}},
	}
	report := Compute(input, Options{})
	if report.Verdict != VerdictComputed {
		t.Fatalf("verdict = %s, want computed: %+v", report.Verdict, report.Diagnostics)
	}
	if report.Completion == nil || *report.Completion != 1 {
		t.Fatalf("unconstrained completion = %v, want 1", report.Completion)
	}
	if len(report.Resources) != 1 || report.Resources[0].Completion == nil || *report.Resources[0].Completion != 1 {
		t.Fatalf("resource scenario = %+v, want completion 1", report.Resources)
	}
	if got := renderList(report.Resources[0].Order); got != "Z, A" {
		t.Fatalf("resource order = %q, want Z, A; A→Z would contradict the declared Z→A", got)
	}
}

// TestResourceBoundariesSingleTaskAndMilestone fixes the small boundaries: one
// resource task alone adds no edge and answers the whole completion; a zero
// milestone alone answers a real zero that is still present in the JSON, which
// is a different thing from the absent completion of a rejection.
func TestResourceBoundariesSingleTaskAndMilestone(t *testing.T) {
	single := Input{
		SchemaVersion: InputSchema,
		TimeUnit:      "day",
		Tasks: []Task{
			{ID: "A", Duration: durationOf(2)},
			{ID: "B", Duration: durationOf(5)},
		},
		ExclusiveResources: []ExclusiveResource{{Name: "rig", Tasks: []string{"A"}}},
	}
	report := Compute(single, Options{})
	if report.Completion == nil || *report.Completion != 5 {
		t.Fatalf("unconstrained completion = %v, want 5", report.Completion)
	}
	if len(report.Resources) != 1 || report.Resources[0].Completion == nil || *report.Resources[0].Completion != 5 {
		t.Fatalf("resource scenario = %+v, want completion 5", report.Resources)
	}
	byID := map[string]TaskSchedule{}
	for _, row := range report.Tasks {
		byID[row.ID] = row
	}
	if row := byID["A"]; row.Slack != 3 {
		t.Fatalf("task A slack = %d, want 3", row.Slack)
	}

	milestone := Input{
		SchemaVersion:      InputSchema,
		TimeUnit:           "day",
		Tasks:              []Task{{ID: "M", Duration: durationOf(0)}},
		ExclusiveResources: []ExclusiveResource{{Name: "gate", Tasks: []string{"M"}}},
	}
	milestoneReport := Compute(milestone, Options{})
	if milestoneReport.Completion == nil || *milestoneReport.Completion != 0 {
		t.Fatalf("milestone completion = %v, want 0", milestoneReport.Completion)
	}
	if len(milestoneReport.Resources) != 1 {
		t.Fatalf("resources = %d, want 1", len(milestoneReport.Resources))
	}
	if milestoneReport.Resources[0].Completion == nil || *milestoneReport.Resources[0].Completion != 0 {
		t.Fatalf("resource completion = %v, want 0; the scenario must carry its own zero, not lean on the top-level one", milestoneReport.Resources[0].Completion)
	}
	raw, err := json.Marshal(milestoneReport)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if !bytes.Contains(raw, []byte(`"completion":0`)) {
		t.Fatalf("the real zero must be present in the JSON: %s", raw)
	}
}

func TestMalformedDeclarationsAreNamedCumulatively(t *testing.T) {
	input := Input{
		Tasks: []Task{
			{ID: "A", Duration: durationOf(2)},
			{ID: "A", Duration: durationOf(-1)},
			{ID: "", Duration: durationOf(0)},
			{ID: "N"},
		},
		Dependencies: []Dependency{
			{From: "A", To: "Z"},
			{From: "A", To: "A"},
			{From: "C", To: "D"},
			{From: "C", To: "D"},
			{From: "", To: "A"},
		},
		WBSParents: []WBSParent{{Task: "Q", Parent: "R"}, {Task: "A", Parent: "A"}},
		ExclusiveResources: []ExclusiveResource{
			{Name: "rig", Tasks: []string{"Z", "", "A", "A"}},
			{Name: "rig", Tasks: []string{"A"}},
			{Name: "", Tasks: []string{"A"}},
		},
	}
	report := Compute(input, Options{})
	if report.Verdict != VerdictRejected {
		t.Fatalf("verdict = %s, want rejected", report.Verdict)
	}
	want := []string{
		DiagTimeUnitMissing,
		DiagTaskIDEmpty,
		DiagDuplicateTask,
		DiagDurationMissing,
		DiagDurationNegative,
		DiagDependencyEmpty,
		DiagDependencyUnknown,
		DiagSelfDependency,
		DiagDuplicateDependency,
		DiagWBSTaskUnknown,
		DiagWBSParentUnknown,
		DiagWBSParentIsSelf,
		DiagResourceNameEmpty,
		DiagResourceNameDuplicated,
		DiagResourceTaskUnknown,
		DiagResourceTaskEmpty,
		DiagResourceTaskDuplicate,
	}
	got := map[string]int{}
	for _, diagnostic := range report.Diagnostics {
		got[diagnostic.Code]++
	}
	for _, code := range want {
		if got[code] == 0 {
			t.Errorf("diagnostic %s is missing from %+v", code, report.Diagnostics)
		}
	}
	if t.Failed() {
		t.FailNow()
	}
}

// TestCompareBites feeds hand-made wrong reports to the expectation reader, so
// the comparison itself is held: a report that invents a zero completion, that
// names an extra loop member, or that splits one identifier into two entries
// must mismatch, not pass. The split-list case mutates the correct base report
// in exactly one field, so the mismatch is the split itself and not some other
// difference sneaking in.
func TestCompareBites(t *testing.T) {
	expected, err := LoadExpected(filepath.Join(fixtureDir(t), "cycle-expected.json"))
	if err != nil {
		t.Fatalf("load expected: %v", err)
	}
	zero := 0
	wrongCompletion := Report{
		SchemaVersion: ReportSchema,
		Verdict:       VerdictRejected,
		Completion:    &zero,
		Tasks:         []TaskSchedule{},
		Diagnostics:   []Diagnostic{{Code: DiagCycleInDependencies, CycleMembers: []string{"A", "B", "D"}}},
	}
	if comparison := Compare(wrongCompletion, expected); comparison.Status != "mismatch" {
		t.Fatalf("a rejected report with a zero completion must mismatch, got %s", comparison.Status)
	}
	extraMember := Report{
		SchemaVersion: ReportSchema,
		Verdict:       VerdictRejected,
		Tasks:         []TaskSchedule{},
		Diagnostics:   []Diagnostic{{Code: DiagCycleInDependencies, CycleMembers: []string{"A", "B", "C", "D"}}},
	}
	if comparison := Compare(extraMember, expected); comparison.Status != "mismatch" {
		t.Fatalf("a report naming downstream C as a member must mismatch, got %s", comparison.Status)
	}

	baseExpected, err := LoadExpected(filepath.Join(fixtureDir(t), "base-expected.json"))
	if err != nil {
		t.Fatalf("load base expected: %v", err)
	}
	baseInput, err := LoadInput(filepath.Join(fixtureDir(t), "base.json"))
	if err != nil {
		t.Fatalf("load base input: %v", err)
	}
	correct := Compute(baseInput, Options{})
	if comparison := Compare(correct, baseExpected); comparison.Status != "ok" {
		t.Fatalf("the correct report must match before the mutation: %+v", comparison.Mismatches)
	}
	folded := correct
	folded.CriticalTasks = []string{"A", "C,D"}
	comparison := Compare(folded, baseExpected)
	if comparison.Status != "mismatch" {
		t.Fatalf("a report that folds C and D into one entry must mismatch, got %s", comparison.Status)
	}
	if len(comparison.Mismatches) != 1 || comparison.Mismatches[0].Field != "criticalTasks" {
		t.Fatalf("the only mismatch must be criticalTasks, got %+v", comparison.Mismatches)
	}

	// An expectation that both fixes a completion and requires it absent is a
	// format error when read, and no report can satisfy it when compared. The
	// compared case starts from the correct cycle report and adds only the
	// Completion field to the expectation, so the contradiction itself is the
	// only mismatch — a verdict or task-count difference must not carry it.
	cycleInput, err := LoadInput(filepath.Join(fixtureDir(t), "cycle.json"))
	if err != nil {
		t.Fatalf("load cycle input: %v", err)
	}
	correctCycle := Compute(cycleInput, Options{})
	if comparison := Compare(correctCycle, expected); comparison.Status != "ok" {
		t.Fatalf("the correct cycle report must match before the mutation: %+v", comparison.Mismatches)
	}
	contradiction := expected
	contradiction.Completion = &zero
	contradictionComparison := Compare(correctCycle, contradiction)
	if contradictionComparison.Status != "mismatch" {
		t.Fatalf("a self-contradictory expectation must mismatch, got %s", contradictionComparison.Status)
	}
	if len(contradictionComparison.Mismatches) != 1 || contradictionComparison.Mismatches[0].Field != "expected:completion" {
		t.Fatalf("the only mismatch must be expected:completion, got %+v", contradictionComparison.Mismatches)
	}
	if _, err := LoadExpectedRaw([]byte(`{"schemaVersion":"tei.reference.planning-cpm-expected/v0","verdict":"rejected","completion":8,"completionAbsent":true}`)); err == nil {
		t.Fatalf("an expectation that fixes a completion and requires it absent must fail to load")
	}

	// Member-fixed expectations pair order-free within one code: the report
	// may carry the diagnostics in either array order.
	memberless := Report{
		SchemaVersion: ReportSchema,
		Verdict:       VerdictRejected,
		Tasks:         []TaskSchedule{},
		Diagnostics: []Diagnostic{
			{Code: DiagCycleInDependencies, Detail: "second", CycleMembers: []string{"C", "D"}},
			{Code: DiagCycleInDependencies, Detail: "first", CycleMembers: []string{"A", "B"}},
		},
	}
	paired := Expected{
		SchemaVersion: ExpectedSchema,
		Verdict:       VerdictRejected,
		TaskCount:     func() *int { value := 0; return &value }(),
		Diagnostics: []ExpectedDiagnostic{
			{Code: DiagCycleInDependencies, CycleMembers: []string{"B", "A"}},
			{Code: DiagCycleInDependencies},
		},
	}
	if comparison := Compare(memberless, paired); comparison.Status != "ok" {
		t.Fatalf("member-fixed expectations must pair order-free: %+v", comparison.Mismatches)
	}
}

func TestTheSameInputComputesTheSameBytes(t *testing.T) {
	dir := fixtureDir(t)
	input, err := LoadInput(filepath.Join(dir, "resource.json"))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	first, err := json.Marshal(Compute(input, Options{}))
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	second, err := json.Marshal(Compute(input, Options{}))
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if !bytes.Equal(first, second) {
		t.Fatalf("the same input produced different bytes:\n%s\n%s", first, second)
	}
	var report Report
	if err := json.Unmarshal(first, &report); err != nil {
		t.Fatalf("the report is not valid json: %v", err)
	}
	if report.SchemaVersion != ReportSchema {
		t.Fatalf("schemaVersion = %q, want %q", report.SchemaVersion, ReportSchema)
	}
}

func resourceInput(t *testing.T) Input {
	t.Helper()
	input, err := LoadInput(filepath.Join(fixtureDir(t), "resource.json"))
	if err != nil {
		t.Fatalf("load resource.json: %v", err)
	}
	return input
}
