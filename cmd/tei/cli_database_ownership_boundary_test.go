package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// The expectations in this file are written from the adopted contract (database
// ownership, ADR-0049 decision 3, ADR-0027, staged adoption sections 2 and 4),
// not from what the commands print.

// The catalog the legacy owner has: the mapping below declares order_id and
// code only; code is CHAR(8) and nullable there, text and required here.
const ownershipCatalogOrders = `{"schema":"public","name":"orders","kind":"table","columns":[
  {"name":"order_id","physicalType":"pg_catalog.int8","nullable":false,"ordinal":1},
  {"name":"code","physicalType":"pg_catalog.bpchar(8)","nullable":true,"ordinal":2},
  {"name":"legacy_note","physicalType":"pg_catalog.text","nullable":true,"ordinal":3},
  {"name":"legacy_flag","physicalType":"pg_catalog.bool","nullable":true,"ordinal":4}],
  "primaryKey":["order_id"]}`

const ownershipCatalogExtraTable = `{"schema":"public","name":"legacy_audit","kind":"table","columns":[
  {"name":"id","physicalType":"pg_catalog.int8","nullable":false,"ordinal":1}]}`

const ownershipHandMigration = `migration 1 {
    database sales_core
    recovery forward-fix

    schema sql postgres {
        ALTER TABLE "public"."orders" ADD COLUMN "by_hand" text;
    }
}
`

func ownershipSnapshot(t *testing.T, tables ...string) string {
	t.Helper()
	return writeObservedSnapshot(t, `{"database":"sales_core","tables":[`+strings.Join(tables, ",")+`]}`)
}

func ownershipWorkspace(t *testing.T, ownership string) string {
	t.Helper()
	root := t.TempDir()
	writeWorkspaceFile(t, root, "tei.workspace.yaml",
		"workspace: ownership_probe\nformatVersion: 1\nsources:\n  - semantic\n  - databases\n")
	writeWorkspaceFile(t, root, "semantic/sales/orders.tei", `namespace sales

data Orders {
    candidate-key OrderKey {
        field sales.orders.order_id
    }
    attribute orderId type std.integer
    attribute code type std.text
}
`)
	writeWorkspaceFile(t, root, "databases/sales-core/database.tei",
		"database sales_core {\n    kind relational\n    ownership "+ownership+"\n    uses semantic sales\n}\n")
	writeWorkspaceFile(t, root, "databases/sales-core/persistence/orders.tei", `persist sales_core.orders {
    database sales_core
    semantic sales.orders
    table public.orders

    column sales.orders.order_id -> order_id storage int64 required
    column sales.orders.code -> code storage text required

    primary-key sales.orders.order_id
}
`)
	return root
}

// ownershipCLI runs the built command and returns its exit code, stdout, stderr.
func ownershipCLI(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	cmd := exec.Command(sharedCLIBinary(t), args...)
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatalf("run %v: %v", args, err)
	}
	return cmd.ProcessState.ExitCode(), stdout.String(), stderr.String()
}

