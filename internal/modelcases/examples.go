package modelcases

import (
	"fmt"
	"sort"

	"tei/internal/core"
	"tei/internal/operations"
	"tei/internal/semantic/validationeval"
	"tei/internal/workspace"
)

// ExampleCompare is one authored example expectation the evaluator did not
// agree with, or could not be asked about.
type ExampleCompare struct {
	// File is the Workspace-relative Source that states the expectation.
	File string `json:"file,omitempty"`
	// Rule is the rule whose answer the example expects.
	Rule string `json:"rule,omitempty"`
	// Line and Column are where the expected answer is written, so a table
	// with several rows says which row disagreed instead of only which rule.
	Line   int `json:"line,omitempty"`
	Column int `json:"column,omitempty"`
	// Code is the checker's word for this result.
	Code    string `json:"code"`
	Message string `json:"message"`
}

// ExampleBaseline is the comparison of the Workspace's authored example tables
// with the running evaluator.
//
// It is deliberately separate from the generated cases' verification: an
// authored example is a hand-written baseline, and its answer is checked against
// the evaluator, not against this generator. A disagreement means the author's
// expectation and the evaluator disagree; which of the two is wrong is a
// person's decision.
type ExampleBaseline struct {
	// Files is the number of documents that hold example tables and Tables is
	// the number of tables: one document may write several tables.
	Files        int      `json:"files"`
	Tables       int      `json:"tables"`
	Data         []string `json:"data,omitempty"`
	Expectations int      `json:"expectations"`
	// Agrees is the number of expectations the evaluator confirmed. It is
	// Expectations minus the mismatches and the ones nobody could ask.
	Agrees     int `json:"agrees"`
	Mismatches int `json:"mismatches"`
	NotChecked int `json:"notChecked"`
	// Results lists the expectations that did not agree or were not checked.
	// An empty list means every authored expectation was checked and agreed.
	Results []ExampleCompare `json:"results"`
}

// compareAuthoredExamples asks the evaluator about every expectation the
// Workspace's authored example tables state, through the same checker
// `tei validate` uses. The answers are reported in the answer's own section
// rather than folded into the generated cases' verification.
func compareAuthoredExamples(loaded workspace.Result, available []validationeval.NamedImplementation) (*ExampleBaseline, []Finding, error) {
	if len(loaded.RuleExamples) == 0 {
		return nil, nil, nil
	}
	files := map[string]bool{}
	baseline := &ExampleBaseline{
		Tables:  len(loaded.RuleExamples),
		Data:    exampleDataIDs(loaded),
		Results: []ExampleCompare{},
	}
	for _, example := range loaded.RuleExamples {
		files[example.File] = true
		baseline.Expectations += len(example.Expectations)
	}
	baseline.Files = len(files)
	diagnostics := operations.CheckRuleExamples(loaded, available)

	var findings []Finding
	for _, diagnostic := range diagnostics {
		compare := ExampleCompare{
			Code:    diagnostic.Diagnostic.Code,
			Message: diagnostic.Diagnostic.Message,
		}
		if diagnostic.Diagnostic.Subject != nil {
			compare.Rule = diagnostic.Diagnostic.Subject.ID
		}
		if len(diagnostic.Sources) > 0 {
			compare.File = diagnostic.Sources[0].ArtifactPath
			compare.Line = diagnostic.Sources[0].Range.Start.Line
			compare.Column = diagnostic.Sources[0].Range.Start.Column
		}
		switch diagnostic.Diagnostic.Code {
		case operations.RuleExampleMismatchCode:
			baseline.Mismatches++
			findings = append(findings, Finding{
				Code:     FindingRuleExampleMismatch,
				Severity: SeverityWarning,
				Subject:  compare.Rule,
				Message:  exampleMessage(compare),
			})
		case operations.RuleExampleNotCheckedCode:
			baseline.NotChecked++
			findings = append(findings, Finding{
				Code:     FindingRuleExampleNotChecked,
				Severity: SeverityWarning,
				Subject:  compare.Rule,
				Message:  exampleMessage(compare),
			})
		default:
			// A result code this comparison does not know is not silently
			// dropped: it is counted as not checked and named.
			baseline.NotChecked++
			findings = append(findings, Finding{
				Code:     FindingRuleExampleNotChecked,
				Severity: SeverityWarning,
				Subject:  compare.Rule,
				Message:  fmt.Sprintf("authored example %s produced the unchecked code %q: %s", compare.File, compare.Code, compare.Message),
			})
		}
		baseline.Results = append(baseline.Results, compare)
	}
	if baseline.Mismatches+baseline.NotChecked > baseline.Expectations {
		// One expectation can be reported twice only if the checker changed
		// shape; refusing to compute a negative agreement count is honest about
		// the mismatch between the counts and the diagnostics.
		return baseline, findings, fmt.Errorf("the example checker reported %d result(s) for %d expectation(s)",
			baseline.Mismatches+baseline.NotChecked, baseline.Expectations)
	}
	baseline.Agrees = baseline.Expectations - baseline.Mismatches - baseline.NotChecked
	sort.SliceStable(baseline.Results, func(i, j int) bool {
		if baseline.Results[i].Rule != baseline.Results[j].Rule {
			return baseline.Results[i].Rule < baseline.Results[j].Rule
		}
		if baseline.Results[i].File != baseline.Results[j].File {
			return baseline.Results[i].File < baseline.Results[j].File
		}
		return baseline.Results[i].Code < baseline.Results[j].Code
	})
	return baseline, findings, nil
}

// exampleMessage renders one comparison for a finding. The position is part of
// the message because a table with several rows must say which row disagreed.
func exampleMessage(compare ExampleCompare) string {
	where := compare.File
	if where == "" {
		where = "a Workspace example table"
	}
	if compare.Line > 0 {
		where = fmt.Sprintf("%s:%d", where, compare.Line)
	}
	if compare.Rule == "" {
		return fmt.Sprintf("authored example %s: %s", where, compare.Message)
	}
	return fmt.Sprintf("authored example %s for rule %s: %s", where, compare.Rule, compare.Message)
}

// exampleDataIDs names the Data elements the authored examples cover, in
// identity order. It is used in the answer so a reader can see which Data
// elements have a hand-written baseline and which do not.
func exampleDataIDs(loaded workspace.Result) []string {
	seen := map[core.CanonicalID]bool{}
	var ids []core.CanonicalID
	for _, example := range loaded.RuleExamples {
		if seen[example.Data] {
			continue
		}
		seen[example.Data] = true
		ids = append(ids, example.Data)
	}
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		out = append(out, string(id))
	}
	sort.Strings(out)
	return out
}
