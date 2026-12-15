package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"tei/internal/codegen/inputrecord"
	"tei/internal/semantic"
	"tei/internal/targetgen"
	"tei/internal/workspace"
)

// targetExamplesBoundary states the limit of an example verification: the
// executable this run built was asked with the records the Workspace's own
// example tables state, and compared with the answers those tables expect. It
// is not Owner acceptance, conformance or execution authority, and an
// expectation that could not be asked is not agreement.
const targetExamplesBoundary = "the executable built in this run was asked with the Workspace's example records and compared with the answers those examples expect; expectations that could not be asked are not agreement, and this is not Owner acceptance, conformance or execution authority"

// targetExampleNotChecked is one expectation this run could not ask.
type targetExampleNotChecked struct {
	// File is the example document the expectation is written in.
	File string `json:"file"`
	// Rule is the Rule the example expects an answer of.
	Rule string `json:"rule"`
	// Reason names why the expectation was not asked: the Rule was not lowered
	// into this application, or it is about all the rows rather than one
	// record.
	Reason string `json:"reason"`
}

// targetExamplesFailedBoundary states the limit of a failed example
// verification: the executable did not answer the Workspace's examples, so the
// generation was not published.
const targetExamplesFailedBoundary = "the rules were lowered and built, but the executable did not answer the Workspace's examples; the generation was not published"

// targetExampleReport is the example verification part of a target result.
type targetExampleReport struct {
	// Cases holds each example row that was asked, in the order the examples
	// are written. A case's expectations come from the Workspace's tables.
	Cases []targetgen.VerificationCaseResult `json:"cases"`
	// Agreeing and NotAgreeing count the cases.
	Agreeing    int `json:"agreeing"`
	NotAgreeing int `json:"notAgreeing"`
	// NotChecked lists the expectations this run could not ask. They are not
	// agreement: the caller sees what remains unchecked rather than being told
	// every example was verified.
	NotChecked []targetExampleNotChecked `json:"notChecked,omitempty"`
	Boundary   string                    `json:"boundary"`
}

// passed reports whether every case that was asked agreed.
func (r targetExampleReport) passed() bool {
	return r.NotAgreeing == 0 && len(r.Cases) != 0
}

// buildExampleCases turns the Workspace's example tables into verification
// cases for the Rules this run lowered.
//
// One case is one example row: the table states the record's values and the
// answers it expects for that row, so the executable is asked once per row
// rather than once per expectation. An expectation about all the rows cannot
// be asked of an application that reads one record, and a Rule this run did
// not lower is not part of the application; both are reported as not checked
// with their reason.
//
// A column the table does not have is not fetched, an empty cell is a record
// that holds no value, and the word for "not read" is not fetched: the record
// is written the way the rule example reader reads the same table.
func buildExampleCases(loaded workspace.Result, rules []targetgen.Rule) (targetgen.VerificationCases, []targetExampleNotChecked) {
	lowered := make(map[string]bool, len(rules))
	for _, rule := range rules {
		lowered[rule.ID] = true
	}
	var notChecked []targetExampleNotChecked
	var cases targetgen.VerificationCases
	for _, example := range loaded.RuleExamples {
		byRow := map[int]map[string]string{}
		for _, expectation := range example.Expectations {
			ruleID := string(expectation.Rule)
			if !lowered[ruleID] {
				notChecked = append(notChecked, targetExampleNotChecked{
					File: example.File, Rule: ruleID,
					Reason: "the Rule was not lowered into this application",
				})
				continue
			}
			if expectation.Row < 0 {
				notChecked = append(notChecked, targetExampleNotChecked{
					File: example.File, Rule: ruleID,
					Reason: "the Rule is about all the rows, and this application answers one record",
				})
				continue
			}
			if byRow[expectation.Row] == nil {
				byRow[expectation.Row] = map[string]string{}
			}
			byRow[expectation.Row][ruleID] = string(expectation.Expect)
		}
		rows := make([]int, 0, len(byRow))
		for row := range byRow {
			rows = append(rows, row)
		}
		sortInts(rows)
		for _, row := range rows {
			if row < 0 || row >= len(example.Rows) {
				continue
			}
			cases.Cases = append(cases.Cases, targetgen.VerificationCase{
				Name:   fmt.Sprintf("%s row %d", example.File, row+1),
				Record: exampleRecord(example, row),
				Expect: byRow[row],
			})
		}
	}
	return cases, notChecked
}

