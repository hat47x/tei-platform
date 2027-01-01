package main

import (
	"fmt"
	"io"
	"strings"

	"tei/internal/workspace"
)

// writeDecideRecordsMarkdown writes one page for a set of records.
//
// The page reuses the header the single-record page and the whole-table page
// use, so a reader meets the same operator, definition and policy wherever they
// start. It then states the counts the text and JSON forms state, and one row
// per record: which record, what the table decided, which row answered, and —
// when the answer is not a value — why not. The reasons are the same two the
// single-record page distinguishes: an input that was not read, and an input the
// record holds no value for.
//
// A record's predecessors are not listed here. The page answers "which records
// were answered and which were not"; the per-record predecessor trail is in the
// JSON form, and listing it for every record would bury the set.
func writeDecideRecordsMarkdown(out io.Writer, table workspace.DecisionTable, batch workspace.DecisionOrderedBatch) error {
	var page strings.Builder
	page.WriteString(workspace.DecisionReportHeader(table))

	counts := batch.Counts()
	fmt.Fprintf(&page, "\n## この記録の集まり\n\n")
	fmt.Fprintf(&page, "%d 件を当てました。一致 %d 件、当たらない %d 件、競合 %d 件、判定できない %d 件。\n\n",
		len(batch.Records), counts.Matched, counts.NoMatch, counts.Conflict, counts.Undecided)
	page.WriteString("| 記録 | 判定 | 行 | 答え | 補足 |\n| --- | --- | --- | --- | --- |\n")
	for _, record := range batch.Records {
		inference := record.Ordered.Inference
		index := fmt.Sprintf("#%d", record.Index)
		switch inference.Outcome {
		case workspace.DecisionMatched:
			fmt.Fprintf(&page, "| %s | 一致（`matched`） | %d | %s | |\n",
				index, inference.Row, workspace.MarkdownReportCode(inference.Answer))
		case workspace.DecisionNoMatch:
			fmt.Fprintf(&page, "| %s | 当たらない（`no-match`） | | | この記録に当たる行はありません |\n", index)
		case workspace.DecisionConflict:
			fmt.Fprintf(&page, "| %s | 競合（`conflict`） | | | 当たった行: %s |\n",
				index, joinDecisionRows(inference.Rows))
		case workspace.DecisionUndecided:
			fmt.Fprintf(&page, "| %s | 判定できない（`undecided`） | | | %s |\n",
				index, decideRecordsUndecidedNote(inference))
		default:
			fmt.Fprintf(&page, "| %s | %s | | | |\n", index, workspace.MarkdownReportCode(string(inference.Outcome)))
		}
	}
	page.WriteString("\n## この判定の範囲\n\n")
	for _, limit := range decisionAuthorityLimits {
		fmt.Fprintf(&page, "- %s\n", decisionMarkdownEscape(limit))
	}
	_, err := io.WriteString(out, page.String())
	return err
}

// decideRecordsUndecidedNote writes why a record stayed undecided, naming each
// cause with the word the single-record page uses for it.
func decideRecordsUndecidedNote(inference workspace.DecisionInference) string {
	var parts []string
	if len(inference.Unread) != 0 {
		parts = append(parts, "読み取っていない入力（not read）: "+strings.Join(inference.Unread, ", "))
	}
	if len(inference.Missing) != 0 {
		parts = append(parts, "記録に値がない入力（no value）: "+strings.Join(inference.Missing, ", "))
	}
	if len(parts) == 0 {
		return "理由は記録されていません"
	}
	return decisionMarkdownEscape(strings.Join(parts, "、"))
}
