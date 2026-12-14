package targetgen_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/targetgen"
	"tei/internal/workspace"
)

// TestGeneratedReaderStopsWhenABindingSelectsACallableForm is the generation
// side of the execution-form contract: the generated application has no
// execution-form switch, so when the same target carries a native SQL
// realization and an executor Binding that selects a callable form, generation
// stops and names the binding rather than emitting a reader that disagrees with
// the composed executor. The expected error is fixed here, not derived from the
// implementation's wording choice alone: it must name the binding identity, the
// callable form, and the conflicting native realization.
func TestGeneratedReaderStopsWhenABindingSelectsACallableForm(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "databases", "sales-core", "query-realizations"), 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"tei.workspace.yaml":                "workspace: fixture\nformatVersion: 1\nsources:\n  - databases\n  - environments\n",
		"databases/sales-core/database.tei": "database sales_core {\n    kind relational\n    ownership external-observed\n}\n",
		"databases/sales-core/contracts/order-line.tei": `contract sales_core.order_line v1.0 {
    query find_by_order {
        input order_id type sales.order.order_id
        result sales.order_line many
    }
}
`,
		"environments/development/environment.tei": "environment development {\n    database-instance sales_core.dev {\n        definition sales_core\n        provider postgres\n    }\n}\n",
		"databases/sales-core/query-realizations/order-line-find-by-order.tei": `contract-query-sql-realization {
    database sales_core
    contract sales_core.order_line
    query find_by_order
    sql postgres {
        SELECT order_line_id, line_number FROM public.order_lines WHERE order_id = :order_id
    }
    input order_id -> order_id
    result {
        column order_line_id -> sales.order_line.order_line_id
        column line_number -> sales.order_line.line_number
    }
}
`,
		"environments/development/contract-query-executors/order-line-find-by-order.tei": `contract-query-executor-binding {
    environment development
    instance sales_core.dev
    database sales_core
    contract sales_core.order_line
    query find_by_order
    executor database.query.postgres
    form database-function
}
`,
	}
	for path, content := range files {
		full := filepath.Join(root, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("load the fixture Workspace: %v", err)
	}
	if len(loaded.World.ContractQueryExecutorBindings) != 1 {
		t.Fatalf("the fixture Workspace loaded %d bindings, want 1", len(loaded.World.ContractQueryExecutorBindings))
	}
	_, err = targetgen.DeclaredReaders(loaded)
	if err == nil {
		t.Fatal("generation produced readers although a binding selects a callable form for the same target")
	}
	message := err.Error()
	for _, want := range []string{
		"development/sales_core.dev/sales_core/sales_core.order_line/find_by_order",
		"database-function",
		"sales_core/sales_core.order_line/find_by_order/sql/postgres",
	} {
		if !strings.Contains(message, want) {
			t.Fatalf("the refusal does not name %q: %v", want, err)
		}
	}
}

// A binding that selects a callable form for a target with no native SQL
// realization keeps today's behaviour: no reader is emitted for that target,
// and generation does not stop for the other targets.
func TestGeneratedReaderSkipsCallableOnlyTargets(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "databases", "sales-core", "query-realizations"), 0o755); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"tei.workspace.yaml":                "workspace: fixture\nformatVersion: 1\nsources:\n  - databases\n",
		"databases/sales-core/database.tei": "database sales_core {\n    kind relational\n    ownership external-observed\n}\n",
		"databases/sales-core/contracts/order-line.tei": `contract sales_core.order_line v1.0 {
    query find_by_order {
        input order_id type sales.order.order_id
        result sales.order_line many
    }
}
`,
		"environments/development/contract-query-executors/order-line-find-by-order.tei": `contract-query-executor-binding {
    environment development
    instance sales_core.dev
    database sales_core
    contract sales_core.order_line
    query find_by_order
    executor database.query.postgres
    form database-function
}
`,
	}
	for path, content := range files {
		full := filepath.Join(root, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("load the fixture Workspace: %v", err)
	}
	readers, err := targetgen.DeclaredReaders(loaded)
	if err != nil {
		t.Fatalf("a callable-only target stopped generation: %v", err)
	}
	if len(readers) != 0 {
		t.Fatalf("a callable-only target emitted a reader: %+v", readers)
	}
}
