package targetgen_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/targetgen"
)

// When a relation rule is lowered over a reader whose declared read does not
// qualify completely, the generated application will report the partial or
// unestablished coverage at read time instead of a relation-wide answer. The
// generation used to say nothing, so a caller could not tell a rule that never
// decides from one that does.
//
// The warning names the reader, the rules and the reason the shared qualifier
// gave; a Workspace whose read qualifies gets no such warning.
const coverageWarningReaderID = "sales_core/sales_core.order_line/find_by_order/sql/postgres"
const coverageWarningRule = "sales.order.lines.line_number_unique"

// partialCoverageWorkspace copies the reference Workspace and makes the detail
// Query a cross join, so the shared qualifier cannot match it as a plain read of
// one table by its parent columns.
func partialCoverageWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	copyTree(t, filepath.Join("..", "..", "reference", "workspace"), root)
	sqlPath := filepath.Join(root, "databases", "sales-core", "query-realizations", "order-line-find-by-order.sql")
	sql, err := os.ReadFile(sqlPath)
	if err != nil {
		t.Fatal(err)
	}
	const anchor = "FROM public.order_lines\n"
	if strings.Count(string(sql), anchor) != 1 {
		t.Fatalf("the reference Query has no unique FROM clause")
	}
	edited := strings.Replace(string(sql), anchor,
		"FROM public.order_lines CROSS JOIN (VALUES (1),(2)) AS fanout(n)\n", 1)
	if err := os.WriteFile(sqlPath, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// TestGenerationWarnsThatARelationRuleCannotDecideOverAPartialRead fixes the
// warning a caller gets when the lowered relation rule cannot report a
// relation-wide answer from the chosen reader.
func TestGenerationWarnsThatARelationRuleCannotDecideOverAPartialRead(t *testing.T) {
	root := partialCoverageWorkspace(t)
	app, err := targetgen.Generate(targetgen.Options{
		Root:     root,
		Rules:    []string{coverageWarningRule},
		ReaderID: coverageWarningReaderID,
	})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	found := false
	for _, warning := range app.Warnings {
		// Other Workspace warnings can name this rule too (the physical
		// enforcement warning does), so the coverage warning is identified by
		// what only it says.
		if !strings.Contains(warning, "cannot report a relation-wide answer") {
			continue
		}
		if !strings.Contains(warning, coverageWarningRule) {
			t.Fatalf("the coverage warning does not name the rule: %q", warning)
		}
		found = true
		if !strings.Contains(warning, coverageWarningReaderID) {
			t.Fatalf("the warning does not name the reader: %q", warning)
		}
		if !strings.Contains(warning, `coverage is "partial"`) {
			t.Fatalf("the warning does not state the coverage the qualifier reported: %q", warning)
		}
	}
	if !found {
		t.Fatalf("the generation does not warn that the relation rule cannot decide over a partial read: %v", app.Warnings)
	}
}

// TestACompleteReadCarriesNoCoverageWarning is the control: the shipped Query
// qualifies, so the same rule over it needs no warning, and the warning is not
// noise on every generation.
func TestACompleteReadCarriesNoCoverageWarning(t *testing.T) {
	root := copyReferenceWorkspace(t)
	app, err := targetgen.Generate(targetgen.Options{
		Root:     root,
		Rules:    []string{coverageWarningRule},
		ReaderID: coverageWarningReaderID,
	})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if app.Reader == nil || app.Reader.Coverage == nil || app.Reader.Coverage.Status != "complete" {
		t.Fatalf("the shipped read does not qualify completely: %+v", app.Reader)
	}
	for _, warning := range app.Warnings {
		if strings.Contains(warning, "cannot report a relation-wide answer") {
			t.Fatalf("a complete read carries the partial-coverage warning: %q", warning)
		}
	}
}
