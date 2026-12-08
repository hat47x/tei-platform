package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A finding that is about two decisions is attached to one of those decisions,
// not to whichever decision happens to come first in the listing. The expected
// values below are written from the tables: `rate` and `final_rate` wait for
// each other, and `audit` has nothing to do with either of them.

const attributionOperators = "```tei\nnamespace sales\n\n" +
	"operator audit:\n" +
	"  takes purchase_amount: number\n\n" +
	"operator rate:\n" +
	"  takes purchase_amount: number\n\n" +
	"operator final_rate:\n" +
	"  takes purchase_amount: number\n" +
	"```\n"

const attributionTables = `<!-- tei: decision of sales.audit unique -->
| purchase_amount | answer |
| --- | --- |
| 0 .. | 1 |

<!-- tei: decision of sales.rate unique after sales.final_rate -->
| purchase_amount | answer |
| --- | --- |
| 0 .. | 0 |

<!-- tei: decision of sales.final_rate unique after sales.rate -->
| purchase_amount | answer |
| --- | --- |
| 0 .. | 10 |
`

func attributionWorkspace(t *testing.T) string {
	t.Helper()
	root := decisionsWorkspace(t, attributionTables)
	operators := filepath.Join(root, "semantic", "sales", "operators.tei.md")
	if err := os.WriteFile(operators, []byte(attributionOperators), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// decisionIndexOf finds the decision in the report by its operator.
func decisionIndexOf(report decisionsJSON, operator string) int {
	for i, decision := range report.Decisions {
		if decision.Operator == operator {
			return i
		}
	}
	return -1
}

// The cycle is reported under a decision it is about. The decision that comes
// first in the listing is not one of them, and it carries no finding.
func TestDecisionsAttachACycleFindingToADecisionItIsAbout(t *testing.T) {
	root := attributionWorkspace(t)
	code, report, out := runDecisions(t, root)
	if code != 0 {
		t.Fatalf("code=%d out=%s", code, out)
	}
	if len(report.Decisions) != 3 {
		t.Fatalf("decisions = %d, want 3", len(report.Decisions))
	}
	audit := decisionIndexOf(report, "sales.audit")
	rate := decisionIndexOf(report, "sales.rate")
	final := decisionIndexOf(report, "sales.final_rate")
	if audit < 0 || rate < 0 || final < 0 {
		t.Fatalf("decisions = %+v, want sales.audit, sales.rate and sales.final_rate", report.Decisions)
	}
	if got := report.Decisions[audit].Findings; len(got) != 0 {
		t.Fatalf("sales.audit carries %+v, want no finding: the cycle is not about it", got)
	}
	if len(report.Decisions[rate].Findings)+len(report.Decisions[final].Findings) != 1 {
		t.Fatalf("the cycle is reported %d times under the two decisions it is about, want once",
			len(report.Decisions[rate].Findings)+len(report.Decisions[final].Findings))
	}
	var reported struct {
		Kind      string   `json:"kind"`
		Decisions []string `json:"decisions"`
		Message   string   `json:"message"`
	}
	if len(report.Decisions[rate].Findings) == 1 {
		reported.Kind = report.Decisions[rate].Findings[0].Kind
		reported.Decisions = report.Decisions[rate].Findings[0].Decisions
		reported.Message = report.Decisions[rate].Findings[0].Message
	} else {
		reported.Kind = report.Decisions[final].Findings[0].Kind
		reported.Decisions = report.Decisions[final].Findings[0].Decisions
		reported.Message = report.Decisions[final].Findings[0].Message
	}
	if !strings.Contains(reported.Message, "sales.rate") ||
		!strings.Contains(reported.Message, "sales.final_rate") {
		t.Fatalf("message = %q, want it to name both decisions", reported.Message)
	}
	// The decisions the finding is about are readable without reading the
	// message, so a reader of the JSON can tell which decisions it concerns.
	if len(reported.Decisions) != 2 {
		t.Fatalf("decisions = %v, want the two decisions of the cycle", reported.Decisions)
	}
	named := map[string]bool{}
	for _, name := range reported.Decisions {
		named[name] = true
	}
	if !named["sales.rate"] || !named["sales.final_rate"] {
		t.Fatalf("decisions = %v, want sales.rate and sales.final_rate", reported.Decisions)
	}
}

// Asking for one decision of the cycle shows the finding: the finding is about
// that decision, so filtering the listing does not hide it.
func TestDecisionsShowTheCycleFindingWhenOneDecisionOfItIsAskedFor(t *testing.T) {
	root := attributionWorkspace(t)
	code, report, out := runDecisions(t, root, "-operator", "sales.rate")
	if code != 0 {
		t.Fatalf("code=%d out=%s", code, out)
	}
	if len(report.Decisions) != 1 || report.Decisions[0].Operator != "sales.rate" {
		t.Fatalf("decisions = %+v, want only sales.rate", report.Decisions)
	}
	if len(report.Decisions[0].Findings) != 1 {
		t.Fatalf("findings = %+v, want the cycle finding", report.Decisions[0].Findings)
	}
}

// Asking for a decision the cycle is not about shows no finding: the cycle is
// not a fault of that decision.
func TestDecisionsShowNoCycleFindingForADecisionTheCycleIsNotAbout(t *testing.T) {
	root := attributionWorkspace(t)
	code, report, out := runDecisions(t, root, "-operator", "sales.audit")
	if code != 0 {
		t.Fatalf("code=%d out=%s", code, out)
	}
	if len(report.Decisions) != 1 || report.Decisions[0].Operator != "sales.audit" {
		t.Fatalf("decisions = %+v, want only sales.audit", report.Decisions)
	}
	if len(report.Decisions[0].Findings) != 0 {
		t.Fatalf("findings = %+v, want none: the cycle is not about sales.audit", report.Decisions[0].Findings)
	}
}

// The text form puts the finding under the decision it is about too, so the
// two forms do not tell the reader different stories.
func TestDecisionsTextFormPutsTheCycleUnderTheDecisionItIsAbout(t *testing.T) {
	root := attributionWorkspace(t)
	var out strings.Builder
	code, err := runDecisionsCommandLine([]string{"-workspace", root}, &out)
	if err != nil || code != 0 {
		t.Fatalf("code = %d, err = %v", code, err)
	}
	text := out.String()
	auditBlock := decisionBlockIn(text, "sales.audit")
	if strings.Contains(auditBlock, "wait for each other") {
		t.Fatalf("the cycle is printed under sales.audit:\n%s", text)
	}
	rateBlock := decisionBlockIn(text, "sales.rate")
	finalBlock := decisionBlockIn(text, "sales.final_rate")
	if !strings.Contains(rateBlock, "wait for each other") && !strings.Contains(finalBlock, "wait for each other") {
		t.Fatalf("the cycle is printed under neither decision of the cycle:\n%s", text)
	}
}

// decisionBlockIn returns the text of one decision's block: the lines from the
// decision's own heading up to the next one.
func decisionBlockIn(text, operator string) string {
	for _, block := range strings.Split(text, "\n\n") {
		if strings.HasPrefix(block, operator+"\t") {
			return block
		}
	}
	return ""
}
