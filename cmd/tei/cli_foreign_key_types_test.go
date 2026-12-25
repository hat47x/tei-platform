package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// A foreign key PostgreSQL cannot create stops both commands that write its
// SQL, and stops neither the declaration check nor SQLite, which accepts it.
func TestAForeignKeyPostgresCannotJoinStopsThePlan(t *testing.T) {
	root := t.TempDir()
	write := func(name, text string) string {
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	write("tei.workspace.yaml", "workspace: fk_types\nformatVersion: 1\nsources:\n  - semantic\n  - databases\n")
	write("semantic/sales/order.tei", "namespace sales\n\ndata Order {\n    candidate-key OrderKey {\n        field sales.order.id\n    }\n    attribute id type std.integer\n}\n")
	write("semantic/sales/line.tei", "namespace sales\n\ndata Line {\n    candidate-key LineKey {\n        field sales.line.id\n    }\n    attribute id type std.integer\n    attribute order_id type std.decimal\n}\n")
	write("databases/sales-core/database.tei", "database sales_core {\n    kind relational\n    ownership managed-here\n    uses semantic sales\n}\n")
	write("databases/sales-core/persistence/order.tei", "persist sales_core.order {\n    database sales_core\n    semantic sales.order\n    table public.orders\n\n    column sales.order.id -> id storage int64 required\n\n    primary-key sales.order.id\n}\n")
	line := func(storage string) {
		write("databases/sales-core/persistence/line.tei", "persist sales_core.line {\n    database sales_core\n    semantic sales.line\n    table public.lines\n\n    column sales.line.id -> id storage int64 required\n    column sales.line.order_id -> order_id storage "+storage+" required\n\n    primary-key sales.line.id\n\n    foreign-key lines_order {\n        source sales.line.order_id\n        references sales_core.order\n        target sales.order.id\n    }\n}\n")
	}
	actual := write("actual.json", `{"database":"sales_core","tables":[]}`)
	binary := buildCLIForLifecycle(t)
	run := func(args ...string) (string, int) {
		command := exec.Command(binary, append(args, "-workspace", root)...)
		output, _ := command.CombinedOutput()
		return string(output), command.ProcessState.ExitCode()
	}
	plan := func(provider string) []string {
		return []string{"plan-migration", "-database", "sales_core", "-provider", provider, "-actual", actual, "-version", "1"}
	}
	schemaSQL := []string{"desired-schema", "-database", "sales_core", "-provider", "postgres", "-format", "sql"}

	line("decimal")
	for _, args := range [][]string{plan("postgres"), schemaSQL} {
		if output, code := run(args...); code != 2 || !strings.Contains(output, "lines_order") || !strings.Contains(output, "42804") {
			t.Errorf("%s: exit %d, want 2 naming the key and 42804:\n%s", args[0], code, output)
		}
	}
	for _, args := range [][]string{{"validate"}, plan("sqlite")} {
		if output, code := run(args...); code != 0 {
			t.Errorf("%v: exit %d, want 0:\n%s", args, code, output)
		}
	}
	line("int64")
	for _, args := range [][]string{plan("postgres"), schemaSQL} {
		if output, code := run(args...); code != 0 || !strings.Contains(output, "FOREIGN KEY") {
			t.Errorf("%s with one type: exit %d:\n%s", args[0], code, output)
		}
	}
}
