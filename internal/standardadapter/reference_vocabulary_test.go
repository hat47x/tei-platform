package standardadapter_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"

	"tei/internal/core"
	sqlitedialect "tei/internal/database/sqlgen/sqlite"
	"tei/internal/driver"
	"tei/internal/operations"
	"tei/internal/realization"
	"tei/internal/semantic/capabilityinvoke"
	"tei/internal/standardadapter"
	"tei/internal/workspace"
)

// This test fixes the vocabulary defect a hard-coded adapter vocabulary would
// hide: the reference fixture's update capability declares `cancelled`, not
// `updated`. An adapter that answered `updated` would pass every direct test
// written against its own word and then be refused by capabilityinvoke inside
// the execution chain - the one place a Host cannot recover from.
//
// The test loads the REAL reference workspace, so the declared words are the
// model's, not the test's.

// referenceStandardCRDRoot locates the fixture from this package's directory.
func referenceStandardCRDRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "..", "reference", "standard-crud", "workspace"))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func openReferenceDatabase(t *testing.T) (writer, reader *sql.DB) {
	t.Helper()
	dir := t.TempDir()
	mainPath := filepath.Join(dir, "ledger.db")
	// The fixture's persistence mapping names public.orders. SQLite has no
	// built-in schema qualifier, so the "public" schema is a separate database
	// file attached under that name. A file (not :memory:) is what lets the
	// independent reader connection see the writer's rows: two in-memory
	// databases would each get their own empty table.
	publicPath := filepath.Join(dir, "public.db")
	writer, err := sql.Open("sqlite", mainPath)
	if err != nil {
		t.Fatalf("open writer: %v", err)
	}
	t.Cleanup(func() { writer.Close() })
	if _, err := writer.Exec(`ATTACH DATABASE ? AS public`, publicPath); err != nil {
		t.Fatalf("attach public schema: %v", err)
	}
	if _, err := writer.Exec(`CREATE TABLE public.orders (
		order_id INTEGER PRIMARY KEY,
		status TEXT NOT NULL
	)`); err != nil {
		t.Fatalf("create table: %v", err)
	}

	reader, err = sql.Open("sqlite", mainPath)
	if err != nil {
		t.Fatalf("open reader: %v", err)
	}
	t.Cleanup(func() { reader.Close() })
	if _, err := reader.Exec(`ATTACH DATABASE ? AS public`, publicPath); err != nil {
		t.Fatalf("attach public schema on the reader: %v", err)
	}
	return writer, reader
}

// referenceAdapterResolver hands one adapter to every binding, which is what a
// Host with a single writable database does.
type referenceAdapterResolver struct{ adapter *standardadapter.Adapter }

func (r referenceAdapterResolver) ResolveAdapter(_ context.Context, _ realization.CustomGoBinding) (capabilityinvoke.Adapter, error) {
	return r.adapter, nil
}

