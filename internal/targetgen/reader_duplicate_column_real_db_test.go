package targetgen_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tei/internal/targetgen"
)

// The generated reader maps result columns onto Attributes by name. A query that
// returns a declared column twice is legal SQL (a self-join or an aliased
// expression) but the read cannot then say which of the two values the
// declaration means. Before this the reader took the last occurrence and
// answered from it, so a Rule could decide the opposite of its meaning without
// any error.
//
// The expected answer is written from the meaning and the seed, before either
// path runs: quantity 1 is positive, so the Rule is satisfied. A read that
// mapped "quantity" to "quantity - 1" would answer not-satisfied.
const (
	duplicatedColumnReaderID = "sales_core/sales_core.order_line/find_by_order/sql/postgres"
	duplicatedColumnRule     = "sales.order_line.quantity_positive"
)

// resultColumnWorkspace copies the reference Workspace and changes only the
// quantity and unit-price projections, leaving the result declaration intact.
func resultColumnWorkspace(t *testing.T, projections string) string {
	t.Helper()
	root := t.TempDir()
	copyTree(t, filepath.Join("..", "..", "reference", "workspace"), root)
	sqlPath := filepath.Join(root, "databases", "sales-core", "query-realizations", "order-line-find-by-order.sql")
	sql, err := os.ReadFile(sqlPath)
	if err != nil {
		t.Fatal(err)
	}
	const anchor = "    quantity,\n    unit_price,\n"
	if strings.Count(string(sql), anchor) != 1 {
		t.Fatalf("the reference Query has no unique quantity column line")
	}
	edited := strings.Replace(string(sql), anchor, projections, 1)
	if err := os.WriteFile(sqlPath, []byte(edited), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// duplicatedColumnApplication generates and builds the application for the
// Workspace and returns the executable path.
func duplicatedColumnApplication(t *testing.T, root string) string {
	t.Helper()
	app, err := targetgen.Generate(targetgen.Options{
		Root:     root,
		Rules:    []string{duplicatedColumnRule},
		ReaderID: duplicatedColumnReaderID,
	})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	built, err := targetgen.Build(targetgen.BuildOptions{
		Generation: app,
		Dir:        filepath.Join(t.TempDir(), "build"),
		ModulePath: "example.com/duplicated-column",
	})
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	binary := filepath.Join(t.TempDir(), "app")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	if err := os.WriteFile(binary, built.Binary, 0o700); err != nil {
		t.Fatal(err)
	}
	return binary
}

// TestTheGeneratedApplicationRefusesADuplicatedResultColumn seeds the row the
// two cells disagree about, then runs the generated application over it. The
// application must refuse the read and say which column is ambiguous rather
// than answer the Rule from the wrong cell.
func TestTheGeneratedApplicationRefusesADuplicatedResultColumn(t *testing.T) {
	db := realReaderDatabase(t)
	for _, statement := range []string{
		`drop table if exists public.order_lines`,
		`create table public.order_lines (
			order_line_id bigint primary key,
			order_id bigint not null,
			line_number bigint not null,
			item_code varchar not null,
			quantity numeric not null,
			unit_price numeric,
			shipped_on date
		)`,
		`insert into public.order_lines
			(order_line_id, order_id, line_number, item_code, quantity, unit_price)
			values (1, 7201, 1, 'A-100', 1, 0)`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("prepare order_lines: %v", err)
		}
	}
	t.Cleanup(func() { _, _ = db.Exec(`drop table if exists public.order_lines`) })

	// Both numeric columns can be parsed by the rule, but only quantity is
	// positive. Swapping their positions must not swap their meaning.
	t.Run("reordered", func(t *testing.T) {
		app := duplicatedColumnApplication(t, resultColumnWorkspace(t, "    unit_price,\n    quantity,\n"))
		if answers := runReadMode(t, app, "order_id=7201"); answers != "1\tsales.order_line.quantity_positive\tsatisfied\n" {
			t.Fatalf("reordered columns answered %q, want satisfied from quantity 1, not unit price 0", answers)
		}
	})
	for _, tc := range []struct{ name, projections, diagnostic string }{
		{"duplicate", "    quantity,\n    quantity - 1 AS quantity,\n    unit_price,\n", `the declared column "quantity" 2 times`},
		{"missing", "    unit_price,\n", `the query does not return the declared column "quantity"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := duplicatedColumnApplication(t, resultColumnWorkspace(t, tc.projections))
			code, output := runReadModeWithCode(t, app, "order_id=7201")
			if code == 0 || !strings.Contains(output, tc.diagnostic) {
				t.Fatalf("exit=%d, want refusal naming the result column: %s", code, output)
			}
			if strings.Contains(output, duplicatedColumnRule) {
				t.Fatalf("the refused read still printed a Rule answer: %s", output)
			}
		})
	}
}

// runReadMode runs the generated application's -read mode and returns its
// output, failing the test on a non-zero exit.
func runReadMode(t *testing.T, binary string, args ...string) string {
	t.Helper()
	code, output := runReadModeWithCode(t, binary, args...)
	if code != 0 {
		t.Fatalf("the application exited %d: %s", code, output)
	}
	return output
}

// runReadModeWithCode runs the generated application's -read mode and returns
// its exit code and combined output. The application opens the same disposable
// database the test prepared through TEI_TARGET_PG_DSN.
func runReadModeWithCode(t *testing.T, binary string, args ...string) (int, string) {
	t.Helper()
	command := exec.Command(binary, append([]string{"-read"}, args...)...)
	command.Env = append(os.Environ(),
		"TEI_TARGET_PG_DSN="+os.Getenv("TEI_TEST_POSTGRES_DSN"),
	)
	output, err := command.CombinedOutput()
	if err == nil {
		return 0, string(output)
	}
	if exit, ok := err.(*exec.ExitError); ok {
		return exit.ExitCode(), string(output)
	}
	t.Fatalf("run the application: %v\n%s", err, output)
	return 0, ""
}
