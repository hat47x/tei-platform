package workspace

import (
	"fmt"
	"sort"
	"strings"

	"tei/internal/core"
	"tei/internal/syntax"
)

// A decision table is written in Markdown so a business reader can read it. The
// same reader wants to see what the table means without opening the source, and
// what the analysis proved about it, in the same form. This file renders that
// one page per decision.
//
// The page is a projection of the table and the analysis, not a second
// statement: it carries the rows, the inputs, the findings and their witnesses,
// and nothing the table does not state. A reader who edits the page does not
// change the decision; the source is the only place a decision is written.
//
// The page deliberately does not apportion blame. A finding says what the table
// states and what contradicts it; whether the answer or the condition is the
// business's mistake is the owner's call.

// DecisionReport is one decision rendered as Markdown.
type DecisionReport struct {
	// Operator is the decision's operator.
	Operator string
	// File is where the table is written.
	File string
	// HitPolicy is the policy the table states.
	HitPolicy string
	// Markdown is the page.
	Markdown string
}

// decisionHitPolicyWords states a hit policy in the words a business reader
// uses, so the page describes the policy the table actually states.
//
// The words are the meaning, not a restatement of the name: unique claims
// exactly one row, and first makes the table's order a priority so more than
// one row may apply while the earliest one answers.
func decisionHitPolicyWords(policy syntax.DecisionHitPolicy) string {
	switch policy {
	case syntax.DecisionHitPolicyUnique:
		return "一つの記録に当たる行はちょうど一つ。二つ当たれば競合として報告する"
	case syntax.DecisionHitPolicyFirst:
		return "表の順序が優先順位。上から順に見て最初に当たった行が答え"
	default:
		// A policy this reader does not know is not described in words it does
		// not have: the page states the name and says the meaning is unknown.
		return "この読み取りが意味を知らない一致方針"
	}
}

// RenderDecisionReport writes one decision table as Markdown for a business
// reader: what it reads, what it answers, and what the analysis proved.
//
// The findings about the decisions as a whole are passed in, because the page
// must not claim that the analysis proved everything while this decision is in
// a ring whose answer cannot be decided from the tables alone.
func DecisionReportHeader(table DecisionTable) string {
	var page strings.Builder
	// The operator name is a canonical id (namespace.name): it is written as the
	// table states it. Escaping it would change the page a reader already
	// shares, for a value that cannot carry Markdown metacharacters.
	fmt.Fprintf(&page, "# %s\n\n", table.Operator)
	fmt.Fprintf(&page, "- 定義: %s\n", MarkdownReportCode(table.File))
	// The policy is described in the reader's words, and the words must match
	// the policy the table states (§71). A page that said "exactly one row
	// applies" under first would tell a reader the opposite of what the table
	// does: under first the order is a priority and more than one row may
	// apply.
	fmt.Fprintf(&page, "- 一致方針: `%s`（%s）\n", table.HitPolicy, decisionHitPolicyWords(table.HitPolicy))
	return page.String()
}

// MarkdownReportText protects values inserted into Markdown prose or table cells.
func MarkdownReportText(s string) string {
	return strings.NewReplacer("\\", "\\\\", "`", "\\`", "|", "\\|", "*", "\\*", "_", "\\_", "[", "\\[", "]", "\\]", "<", "&lt;", ">", "&gt;", "\r\n", "<br>", "\n", "<br>", "\r", "<br>").Replace(s)
}

// MarkdownReportCode uses a fence longer than any backtick run in the value.
func MarkdownReportCode(s string) string {
	s = strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ").Replace(s)
	fence := "`"
	for strings.Contains(s, fence) {
		fence += "`"
	}
	if strings.HasPrefix(s, "`") || strings.HasSuffix(s, "`") || strings.HasPrefix(s, " ") || strings.HasSuffix(s, " ") {
		return fence + " " + s + " " + fence
	}
	return fence + s + fence
}

