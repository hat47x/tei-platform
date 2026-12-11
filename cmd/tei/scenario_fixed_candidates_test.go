//go:build !tei_order_only && !tei_repair_only

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"tei/internal/scenariotest"
)

// The fixed candidate fixture (testdata/model-test-cases/fixed-candidates/
// order-entry-order-line.json, blob bc6111363f8ae50f0c50d6457cbb03900526d9cb)
// is the independent Expected of the model-derived candidates. This file
// connects the SAME fixture and Expected to the existing Driver Scenario path:
// `tei scenario run` with evaluate-validations steps. No new runner, no new
// DSL, no second Expected store: the scenario JSON and the validation fixtures
// are generated at test time FROM the fixed fixture file, so the fixture stays
// the single source of the expectations.
//
// The reference application order_entry registers three validations; each
// fixture case states the rules it is about (the two positive rules for the
// single-record cases, the relation-unique rule for the relation cases). A
// scenario step must expect exactly the rules the application declares, so the
// copied Workspace's application registration is trimmed to the rules the case
// states. The rules themselves, their operators and the selected
// implementations are the reference declarations unchanged.
//
// The scenario grammar has no word for an undecided answer, by decision: a
// rule the fixture cannot decide stops the step with TEI_VALIDATION_UNDECIDED
// and cannot be expected as satisfied or not-satisfied. The fixture's
// undecided cases therefore connect as fail-closed refusals: the step is
// trimmed to the one rule the fixture marks undecided, the stated expectation
// is a placeholder the refusal fires before, and the run must stop naming
// that rule.
//
// The fixed fixture file is hashed before and after the run; the connection
// must not move the independent Expected.
const fixedFixtureSourcePath = "../../testdata/model-test-cases/fixed-candidates/order-entry-order-line.json"

type fixedFixtureFile struct {
	GeneratedData string `json:"generatedData"`
	SingleRecord  []struct {
		CaseID string            `json:"caseId"`
		Class  string            `json:"class"`
		Expect map[string]string `json:"expect"`
		Cells  []struct {
			Attribute string `json:"attribute"`
			State     string `json:"state"`
			Value     string `json:"value,omitempty"`
		} `json:"cells"`
	} `json:"singleRecordCases"`
	Relation []struct {
		CaseID     string            `json:"caseId"`
		RelationID string            `json:"relationId"`
		Subject    string            `json:"subject"`
		Class      string            `json:"class"`
		Coverage   string            `json:"coverage"`
		Expect     map[string]string `json:"expect"`
		Rows       []struct {
			Cells []struct {
				Attribute string `json:"attribute"`
				State     string `json:"state"`
				Value     string `json:"value,omitempty"`
			} `json:"cells"`
		} `json:"rows"`
	} `json:"relationCases"`
}

var stepIDRule = regexp.MustCompile(`^[a-z][a-z0-9_-]*$`)

// scenarioStepID maps a fixture case ID to a step ID the Scenario grammar
// accepts (lower case, digits, '-' and '_', no dots).
func scenarioStepID(caseID string) string {
	id := strings.ReplaceAll(caseID, ".", "-")
	if !stepIDRule.MatchString(id) {
		panic("fixture case id does not map to a Scenario step id: " + caseID)
	}
	return id
}

// trimApplicationRegistrations keeps only the `uses validation` lines that
// name one of the allowed rules. The reference declarations are unchanged;
// the copy's application registers the subset the fixture case states.
func trimApplicationRegistrations(t *testing.T, root string, allowed map[string]bool) {
	t.Helper()
	path := filepath.Join(root, "applications", "order-entry", "application.tei")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var kept []string
	for _, line := range strings.Split(string(raw), "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "uses validation ") {
			rule := strings.TrimSpace(strings.TrimPrefix(trimmed, "uses validation "))
			if !allowed[rule] {
				continue
			}
		}
		kept = append(kept, line)
	}
	if err := os.WriteFile(path, []byte(strings.Join(kept, "\n")), 0o644); err != nil {
		t.Fatal(err)
	}
}

