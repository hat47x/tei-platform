package plancheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A design document states what the code does and names the words the code
// uses: a grammar token, a table, a finding kind. When a token is renamed in
// the code and the document keeps the old word, a reader who tries to write the
// declaration the document shows gets a parse error, and nothing noticed.
//
// This check ties the migration design's named words to the place that
// declares them. The list is written here, not read from the document: it pins
// the words the document is expected to keep using, so a rename has to update
// both. It is deliberately a list of a few words rather than a parser of
// prose.
func TestMigrationDesignNamesWordsTheCodeDeclares(t *testing.T) {
	root := repositoryRoot(t)
	docPath := filepath.Join(root, "plan", "design", "DATA_MODEL_PHYSICAL_DB_ROUNDTRIP_2026-12.md")
	doc, err := os.ReadFile(docPath)
	if err != nil {
		t.Fatalf("read the migration design: %v", err)
	}
	docText := string(doc)

	cases := []struct {
		// word is the spelling the document uses.
		word string
		// file declares the word, relative to the repository root.
		file string
		// symbol is the identifier in that file that carries the word.
		symbol string
	}{
		{word: "violations", file: filepath.Join("internal", "database", "migration", "expected_rows.go"), symbol: "ViolationRowsDeclaration"},
		{word: "expect 0", file: filepath.Join("internal", "database", "migration", "expected_rows.go"), symbol: "ParseExpectedRows"},
		{word: "tei_migration_history", file: filepath.Join("internal", "database", "migration", "declared_history.go"), symbol: "MigrationHistoryTable"},
		{word: "server_identity", file: filepath.Join("internal", "database", "migration", "declared_history.go"), symbol: "server_identity"},
		{word: "history-from-another-server", file: filepath.Join("internal", "database", "reconcile", "model.go"), symbol: "FindingHistoryFromAnotherServer"},
		{word: "ApplyDataStepsWithHistory", file: filepath.Join("internal", "database", "migration", "apply_data_history.go"), symbol: "func ApplyDataStepsWithHistory"},
		{word: "ApplyDeclaredStepsInLockedTransaction", file: filepath.Join("internal", "database", "migration", "locked_apply.go"), symbol: "func ApplyDeclaredStepsInLockedTransaction"},
		{word: "MIGRATION_VERIFY_EXPECTATION_UNDECLARED", file: filepath.Join("internal", "validation", "validation.go"), symbol: "MIGRATION_VERIFY_EXPECTATION_UNDECLARED"},
		{word: "violations", file: filepath.Join("tools", "reference-application-binary", "templates", "migrations.go.tmpl"), symbol: "checkViolationRowsT"},
		{word: "violations", file: filepath.Join("tools", "reference-application-binary", "internal", "teiparse", "parser.go"), symbol: "case \"violations\""},
		{word: "instruction", file: filepath.Join("internal", "database", "migration", "model.go"), symbol: "StepInstruction"},
		{word: "instruction {", file: filepath.Join("internal", "database", "migration", "source.go"), symbol: "\"    instruction {\\n\""},
		{word: "StepInstruction", file: filepath.Join("internal", "syntax", "parser.go"), symbol: "migration.StepInstruction"},
	}
	for _, c := range cases {
		if !strings.Contains(docText, c.word) {
			t.Errorf("the migration design no longer names %q; if it was renamed on purpose, update this check together with the document", c.word)
			continue
		}
		source, err := os.ReadFile(filepath.Join(root, c.file))
		if err != nil {
			t.Errorf("read %s (named by the design as %q): %v", c.file, c.word, err)
			continue
		}
		if !strings.Contains(string(source), c.symbol) {
			t.Errorf("%s no longer carries %q, which the migration design names as %q", c.file, c.symbol, c.word)
		}
	}
}
