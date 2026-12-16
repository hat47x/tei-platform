package targetgen_test

import (
	"database/sql"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"tei/internal/targetgen"
)

// readerRealDBName is the disposable database this test is allowed to modify.
// The suite is named in .github/workflows/tei-postgres-unrun-suites-ci.yml.
const readerRealDBName = "tei_fixture"

// realReaderDatabase opens the disposable database and refuses to run against
// any other one.
func realReaderDatabase(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TEI_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TEI_TEST_POSTGRES_DSN is unset; real PostgreSQL reader not run")
	}
	if os.Getenv("TEI_TEST_POSTGRES_CONFIRM_ISOLATED") != readerRealDBName {
		t.Fatalf("refusing to modify the database without the disposable-database confirmation %q", readerRealDBName)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal("cannot initialize the isolated PostgreSQL database")
	}
	t.Cleanup(func() { _ = db.Close() })
	var actual string
	if err := db.QueryRow("select current_database()").Scan(&actual); err != nil {
		t.Fatalf("cannot read current_database: %v", err)
	}
	if actual != readerRealDBName {
		t.Fatalf("expected %q, got %q: refusing to modify a database this test does not own",
			readerRealDBName, actual)
	}
	return db
}

// The generated application reads real rows with the Workspace's declared SQL
// and answers each Rule for each row. The expected answers are decided from
// the rule text and from the rows the test inserted — not from the output.
//
// The table is created here rather than by the Workspace's migration so the
// test does not depend on that path succeeding; what it checks is the reader,
// and the SQL the Workspace declares reads exactly this table.
func TestTheGeneratedApplicationReadsRealRows(t *testing.T) {
	db := realReaderDatabase(t)
	if _, err := db.Exec(`drop table if exists public.order_lines`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.Exec(`drop table if exists public.order_lines`) })
	// The table shape the Workspace's SQL expects: the columns it selects.
	if _, err := db.Exec(`create table public.order_lines (
		order_line_id bigint not null primary key,
		line_number bigint not null,
		item_code varchar not null,
		quantity numeric not null,
		unit_price numeric not null,
		shipped_on date,
		order_id bigint not null
	)`); err != nil {
		t.Fatalf("create the table the declared SQL reads: %v", err)
	}
	// Two rows under one order. The declared SQL reads where order_id = :order_id.
	if _, err := db.Exec(`insert into public.order_lines
		(order_line_id, line_number, item_code, quantity, unit_price, order_id)
		values (1, 1, 'A-100', 2, 100, 1001), (2, 2, 'B-200', 0, 250, 1001)`); err != nil {
		t.Fatalf("seed the rows: %v", err)
	}

	root := filepath.Join(repositoryRoot(t), "reference", "workspace")
	if _, err := os.Stat(filepath.Join(root, "tei.workspace.yaml")); err != nil {
		t.Skipf("the reference Workspace is unavailable: %v", err)
	}
	binary := buildOrderLineReader(t, root)

	// The connection string reaches the generated application through the
	// environment only, which is what the program is written to read.
	run := exec.Command(binary, "-read", "order_id=1001")
	run.Env = append(os.Environ(), "TEI_TARGET_PG_DSN="+os.Getenv("TEI_TEST_POSTGRES_DSN"))
	output, err := run.CombinedOutput()
	if err != nil {
		t.Fatalf("the generated application did not read the database: %v\n%s", err, output)
	}

	// The expectations are decided from the rule text ("positive" is greater
	// than zero) and from the two rows the test inserted.
	const want = "1\tsales.order_line.line_number_positive\tsatisfied\n" +
		"1\tsales.order_line.quantity_positive\tsatisfied\n" +
		"2\tsales.order_line.line_number_positive\tsatisfied\n" +
		"2\tsales.order_line.quantity_positive\tnot-satisfied\n"
	if got := string(output); got != want {
		t.Fatalf("the generated application answered:\n%s\nwant:\n%s", got, want)
	}

	// An SQL alias can repeat a declared column even when the mapping
	// itself is unambiguous. On the second row quantity is zero and unit
	// price is positive. Picking the first or last occurrence silently
	// changes the answer in one of these two orders.
	for _, tc := range []struct{ name, columns string }{
		{"alias-first", "unit_price AS quantity, quantity,"},
		{"alias-last", "quantity, unit_price AS quantity,"},
		{"undeclared-label", "quantity AS extra_label, unit_price AS extra_label, quantity,"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			workspace := t.TempDir()
			copyTree(t, root, workspace)
			path := filepath.Join(workspace, "databases", "sales-core", "query-realizations", "order-line-find-by-order.sql")
			sql, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Count(string(sql), "quantity,") != 1 {
				t.Fatal("expected one quantity in the reference SELECT list")
			}
			changed := strings.Replace(string(sql), "quantity,", tc.columns, 1)
			if err := os.WriteFile(path, []byte(changed), 0o600); err != nil {
				t.Fatal(err)
			}
			app := buildOrderLineReader(t, workspace)
			// Even an empty result has a column shape. Refuse it before
			// scanning rows, not as a side effect of reading the first value.
			for _, order := range []string{"1001", "1003"} {
				cmd := exec.Command(app, "-read", "order_id="+order)
				cmd.Env = append(os.Environ(), "TEI_TARGET_PG_DSN="+os.Getenv("TEI_TEST_POSTGRES_DSN"))
				stdout, err := cmd.Output()
				exit, ok := err.(*exec.ExitError)
				if !ok || exit.ExitCode() != 1 || len(stdout) != 0 {
					t.Errorf("order %s: expected refusal with no answers; err=%v stdout=%q", order, err, stdout)
					continue
				}
				// Even a label outside the declaration must not reach callers.
				const wantError = "the Contract Query returned a repeated column name"
				if got := strings.TrimSpace(string(exit.Stderr)); got != wantError {
					t.Errorf("order %s: got diagnostic %q, want %q", order, got, wantError)
				}
			}
		})
	}
}

