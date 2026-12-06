package workspace

import (
	"strings"
	"testing"
)

// The shared page must not claim that the analysis proved everything when the
// decision is in a ring whose answer cannot be decided from the tables alone.
// The expected text below is written from the tables, not read back from the
// renderer.

// reportCycleTables are two decisions that each wait for the other.
const reportCycleTables = `<!-- tei: decision of sales.rate unique after sales.band -->
| member_class | purchase_amount | answer |
| --- | --- | --- |
| "standard" | 0 .. | 0 |

<!-- tei: decision of sales.band unique after sales.rate -->
| purchase_amount | answer |
| --- | --- |
| 0 .. | 5 |
`

// The page of a decision in a ring carries the ring, and does not say that the
// analysis proved there was nothing to find.
func TestDecisionReportPageOfADecisionInARingCarriesTheRing(t *testing.T) {
	loaded, err := Load(reportWorkspace(t, reportCycleTables))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	reports := RenderDecisionReports(loaded)
	if len(reports) != 2 {
		t.Fatalf("reports = %d, want 2", len(reports))
	}
	for _, report := range reports {
		page := report.Markdown
		if strings.Contains(page, "この解析が証明できた重複も漏れもありません") {
			t.Fatalf("the page of %s claims the analysis proved everything while it is in a ring:\n%s",
				report.Operator, page)
		}
		if !strings.Contains(page, "表どうしが互いを待っている（循環）") {
			t.Fatalf("the page of %s does not carry the ring:\n%s", report.Operator, page)
		}
		if !strings.Contains(page, "sales.rate") || !strings.Contains(page, "sales.band") {
			t.Fatalf("the page of %s does not name both decisions of the ring:\n%s", report.Operator, page)
		}
	}
}

// A decision that is not in a ring still gets the sentence that says the
// analysis found nothing to fault: the sentence is about what the analysis
// proved, and nothing has changed that.
func TestDecisionReportPageOfADecisionOutsideARingStillSaysNothingWasFound(t *testing.T) {
	loaded, err := Load(reportWorkspace(t, reportNumberTable))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	reports := RenderDecisionReports(loaded)
	if len(reports) != 1 {
		t.Fatalf("reports = %d, want 1", len(reports))
	}
	if !strings.Contains(reports[0].Markdown, "この解析が証明できた重複も漏れもありません") {
		t.Fatalf("the page does not say that the analysis found nothing to fault:\n%s", reports[0].Markdown)
	}
}
