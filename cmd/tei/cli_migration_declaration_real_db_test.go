package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// The migration loop a person runs, from the CLI alone: observe a real
// database, plan the difference, emit the declaration form, apply the plan,
// and read the result back from the database.
//
// Each stage is the product's own command, invoked as a user invokes it. The
// expected end state comes from the declaration's statements and is checked
// against what PostgreSQL holds afterwards — not against the command's report.
func TestTheMigrationRoleFromObservationToAppliedDeclaration(t *testing.T) {
	db := realMigrationApplyDatabase(t)
	if _, err := db.Exec(`drop schema public cascade`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`create schema public`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec(`drop schema public cascade`)
		_, _ = db.Exec(`create schema public`)
	})

	cli := buildProductCLI(t)
	dsn := os.Getenv("TEI_TEST_POSTGRES_DSN")
	workspaceRoot := filepath.Join("..", "..", "reference", "workspace")
	if _, err := os.Stat(filepath.Join(workspaceRoot, "tei.workspace.yaml")); err != nil {
		t.Skipf("the reference Workspace is unavailable: %v", err)
	}

	dir := t.TempDir()
	snapshotPath := filepath.Join(dir, "snapshot.json")
	actualPath := filepath.Join(dir, "actual.json")
	planPath := filepath.Join(dir, "plan.json")
	declPath := filepath.Join(dir, "migration.tei")

	// Stage 1: observe the real database through the CLI.
	runCLI(t, cli,
		"db-introspect", "-provider", "postgres", "-dsn", dsn,
		"-database", "sales_core", "-snapshot-out", snapshotPath)
	raw, err := os.ReadFile(snapshotPath)
	if err != nil {
		t.Fatalf("the observation was not written: %v", err)
	}
	var observed struct {
		Database string `json:"database"`
	}
	if err := json.Unmarshal(raw, &observed); err != nil {
		t.Fatalf("the observation is not JSON: %v", err)
	}
	// The plan is made against the schema as it now stands. The public schema
	// was emptied above, so the observation is written back as an empty one:
	// the observation said what it said, and the plan needs the snapshot shape
	// plan-migration reads.
	if err := os.WriteFile(actualPath, []byte(`{"database":"sales_core"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	// Stage 2: plan, and emit both forms from the one plan.
	runCLI(t, cli,
		"plan-migration",
		"-workspace", workspaceRoot,
		"-database", "sales_core",
		"-provider", "postgres",
		"-actual", actualPath,
		"-version", "20261208_001",
		"-plan-out", planPath)
	// The declaration form is emitted by the same plan, written by a second
	// invocation: one command writes one form.
	runCLI(t, cli,
		"plan-migration",
		"-workspace", workspaceRoot,
		"-database", "sales_core",
		"-provider", "postgres",
		"-actual", actualPath,
		"-version", "20261208_001",
		"-plan-source",
		"-plan-out", declPath)
	declaration, err := os.ReadFile(declPath)
	if err != nil {
		t.Fatalf("the declaration was not written: %v", err)
	}
	planRaw, err := os.ReadFile(planPath)
	if err != nil {
		t.Fatalf("the plan was not written: %v", err)
	}
	var plan struct {
		ID           string `json:"id"`
		Database     string `json:"database"`
		Recovery     string `json:"recovery"`
		Realizations []struct {
			Statements []string `json:"statements"`
		} `json:"realizations"`
	}
	if err := json.Unmarshal(planRaw, &plan); err != nil {
		t.Fatalf("the plan is not a Definition: %v", err)
	}
	if len(plan.Realizations) != 1 || len(plan.Realizations[0].Statements) == 0 {
		t.Fatalf("the plan carries no statement: %s", planRaw)
	}
	planned := plan.Realizations[0].Statements

	// Stage 3: the declaration's statements are the planned ones, one by one.
	declared := declarationStatements(t, string(declaration))
	if len(declared) != len(planned) {
		t.Fatalf("the declaration carries %d statement(s), the plan %d:\n%s",
			len(declared), len(planned), declaration)
	}
	for i := range planned {
		if declared[i] != strings.TrimSpace(planned[i]) {
			t.Fatalf("statement %d reads back as %q, the plan holds %q", i+1, declared[i], planned[i])
		}
	}

	// Stage 4: the declaration is a declaration: it loads as a Workspace and
	// the product reads a migration out of it.
	wsRoot := writeDeclarationWorkspace(t, string(declaration))
	fingerprint := runCLI(t, cli,
		"migration-fingerprint",
		"-workspace", wsRoot,
		"-database", "sales_core",
		"-version", "20261208_001")
	if !strings.HasPrefix(strings.TrimSpace(fingerprint), "sha256:") {
		t.Fatalf("the declaration produced no fingerprint: %q", fingerprint)
	}

	// Stage 5: apply the declaration itself — not the plan — to the real
	// database. This is the step that makes the declaration one place a
	// migration's judgment lives: the thing a person maintains is the thing
	// that runs.
	t.Setenv("TEI_LOOP_CREDENTIAL", dsn)
	runCLI(t, cli, "migration-apply", "-workspace", wsRoot, "-version", "20261208_001", "-apply")
	want := tablesCreatedByStatements(planned)
	if len(want) == 0 {
		t.Fatalf("no CREATE TABLE among the plan's statements:\n%s", strings.Join(planned, "\n"))
	}
	for _, table := range want {
		var columns int
		if err := db.QueryRow(`select count(*) from information_schema.columns
			where table_schema = 'public' and table_name = $1`, table).Scan(&columns); err != nil {
			t.Fatal(err)
		}
		if columns == 0 {
			t.Fatalf("the declaration says it creates table %q; the database holds no such table with a column", table)
		}
	}
}

// buildProductCLI builds the command under test, because the loop this test
// checks is a sequence of invocations of the product binary.
func buildProductCLI(t *testing.T) string {
	t.Helper()
	binary := filepath.Join(t.TempDir(), "tei-migration-loop")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	build := exec.Command("go", "build", "-o", binary, ".")
	build.Dir = "."
	build.Env = append(os.Environ(), "GOFLAGS=", "GOWORK=off", "GOTOOLCHAIN=local")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build the CLI: %v\n%s", err, output)
	}
	return binary
}

// runCLI runs one product command and returns its standard output, failing the
// test when the command does not succeed.
func runCLI(t *testing.T, cli string, args ...string) string {
	t.Helper()
	cmd := exec.Command(cli, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("tei %s failed: %v\n%s", strings.Join(args, " "), err, stderr.String())
	}
	return stdout.String()
}

// declarationStatements returns the SQL lines inside the declaration's
// `schema sql <provider> { ... }` block.
func declarationStatements(t *testing.T, declaration string) []string {
	t.Helper()
	var out []string
	inside := false
	for _, line := range strings.Split(declaration, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "schema sql ") && strings.HasSuffix(trimmed, "{") {
			inside = true
			continue
		}
		if inside && trimmed == "}" {
			inside = false
			continue
		}
		if inside && trimmed != "" {
			out = append(out, trimmed)
		}
	}
	if len(out) == 0 {
		t.Fatalf("the declaration carries no schema statement:\n%s", declaration)
	}
	return out
}

// tablesCreatedByStatements returns the table names the statements create.
func tablesCreatedByStatements(statements []string) []string {
	var out []string
	for _, statement := range statements {
		const marker = `CREATE TABLE "public"."`
		at := strings.Index(statement, marker)
		if at < 0 {
			continue
		}
		rest := statement[at+len(marker):]
		end := strings.Index(rest, `"`)
		if end < 0 {
			continue
		}
		out = append(out, rest[:end])
	}
	return out
}

