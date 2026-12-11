package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The expected values below are written from the fixture Workspace's
// declarations in testdata/model-test-cases/workspace: seven rules on one Data
// element, all derivable, and every derived answer must agree with the
// evaluator. They are not read back from the command.

const testCasesSchemaVersion = "tei.cli.model-test-cases/v0"

func runTestCases(t *testing.T, argv ...string) (int, []byte) {
	t.Helper()
	binary := sharedCLIBinary(t)
	cmd := exec.Command(binary, argv...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	code := 0
	if err := cmd.Run(); err != nil {
		if exitError, ok := err.(*exec.ExitError); ok {
			code = exitError.ExitCode()
		} else {
			t.Fatalf("run %v: %v", argv, err)
		}
	}
	return code, stdout.Bytes()
}

type testCasesAnswer struct {
	SchemaVersion string `json:"schemaVersion"`
	OK            bool   `json:"ok"`
	OKScope       string `json:"okScope"`
	Error         *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
	Workspace *struct {
		Name string `json:"name"`
	} `json:"workspace"`
	Verification *struct {
		Agrees       int `json:"agrees"`
		Disagrees    int `json:"disagrees"`
		NotDerived   int `json:"notDerived"`
		NotEvaluated int `json:"notEvaluated"`
		Evaluated    int `json:"evaluated"`
	} `json:"verification"`
	// Examples is the envelope-level authored-example summary. It is separate
	// from Verification and does not change the exit code.
	Examples *struct {
		Files        int `json:"files"`
		Tables       int `json:"tables"`
		Expectations int `json:"expectations"`
		Agrees       int `json:"agrees"`
		Mismatches   int `json:"mismatches"`
		NotChecked   int `json:"notChecked"`
	} `json:"examples"`
	// FixedCandidates is the hand-written fixed fixture comparison. Its
	// mismatches are errors and change the exit code.
	FixedCandidates *struct {
		SchemaVersion       string `json:"schemaVersion"`
		CasesExpected       int    `json:"casesExpected"`
		SingleCasesFound    int    `json:"singleCasesFound"`
		RelationCasesFound  int    `json:"relationCasesFound"`
		ExpectationsChecked int    `json:"expectationsChecked"`
		CellChecks          int    `json:"cellChecks"`
		ViolationsChecked   int    `json:"violationsChecked"`
		Agrees              int    `json:"agrees"`
		Mismatches          []struct {
			CaseID string `json:"caseId"`
			Kind   string `json:"kind"`
			Detail string `json:"detail"`
		} `json:"mismatches"`
	} `json:"fixedCandidates"`
	Result *struct {
		Datasets []struct {
			DataID string `json:"dataId"`
			Cases  []struct {
				CaseID         string   `json:"caseId"`
				Class          string   `json:"class"`
				Subject        string   `json:"subject"`
				ProcedureSteps []string `json:"procedureSteps"`
			} `json:"cases"`
			Rules        int `json:"rules"`
			RulesDerived int `json:"rulesDerived"`
		} `json:"datasets"`
		Procedures []struct {
			ProcedureID string `json:"procedureId"`
			Steps       []struct {
				ID          string   `json:"id"`
				RuleIDs     []string `json:"ruleIds"`
				UnusedRules []string `json:"rulesWithoutCase"`
			} `json:"steps"`
		} `json:"procedures"`
		Verification struct {
			Agrees    int `json:"agrees"`
			Disagrees int `json:"disagrees"`
		} `json:"verification"`
		Examples *struct {
			Files        int      `json:"files"`
			Tables       int      `json:"tables"`
			Data         []string `json:"data"`
			Expectations int      `json:"expectations"`
			Agrees       int      `json:"agrees"`
			Mismatches   int      `json:"mismatches"`
			NotChecked   int      `json:"notChecked"`
			Results      []struct {
				Code    string `json:"code"`
				Rule    string `json:"rule"`
				File    string `json:"file"`
				Line    int    `json:"line"`
				Column  int    `json:"column"`
				Message string `json:"message"`
			} `json:"results"`
		} `json:"examples"`
		RelationDatasets []struct {
			DataID     string `json:"dataId"`
			RelationID string `json:"relationId"`
			Subject    string `json:"subject"`
			Cases      []struct {
				CaseID       string        `json:"caseId"`
				Class        string        `json:"class"`
				Coverage     string        `json:"coverage"`
				Rows         []interface{} `json:"rows"`
				Expectations []struct {
					RuleID   string `json:"ruleId"`
					Expected string `json:"expected"`
				} `json:"expectations"`
			} `json:"cases"`
		} `json:"relationDatasets"`
		Coverage struct {
			Cases                   int `json:"cases"`
			Rules                   int `json:"rules"`
			RulesDerived            int `json:"rulesDerived"`
			ExampleFiles            int `json:"exampleFiles"`
			Examples                int `json:"examples"`
			ExampleExpectations     int `json:"exampleExpectations"`
			ExampleAgrees           int `json:"exampleAgrees"`
			ExampleMismatches       int `json:"exampleMismatches"`
			ExampleNotChecked       int `json:"exampleNotChecked"`
			RelationRules           int `json:"relationRules"`
			RelationRulesDerived    int `json:"relationRulesDerived"`
			RelationRulesNotDerived int `json:"relationRulesNotDerived"`
			RelationCases           int `json:"relationCases"`
		} `json:"coverage"`
		Findings []struct {
			Code    string `json:"code"`
			Subject string `json:"subject"`
		} `json:"findings"`
		NotCovered      []string `json:"notCovered"`
		AuthorityLimits []string `json:"authorityLimits"`
	} `json:"result"`
}

func decodeTestCasesAnswer(t *testing.T, stdout []byte) testCasesAnswer {
	t.Helper()
	var answer testCasesAnswer
	if err := json.Unmarshal(stdout, &answer); err != nil {
		t.Fatalf("decode answer: %v\n%s", err, stdout)
	}
	return answer
}

func TestTestCasesCommandDerivesAndVerifies(t *testing.T) {
	fixture := filepath.Join("..", "..", "testdata", "model-test-cases", "workspace")
	code, stdout := runTestCases(t, "test-cases", "-workspace", fixture)
	if code != 0 {
		t.Fatalf("exit = %d, want 0\n%s", code, stdout)
	}
	answer := decodeTestCasesAnswer(t, stdout)
	if answer.SchemaVersion != testCasesSchemaVersion {
		t.Fatalf("schemaVersion = %q", answer.SchemaVersion)
	}
	if !answer.OK || answer.OKScope != "candidates-produced-only" {
		t.Fatalf("ok = %v scope = %q", answer.OK, answer.OKScope)
	}
	if answer.Result == nil || len(answer.Result.Datasets) != 1 {
		t.Fatalf("result = %+v", answer.Result)
	}
	dataset := answer.Result.Datasets[0]
	if dataset.DataID != "cases.order_line" {
		t.Fatalf("dataId = %q", dataset.DataID)
	}
	// 7 rules on this Data element, all derivable, and every derived answer
	// agreed with the evaluator.
	if answer.Result.Coverage.Rules != 7 || answer.Result.Coverage.RulesDerived != 7 {
		t.Fatalf("rules = %d derived = %d, want 7/7", answer.Result.Coverage.Rules, answer.Result.Coverage.RulesDerived)
	}
	if answer.Result.Verification.Disagrees != 0 {
		t.Fatalf("disagrees = %d", answer.Result.Verification.Disagrees)
	}
	if answer.Result.Verification.Agrees == 0 {
		t.Fatal("no derived answer was verified")
	}
	// The four classes are emitted, so a reader can tell a boundary from a
	// counterexample.
	classes := map[string]bool{}
	for _, c := range dataset.Cases {
		classes[c.Class] = true
	}
	for _, want := range []string{"normal", "boundary", "abnormal", "undecided"} {
		if !classes[want] {
			t.Errorf("no %s case was emitted", want)
		}
	}
	// The declarations the model does not state as a rule are named: the
	// quantity has only the greater-than-zero rule, and the note declares a
	// max-length that no rule evaluates.
	seen := map[string]bool{}
	for _, finding := range answer.Result.Findings {
		seen[finding.Code] = true
	}
	for _, want := range []string{"VALUE_RANGE_NOT_DECLARED", "MAX_LENGTH_WITHOUT_RULE"} {
		if !seen[want] {
			t.Errorf("finding %s was not reported", want)
		}
	}
	// The answer states what it does not judge.
	if len(answer.Result.NotCovered) == 0 || len(answer.Result.AuthorityLimits) == 0 {
		t.Fatalf("notCovered = %v authorityLimits = %v", answer.Result.NotCovered, answer.Result.AuthorityLimits)
	}
}

func TestTestCasesCommandRefusesAMissingWorkspace(t *testing.T) {
	code, stdout := runTestCases(t, "test-cases")
	if code != 2 {
		t.Fatalf("exit = %d, want 2", code)
	}
	answer := decodeTestCasesAnswer(t, stdout)
	if answer.Error == nil || answer.Error.Code != "INVALID_ARGUMENT" {
		t.Fatalf("error = %+v", answer.Error)
	}
}

func TestTestCasesCommandReportsAnUnreadableWorkspace(t *testing.T) {
	code, stdout := runTestCases(t, "test-cases", "-workspace", filepath.Join(t.TempDir(), "does-not-exist"))
	if code != 2 {
		t.Fatalf("exit = %d, want 2", code)
	}
	answer := decodeTestCasesAnswer(t, stdout)
	if answer.Error == nil || answer.Error.Code != "WORKSPACE_LOAD_FAILED" {
		t.Fatalf("error = %+v", answer.Error)
	}
}

func TestTestCasesHelpNamesItselfWithoutPointingAtTheCatalogue(t *testing.T) {
	code, stdout := runTestCases(t, "test-cases", "-h")
	if code != 0 {
		t.Fatalf("exit = %d, want 0", code)
	}
	help := string(stdout)
	if !strings.Contains(help, "test-cases") {
		t.Fatalf("help does not name the command:\n%s", help)
	}
	if strings.Contains(help, "run `tei commands` for the advertised commands") {
		t.Fatalf("help points at a catalogue that omits the command:\n%s", help)
	}
	if !strings.Contains(help, "-workspace") {
		t.Fatalf("help does not describe -workspace:\n%s", help)
	}
}

func TestTestCasesCommandLinksProcedureSteps(t *testing.T) {
	workspace := filepath.Join("..", "..", "reference", "workspace")
	procedure := filepath.Join("..", "..", "reference", "business-system-design", "order-acceptance-business-procedure.json")
	code, stdout := runTestCases(t, "test-cases", "-workspace", workspace, "-procedure", procedure)
	if code != 0 {
		t.Fatalf("exit = %d, want 0\n%s", code, stdout)
	}
	answer := decodeTestCasesAnswer(t, stdout)
	if answer.Result == nil || len(answer.Result.Procedures) != 1 {
		t.Fatalf("procedures = %+v", answer.Result)
	}
	// The reference procedure names the quantity rule at step BP-A04.
	linked := false
	for _, dataset := range answer.Result.Datasets {
		for _, c := range dataset.Cases {
			for _, step := range c.ProcedureSteps {
				if step == "BP-A04" {
					linked = true
				}
			}
		}
	}
	if !linked {
		t.Fatal("the procedure step that names the quantity rule was not linked to any case")
	}
	// A procedure branch states an outcome the model does not link to a rule
	// answer, so the answer names it instead of claiming the case exercises it.
	branchFindings := 0
	stepFindings := 0
	for _, finding := range answer.Result.Findings {
		switch finding.Code {
		case "PROCEDURE_BRANCH_NOT_LINKED_TO_RULE":
			branchFindings++
		case "PROCEDURE_STEP_RULE_WITHOUT_CASE":
			stepFindings++
		}
	}
	if branchFindings == 0 {
		t.Fatalf("no procedure branch finding: %+v", answer.Result.Findings)
	}
	// The quantity rule is derived, so no step names a rule without a case.
	if stepFindings != 0 {
		t.Fatalf("step-without-case findings = %d, want 0", stepFindings)
	}
}

func TestTestCasesCommandReportsAnUnreadableProcedure(t *testing.T) {
	workspace := filepath.Join("..", "..", "reference", "workspace")
	code, stdout := runTestCases(t, "test-cases", "-workspace", workspace, "-procedure", filepath.Join(t.TempDir(), "missing.json"))
	if code != 2 {
		t.Fatalf("exit = %d, want 2", code)
	}
	answer := decodeTestCasesAnswer(t, stdout)
	if answer.Error == nil || answer.Error.Code != "PROCEDURE_LOAD_FAILED" {
		t.Fatalf("error = %+v", answer.Error)
	}
}

func TestTestCasesCommandRefusesAPositionalArgument(t *testing.T) {
	// A positional argument stops the flag parse, and a flag written after it
	// would be silently ignored. The command refuses the shape instead.
	fixture := filepath.Join("..", "..", "testdata", "model-test-cases", "workspace")
	code, stdout := runTestCases(t, "test-cases", "-workspace", fixture, "stray", "-procedure", "ignored.json")
	if code != 2 {
		t.Fatalf("exit = %d, want 2", code)
	}
	answer := decodeTestCasesAnswer(t, stdout)
	if answer.Error == nil || answer.Error.Code != "INVALID_ARGUMENT" {
		t.Fatalf("error = %+v", answer.Error)
	}
}

func TestTestCasesCommandReportsAContradictoryModel(t *testing.T) {
	// Two rules state disjoint ranges on one attribute. The answer names the
	// contradiction and its own generated answers cannot be counted as
	// verified: the command exits 1 while the candidate set was produced.
	fixture := filepath.Join("..", "..", "testdata", "model-test-cases", "contradiction")
	code, stdout := runTestCases(t, "test-cases", "-workspace", fixture)
	if code != 1 {
		t.Fatalf("exit = %d, want 1\n%s", code, stdout)
	}
	answer := decodeTestCasesAnswer(t, stdout)
	if !answer.OK || answer.OKScope != "candidates-produced-only" {
		t.Fatalf("ok = %v scope = %q", answer.OK, answer.OKScope)
	}
	if answer.Result == nil || answer.Verification == nil {
		t.Fatalf("result/verification missing: %+v", answer.Result)
	}
	if answer.Verification.Disagrees == 0 {
		t.Fatal("no disagreement was reported for the contradiction")
	}
	codes := map[string]bool{}
	for _, finding := range answer.Result.Findings {
		codes[finding.Code] = true
	}
	for _, want := range []string{"DECLARED_CONSTRAINTS_CONFLICT", "VERIFICATION_DISAGREES"} {
		if !codes[want] {
			t.Errorf("finding %s was not reported", want)
		}
	}
}

func TestTestCasesCommandNamesAForeignProcedureSchema(t *testing.T) {
	workspace := filepath.Join("..", "..", "reference", "workspace")
	foreign := filepath.Join(t.TempDir(), "foreign.json")
	if err := os.WriteFile(foreign, []byte(`{"schemaVersion":"another-schema/v0"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	code, stdout := runTestCases(t, "test-cases", "-workspace", workspace, "-procedure", foreign)
	if code != 2 {
		t.Fatalf("exit = %d, want 2", code)
	}
	answer := decodeTestCasesAnswer(t, stdout)
	if answer.Error == nil || answer.Error.Code != "PROCEDURE_SCHEMA_UNSUPPORTED" {
		t.Fatalf("error = %+v", answer.Error)
	}
}

func TestTestCasesCommandReportsTheAuthoredExampleBaseline(t *testing.T) {
	fixture := filepath.Join("..", "..", "testdata", "model-test-cases", "example-mismatch")
	code, stdout := runTestCases(t, "test-cases", "-workspace", fixture)
	if code != 0 {
		t.Fatalf("exit = %d, want 0 (an authored mismatch is a warning, not a generation failure)\n%s", code, stdout)
	}
	answer := decodeTestCasesAnswer(t, stdout)
	if answer.Result == nil || answer.Result.Examples == nil {
		t.Fatalf("examples section missing: %+v", answer.Result)
	}
	// One correct row and one deliberately wrong row: the wrong row is the
	// author's expectation against the evaluator, reported separately from the
	// generated cases.
	if answer.Result.Examples.Files != 1 || answer.Result.Examples.Tables != 1 {
		t.Fatalf("examples files/tables = %+v", answer.Result.Examples)
	}
	if answer.Result.Examples.Mismatches != 1 || answer.Result.Examples.Agrees != 1 {
		t.Fatalf("examples = %+v", answer.Result.Examples)
	}
	if len(answer.Result.Examples.Results) != 1 || answer.Result.Examples.Results[0].Line != 11 {
		t.Fatalf("example result position does not name the disagreeing row: %+v", answer.Result.Examples.Results)
	}
	if answer.Result.Coverage.ExampleMismatches != 1 || answer.Result.Coverage.ExampleFiles != 1 {
		t.Fatalf("coverage example fields = %+v", answer.Result.Coverage)
	}
	// The envelope carries the same counts without parsing the result.
	if answer.Examples == nil || answer.Examples.Mismatches != 1 || answer.Examples.Tables != 1 {
		t.Fatalf("envelope examples = %+v", answer.Examples)
	}
	// The exit code reports the generated cases' verification: an authored
	// mismatch is a warning and does not turn the run into a failure.
	if answer.Verification == nil || answer.Verification.Disagrees != 0 {
		t.Fatalf("verification = %+v", answer.Verification)
	}
	codes := map[string]bool{}
	for _, finding := range answer.Result.Findings {
		codes[finding.Code] = true
	}
	if !codes["RULE_EXAMPLE_MISMATCH"] {
		t.Fatalf("no RULE_EXAMPLE_MISMATCH finding: %+v", answer.Result.Findings)
	}
}

func TestTestCasesCommandReportsAnUncheckedAuthorExample(t *testing.T) {
	fixture := filepath.Join("..", "..", "testdata", "model-test-cases", "example-unchecked")
	code, stdout := runTestCases(t, "test-cases", "-workspace", fixture)
	if code != 0 {
		t.Fatalf("exit = %d, want 0 (an unchecked authored example is a warning)\n%s", code, stdout)
	}
	answer := decodeTestCasesAnswer(t, stdout)
	if answer.Examples == nil {
		t.Fatalf("envelope examples missing: %+v", answer.Result)
	}
	if answer.Examples.NotChecked != 1 || answer.Examples.Mismatches != 0 || answer.Examples.Agrees != 0 {
		t.Fatalf("envelope examples = %+v", answer.Examples)
	}
	if answer.Result == nil || answer.Result.Examples == nil || answer.Result.Examples.NotChecked != 1 {
		t.Fatalf("result examples = %+v", answer.Result)
	}
	codes := map[string]bool{}
	for _, finding := range answer.Result.Findings {
		codes[finding.Code] = true
	}
	if !codes["RULE_EXAMPLE_NOT_CHECKED"] {
		t.Fatalf("no RULE_EXAMPLE_NOT_CHECKED finding: %+v", answer.Result.Findings)
	}
}

func TestTestCasesCommandGeneratesRelationCasesForTheReferenceModel(t *testing.T) {
	// The reference Workspace declares one relation-unique rule over
	// sales.order.lines. Its answer cannot be stated by one record, so it is
	// produced as a row-set dataset and verified by the three-valued row
	// evaluator; the answer must not count it as a single-record case.
	workspacePath := filepath.Join("..", "..", "reference", "workspace")
	code, stdout := runTestCases(t, "test-cases", "-workspace", workspacePath)
	if code != 0 {
		t.Fatalf("exit = %d, want 0\n%s", code, stdout)
	}
	answer := decodeTestCasesAnswer(t, stdout)
	if answer.Result == nil {
		t.Fatal("result missing")
	}
	if len(answer.Result.RelationDatasets) != 1 {
		t.Fatalf("relationDatasets = %+v", answer.Result.RelationDatasets)
	}
	dataset := answer.Result.RelationDatasets[0]
	if dataset.RelationID != "sales.order.lines" || dataset.DataID != "sales.order_line" {
		t.Fatalf("dataset = %+v", dataset)
	}
	if dataset.Subject != "sales.order.lines.line_number_unique" {
		t.Fatalf("subject = %q", dataset.Subject)
	}
	// Three distinct rows, a duplicate, an empty relation, two nulls, a
	// partial read without a duplicate and a partial read with one.
	if len(dataset.Cases) != 6 {
		t.Fatalf("cases = %d, want 6", len(dataset.Cases))
	}
	if answer.Result.Coverage.RelationRules != 1 || answer.Result.Coverage.RelationRulesDerived != 1 {
		t.Fatalf("relation rule coverage = %+v", answer.Result.Coverage)
	}
	if answer.Result.Coverage.RelationCases != 6 {
		t.Fatalf("relationCases = %d, want 6", answer.Result.Coverage.RelationCases)
	}
	if answer.Result.Coverage.Rules != 2 {
		// Two remaining single-record rules; the relation rule is counted in
		// the relation fields, not added to the per-Data rule count.
		t.Fatalf("single-record rules = %d, want 2", answer.Result.Coverage.Rules)
	}
	if answer.Verification == nil || answer.Verification.Disagrees != 0 {
		t.Fatalf("verification = %+v", answer.Verification)
	}
	// Classes and derived answers: the normal and empty-row cases hold, two
	// duplicate row sets are refuted, and two reads that leave the question open
	// are undecided.
	classes := map[string]int{}
	expected := map[string]int{}
	for _, relationCase := range dataset.Cases {
		classes[relationCase.Class]++
		if len(relationCase.Expectations) != 1 {
			t.Fatalf("case %s has %d expectations", relationCase.CaseID, len(relationCase.Expectations))
		}
		expected[relationCase.Expectations[0].Expected]++
	}
	if classes["normal"] != 1 || classes["boundary"] != 1 || classes["abnormal"] != 2 || classes["undecided"] != 2 {
		t.Fatalf("class counts = %v", classes)
	}
	if expected["satisfied"] != 2 || expected["not-satisfied"] != 2 || expected["undecided"] != 2 {
		t.Fatalf("expected counts = %v", expected)
	}
}

// fixedCandidateFixturePath is the hand-written fixture beside reference
// Workspace's generated candidates. The expectations in the file were written
// from the declarations, not copied from the command's output.
const fixedCandidateFixturePath = "../../testdata/model-test-cases/fixed-candidates/order-entry-order-line.json"

// TestTestCasesCommandComparesTheHandWrittenFixedCandidates pins the P0-B
// entry: the same candidates that are derived are compared with a finite fixture
// whose answers a person wrote, and the counts make the comparison non-vacuous.
func TestTestCasesCommandComparesTheHandWrittenFixedCandidates(t *testing.T) {
	workspacePath := filepath.Join("..", "..", "reference", "workspace")
	code, stdout := runTestCases(t, "test-cases", "-workspace", workspacePath,
		"-fixed-candidates", fixedCandidateFixturePath)
	if code != 0 {
		t.Fatalf("exit = %d, want 0\n%s", code, stdout)
	}
	answer := decodeTestCasesAnswer(t, stdout)
	if answer.FixedCandidates == nil {
		t.Fatalf("the answer carries no fixedCandidates: %s", stdout)
	}
	candidates := answer.FixedCandidates
	if candidates.SchemaVersion != "tei.modelcases.fixed-candidate-fixture/v0" {
		t.Fatalf("schemaVersion = %q", candidates.SchemaVersion)
	}
	if candidates.CasesExpected != 13 || candidates.SingleCasesFound != 7 || candidates.RelationCasesFound != 6 {
		t.Fatalf("fixed candidates = %+v; want 7 single and 6 relation candidates", candidates)
	}
	if candidates.ExpectationsChecked != 20 {
		t.Fatalf("expectationsChecked = %d, want 20", candidates.ExpectationsChecked)
	}
	if candidates.CellChecks == 0 || candidates.ViolationsChecked == 0 {
		t.Fatalf("the fixture compares no cells or no violation: %+v", candidates)
	}
	if len(candidates.Mismatches) != 0 || candidates.Agrees == 0 {
		t.Fatalf("mismatches = %+v agrees = %d", candidates.Mismatches, candidates.Agrees)
	}
	// The generated-case verification is still reported separately.
	if answer.Verification == nil || answer.Verification.Disagrees != 0 || answer.Verification.Agrees != 20 {
		t.Fatalf("verification = %+v", answer.Verification)
	}
}

// TestTestCasesCommandRefusesAFixedCandidateAnswerThatChanged is the
// answer-mutation control through the CLI: flipping one hand-written answer
// leaves the command at 1 and names the mismatch, while the generated-case
// verification still agrees.
func TestTestCasesCommandRefusesAFixedCandidateAnswerThatChanged(t *testing.T) {
	raw, err := os.ReadFile(fixedCandidateFixturePath)
	if err != nil {
		t.Fatal(err)
	}
	const original = `"sales.order_line.line_number_positive": "satisfied",
        "sales.order_line.quantity_positive": "satisfied"`
	const mutated = `"sales.order_line.line_number_positive": "not-satisfied",
        "sales.order_line.quantity_positive": "satisfied"`
	if !strings.Contains(string(raw), original) {
		t.Fatalf("the fixture no longer holds the answer this test changes:\n%s", raw)
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "mutated.json")
	if err := os.WriteFile(path, []byte(strings.Replace(string(raw), original, mutated, 1)), 0o644); err != nil {
		t.Fatal(err)
	}

	workspacePath := filepath.Join("..", "..", "reference", "workspace")
	code, stdout := runTestCases(t, "test-cases", "-workspace", workspacePath,
		"-fixed-candidates", path)
	if code != 1 {
		t.Fatalf("exit = %d, want 1 for a mismatched fixed fixture\n%s", code, stdout)
	}
	answer := decodeTestCasesAnswer(t, stdout)
	if answer.FixedCandidates == nil || len(answer.FixedCandidates.Mismatches) == 0 {
		t.Fatalf("the mismatch is not in the answer: %s", stdout)
	}
	// The mismatch is reported as the error it is, and the generated-case
	// verification is not re-labelled as failed: the two baselines stay
	// separate.
	found := false
	for _, finding := range answer.Result.Findings {
		if finding.Code == "FIXED_CANDIDATE_MISMATCH" {
			found = true
		}
	}
	if !found {
		t.Fatalf("no FIXED_CANDIDATE_MISMATCH finding: %s", stdout)
	}
	if answer.Verification == nil || answer.Verification.Agrees != 20 || answer.Verification.Disagrees != 0 {
		t.Fatalf("the generated-case verification moved: %+v", answer.Verification)
	}
}

// TestTestCasesCommandRefusesAnEmptyFixedCandidateFixture is the empty
// control: a fixture that names no case proves nothing and must not be counted
// as agreement.
func TestTestCasesCommandRefusesAnEmptyFixedCandidateFixture(t *testing.T) {
	path := filepath.Join(t.TempDir(), "empty.json")
	raw := `{"schemaVersion":"tei.modelcases.fixed-candidate-fixture/v0","about":"empty control","workspace":"reference/workspace","generatedData":"sales.order_line","attributeOrder":["sales.order_line.line_number"]}`
	if err := os.WriteFile(path, []byte(raw), 0o644); err != nil {
		t.Fatal(err)
	}
	workspacePath := filepath.Join("..", "..", "reference", "workspace")
	code, stdout := runTestCases(t, "test-cases", "-workspace", workspacePath,
		"-fixed-candidates", path)
	if code != 1 {
		t.Fatalf("exit = %d, want 1 for an empty fixture\n%s", code, stdout)
	}
	answer := decodeTestCasesAnswer(t, stdout)
	found := false
	for _, finding := range answer.Result.Findings {
		if finding.Code == "FIXED_CANDIDATE_FIXTURE_EMPTY" {
			found = true
		}
	}
	if !found {
		t.Fatalf("no FIXED_CANDIDATE_FIXTURE_EMPTY finding: %s", stdout)
	}
}

// TestTestCasesCommandRefusesAnUnreadableFixedCandidateFixture checks the
// boundary: a fixture that cannot be read is an argument failure, not a
// comparison with nothing.
func TestTestCasesCommandRefusesAnUnreadableFixedCandidateFixture(t *testing.T) {
	workspacePath := filepath.Join("..", "..", "reference", "workspace")
	code, stdout := runTestCases(t, "test-cases", "-workspace", workspacePath,
		"-fixed-candidates", filepath.Join(t.TempDir(), "missing.json"))
	if code != 2 {
		t.Fatalf("exit = %d, want 2\n%s", code, stdout)
	}
	answer := decodeTestCasesAnswer(t, stdout)
	if answer.Error == nil || answer.Error.Code != "FIXED_CANDIDATE_FIXTURE_INVALID" {
		t.Fatalf("error = %+v", answer.Error)
	}
}
