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

// A generated application whose connection reaches a different database than
// the one its Workspace declares is refused.
//
// Reading a database of the right shape but the wrong identity would report
// the wrong rows under the right Rules, and every answer would look correct.
// The generated reader therefore compares what it reached against the database
// the declaration names, when the caller says which physical database that is.
func TestTheGeneratedApplicationRefusesAnotherDatabase(t *testing.T) {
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
	if app.Reader == nil {
		t.Fatal("the generation names no reader")
	}
	// The declaration names the logical Database definition.
	if string(app.Reader.Database) != "sales_core" {
		t.Fatalf("the reader belongs to database %q, want sales_core", app.Reader.Database)
	}
	built, err := targetgen.Build(targetgen.BuildOptions{
		Generation: app,
		Dir:        filepath.Join(t.TempDir(), "build"),
		ModulePath: "example.com/wrong-database",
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

	// A reachable database, but the caller says the reader belongs to a
	// different one. The refusal is about the identity, not the connection.
	dsn := os.Getenv("TEI_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TEI_TEST_POSTGRES_DSN is unset; the database-identity refusal is not run")
	}
	run := exec.Command(binary, "-read", "order_id=1001")
	run.Env = append(os.Environ(),
		"TEI_TARGET_PG_DSN="+dsn,
		"TEI_TARGET_PG_DATABASE=not_the_declared_database")
	output, err := run.CombinedOutput()
	if err == nil {
		t.Fatalf("the application read another database's rows:\n%s", output)
	}
	text := string(output)
	if !strings.Contains(text, "refusing to read another database") {
		t.Fatalf("the refusal does not state the reason:\n%s", text)
	}
	if !strings.Contains(text, "sales_core") {
		t.Fatalf("the refusal does not name the declared database:\n%s", text)
	}
	// It names the setting to correct and neither database: the page shows the
	// same sentence.
	if !strings.Contains(text, "TEI_TARGET_PG_DATABASE") || strings.Contains(text, "not_the_declared_database") {
		t.Fatalf("the refusal does not name the setting alone:\n%s", text)
	}
}

// Without the physical database name the reader does not claim it checked.
// The declaration names a logical Database, not a physical one, so the two
// cannot be compared unless the caller says what the physical name is.
func TestTheGeneratedApplicationReadsWhenNoDatabaseNameIsGiven(t *testing.T) {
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
		ModulePath: "example.com/no-database-name",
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
	// A connection that cannot reach anything: the failure must be about the
	// connection, which proves the database check did not run without a name.
	run := exec.Command(binary, "-read", "order_id=1001")
	env := []string{}
	for _, entry := range os.Environ() {
		if strings.HasPrefix(entry, "TEI_TARGET_PG_") {
			continue
		}
		env = append(env, entry)
	}
	env = append(env, "TEI_TARGET_PG_DSN=postgres://127.0.0.1:1/none?sslmode=disable")
	run.Env = env
	output, _ := run.CombinedOutput()
	if strings.Contains(string(output), "refusing to read another database") {
		t.Fatalf("the reader compared databases without being told the physical name:\n%s", output)
	}
}