func RenderDecisionReport(table DecisionTable, aboutDecisions []DecisionFinding) DecisionReport {
	var page strings.Builder
	page.WriteString(DecisionReportHeader(table))
	if table.AnswerKind != "" {
		fmt.Fprintf(&page, "- 答えの型: `%s`\n", table.AnswerKind)
	}
	if len(table.Domains) != 0 {
		// The domain is the business's own statement of scope. A reader has to
		// see it beside the rows, because the analysis proves a gap against it
		// and nothing below it.
		parts := make([]string, 0, len(table.Domains))
		for _, domain := range table.Domains {
			parts = append(parts, fmt.Sprintf("`%s %s`", domain.Input, domain.Written))
		}
		fmt.Fprintf(&page, "- 答える範囲: %s\n", strings.Join(parts, "、"))
	}
	if len(table.After) != 0 {
		// The order and the feed are the table's own statements (§61, §78). A
		// reader of this page has to see them: the answer a decision gives can
		// depend on a decision decided before it, and an input it reads can be
		// an earlier decision's answer. A page that left them out would show a
		// table that reads an input nobody could see the source of.
		parts := make([]string, 0, len(table.After))
		for _, after := range table.After {
			if after.Takes != "" {
				parts = append(parts, fmt.Sprintf("`%s` の後に当て、その答えを `%s` に入れる", after.Operator, after.Takes))
				continue
			}
			parts = append(parts, fmt.Sprintf("`%s` の後に当てる（答えは渡さない）", after.Operator))
		}
		fmt.Fprintf(&page, "- 順序: %s\n", strings.Join(parts, "、"))
	}
	// Whether this table can become code is part of what a reader needs to
	// know, and of what this product can promise (§80). A page that stayed
	// quiet would let a reader write an ordered table and then wonder why no
	// generated function appeared.
	if verdict := DecisionCodegenVerdictFor(table); !verdict.Lowerable {
		fmt.Fprintf(&page, "- 生成Go: 下げられない（%s）\n", verdict.Reason)
	}
	page.WriteString("\n")

	page.WriteString("## 読む値\n\n")
	page.WriteString("| 入力 | 型 |\n| --- | --- |\n")
	for _, input := range table.Inputs {
		fmt.Fprintf(&page, "| %s | %s |\n", input.Name, input.Input.Type)
	}
	page.WriteString("\n")

	if len(table.Derivations) > 0 {
		// The table state which inputs the mark derives, and from which rules, so
		// a reader of the table knows an input is filled from the record's rules
		// rather than supplied by the caller. The page carries no record, so it
		// states no value: the value is per record, and the single-record page
		// states it (§108). The rule list is the mark's declared one, in written
		// order, and is not the set the evaluation reached (#8141).
		page.WriteString("## 導出する入力\n\n")
		page.WriteString("この表の mark が規則から導出すると宣言した入力です。規則は mark に書いた順です。値は記録ごとに決まるので、このページには出ません（`tei decide` の答えのページに出ます）。\n\n")
		for _, derivation := range table.Derivations {
			rules := make([]string, 0, len(derivation.Rules))
			for _, rule := range derivation.Rules {
				rules = append(rules, MarkdownReportCode(string(rule)))
			}
			fmt.Fprintf(&page, "- %s の宣言された規則: %s\n", MarkdownReportCode(derivation.Input), strings.Join(rules, "、"))
		}
		page.WriteString("\n")
	}

	page.WriteString("## 判定表\n\n")
	page.WriteString("| 行 | ")
	for _, input := range table.Inputs {
		fmt.Fprintf(&page, "%s | ", input.Name)
	}
	page.WriteString("答え |\n")
	page.WriteString("| --- | ")
	for range table.Inputs {
		page.WriteString("--- | ")
	}
	page.WriteString("--- |\n")
	for i, row := range table.Rows {
		fmt.Fprintf(&page, "| %d | ", i+1)
		for column, input := range table.Inputs {
			fmt.Fprintf(&page, "%s | ", renderReportCondition(input, row.Conditions[column].Written))
		}
		fmt.Fprintf(&page, "%s |\n", row.Answer)
	}
	page.WriteString("\n")

	findings := append(AnalyzeDecisionTable(table), aboutDecisions...)
	page.WriteString("## 検査結果\n\n")
	if len(findings) == 0 {
		page.WriteString("この解析が証明できた重複も漏れもありません。**これは表が正しいという意味ではありません。**\n")
		page.WriteString("解析は表が書いた範囲だけを見ます。実DBの行、他の規則との一致、\n")
		page.WriteString("Ownerの受理は別の資格です。\n")
		return DecisionReport{Operator: string(table.Operator), File: table.File, HitPolicy: string(table.HitPolicy), Markdown: page.String()}
	}

	for _, finding := range findings {
		fmt.Fprintf(&page, "### %s\n\n", decisionFindingTitle(finding.Kind))
		fmt.Fprintf(&page, "%s\n\n", finding.Message)
		if len(finding.Witness) != 0 {
			page.WriteString("反例の記録: ")
			page.WriteString(renderReportWitness(finding.Witness))
			page.WriteString("\n\n")
		}
		if len(finding.Rows) != 0 {
			rows := make([]string, 0, len(finding.Rows))
			for _, row := range finding.Rows {
				rows = append(rows, fmt.Sprintf("%d", row))
			}
			sort.Strings(rows)
			fmt.Fprintf(&page, "関係する行: %s\n\n", strings.Join(rows, ", "))
		}
	}
	page.WriteString("**指摘は、表が述べたことと、それと矛盾する証明です。** 答えと条件のどちらを直すかは、\n")
	page.WriteString("業務のOwnerが決めます。解析はどちらも選びません。\n")
	return DecisionReport{Operator: string(table.Operator), File: table.File, HitPolicy: string(table.HitPolicy), Markdown: page.String()}
}