// exampleRecord writes one example row as the record the generated application
// reads.
func exampleRecord(example workspace.RuleExample, row int) map[string]*string {
	record := make(map[string]*string, len(example.Items))
	for column, item := range example.Items {
		text := example.Rows[row][column].Text
		if semantic.IsOperatorCaseNotFetchedWord(text) {
			// The cell states the value was not read; the application reads a
			// missing key as not fetched, which is that state.
			continue
		}
		if text == "" {
			// An empty cell is a record that holds no value, which the
			// application holds as null rather than as a missing key.
			record[string(item.Attribute)] = nil
			continue
		}
		value := text
		record[string(item.Attribute)] = &value
	}
	return record
}

// reportExamples runs the built executable on every example case and projects
// the result.
func reportExamples(loaded workspace.Result, rules []targetgen.Rule, run func([]byte) (map[string]string, error)) (targetgen.VerificationResult, []targetExampleNotChecked, error) {
	cases, notChecked := buildExampleCases(loaded, rules)
	if len(cases.Cases) == 0 {
		return targetgen.VerificationResult{}, notChecked, fmt.Errorf("the Workspace's example tables state no record an application built from this run's Rules could answer")
	}
	verified, err := targetgen.VerifyCases(rules, run, cases)
	if err != nil {
		return targetgen.VerificationResult{}, notChecked, err
	}
	return verified, notChecked, nil
}

// The example tables can be in files other than the Rule declarations.
// Compare the managed revision as well as the manifest and the selected Rules.
// This checks two observations, not an atomic read or a generation attempt.
func checkTargetExampleInputs(root string, loaded workspace.Result, app targetgen.Application) error {
	ids := make([]string, len(app.Rules))
	for i, rule := range app.Rules {
		ids[i] = rule.ID
	}
	observed, err := inputrecord.ObserveRules(loaded, root, ids)
	if err != nil {
		return fmt.Errorf("cannot confirm the Workspace inputs for the examples; no example rows were run")
	}
	if observed.Workspace != app.Input.Workspace || observed.SourceRevision != app.Input.SourceRevision ||
		!slices.Equal(observed.Rules, app.Input.Rules) {
		return fmt.Errorf("the Workspace inputs for the examples differ from the generation; no example rows were run")
	}
	return nil
}

// verifyExamplesWithBuiltApplication runs the executable this run built on the
// Workspace's example records, from a scratch directory beside the output
// directory. The generation itself is not touched.
func verifyExamplesWithBuiltApplication(cli targetCLIArgs, binary []byte, loaded workspace.Result, app targetgen.Application) (targetgen.VerificationResult, []targetExampleNotChecked, error) {
	if err := checkTargetExampleInputs(cli.workspace, loaded, app); err != nil {
		return targetgen.VerificationResult{}, nil, err
	}
	if len(binary) == 0 {
		return targetgen.VerificationResult{}, nil, fmt.Errorf("example verification needs the executable the build produced, and the build produced none")
	}
	absoluteParent, err := filepath.Abs(filepath.Dir(filepath.Clean(cli.out)))
	if err != nil {
		return targetgen.VerificationResult{}, nil, fmt.Errorf("resolve the directory for the example verification: %w", err)
	}
	dir, err := os.MkdirTemp(absoluteParent, ".tei-target-examples-")
	if err != nil {
		return targetgen.VerificationResult{}, nil, fmt.Errorf("make a directory for the example verification: %w", err)
	}
	defer os.RemoveAll(dir)
	run, err := builtApplicationRunner(dir, binary)
	if err != nil {
		return targetgen.VerificationResult{}, nil, err
	}
	return reportExamples(loaded, app.Rules, run)
}

// sortInts sorts a small slice of row indexes.
func sortInts(values []int) {
	for i := 1; i < len(values); i++ {
		for j := i; j > 0 && values[j] < values[j-1]; j-- {
			values[j], values[j-1] = values[j-1], values[j]
		}
	}
}

// targetResultBoundary selects the boundary of a successful result: a
// placement describes a Host directory, an example verification describes the
// Workspace's own expectations, and any other publication describes the
// generated output directory.
func targetResultBoundary(place, verifyExamples bool) string {
	switch {
	case place:
		return targetPlacementBoundary
	case verifyExamples:
		return targetExamplesBoundary
	default:
		return targetBoundary
	}
}
