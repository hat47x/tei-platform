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

	"tei/internal/database/migration"
)

// The migration loop a person runs, from the CLI alone: observe a real
// database, plan the difference, write the version, apply that declaration,
// and read the result back from the database.
//
// Each stage is the product's own command, invoked as a user invokes it. The
// expected end state comes from the declaration's statements and is checked
// against what PostgreSQL holds afterwards — not against the command's report.
func TestTheMigrationRoleFromObservationToAppliedDeclaration(t *testing.T) {
	db := newMigrationGuardDB(t)
	cli := buildProductCLI(t)
	dsn := os.Getenv("TEI_PROBE_CREDENTIAL")
	dir := t.TempDir()
	workspaceRoot := filepath.Join(dir, "workspace")
	if err := os.CopyFS(workspaceRoot, os.DirFS(filepath.Join("..", "..", "reference", "workspace"))); err != nil {
		t.Fatal(err)
	}
	// Give the disposable development database a dedicated injection target.
	dev := filepath.Join(workspaceRoot, "environments", "development", "environment.tei")
	env, err := os.ReadFile(dev)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dev, bytes.ReplaceAll(env, []byte("TEI_DATABASE_CREDENTIAL"), []byte("TEI_LOOP_CREDENTIAL")), 0600); err != nil {
		t.Fatal(err)
	}
	snapshotPath := filepath.Join(dir, "snapshot.json")
	planPath := filepath.Join(dir, "plan.json")
	declPath := filepath.Join(dir, "migration.tei")

	// Never include the DSN in a failing command's diagnostics.
	if err := exec.Command(cli, "db-introspect", "-provider", "postgres", "-dsn", dsn, "-database", "sales_core", "-snapshot-out", snapshotPath).Run(); err != nil {
		t.Fatalf("observe disposable database: %v", err)
	}
	// Stage 2: plan, and emit both forms from the one plan.
	runCLI(t, cli,
		"plan-migration",
		"-workspace", workspaceRoot,
		"-database", "sales_core",
		"-provider", "postgres",
		"-actual", snapshotPath,
		"-version", "20261208_001",
		"-plan-out", planPath)
	// The declaration form is emitted by the same plan, written by a second
	// invocation: one command writes one form.
	runCLI(t, cli,
		"plan-migration",
		"-workspace", workspaceRoot,
		"-database", "sales_core",
		"-provider", "postgres",
		"-actual", snapshotPath,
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

	// Write into the same workspace, preserving the shipped historical version.
	versions := filepath.Join(workspaceRoot, "databases", "sales-core", "migrations")
	legacyPath := filepath.Join(versions, "20260826_001", "migration.tei")
	legacy, err := os.ReadFile(legacyPath)
	if err != nil {
		t.Fatal(err)
	}
	args := []string{"plan-migration", "-workspace", workspaceRoot, "-database", "sales_core", "-provider", "postgres", "-actual", snapshotPath, "-version", "20261208_001", "-write-version"}
	runCLI(t, cli, args...)
	if err := exec.Command(cli, args...).Run(); err == nil {
		t.Fatal("repeated write-version succeeded")
	}
	written, err := os.ReadFile(filepath.Join(versions, "20261208_001", "migration.tei"))
	if err != nil || !bytes.Equal(written, declaration) || !bytes.Contains(written, []byte("based-on ")) {
		t.Fatalf("written version differs from plan-source or lacks its observation: %v", err)
	}
	if after, err := os.ReadFile(legacyPath); err != nil || !bytes.Equal(legacy, after) {
		t.Fatal("shipped migration changed")
	}
	// The loader uses the declared ID even when its directory has another name.
	original := filepath.Join(versions, "20261208_001")
	if err := os.Rename(original, filepath.Join(versions, "initial")); err != nil {
		t.Fatal(err)
	}
	if output, err := exec.Command(cli, args...).CombinedOutput(); err == nil || !bytes.Contains(output, []byte("already exists")) {
		t.Fatal("did not refuse a duplicate ID under a different directory")
	}
	if _, err := os.Stat(original); !os.IsNotExist(err) {
		t.Fatal("created a duplicate version directory")
	}
	fingerprint := runCLI(t, cli,
		"migration-fingerprint",
		"-workspace", workspaceRoot,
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
	// A database that already carries the native history table is not the
	// empty observation used for this version. The planning projection must
	// not make that structural difference invisible to the apply guard.
	tx, err := db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if err := migration.EnsureHistoryTable(t.Context(), tx); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	apply := []string{"migration-apply", "-workspace", workspaceRoot, "-version", "20261208_001", "-instance", "sales_core.dev", "-apply"}
	output, err := exec.Command(cli, append(append([]string(nil), apply...), "-allow-destructive", "20261208_001")...).Output()
	if err == nil || !bytes.Contains(output, []byte("the database changed since version")) {
		t.Fatal("the initial version must refuse the different physical observation")
	}
	var unchanged bool
	if err := db.QueryRow(`SELECT to_regclass('public.orders') IS NULL
		AND to_regclass('public.order_lines') IS NULL
		AND NOT EXISTS (SELECT 1 FROM public.tei_migration_history)`).Scan(&unchanged); err != nil || !unchanged {
		t.Fatalf("the refused apply changed the tables or history: %v", err)
	}
	if _, err := db.Exec("DROP TABLE public.tei_migration_history"); err != nil {
		t.Fatal(err)
	}
	runCLI(t, cli, apply...)
	after := filepath.Join(dir, "after.json")
	if err := exec.Command(cli, "db-introspect", "-provider", "postgres", "-dsn", dsn, "-database", "sales_core", "-snapshot-out", after).Run(); err != nil {
		t.Fatalf("observe after apply: %v", err)
	}
	result := runCLI(t, cli, "plan-migration", "-workspace", workspaceRoot, "-database", "sales_core", "-provider", "postgres", "-actual", after, "-version", "20261208_002")
	var again struct {
		Realizations []struct {
			Statements []string `json:"statements"`
		} `json:"realizations"`
	}
	if err := json.Unmarshal([]byte(result), &again); err != nil || len(again.Realizations) != 1 || len(again.Realizations[0].Statements) != 0 {
		t.Fatalf("a fresh plan after apply must contain no application SQL: %v", err)
	}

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
	// Check the shipped orders independently of the planner's own SQL.
	for _, name := range []string{"seed-orders.sql", "seed.sql"} {
		data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "destination-order-change", name))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(string(data)); err != nil {
			t.Fatalf("load %s: %v", name, err)
		}
	}
	var matches bool
	if err := db.QueryRow(`SELECT (SELECT count(*) FROM public.orders)=3
 AND (SELECT count(*) FROM public.order_lines WHERE order_id=1001)=3
 AND (SELECT count(*) FROM public.order_lines WHERE order_id=1002)=2
 AND NOT EXISTS (SELECT 1 FROM public.order_lines WHERE order_id=1003)
 AND count(*)=1 AND bool_and(id='20261208_001' AND checksum=$1 AND state='applied')
 FROM public.tei_migration_history`, strings.TrimSpace(fingerprint)).Scan(&matches); err != nil || !matches {
		t.Fatalf("unexpected order rows or version history: %v", err)
	}

	// An existing database that already matches the declaration, beside a table no
	// mapping names: plan-migration has no statement to write, so a data correction
	// written by hand is its first version. It runs only with the observation it
	// was written for.
	if _, err := db.Exec("DROP TABLE public.tei_migration_history; CREATE TABLE public.undeclared (id int4)"); err != nil {
		t.Fatal(err)
	}
	if err := exec.Command(cli, "db-introspect", "-provider", "postgres", "-dsn", dsn, "-database", "sales_core", "-snapshot-out", after).Run(); err != nil {
		t.Fatalf("observe the existing database: %v", err)
	}
	basedOn := runCLI(t, cli, "migration-fingerprint", "-workspace", workspaceRoot, "-database", "sales_core", "-actual", after)
	byHand := filepath.Join(versions, "20261224_001", "migration.tei")
	if err := os.MkdirAll(filepath.Dir(byHand), 0o755); err != nil {
		t.Fatal(err)
	}
	correct := []string{"migration-apply", "-workspace", workspaceRoot, "-version", "20261224_001", "-instance", "sales_core.dev", "-apply", "-allow-destructive", "20261224_001"}
	for _, step := range []struct{ name, line, before, refusal string }{
		{"without based-on", "", "SELECT 1", "no migration history"},
		{"after the schema changed", basedOn, "ALTER TABLE public.orders ADD COLUMN by_hand text", "the database changed since version"},
		{"as observed", basedOn, "ALTER TABLE public.orders DROP COLUMN by_hand", ""},
	} {
		if _, err := db.Exec(step.before); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(byHand, []byte("migration 20261224_001 {\n    database sales_core\n    recovery forward-fix\n    "+step.line+"\n    data sql postgres {\n        UPDATE public.orders SET total_amount = 1 WHERE order_id = 1001;\n    }\n}\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		output, err := exec.Command(cli, correct...).Output()
		if (err == nil) != (step.refusal == "") || !bytes.Contains(output, []byte(step.refusal)) {
			t.Fatalf("%s: %v", step.name, err)
		}
		var corrected, recorded bool
		if err := db.QueryRow(`SELECT (SELECT total_amount = 1 FROM public.orders WHERE order_id = 1001), to_regclass('public.tei_migration_history') IS NOT NULL`).Scan(&corrected, &recorded); err != nil || corrected != (step.refusal == "") || recorded != corrected {
			t.Fatalf("%s: corrected %v, recorded %v: %v", step.name, corrected, recorded, err)
		}
	}

	// 20260826_001 is still declared and not applied. The next version by hand
	// runs only when it states what it follows.
	next := filepath.Join(versions, "20261224_002", "migration.tei")
	if err := os.MkdirAll(filepath.Dir(next), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, line := range []string{"", "parent 20261224_001"} {
		if err := os.WriteFile(next, []byte("migration 20261224_002 {\n    database sales_core\n    recovery forward-fix\n    "+line+"\n    schema sql postgres {\n        CREATE TABLE public.next (id int4);\n    }\n}\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		output, err := exec.Command(cli, "migration-apply", "-workspace", workspaceRoot, "-version", "20261224_002", "-instance", "sales_core.dev", "-apply").Output()
		if (err == nil) != (line != "") || line == "" && !bytes.Contains(output, []byte("version 20260826_001, whose name comes before it")) {
			t.Fatalf("next version with %q: %v", line, err)
		}
		var ran, recorded bool
		if err := db.QueryRow(`SELECT to_regclass('public.next') IS NOT NULL, EXISTS (SELECT 1 FROM public.tei_migration_history WHERE id = '20261224_002')`).Scan(&ran, &recorded); err != nil || ran != (line != "") || recorded != ran {
			t.Fatalf("next version with %q: ran %v, recorded %v: %v", line, ran, recorded, err)
		}
	}
	checkTheModelIsComparedAfterTheLastVersion(t)
}

// Once every declared version has run, the database must be what the model
// states. What the model does not state is kept and is not a difference.
func checkTheModelIsComparedAfterTheLastVersion(t *testing.T) {
	db := newMigrationGuardDB(t)
	version := func(id, statement string) string {
		return "migration " + id + " {\n    database sales_core\n    recovery forward-fix\n    schema sql postgres {\n        " + statement + ";\n    }\n}\n"
	}
	root := writeDeclarationProbeWorkspace(t, version("20261227_001", "CREATE TABLE public.orders (order_id bigint PRIMARY KEY, legacy text)"))
	writeWorkspaceFile(t, root, "tei.workspace.yaml",
		"workspace: declared_apply_probe\nformatVersion: 1\nsources:\n  - plugins\n  - bundles\n  - semantic\n  - databases\n  - environments\n")
	writeWorkspaceFile(t, root, "databases/sales-core/database.tei", "database sales_core {\n    kind relational\n    ownership managed-here\n    uses semantic sales\n}\n")
	model := func(optional ...string) {
		attributes, columns := "", ""
		for _, name := range optional {
			attributes += "    attribute " + name + " type std.text\n"
			columns += "    column sales.orders." + name + " -> " + name + " storage text optional\n"
		}
		writeWorkspaceFile(t, root, "semantic/sales/orders.tei", "namespace sales\n\ndata Orders {\n    candidate-key OrderKey {\n        field sales.orders.order_id\n    }\n    attribute orderId type std.integer\n"+attributes+"}\n")
		writeWorkspaceFile(t, root, "databases/sales-core/persistence/orders.tei", "persist sales_core.orders {\n    database sales_core\n    semantic sales.orders\n    table public.orders\n\n    column sales.orders.order_id -> order_id storage int64 required\n"+columns+"\n    primary-key sales.orders.order_id\n}\n")
	}
	declare := func(id, statement string) {
		writeWorkspaceFile(t, root, "databases/sales-core/migrations/"+id+"/migration.tei", version(id, statement))
	}
	apply := func(id, code, pending, kept, statement string) {
		t.Helper()
		exit, envelope := runMigrationApply(t, "-workspace", root, "-version", id, "-apply")
		raw, err := json.Marshal(envelope["result"])
		if err != nil {
			t.Fatal(err)
		}
		var result migrationApplyResult
		if err := json.Unmarshal(raw, &result); err != nil || result.Model == nil {
			t.Fatalf("version %s reports no comparison: %v %v", id, err, envelope)
		}
		if (exit == 0) != (code == "") || migrationErrorCode(envelope) != code || !result.Applied ||
			strings.Join(result.Model.Pending, ",") != pending || !strings.Contains(strings.Join(result.Model.Kept, ","), kept) ||
			(len(result.Model.Statements) == 0) != (statement == "") || !strings.Contains(migrationErrorMessage(envelope), statement) {
			t.Fatalf("version %s: exit %d, %v", id, exit, envelope)
		}
		var recorded bool
		if err := db.QueryRow("SELECT EXISTS (SELECT 1 FROM public.tei_migration_history WHERE id = $1 AND state = 'applied')", id).Scan(&recorded); err != nil || !recorded {
			t.Fatalf("version %s is not recorded: %v", id, err)
		}
	}
	model("carrier")
	declare("20261227_002", "ALTER TABLE public.orders ADD COLUMN carrier text")
	apply("20261227_001", "", "20261227_002", "", "")
	apply("20261227_002", "", "", "legacy", "")
	model("carrier", "note")
	declare("20261227_003", "CREATE TABLE public.side (id bigint)")
	apply("20261227_003", resultCodeMigrationModelDiffers, "", "side", `ADD COLUMN "note"`)
	declare("20261227_004", "ALTER TABLE public.orders ADD COLUMN note text")
	apply("20261227_004", "", "", "legacy", "")

	// Two mappings of one table are a valid declaration, but no model can be built
	// from them, as in a plan. That is not a match and not a difference.
	semantic, err := os.ReadFile(filepath.Join(root, "semantic", "sales", "orders.tei"))
	if err != nil {
		t.Fatal(err)
	}
	model("carrier")
	writeWorkspaceFile(t, root, "semantic/sales/orders.tei", string(semantic))
	writeWorkspaceFile(t, root, "databases/sales-core/persistence/notes.tei", "persist sales_core.notes {\n    database sales_core\n    semantic sales.orders\n    table public.orders\n\n    column sales.orders.note -> note storage text optional\n}\n")
	declare("20261227_005", "CREATE TABLE public.other (id bigint)")
	exit, envelope := runMigrationApply(t, "-workspace", root, "-version", "20261227_005", "-apply")
	result, _ := envelope["result"].(map[string]any)
	if _, compared := result["model"]; exit == 0 || migrationErrorCode(envelope) != resultCodeMigrationModelNotCompared || result["applied"] != true || compared {
		t.Fatalf("two mappings of one table: exit %d, %v", exit, envelope)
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