// decisionFindingTitle is the heading of one finding kind, in a reader's words.
func decisionFindingTitle(kind DecisionFindingKind) string {
	switch kind {
	case DecisionFindingOverlap:
		return "同じ記録に二つの行が当たる（重複）"
	case DecisionFindingGap:
		return "どの行も当たらない記録がある（漏れ）"
	case DecisionFindingCycle:
		return "表どうしが互いを待っている（循環）"
	}
	return "この解析では決められない"
}

// renderReportCondition writes one condition the way the table writes it, with
// the input name in front so the cell reads on its own.
func renderReportCondition(input DecisionInput, written string) string {
	return input.Name + " " + written
}

// renderReportWitness writes a witness record for a reader.
func renderReportWitness(witness []DecisionWitnessValue) string {
	parts := make([]string, 0, len(witness))
	for _, value := range witness {
		parts = append(parts, fmt.Sprintf("`%s = %s`", value.Input, value.Value))
	}
	return strings.Join(parts, ", ")
}

// RenderDecisionReports renders every decision table of one Load, in the order
// the Load read them.
//
// Each page carries the findings about the decisions as a whole that name it,
// so a page for a decision in a ring does not claim that the analysis proved
// everything.
func RenderDecisionReports(loaded Result) []DecisionReport {
	graphFindings := DecisionGraphFindings(BuildDecisionGraph(loaded))
	reports := make([]DecisionReport, 0, len(loaded.DecisionTables))
	for _, table := range loaded.DecisionTables {
		reports = append(reports, RenderDecisionReport(table, DecisionFindingsAbout(graphFindings, table.Operator)))
	}
	return reports
}

// DecisionFindingsAbout returns the findings that are about one decision: the
// ones that name it. A finding about several decisions is about each of them,
// so a page for any decision of a ring carries it.
func DecisionFindingsAbout(findings []DecisionFinding, operator core.CanonicalID) []DecisionFinding {
	var out []DecisionFinding
	for _, finding := range findings {
		for _, named := range finding.Decisions {
			if named == operator {
				out = append(out, finding)
				break
			}
		}
	}
	return out
}