// derivedUpdateBinding reads the binding the derivation names for the fixture's
// update operation. The expectation below is written from the fixture's
// `realize sales.order.cancel with custom go` declaration, not from the output.
func derivedUpdateBinding(t *testing.T) string {
	t.Helper()
	surface, err := operations.SurfaceWorkspace(referenceStandardCRDRoot(t), "ledger")
	if err != nil {
		t.Fatalf("derive surface: %v", err)
	}
	for _, operation := range surface.Operations {
		if operation.ID == "ledger.update.sales.order" {
			return operation.Binding
		}
	}
	t.Fatal("the fixture no longer derives ledger.update.sales.order")
	return ""
}
func TestTheReferenceFixtureVocabularyIsHonoured(t *testing.T) {
	loaded, err := workspace.Load(referenceStandardCRDRoot(t))
	if err != nil {
		t.Fatalf("load reference standard-crud: %v", err)
	}

	// The adapter is deliberately configured with the vocabulary the fixture
	// declares, which is what a Host composing this workspace would do.
	words := standardadapter.Outcomes{
		Created:  "created",
		Updated:  "cancelled", // the fixture's word for a completed update
		Conflict: "conflict",
	}
	writer, reader := openReferenceDatabase(t)
	adapter, err := standardadapter.New(loaded.World, writer, sqlitedialect.NewDialect(), "sales_core")
	if err != nil {
		t.Fatalf("compose adapter: %v", err)
	}
	adapter.OutcomeWords = words

	if _, err := writer.Exec(`INSERT INTO orders (order_id, status) VALUES (1, 'open')`); err != nil {
		t.Fatalf("seed row: %v", err)
	}

	// The binding the derivation named for update is the one this check uses,
	// and the fixture declares it with `realize sales.order.cancel`.
	updateBinding := derivedUpdateBinding(t)
	if updateBinding != "sales.order.cancel" {
		t.Fatalf("derived update binding=%q, want sales.order.cancel", updateBinding)
	}

	resolver := driver.NewResolver(loaded.World)
	invocation, err := resolver.InvokeCapability(
		context.Background(), "ledger", core.CanonicalID(updateBinding),
		referenceAdapterResolver{adapter: adapter},
		map[string]any{
			"sales.order.order_id":        int64(1),
			"sales.order.status":          "cancelled",
			"expected:sales.order.status": "open",
		},
	)
	if err != nil {
		t.Fatalf("the fixture's declared vocabulary must be honoured: %v", err)
	}
	if invocation.Result.Outcome != "cancelled" {
		t.Fatalf("outcome=%q, want the declared word \"cancelled\"", invocation.Result.Outcome)
	}

	var status string
	if err := reader.QueryRow(`SELECT status FROM orders WHERE order_id = 1`).Scan(&status); err != nil {
		t.Fatalf("independent read: %v", err)
	}
	if status != "cancelled" {
		t.Fatalf("status=%q, want \"cancelled\"", status)
	}
}

// TestAnUndeclaredWordIsRefused fixes the other direction: when the adapter is
// configured with a word the capability does not declare, it must refuse
// before emitting it rather than let capabilityinvoke reject the result
// downstream.
//
// The fixture declares `cancelled` and `conflict` for sales.order.cancel but
// NOT `updated`. The adapter is left at its default vocabulary, so a successful
// update would answer `updated` - which the declaration does not carry. The
// row is seeded and the expected state matches, so the write reaches the
// success path; that is where the undeclared word must be refused.
func TestAnUndeclaredWordIsRefused(t *testing.T) {
	loaded, err := workspace.Load(referenceStandardCRDRoot(t))
	if err != nil {
		t.Fatalf("load reference standard-crud: %v", err)
	}
	writer, _ := openReferenceDatabase(t)
	adapter, err := standardadapter.New(loaded.World, writer, sqlitedialect.NewDialect(), "sales_core")
	if err != nil {
		t.Fatalf("compose adapter: %v", err)
	}
	// The default word for a completed update is `updated`, which
	// sales.order.cancel does not declare.
	if adapter.OutcomeWords.Updated != "" {
		t.Fatalf("this test needs the package default, got %q", adapter.OutcomeWords.Updated)
	}
	if _, err := writer.Exec(`INSERT INTO public.orders (order_id, status) VALUES (1, 'open')`); err != nil {
		t.Fatalf("seed row: %v", err)
	}
	_, err = adapter.Invoke(context.Background(), "sales.order.cancel", map[string]any{
		"sales.order.order_id":        int64(1),
		"sales.order.status":          "cancelled",
		"expected:sales.order.status": "open",
	})
	if err == nil {
		t.Fatal("an undeclared outcome word must be refused instead of emitted")
	}
	// The refusal names the declared words, so a reader can act on it.
	if !strings.Contains(err.Error(), "does not declare outcome") {
		t.Fatalf("the refusal must name the vocabulary mismatch: %v", err)
	}
}