func ownershipFiles(t *testing.T, root string) map[string]string {
	t.Helper()
	files := map[string]string{}
	err := fs.WalkDir(os.DirFS(root), ".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() {
			return err
		}
		raw, err := os.ReadFile(filepath.Join(root, path))
		files[path] = string(raw)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func ownershipPlanArgs(root, actual string, extra ...string) []string {
	return append([]string{"plan-migration", "-workspace", root, "-database", "sales_core",
		"-provider", "postgres", "-actual", actual, "-version", "1"}, extra...)
}

func TestExternalObservedDatabaseAcceptsNoMigration(t *testing.T) {
	root := ownershipWorkspace(t, "external-observed")
	actual := ownershipSnapshot(t, ownershipCatalogOrders, ownershipCatalogExtraTable)

	// A partial mapping over an observed database is a valid declaration.
	if code, out, errOut := ownershipCLI(t, "validate", "-workspace", root); code != 0 {
		t.Fatalf("validate: code=%d out=%s err=%s", code, out, errOut)
	}

	before := ownershipFiles(t, root)
	planPath := filepath.Join(t.TempDir(), "plan.json")
	// The second snapshot has no extra table, so nothing but ownership stands
	// between these inputs and a written plan.
	for _, observed := range []string{ownershipSnapshot(t, ownershipCatalogOrders), actual} {
		for _, output := range [][]string{{"-plan-out", planPath}, {"-write-version"}} {
			code, out, errOut := ownershipCLI(t, ownershipPlanArgs(root, observed, output...)...)
			if code == 0 || out != "" || !strings.Contains(errOut, "external-observed") {
				t.Fatalf("plan-migration %s was not refused for ownership: code=%d out=%q err=%q", output[0], code, out, errOut)
			}
		}
	}
	if _, err := os.Stat(planPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a refused plan left a plan file (stat err=%v)", err)
	}
	if after := ownershipFiles(t, root); !reflect.DeepEqual(before, after) {
		t.Fatalf("a refused plan changed the Workspace: %v", after)
	}

	// A version placed by hand is refused by both readers of the Workspace.
	writeWorkspaceFile(t, root, "databases/sales-core/migrations/1/migration.tei", ownershipHandMigration)
	code, out, errOut := ownershipCLI(t, "validate", "-workspace", root)
	if code == 0 || !strings.Contains(out, "MIGRATION_DATABASE_NOT_MANAGED_HERE") {
		t.Fatalf("validate accepted a hand-placed version: code=%d out=%s err=%s", code, out, errOut)
	}
	code, envelope := runMigrationApply(t, "-workspace", root, "-version", "1",
		"-apply", "-dsn", "postgres://127.0.0.1:1/none?sslmode=disable")
	if code == 0 || migrationErrorCode(envelope) != resultCodeValidationFailed ||
		!strings.Contains(migrationErrorMessage(envelope), "MIGRATION_DATABASE_NOT_MANAGED_HERE") {
		t.Fatalf("migration-apply did not refuse for ownership: code=%d envelope=%+v", code, envelope)
	}
}

func TestManagedHerePlanKeepsUnmappedColumnsAndNamesDestructiveChanges(t *testing.T) {
	root := ownershipWorkspace(t, "managed-here")
	actual := ownershipSnapshot(t, ownershipCatalogOrders)
	planPath := filepath.Join(t.TempDir(), "plan.json")
	planCode, out, errOut := ownershipCLI(t, ownershipPlanArgs(root, actual, "-plan-out", planPath)...)
	if planCode != 0 {
		t.Fatalf("plan-migration: code=%d out=%s err=%s", planCode, out, errOut)
	}
	// #6964: who created these columns is recorded nowhere, so they are kept and
	// the caller is told, never planned for removal.
	plan, err := os.ReadFile(planPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(plan), "legacy_") || strings.Contains(string(plan), "drop-column") {
		t.Fatalf("the plan touches a column no mapping names: %s", plan)
	}
	for _, want := range []string{"public.orders.legacy_note", "public.orders.legacy_flag"} {
		if !strings.Contains(errOut, "kept "+want) {
			t.Fatalf("plan-migration does not say it kept %s: %q", want, errOut)
		}
	}
	// The type change on the mapped column is still destructive.
	// Nothing listens on port 1: reaching the connection would report a
	// connection failure instead of the naming refusal.
	apply := []string{"-plan", planPath, "-confirm", "sales_core", "-apply", "-dsn", "postgres://127.0.0.1:1/none?sslmode=disable"}
	code, envelope := runMigrationApply(t, apply...)
	if code == 0 || migrationErrorCode(envelope) != resultCodeMigrationScopeRefused {
		t.Fatalf("an unnamed destructive plan was not refused: code=%d envelope=%+v", code, envelope)
	}
	message := migrationErrorMessage(envelope)
	for _, want := range []string{"-allow-destructive 1", `ALTER COLUMN "code"`} {
		if !strings.Contains(message, want) {
			t.Fatalf("the refusal does not name %s: %q", want, message)
		}
	}
	// Control: naming the version gets as far as the connection.
	code, envelope = runMigrationApply(t, append(apply, "-allow-destructive", "1")...)
	if code == 0 || migrationErrorCode(envelope) != resultCodeMigrationApplyFailed {
		t.Fatalf("the named run did not stop at the connection: code=%d envelope=%+v", code, envelope)
	}
}

// The version a person can edit carries no removal either, and a schema whose
// only difference is an unmapped column plans no statement.
func TestManagedHereVersionKeepsUnmappedColumns(t *testing.T) {
	root := ownershipWorkspace(t, "managed-here")
	onlyUnmapped := strings.NewReplacer("pg_catalog.bpchar(8)\",\"nullable\":true", "pg_catalog.text\",\"nullable\":false").Replace(ownershipCatalogOrders)
	code, out, errOut := ownershipCLI(t, ownershipPlanArgs(root, ownershipSnapshot(t, onlyUnmapped))...)
	var plan struct {
		Realizations []struct {
			Statements []string `json:"statements"`
		} `json:"realizations"`
	}
	if code != 0 || json.Unmarshal([]byte(out), &plan) != nil || len(plan.Realizations) != 1 ||
		len(plan.Realizations[0].Statements) != 0 || !strings.Contains(errOut, "kept public.orders.legacy_note") {
		t.Fatalf("code=%d out=%s err=%s", code, out, errOut)
	}

	code, out, errOut = ownershipCLI(t, ownershipPlanArgs(root, ownershipSnapshot(t, ownershipCatalogOrders), "-write-version")...)
	if code != 0 {
		t.Fatalf("write-version: code=%d out=%s err=%s", code, out, errOut)
	}
	version, err := os.ReadFile(filepath.Join(root, "databases/sales-core/migrations/1/migration.tei"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(version), "legacy_") || !strings.Contains(string(version), `"code"`) {
		t.Fatalf("version: %s", version)
	}
}

// ADR-0027: seeing a table nobody mapped is not permission to drop it. It is kept
// and named like an unmapped column, and the mapped table's change is planned.
func TestManagedHereExtraTableIsKeptAndNamed(t *testing.T) {
	root := ownershipWorkspace(t, "managed-here")
	actual := ownershipSnapshot(t, ownershipCatalogOrders, ownershipCatalogExtraTable)
	planPath := filepath.Join(t.TempDir(), "plan.json")
	for output, written := range map[string]string{
		"-plan-out":      planPath,
		"-write-version": filepath.Join(root, "databases/sales-core/migrations/1/migration.tei"),
	} {
		args := []string{output}
		if output == "-plan-out" {
			args = append(args, planPath)
		}
		code, out, errOut := ownershipCLI(t, ownershipPlanArgs(root, actual, args...)...)
		if code != 0 || !strings.Contains(errOut, "kept public.legacy_audit:") {
			t.Fatalf("plan-migration %s: code=%d out=%q err=%q", output, code, out, errOut)
		}
		plan, err := os.ReadFile(written)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(plan), "legacy_audit") || !strings.Contains(string(plan), "ALTER COLUMN") {
			t.Fatalf("plan-migration %s must change only the mapped table: %s", output, plan)
		}
	}
}

// A mapping cannot state an update action. The plan has nothing to change, and
// says that the database does something the mapping does not describe.
func TestPlanMigrationNamesAnUpdateActionTheMappingCannotState(t *testing.T) {
	root := ownershipWorkspace(t, "managed-here")
	writeWorkspaceFile(t, root, "databases/sales-core/persistence/orders.tei", `persist sales_core.orders {
    database sales_core
    semantic sales.orders
    table public.orders

    column sales.orders.order_id -> order_id storage int64 required
    column sales.orders.code -> code storage text required

    primary-key sales.orders.order_id

    foreign-key f_self {
        source sales.orders.order_id
        references sales_core.orders
        target sales.orders.order_id
    }
}
`)
	for _, provider := range []string{"sqlite", "postgres"} {
		code, out, errOut := ownershipCLI(t, "desired-schema", "-workspace", root, "-database", "sales_core", "-provider", provider)
		const table = `"referencedTable": "orders"`
		if code != 0 || strings.Count(out, table) != 1 {
			t.Fatalf("%s desired-schema: code=%d out=%s err=%s", provider, code, out, errOut)
		}
		for action, named := range map[string]bool{"cascade": true, "no-action": false} {
			actual := filepath.Join(t.TempDir(), "actual.json")
			if err := os.WriteFile(actual, []byte(strings.Replace(out, table, table+`, "onUpdate": "`+action+`"`, 1)), 0o600); err != nil {
				t.Fatal(err)
			}
			code, planned, errOut := ownershipCLI(t, "plan-migration", "-workspace", root, "-database", "sales_core", "-provider", provider, "-actual", actual, "-version", "1")
			if code != 0 || strings.Contains(planned, "ALTER") || strings.Contains(errOut, `foreign-key-on-update f_self`) != named || strings.Contains(errOut, `"cascade"`) != named {
				t.Fatalf("%s %s: code=%d out=%s err=%s", provider, action, code, planned, errOut)
			}
			if provider == "sqlite" { // it refuses a plan that drops a foreign key
				continue
			}
			unmapped := ownershipWorkspace(t, "managed-here")
			code, planned, errOut = ownershipCLI(t, ownershipPlanArgs(unmapped, actual)...)
			if code != 0 || !strings.Contains(planned, "DROP CONSTRAINT") || strings.Contains(errOut, "neither rewrites") || strings.Contains(errOut, `foreign-key-on-update f_self on public.orders (order_id): the database has "cascade": matching the mapping means dropping the foreign key`) != named {
				t.Fatalf("dropped, %s: code=%d out=%s err=%s", action, code, planned, errOut)
			}
		}
	}
}

// Reconciliation reads what the mapping omits as a removal, so it stops at the
// same ownership boundary as planning. The managed-here control is
// TestMappedColumnDifferenceIsReportedAndNothingIsRewritten.
func TestExternalObservedReconcileIsRefusedForOwnership(t *testing.T) {
	root := ownershipWorkspace(t, "external-observed")
	history := filepath.Join(t.TempDir(), "history.json")
	if err := os.WriteFile(history, []byte(`{"database":"sales_core","tool":"native","entries":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := ownershipCLI(t, "database-reconcile", "-workspace", root, "-database", "sales_core",
		"-provider", "postgres", "-actual", ownershipSnapshot(t, ownershipCatalogOrders, ownershipCatalogExtraTable),
		"-history", history)
	if code != 2 || out != "" || !strings.Contains(errOut, "external-observed") {
		t.Fatalf("database-reconcile was not refused for ownership: code=%d out=%s err=%s", code, out, errOut)
	}
}

func TestMappedColumnDifferenceIsReportedAndNothingIsRewritten(t *testing.T) {
	root := ownershipWorkspace(t, "managed-here")
	actual := ownershipSnapshot(t, ownershipCatalogOrders)
	history := filepath.Join(t.TempDir(), "history.json")
	if err := os.WriteFile(history, []byte(`{"database":"sales_core","tool":"native","entries":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	before := ownershipFiles(t, root)
	snapshot, err := os.ReadFile(actual)
	if err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) string {
		t.Helper()
		code, out, errOut := ownershipCLI(t, args...)
		if code != 0 {
			t.Fatalf("%s: code=%d out=%s err=%s", args[0], code, out, errOut)
		}
		return out
	}

	run("validate", "-workspace", root)

	var adoption struct {
		Result struct {
			Tables []struct {
				State            string   `json:"state"`
				NullabilityDrift []string `json:"nullabilityDrift"`
			} `json:"tables"`
		} `json:"result"`
	}
	out := run("adoption-plan", "-workspace", root, "-observed", actual)
	if err := json.Unmarshal([]byte(out), &adoption); err != nil {
		t.Fatalf("decode: %v\n%s", err, out)
	}
	if len(adoption.Result.Tables) != 1 || adoption.Result.Tables[0].State != "mapped-with-drift" ||
		len(adoption.Result.Tables[0].NullabilityDrift) != 1 ||
		!strings.HasPrefix(adoption.Result.Tables[0].NullabilityDrift[0], "code:") {
		t.Fatalf("adoption-plan does not report the nullability difference on code: %s", out)
	}

	type column struct {
		Name     string `json:"name"`
		Type     string `json:"physicalType"`
		Nullable bool   `json:"nullable"`
	}
	var reconciled struct {
		SchemaDiff struct {
			Changes []struct {
				Kind   string `json:"kind"`
				Column column `json:"column"`
				Before column `json:"beforeColumn"`
			} `json:"changes"`
		} `json:"schemaDiff"`
	}
	out = run("database-reconcile", "-workspace", root, "-database", "sales_core",
		"-provider", "postgres", "-actual", actual, "-history", history)
	if err := json.Unmarshal([]byte(out), &reconciled); err != nil {
		t.Fatalf("decode: %v\n%s", err, out)
	}
	found := false
	for _, change := range reconciled.SchemaDiff.Changes {
		if change.Kind == "alter-column" && change.Column.Name == "code" {
			found = true
			if change.Before != (column{"code", "pg_catalog.bpchar(8)", true}) || change.Column != (column{"code", "pg_catalog.text", false}) {
				t.Fatalf("code: before=%+v desired=%+v", change.Before, change.Column)
			}
		}
	}
	if !found {
		t.Fatalf("database-reconcile does not report the difference on code: %s", out)
	}

	planPath := filepath.Join(t.TempDir(), "plan.json")
	run(ownershipPlanArgs(root, actual, "-plan-out", planPath)...)
	// Report-only: the destructive plan is named, so it is listed, not run.
	if code, envelope := runMigrationApply(t, "-plan", planPath, "-confirm", "sales_core", "-allow-destructive", "1"); code != 0 {
		t.Fatalf("report-only apply: %+v", envelope)
	}

	if after := ownershipFiles(t, root); !reflect.DeepEqual(before, after) {
		t.Fatalf("a command rewrote the Workspace: %v", after)
	}
	if now, err := os.ReadFile(actual); err != nil || !bytes.Equal(snapshot, now) {
		t.Fatalf("a command rewrote the snapshot (err=%v)", err)
	}
}

// The mapped columns match the catalog; the only thing no Source states is the
// default the database gives "code".
const ownershipCatalogDefault = `{"schema":"public","name":"orders","kind":"table","columns":[
  {"name":"order_id","physicalType":"pg_catalog.int8","nullable":false,"ordinal":1},
  {"name":"code","physicalType":"pg_catalog.text","nullable":NULLABLE,"default":"''::text","ordinal":2}],
  "primaryKey":["order_id"]}`

func TestManagedHerePlanKeepsADefaultNoSourceStates(t *testing.T) {
	for name, tc := range map[string]struct{ nullable, statement string }{
		"only the default differs":     {"false", ""},
		"another change on the column": {"true", `ALTER COLUMN "code" SET NOT NULL`},
	} {
		t.Run(name, func(t *testing.T) {
			root := ownershipWorkspace(t, "managed-here")
			planPath := filepath.Join(t.TempDir(), "plan.json")
			actual := ownershipSnapshot(t, strings.ReplaceAll(ownershipCatalogDefault, "NULLABLE", tc.nullable))
			code, out, errOut := ownershipCLI(t, ownershipPlanArgs(root, actual, "-plan-out", planPath)...)
			if code != 0 {
				t.Fatalf("plan-migration: code=%d out=%s err=%s", code, out, errOut)
			}
			if !strings.Contains(errOut, "kept default of public.orders.code") {
				t.Errorf("does not say it kept the default: %q", errOut)
			}
			plan, err := os.ReadFile(planPath)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(plan), "DROP DEFAULT") || strings.Contains(string(plan), "ALTER COLUMN") != (tc.statement != "") ||
				!strings.Contains(strings.ReplaceAll(string(plan), `\"`, `"`), tc.statement) {
				t.Errorf("plan = %s", plan)
			}
		})
	}
}