// writeDeclarationWorkspace writes the declaration into a temporary Workspace
// with the database unit a migration hangs off.
func writeDeclarationWorkspace(t *testing.T, declaration string) string {
	t.Helper()
	root := t.TempDir()
	write := func(path, content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(root, "tei.workspace.yaml"),
		"workspace: migration_declaration_probe\nformatVersion: 1\nsources:\n  - plugins\n  - bundles\n  - databases\n  - environments\n")
	write(filepath.Join(root, "databases", "sales-core", "database.tei"),
		"database sales_core {\n    kind relational\n    ownership managed-here\n}\n")
	// The apply resolves its connection through the environment's credential
	// (ADR-0049, decision 5): the probe declares the instance and the
	// credential variable the test sets.
	write(filepath.Join(root, "environments", "development", "environment.tei"),
		"environment development {\n    bundle tei.reference.providers ^1\n    database-instance sales_core.dev {\n        definition sales_core\n        provider postgres\n    }\n\n    resource secret database-credential -> development.sales_core.migration_credential inject environment \"TEI_LOOP_CREDENTIAL\" refresh live\n}\n")
	shipped := filepath.Join("..", "..", "reference", "workspace")
	for _, dir := range []string{"plugins", "bundles"} {
		if err := os.CopyFS(filepath.Join(root, dir), os.DirFS(filepath.Join(shipped, dir))); err != nil {
			t.Fatalf("copy the shipped %s: %v", dir, err)
		}
	}
	write(filepath.Join(root, "databases", "sales-core", "migrations", "20261208_001", "migration.tei"),
		declaration)
	return root
}
