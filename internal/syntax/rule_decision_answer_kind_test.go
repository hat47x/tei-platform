package syntax_test

// The three answer kinds a decision mark may name, reached through
// ParseDecisionTable and pinned by the constant each answer carries.
//
// An answer kind is a contract: the table's answer cells are read as a number,
// as text, or as truth, and a consumer branches on which one it got. The words
// are named as the constants rather than as copies of their text, so a rename
// in rule_decision_authoring.go fails here instead of reaching a reader as an
// unexplained kind.
//
// The expectations are the rule the mark states ("answers names a kind:
// answers number, answers text or answers truth"), not the output of a run.

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/syntax"
)

// decisionTable builds the smallest marked table the parser accepts: the mark,
// a header, and one row. The row is empty because this test is about the mark's
// answer kind, not about the cells.
func decisionTable(t *testing.T, markWords ...string) syntax.MarkdownTable {
	t.Helper()
	words := make([]syntax.MarkdownCell, 0, len(markWords))
	for _, w := range markWords {
		words = append(words, syntax.MarkdownCell{Text: w})
	}
	return syntax.MarkdownTable{
		Words: words,
		Header: []syntax.MarkdownCell{
			{Text: "rate"},
			{Text: "answer"},
		},
		Rows: [][]syntax.MarkdownCell{
			{{Text: "1"}, {Text: "ok"}},
		},
	}
}

// A decision marked `answers number` reads its answer cells as numbers, and the
// kind it reports is the declared constant.
func TestADecisionAnswersAsANumber(t *testing.T) {
	table := decisionTable(t, "decision", "of", "sales.rate_check", "unique",
		"answers", "number")
	parsed, err := syntax.ParseDecisionTable(table)
	if err != nil {
		t.Fatalf("a decision with a number answer was refused: %v", err)
	}
	if parsed.AnswerKind != syntax.DecisionAnswerNumber {
		t.Fatalf("AnswerKind = %q, want DecisionAnswerNumber", parsed.AnswerKind)
	}
}

// A decision marked `answers text` reads its answer cells as text.
func TestADecisionAnswersAsText(t *testing.T) {
	table := decisionTable(t, "decision", "of", "sales.rate_check", "unique",
		"answers", "text")
	parsed, err := syntax.ParseDecisionTable(table)
	if err != nil {
		t.Fatalf("a decision with a text answer was refused: %v", err)
	}
	if parsed.AnswerKind != syntax.DecisionAnswerText {
		t.Fatalf("AnswerKind = %q, want DecisionAnswerText", parsed.AnswerKind)
	}
}

// A decision marked `answers truth` reads its answer cells as true or false.
func TestADecisionAnswersAsTruth(t *testing.T) {
	table := decisionTable(t, "decision", "of", "sales.rate_check", "unique",
		"answers", "truth")
	parsed, err := syntax.ParseDecisionTable(table)
	if err != nil {
		t.Fatalf("a decision with a truth answer was refused: %v", err)
	}
	if parsed.AnswerKind != syntax.DecisionAnswerTruth {
		t.Fatalf("AnswerKind = %q, want DecisionAnswerTruth", parsed.AnswerKind)
	}
}

// The three kinds must stay distinct: a consumer branches on them, so two kinds
// sharing a word would make two different answers indistinguishable.
func TestTheDecisionAnswerKindsStayDistinct(t *testing.T) {
	kinds := []syntax.DecisionAnswerKind{
		syntax.DecisionAnswerNumber,
		syntax.DecisionAnswerText,
		syntax.DecisionAnswerTruth,
	}
	seen := map[string]bool{}
	for _, kind := range kinds {
		word := string(kind)
		if seen[word] {
			t.Fatalf("two answer kinds share the word %q", word)
		}
		seen[word] = true
	}
}

// A kind the mark does not name is refused with the words the reader can act
// on, rather than being read as the nearest kind.
func TestAnUnknownAnswerKindIsRefused(t *testing.T) {
	table := decisionTable(t, "decision", "of", "sales.rate_check", "unique",
		"answers", "boolean")
	_, err := syntax.ParseDecisionTable(table)
	if err == nil {
		t.Fatal("an answer kind this tei does not read was accepted")
	}
	if !strings.Contains(err.Error(), "write number, text or truth") {
		t.Fatalf("the refusal does not name the kinds as the parser states them: %v", err)
	}
}

// The operator in the mark must be a qualified canonical id; this keeps the
// fixture above honest about what the parser requires.
func TestTheDecisionOperatorIsQualified(t *testing.T) {
	if _, err := core.ParseCanonicalID("sales.rate_check"); err != nil {
		t.Fatalf("the fixture operator is not a canonical id: %v", err)
	}
}