func buildOrderLineReader(t *testing.T, root string) string {
	t.Helper()
	const readerID = "sales_core/sales_core.order_line/find_by_order/sql/postgres"
	app, err := targetgen.Generate(targetgen.Options{
		Root: root,
		Rules: []string{
			"sales.order_line.quantity_positive",
			"sales.order_line.line_number_positive",
		},
		ReaderID: readerID,
	})
	if err != nil {
		t.Fatalf("generate with the declared reader: %v", err)
	}
	if app.Reader == nil || app.Reader.ID != readerID {
		t.Fatalf("the generation did not use the named reader")
	}

	built, err := targetgen.Build(targetgen.BuildOptions{
		Generation: app,
		Dir:        filepath.Join(t.TempDir(), "build"),
		ModulePath: "example.com/generated-reader",
	})
	if err != nil {
		t.Fatalf("build the generated application: %v", err)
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

// The generated application refuses to run without a connection string, and
// says which variable it needs. A program that guessed a connection would be
// one that could reach a database nobody told it about.
func TestTheGeneratedApplicationRefusesWithoutAConnectionString(t *testing.T) {
	root := filepath.Join(repositoryRoot(t), "reference", "workspace")
	if _, err := os.Stat(filepath.Join(root, "tei.workspace.yaml")); err != nil {
		t.Skipf("the reference Workspace is unavailable: %v", err)
	}
	app, err := targetgen.Generate(targetgen.Options{
		Root: root,
		Rules: []string{
			"sales.order_line.quantity_positive",
			"sales.order_line.line_number_positive",
		},
		ReaderID: "sales_core/sales_core.order_line/find_by_order/sql/postgres",
	})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	built, err := targetgen.Build(targetgen.BuildOptions{
		Generation: app,
		Dir:        filepath.Join(t.TempDir(), "build"),
		ModulePath: "example.com/generated-reader",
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
	// A clean environment: no connection string at all.
	var env []string
	for _, entry := range os.Environ() {
		if !strings.HasPrefix(entry, "TEI_TARGET_PG_DSN=") {
			env = append(env, entry)
		}
	}
	run := exec.Command(binary, "-read", "order_id=1001")
	run.Env = env
	output, err := run.CombinedOutput()
	if err == nil {
		t.Fatalf("the generated application read without a connection string:\n%s", output)
	}
	if !strings.Contains(string(output), "TEI_TARGET_PG_DSN") {
		t.Fatalf("the refusal does not name the variable it needs:\n%s", output)
	}
}

// A required input the caller did not supply is refused, and the refusal
// names it. The connection is opened first, so this test uses a real
// disposable database: the input check happens against a database that
// answered.
func TestTheGeneratedApplicationRefusesAMissingRequiredInput(t *testing.T) {
	db := realReaderDatabase(t)
	_ = db
	root := filepath.Join(repositoryRoot(t), "reference", "workspace")
	if _, err := os.Stat(filepath.Join(root, "tei.workspace.yaml")); err != nil {
		t.Skipf("the reference Workspace is unavailable: %v", err)
	}
	app, err := targetgen.Generate(targetgen.Options{
		Root: root,
		Rules: []string{
			"sales.order_line.quantity_positive",
			"sales.order_line.line_number_positive",
		},
		ReaderID: "sales_core/sales_core.order_line/find_by_order/sql/postgres",
	})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	built, err := targetgen.Build(targetgen.BuildOptions{
		Generation: app,
		Dir:        filepath.Join(t.TempDir(), "build"),
		ModulePath: "example.com/generated-reader",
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
	// A reachable database, so the refusal is about the input and not about
	// the connection.
	run := exec.Command(binary, "-read")
	run.Env = append(os.Environ(), "TEI_TARGET_PG_DSN="+os.Getenv("TEI_TEST_POSTGRES_DSN"))
	output, err := run.CombinedOutput()
	if err == nil {
		t.Fatalf("the generated application read without a required input:\n%s", output)
	}
	if !strings.Contains(string(output), "order_id") {
		t.Fatalf("a missing required input was not named:\n%s", output)
	}
}