func newScenarioDir(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "scenario")
	if err := os.MkdirAll(filepath.Join(dir, "fixtures"), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

func writeScenarioGroup(t *testing.T, dir, id, application string, steps []scenariotest.Step) string {
	t.Helper()
	scenario := scenariotest.Scenario{
		SchemaVersion: scenariotest.SchemaVersion,
		ID:            id,
		Application:   application,
		Steps:         steps,
	}
	source, err := json.Marshal(scenario)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, id+".json")
	if err := os.WriteFile(path, source, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func writeStepFixture(t *testing.T, dir string, caseID string, fixture []byte) {
	t.Helper()
	name := filepath.Join(dir, "fixtures", scenarioStepID(caseID)+".json")
	if err := os.WriteFile(name, fixture, 0o644); err != nil {
		t.Fatal(err)
	}
}

func evidenceValidations(t *testing.T, stdout string, stepID string) map[string]string {
	t.Helper()
	var answer struct {
		Evidence []struct {
			StepID            string            `json:"stepId"`
			Verified          bool              `json:"verified"`
			ValidationResults map[string]string `json:"validationResults"`
		} `json:"evidence"`
	}
	if err := json.Unmarshal([]byte(stdout), &answer); err != nil {
		t.Fatalf("decode scenario evidence: %v\n%s", err, stdout)
	}
	for _, entry := range answer.Evidence {
		if entry.StepID != stepID {
			continue
		}
		if !entry.Verified {
			t.Fatalf("step %s is not verified: %+v", stepID, entry)
		}
		return entry.ValidationResults
	}
	t.Fatalf("the evidence holds no step %s: %s", stepID, stdout)
	return nil
}

func scenarioFileSource(t *testing.T, path string) []byte {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestTheFixedCandidateFixtureRunsThroughTheDriverScenarioPath(t *testing.T) {
	fixtureBytes, err := os.ReadFile(fixedFixtureSourcePath)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(fixtureBytes)
	fixtureHashBefore := hex.EncodeToString(sum[:])
	var fixture fixedFixtureFile
	if err := json.Unmarshal(fixtureBytes, &fixture); err != nil {
		t.Fatalf("decode the fixed candidate fixture: %v", err)
	}
	if fixture.GeneratedData != "sales.order_line" || len(fixture.SingleRecord) != 7 || len(fixture.Relation) != 6 {
		t.Fatalf("the fixture shape moved: data=%s single=%d relation=%d", fixture.GeneratedData, len(fixture.SingleRecord), len(fixture.Relation))
	}

	binary := buildCLIForLifecycle(t)
	reference := filepath.Join("..", "..", "reference", "workspace")

	newWorkspace := func(allowed map[string]bool) string {
		t.Helper()
		root := filepath.Join(t.TempDir(), "workspace")
		copyTreeForDestination(t, reference, root)
		trimApplicationRegistrations(t, root, allowed)
		return root
	}

	// Decided single-record cases: the two positive rules the cases state.
	singleSteps := []scenariotest.Step{}
	singleDir := newScenarioDir(t)
	for _, c := range fixture.SingleRecord {
		if c.Class == "undecided" {
			continue
		}
		fx := scenariotest.ValidationFixture{Numbers: map[string]string{}, NumberStates: map[string]string{}, RelationKeys: []scenariotest.ValidationRelation{}}
		for _, cell := range c.Cells {
			switch cell.State {
			case "present":
				fx.Numbers[cell.Attribute] = cell.Value
			case "null":
				fx.NumberStates[cell.Attribute] = scenariotest.ValidationStateNull
			default:
				t.Fatalf("case %s: unsupported cell state %q", c.CaseID, cell.State)
			}
		}
		source, err := json.Marshal(fx)
		if err != nil {
			t.Fatal(err)
		}
		writeStepFixture(t, singleDir, c.CaseID, source)
		singleSteps = append(singleSteps, scenariotest.Step{
			ID:                scenarioStepID(c.CaseID),
			Operation:         "evaluate-validations",
			Fixture:           "fixtures/" + scenarioStepID(c.CaseID) + ".json",
			ExpectValidations: c.Expect,
		})
	}
	singleScenario := writeScenarioGroup(t, singleDir, "fixed-candidates-single", "order_entry", singleSteps)
	singleWorkspace := newWorkspace(map[string]bool{
		"sales.order_line.quantity_positive":    true,
		"sales.order_line.line_number_positive": true,
	})

	// Decided relation cases: the relation-unique rule the cases state.
	relationSteps := []scenariotest.Step{}
	relationDir := newScenarioDir(t)
	for _, c := range fixture.Relation {
		if c.Class == "undecided" {
			continue
		}
		attribute := ""
		keys := []string{}
		nullKeys := 0
		for _, row := range c.Rows {
			for _, cell := range row.Cells {
				attribute = cell.Attribute
				switch cell.State {
				case "present":
					keys = append(keys, cell.Value)
				case "null":
					nullKeys++
				default:
					t.Fatalf("case %s: unsupported relation cell state %q", c.CaseID, cell.State)
				}
			}
		}
		if attribute == "" {
			attribute = "sales.order_line.line_number"
		}
		fx := scenariotest.ValidationFixture{
			Numbers: map[string]string{},
			RelationKeys: []scenariotest.ValidationRelation{{
				Relation:  c.RelationID,
				Attribute: attribute,
				Keys:      keys,
				Coverage:  c.Coverage,
				NullKeys:  nullKeys,
			}},
		}
		source, err := json.Marshal(fx)
		if err != nil {
			t.Fatal(err)
		}
		writeStepFixture(t, relationDir, c.CaseID, source)
		relationSteps = append(relationSteps, scenariotest.Step{
			ID:                scenarioStepID(c.CaseID),
			Operation:         "evaluate-validations",
			Fixture:           "fixtures/" + scenarioStepID(c.CaseID) + ".json",
			ExpectValidations: c.Expect,
		})
	}
	relationScenario := writeScenarioGroup(t, relationDir, "fixed-candidates-relation", "order_entry", relationSteps)
	relationWorkspace := newWorkspace(map[string]bool{
		"sales.order.lines.line_number_unique": true,
	})

	// runDecidedGroup runs one decided group in a single scenario invocation
	// (the group holds no undecided step, so nothing stops it halfway) and
	// asserts every case's validation results against the fixed fixture.
	runDecidedGroup := func(scenario, workspace, group string, cases []struct {
		CaseID string            `json:"caseId"`
		Class  string            `json:"class"`
		Expect map[string]string `json:"expect"`
	}) {
		t.Helper()
		got := runCLIProcessWithStreams(t, binary, "scenario", "run",
			"-scenario", scenario, "-workspace", workspace)
		if got.code != 0 {
			t.Fatalf("%s: scenario run failed: %s%s", group, got.stdout, got.stderr)
		}
		var answer struct {
			Evidence []struct {
				StepID            string            `json:"stepId"`
				Verified          bool              `json:"verified"`
				ValidationResults map[string]string `json:"validationResults"`
			} `json:"evidence"`
		}
		if err := json.Unmarshal([]byte(got.stdout), &answer); err != nil {
			t.Fatalf("%s: decode scenario evidence: %v\n%s", group, err, got.stdout)
		}
		byStep := map[string]struct {
			Verified          bool
			ValidationResults map[string]string
		}{}
		for _, entry := range answer.Evidence {
			byStep[entry.StepID] = struct {
				Verified          bool
				ValidationResults map[string]string
			}{entry.Verified, entry.ValidationResults}
		}
		for _, c := range cases {
			stepID := scenarioStepID(c.CaseID)
			entry, found := byStep[stepID]
			if !found {
				t.Fatalf("%s: the evidence holds no step %s: %s", group, stepID, got.stdout)
			}
			if !entry.Verified {
				t.Fatalf("%s: step %s is not verified", group, stepID)
			}
			if len(entry.ValidationResults) != len(c.Expect) {
				t.Fatalf("%s: case %s answered %d rules (%v), want %d", group, c.CaseID, len(entry.ValidationResults), entry.ValidationResults, len(c.Expect))
			}
			for rule, want := range c.Expect {
				if entry.ValidationResults[rule] != want {
					t.Fatalf("%s: case %s rule %s answered %q, the fixed fixture expects %q", group, c.CaseID, rule, entry.ValidationResults[rule], want)
				}
			}
			t.Logf("%s case %s: %v", group, c.CaseID, entry.ValidationResults)
		}
	}

	// Undecided cases: the grammar cannot state undecided, so the step is
	// trimmed to the one rule the fixture marks undecided and the stated
	// expectation is a placeholder the refusal fires before. The run must
	// stop with TEI_VALIDATION_UNDECIDED naming that rule.
	runUndecided := func(caseID, rule string, fixtureJSON []byte) {
		t.Helper()
		dir := newScenarioDir(t)
		writeStepFixture(t, dir, caseID, fixtureJSON)
		scenario := writeScenarioGroup(t, dir, "fixed-candidates-undecided-"+scenarioStepID(rule), "order_entry",
			[]scenariotest.Step{{
				ID:                scenarioStepID(caseID),
				Operation:         "evaluate-validations",
				Fixture:           "fixtures/" + scenarioStepID(caseID) + ".json",
				ExpectValidations: map[string]string{rule: "satisfied"},
			}})
		workspace := newWorkspace(map[string]bool{rule: true})
		got := runCLIProcessWithStreams(t, binary, "scenario", "run",
			"-scenario", scenario, "-workspace", workspace, "-step", scenarioStepID(caseID))
		if got.code == 0 {
			t.Fatalf("case %s: the undecided expectation ran as decided: %s%s", caseID, got.stdout, got.stderr)
		}
		combined := got.stdout + got.stderr
		if !strings.Contains(combined, "TEI_VALIDATION_UNDECIDED") {
			t.Fatalf("case %s: the refusal does not name TEI_VALIDATION_UNDECIDED: %s%s", caseID, got.stdout, got.stderr)
		}
		if !strings.Contains(combined, rule) {
			t.Fatalf("case %s: the refusal does not name the undecided rule %s: %s%s", caseID, rule, got.stdout, got.stderr)
		}
		t.Logf("case %s: undecided refused fail-closed (TEI_VALIDATION_UNDECIDED names %s), as the fixture's undecided Expected requires", caseID, rule)
	}

	decidedSingle := []struct {
		CaseID string            `json:"caseId"`
		Class  string            `json:"class"`
		Expect map[string]string `json:"expect"`
	}{}
	for _, c := range fixture.SingleRecord {
		if c.Class == "undecided" {
			rule := ""
			for candidate, expected := range c.Expect {
				if expected == "undecided" {
					rule = candidate
				}
			}
			if rule == "" {
				t.Fatalf("case %s is undecided but states no undecided rule", c.CaseID)
			}
			// The undecided attribute is the cell that holds no value; the
			// rule reads it, whatever the rule id spells.
			attribute := ""
			for _, cell := range c.Cells {
				if cell.State == "null" {
					attribute = cell.Attribute
				}
			}
			if attribute == "" {
				t.Fatalf("case %s: no cell holds the undecided attribute", c.CaseID)
			}
			fx := scenariotest.ValidationFixture{Numbers: map[string]string{}, NumberStates: map[string]string{}, RelationKeys: []scenariotest.ValidationRelation{}}
			fx.NumberStates[attribute] = scenariotest.ValidationStateNull
			source, err := json.Marshal(fx)
			if err != nil {
				t.Fatal(err)
			}
			runUndecided(c.CaseID, rule, source)
			continue
		}
		decidedSingle = append(decidedSingle, struct {
			CaseID string            `json:"caseId"`
			Class  string            `json:"class"`
			Expect map[string]string `json:"expect"`
		}{c.CaseID, c.Class, c.Expect})
	}
	runDecidedGroup(singleScenario, singleWorkspace, "single", decidedSingle)
	decidedRelation := []struct {
		CaseID string            `json:"caseId"`
		Class  string            `json:"class"`
		Expect map[string]string `json:"expect"`
	}{}
	for _, c := range fixture.Relation {
		if c.Class == "undecided" {
			for rule, expected := range c.Expect {
				if expected != "undecided" {
					continue
				}
				attribute := ""
				keys := []string{}
				nullKeys := 0
				for _, row := range c.Rows {
					for _, cell := range row.Cells {
						attribute = cell.Attribute
						switch cell.State {
						case "present":
							keys = append(keys, cell.Value)
						case "null":
							nullKeys++
						}
					}
				}
				if attribute == "" {
					attribute = "sales.order_line.line_number"
				}
				fx := scenariotest.ValidationFixture{
					Numbers: map[string]string{},
					RelationKeys: []scenariotest.ValidationRelation{{
						Relation:  c.RelationID,
						Attribute: attribute,
						Keys:      keys,
						Coverage:  c.Coverage,
						NullKeys:  nullKeys,
					}},
				}
				source, err := json.Marshal(fx)
				if err != nil {
					t.Fatal(err)
				}
				runUndecided(c.CaseID, rule, source)
			}
			continue
		}
		decidedRelation = append(decidedRelation, struct {
			CaseID string            `json:"caseId"`
			Class  string            `json:"class"`
			Expect map[string]string `json:"expect"`
		}{c.CaseID, c.Class, c.Expect})
	}
	runDecidedGroup(relationScenario, relationWorkspace, "relation", decidedRelation)

	// Negative control: one expectation flipped in the generated scenario JSON
	// (never in the fixed fixture) must make the runner refuse the step.
	original := string(scenarioFileSource(t, singleScenario))
	flipped := strings.Replace(original,
		`"sales.order_line.quantity_positive":"satisfied"`,
		`"sales.order_line.quantity_positive":"not-satisfied"`, 1)
	if flipped == original {
		t.Fatalf("the negative control did not find the expectation to flip; the scenario encoding changed")
	}
	flippedPath := filepath.Join(singleDir, "flipped.json")
	if err := os.WriteFile(flippedPath, []byte(flipped), 0o644); err != nil {
		t.Fatal(err)
	}
	got := runCLIProcessWithStreams(t, binary, "scenario", "run",
		"-scenario", flippedPath, "-workspace", singleWorkspace,
		"-step", scenarioStepID("order_line.normal"))
	if got.code == 0 {
		t.Fatalf("the flipped expectation was accepted: %s%s", got.stdout, got.stderr)
	}
	if !strings.Contains(got.stdout+got.stderr, "expected=") {
		t.Fatalf("the refusal does not name the expected answer: %s%s", got.stdout, got.stderr)
	}

	// The independent Expected moved nowhere.
	after, err := os.ReadFile(fixedFixtureSourcePath)
	if err != nil {
		t.Fatal(err)
	}
	sumAfter := sha256.Sum256(after)
	if hex.EncodeToString(sumAfter[:]) != fixtureHashBefore {
		t.Fatal("the fixed fixture file changed during the scenario runs")
	}
}
