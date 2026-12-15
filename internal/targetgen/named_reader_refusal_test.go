package targetgen_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/targetgen"
)

// removeResultColumn drops a raw column from both the detail Query's SELECT
// list and its `result` block, so the reader no longer maps the Attribute the
// column carries. The table still holds it: the difference between "the table
// holds a value" and "the read brought it back" is what the reader reports.
func removeResultColumn(t *testing.T, root, raw, attribute string) {
	t.Helper()
	realizationPath := filepath.Join(root, "databases", "sales-core", "query-realizations", "order-line-find-by-order.tei")
	realization, err := os.ReadFile(realizationPath)
	if err != nil {
		t.Fatal(err)
	}
	mapping := "        column " + raw + " -> " + attribute + "\n"
	if strings.Count(string(realization), mapping) != 1 {
		t.Fatalf("the realization does not map %q exactly once", mapping)
	}
	edited := strings.Replace(string(realization), mapping, "", 1)
	if err := os.WriteFile(realizationPath, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}

	sqlPath := filepath.Join(root, "databases", "sales-core", "query-realizations", "order-line-find-by-order.sql")
	sqlText, err := os.ReadFile(sqlPath)
	if err != nil {
		t.Fatal(err)
	}
	// The column is written as `    <raw>` followed by a comma on the line
	// before the next one. Dropping `    <raw>,\n` leaves the previous line's
	// newline in place, so the SELECT list stays well formed.
	spelling := "    " + raw + ",\n"
	if strings.Count(string(sqlText), spelling) != 1 {
		t.Fatalf("the Query does not select %q in the spelling this helper can drop", raw)
	}
	if err := os.WriteFile(sqlPath, []byte(strings.Replace(string(sqlText), spelling, "", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestNamedReaderRefusalNamesTheUnfilledAttribute drives the refusal a reader
// that cannot bring back a Rule's Attribute must give. Before this the refusal
// said only that the reader "does not fill every Attribute the selected Rules
// read", which leaves the author to guess which Query to fix. It now names the
// Attribute, so the Workspace's own vocabulary points at the read.
func TestNamedReaderRefusalNamesTheUnfilledAttribute(t *testing.T) {
	const readerID = "sales_core/sales_core.order_line/find_by_order/sql/postgres"
	const quantityRule = "sales.order_line.quantity_positive"

	// The control: the shipped read brings the quantity back, so the named
	// reader is accepted for the rule that reads it.
	root := copyReferenceWorkspace(t)
	if _, err := targetgen.Generate(targetgen.Options{
		Root:     root,
		Rules:    []string{quantityRule},
		ReaderID: readerID,
	}); err != nil {
		t.Fatalf("the named reader was refused for a rule it fills: %v", err)
	}

	// The read no longer brings the quantity back. The generation is refused
	// rather than emitting an application that would answer undecided for every
	// row, and the refusal names the Attribute the read omits.
	unfilled := copyReferenceWorkspace(t)
	removeResultColumn(t, unfilled, "quantity", "sales.order_line.quantity")
	_, err := targetgen.Generate(targetgen.Options{
		Root:     unfilled,
		Rules:    []string{quantityRule},
		ReaderID: readerID,
	})
	if err == nil {
		t.Fatal("the generation accepted a reader that does not bring back the quantity")
	}
	if !strings.Contains(err.Error(), "does not fill every Attribute the selected Rules read") {
		t.Fatalf("the refusal does not state the reason: %v", err)
	}
	if !strings.Contains(err.Error(), "sales.order_line.quantity") {
		t.Fatalf("the refusal does not name the Attribute the read omits: %v", err)
	}
}
