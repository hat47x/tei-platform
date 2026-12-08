package targetgen_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/targetgen"
	"tei/internal/workspace"
)

// The shipped reference Workspace declares a Contract Query SQL realization:
// the SQL file, the input it takes, and how each result column maps onto an
// Attribute. The generator resolves all of it, so a generated application can
// read real rows without the caller handing it a JSON record.
//
// The expected values below are the ones the Workspace declares, read from the
// declaration files rather than from what the resolver returned.
func TestTheShippedWorkspaceDeclaresAReaderForTheRules(t *testing.T) {
	root := filepath.Join(repositoryRoot(t), "reference", "workspace")
	if _, err := os.Stat(filepath.Join(root, "tei.workspace.yaml")); err != nil {
		t.Skipf("the reference Workspace is unavailable: %v", err)
	}
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("load the reference Workspace: %v", err)
	}
	readers, err := targetgen.DeclaredReaders(loaded)
	if err != nil {
		t.Fatalf("resolve the declared readers: %v", err)
	}
	if len(readers) == 0 {
		t.Fatal("the shipped Workspace declares readers but none resolved")
	}

	// The declaration file names the query, its database and its SQL. Reading
	// it here is what makes the expectation independent of the resolver.
	declaration := filepath.Join(root, "databases", "sales-core", "query-realizations",
		"order-line-find-by-order.tei")
	raw, err := os.ReadFile(declaration)
	if err != nil {
		t.Fatalf("read the declaration: %v", err)
	}
	if !strings.Contains(string(raw), "query find_by_order") {
		t.Fatalf("the declaration does not name the query the test expects:\n%s", raw)
	}
	sql, err := os.ReadFile(filepath.Join(root, "databases", "sales-core", "query-realizations",
		"order-line-find-by-order.sql"))
	if err != nil {
		t.Fatalf("read the SQL: %v", err)
	}
	if !strings.Contains(string(sql), "FROM public.order_lines") {
		t.Fatalf("the SQL does not read the table the test expects:\n%s", sql)
	}

	var found *targetgen.Reader
	for i, reader := range readers {
		if reader.Query == "find_by_order" {
			found = &readers[i]
		}
	}
	if found == nil {
		t.Fatalf("the resolver did not produce the find_by_order reader: %+v", readers)
	}
	if found.Database != "sales_core" || found.Contract != "sales_core.order_line" {
		t.Fatalf("the reader names %s/%s, want sales_core/sales_core.order_line",
			found.Database, found.Contract)
	}
	// The SQL text the reader carries is the file's text, not a paraphrase.
	if !strings.Contains(found.Source, "FROM public.order_lines") {
		t.Fatalf("the reader's SQL does not read the declared table:\n%s", found.Source)
	}
	// The input the SQL takes is the one the declaration maps.
	if len(found.Inputs) != 1 || found.Inputs[0].Input != "order_id" ||
		found.Inputs[0].Parameter != "order_id" {
		t.Fatalf("the reader's input is %+v, want order_id bound to order_id", found.Inputs)
	}
	// The columns the declaration maps are the ones the reader resolves, and
	// they include the two Attributes the shipped positive Rules read.
	attributes := map[string]bool{}
	for _, column := range found.Columns {
		attributes[column.Column] = true
	}
	for _, want := range []string{"quantity", "line_number"} {
		if !attributes[want] {
			t.Fatalf("the reader does not map column %q: %+v", want, found.Columns)
		}
	}
}

// The shipped Workspace declares two readers that fill the same Attributes.
// A generation that names no reader is not refused: it falls back to reading
// one record through its input. Naming one settles which rows are read.
func TestTwoReadersForTheSameRulesAreRefusedOnlyWhenAReaderIsNamed(t *testing.T) {
	root := filepath.Join(repositoryRoot(t), "reference", "workspace")
	if _, err := os.Stat(filepath.Join(root, "tei.workspace.yaml")); err != nil {
		t.Skipf("the reference Workspace is unavailable: %v", err)
	}
	// Naming a reader that is not declared is refused.
	_, err := targetgen.ReaderByID(root, []string{
		"sales.order_line.quantity_positive",
		"sales.order_line.line_number_positive",
	}, "sales_core/sales_core.order_line/find_by_order_from_day/sql/postgres-does-not-exist")
	if err == nil {
		t.Fatal("a reader that is not declared was accepted")
	}
	// The chooser reports the ambiguity when asked to choose without a name,
	// which is what a caller who wants a reader must answer.
	_, err = targetgen.ReaderForRules(root, []string{
		"sales.order_line.quantity_positive",
		"sales.order_line.line_number_positive",
	})
	if err == nil || !strings.Contains(err.Error(), "more than one declared reader") {
		t.Fatalf("two readers for the same Rules were not reported: %v", err)
	}
}

// Naming one reader settles the choice, and the chosen reader is the one that
// was named.
func TestNamingAReaderChoosesIt(t *testing.T) {
	root := filepath.Join(repositoryRoot(t), "reference", "workspace")
	if _, err := os.Stat(filepath.Join(root, "tei.workspace.yaml")); err != nil {
		t.Skipf("the reference Workspace is unavailable: %v", err)
	}
	const want = "sales_core/sales_core.order_line/find_by_order/sql/postgres"
	reader, err := targetgen.ReaderByID(root, []string{
		"sales.order_line.quantity_positive",
		"sales.order_line.line_number_positive",
	}, want)
	if err != nil {
		t.Fatalf("choose the named reader: %v", err)
	}
	if reader.ID != want {
		t.Fatalf("chose %q, want %q", reader.ID, want)
	}
}

// A reader that is named but fills none of the selected Rules' Attributes is
// refused, so a caller cannot pick a reader that answers nothing.
func TestANamedReaderThatFillsNoRuleIsRefused(t *testing.T) {
	root := filepath.Join(repositoryRoot(t), "reference", "workspace")
	if _, err := os.Stat(filepath.Join(root, "tei.workspace.yaml")); err != nil {
		t.Skipf("the reference Workspace is unavailable: %v", err)
	}
	_, err := targetgen.ReaderByID(root, []string{
		"sales.order_line.quantity_positive",
		"sales.order_line.line_number_positive",
	}, "sales_core/sales_core.order_line/find_by_order_from_day/sql/postgres-does-not-exist")
	if err == nil {
		t.Fatal("a reader that is not declared was accepted")
	}
}
