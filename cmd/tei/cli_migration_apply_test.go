package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/database/migration"
	"tei/internal/database/schemadiff"
	"tei/internal/environment"
)

// writePlan writes one migration Definition to a file and returns its path.
func writePlan(t *testing.T, definition migration.Definition) string {
	t.Helper()
	raw, err := json.MarshalIndent(definition, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "plan.json")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// postgresPlan builds a PostgreSQL plan whose statements are the given ones.
func postgresPlan(database string, statements []string) migration.Definition {
	return migration.Definition{
		ID:       "sales_core.1",
		Database: core.CanonicalID(database),
		Realizations: []migration.Realization{{
			Provider:   environment.ProviderPostgres,
			Statements: statements,
		}},
	}
}

// runMigrationApply runs the command in process and reads its envelope back
// even when the command refused.
func runMigrationApply(t *testing.T, args ...string) (int, map[string]any) {
	t.Helper()
	var out bytes.Buffer
	code, err := runMigrationApplyCommand(args, &out)
	if err != nil {
		t.Fatalf("the command reported an error instead of an envelope: %v (%s)", err, out.String())
	}
	var envelope map[string]any
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("the command did not write one JSON envelope: %v\n%s", err, out.String())
	}
	return code, envelope
}

// migrationErrorCode returns the envelope's error code, or "" when it has none.
func migrationErrorCode(envelope map[string]any) string {
	failure, _ := envelope["error"].(map[string]any)
	code, _ := failure["code"].(string)
	return code
}

// Without -apply the command reports what would run and changes nothing: it
// does not open a connection, so a missing DSN is not an error.
func TestMigrationApplyReportsWithoutApplying(t *testing.T) {
	path := writePlan(t, postgresPlan("sales_core", []string{
		`CREATE TABLE "public"."sl_order" ("order_id" text)`,
	}))
	code, envelope := runMigrationApply(t, "-plan", path, "-confirm", "sales_core")
	if code != 0 {
		t.Fatalf("the report-only run failed: code=%d envelope=%+v", code, envelope)
	}
	if ok, _ := envelope["ok"].(bool); !ok {
		t.Fatalf("the report-only run was not ok: %+v", envelope)
	}
	result, _ := envelope["result"].(map[string]any)
	if applied, _ := result["applied"].(bool); applied {
		t.Fatal("a report-only run claimed to have applied the plan")
	}
	statements, _ := result["statements"].([]any)
	if len(statements) != 1 || !strings.Contains(statements[0].(string), "sl_order") {
		t.Fatalf("the report does not name the planned statement: %+v", result["statements"])
	}
	// Nothing was observed, so the result must not name an observation.
	if fingerprint, present := result["observationFingerprint"]; present && fingerprint != "" {
		t.Fatalf("a report-only run named an observation fingerprint: %v", fingerprint)
	}
}

// A plan is applied only to the database the caller confirmed. A stale plan
// that names another database stops before anything runs.
func TestMigrationApplyRefusesAnotherDatabase(t *testing.T) {
	path := writePlan(t, postgresPlan("sales_core", []string{
		`CREATE TABLE "public"."sl_order" ("order_id" text)`,
	}))
	code, envelope := runMigrationApply(t, "-plan", path, "-confirm", "other_database", "-apply", "-dsn", "postgres://ignored")
	if code == 0 {
		t.Fatal("a plan for another database was applied")
	}
	if got := migrationErrorCode(envelope); got != resultCodeMigrationScopeRefused {
		t.Fatalf("error code %q, want %q", got, resultCodeMigrationScopeRefused)
	}
	// Nothing ran, so the failure must not say the database was changed.
	result, _ := envelope["result"].(map[string]any)
	if changed, _ := result["databaseChanged"].(bool); changed {
		t.Fatal("a refused plan reported that the database changed")
	}
}

// A plan whose provider is not PostgreSQL is refused: the apply path executes
// PostgreSQL statements only.
func TestMigrationApplyRefusesANonPostgresPlan(t *testing.T) {
	definition := postgresPlan("sales_core", []string{"CREATE TABLE t (a text)"})
	definition.Realizations[0].Provider = environment.ProviderSQLite
	path := writePlan(t, definition)
	code, envelope := runMigrationApply(t, "-plan", path, "-confirm", "sales_core", "-apply", "-dsn", "postgres://ignored")
	if code == 0 {
		t.Fatal("a non-PostgreSQL plan was applied")
	}
	if got := migrationErrorCode(envelope); got != resultCodeMigrationScopeRefused {
		t.Fatalf("error code %q, want %q", got, resultCodeMigrationScopeRefused)
	}
}

// A plan that drops something is refused unless the caller says it means it.
func TestMigrationApplyRefusesADestructivePlanWithoutConsent(t *testing.T) {
	for _, statement := range []string{
		`DROP TABLE "public"."sl_order"`,
		`TRUNCATE "public"."sl_order"`,
		`DELETE FROM "public"."sl_order" WHERE true`,
	} {
		t.Run(strings.Fields(statement)[0], func(t *testing.T) {
			path := writePlan(t, postgresPlan("sales_core", []string{statement}))
			code, envelope := runMigrationApply(t, "-plan", path, "-confirm", "sales_core", "-apply", "-dsn", "postgres://ignored")
			if code == 0 {
				t.Fatalf("a destructive plan was applied: %s", statement)
			}
			if got := migrationErrorCode(envelope); got != resultCodeMigrationScopeRefused {
				t.Fatalf("error code %q, want %q", got, resultCodeMigrationScopeRefused)
			}
		})
	}
	// With the version named the command gets past the scope check and fails
	// later, at the connection, rather than refusing the plan. The naming is
	// per execution: the flag carries the version's ID, not a blanket consent.
	path := writePlan(t, postgresPlan("sales_core", []string{`DROP TABLE "public"."sl_order"`}))
	code, envelope := runMigrationApply(t, "-plan", path, "-confirm", "sales_core",
		"-allow-destructive", "sales_core.1", "-apply", "-dsn", "postgres://127.0.0.1:1/none?sslmode=disable")
	if code == 0 {
		t.Fatal("a plan was applied without a reachable database")
	}
	if got := migrationErrorCode(envelope); got == resultCodeMigrationScopeRefused {
		t.Fatalf("the consent flag did not get past the scope check: %+v", envelope)
	}
	// A different version's naming does not cover this one: the naming is per
	// version, so a typo cannot read as another version's ID.
	code, envelope = runMigrationApply(t, "-plan", path, "-confirm", "sales_core",
		"-allow-destructive", "sales_core.2", "-apply", "-dsn", "postgres://ignored")
	if code == 0 || migrationErrorCode(envelope) != resultCodeMigrationScopeRefused {
		t.Fatalf("another version's naming covered this plan: code=%d envelope=%+v", code, envelope)
	}
}

// A plan corrupt enough that it cannot name a database is refused before any
// /connection is opened.
func TestMigrationApplyRefusesAnUnnamedPlan(t *testing.T) {
	for _, trial := range []struct {
		why        string
		definition migration.Definition
		wantCode   string
	}{
		{
			why:        "no ID",
			definition: migration.Definition{Database: "sales_core", Realizations: []migration.Realization{{Provider: environment.ProviderPostgres}}},
			wantCode:   resultCodeInvalidPluginLock,
		},
		{
			why:        "no database",
			definition: migration.Definition{ID: "sales_core.1", Realizations: []migration.Realization{{Provider: environment.ProviderPostgres}}},
			wantCode:   resultCodeInvalidPluginLock,
		},
		{
			why: "two realizations",
			definition: migration.Definition{ID: "sales_core.1", Database: "sales_core",
				Realizations: []migration.Realization{{Provider: environment.ProviderPostgres}, {Provider: environment.ProviderPostgres}}},
			wantCode: resultCodeInvalidPluginLock,
		},
		{
			why:        "no provider",
			definition: migration.Definition{ID: "sales_core.1", Database: "sales_core", Realizations: []migration.Realization{{}}},
			wantCode:   resultCodeInvalidPluginLock,
		},
	} {
		t.Run(trial.why, func(t *testing.T) {
			path := writePlan(t, trial.definition)
			code, envelope := runMigrationApply(t, "-plan", path, "-confirm", "sales_core", "-apply", "-dsn", "postgres://ignored")
			if code == 0 {
				t.Fatalf("%s was applied: %+v", trial.why, envelope)
			}
			if got := migrationErrorCode(envelope); got != trial.wantCode {
				t.Fatalf("%s: error code %q, want %q", trial.why, got, trial.wantCode)
			}
		})
	}
}

// Missing arguments and a positional argument are reported as argument
// problems, before any plan is read.
func TestMigrationApplyRejectsBadArguments(t *testing.T) {
	for _, trial := range []struct {
		why  string
		args []string
	}{
		{"no plan", []string{"-confirm", "sales_core"}},
		{"no confirm", []string{"-plan", "x.json"}},
		{"positional", []string{"-plan", "x.json", "-confirm", "sales_core", "extra"}},
		{"unknown flag", []string{"-plan", "x.json", "-confirm", "sales_core", "-no-such-option", "x"}},
	} {
		t.Run(trial.why, func(t *testing.T) {
			code, envelope := runMigrationApply(t, trial.args...)
			if code != 2 {
				t.Fatalf("%s: code=%d, want 2", trial.why, code)
			}
			if got := migrationErrorCode(envelope); got != resultCodeInvalidArgument {
				t.Fatalf("%s: error code %q, want %q", trial.why, got, resultCodeInvalidArgument)
			}
		})
	}
}

// -apply without a DSN is an argument problem: the command cannot connect.
func TestMigrationApplyNeedsADSNToApply(t *testing.T) {
	path := writePlan(t, postgresPlan("sales_core", []string{`CREATE TABLE "public"."t" ("a" text)`}))
	code, envelope := runMigrationApply(t, "-plan", path, "-confirm", "sales_core", "-apply")
	if code != 2 {
		t.Fatalf("code=%d, want 2", code)
	}
	if got := migrationErrorCode(envelope); got != resultCodeInvalidArgument {
		t.Fatalf("error code %q, want %q", got, resultCodeInvalidArgument)
	}
}

// The envelope names its schema, so a caller can branch on the version before
// reading the result (#7341). The literal is written out here rather than
// derived from the constant: a test that only used the constant would agree
// with the source even if the source renamed the schema.
func TestMigrationApplyNamesItsSchemaVersion(t *testing.T) {
	path := writePlan(t, postgresPlan("sales_core", []string{`CREATE TABLE "public"."t" ("a" text)`}))
	code, envelope := runMigrationApply(t, "-plan", path, "-confirm", "sales_core")
	if code != 0 {
		t.Fatalf("the report-only run failed: code=%d", code)
	}
	if got, _ := envelope["schemaVersion"].(string); got != "tei.cli.migration-apply/v0" {
		t.Fatalf("schemaVersion=%q, want %q", got, "tei.cli.migration-apply/v0")
	}
	if mode, _ := envelope["mode"].(string); mode != "plan" {
		t.Fatalf("mode=%q, want plan for a run without -apply", mode)
	}
}

// The command is dispatched by name and explained by -h.
func TestMigrationApplyIsDispatchedAndExplained(t *testing.T) {
	if !isAcceptedCommand("migration-apply") {
		t.Fatal("migration-apply is not an accepted command")
	}
	if !isResultEnvelopeCommand("migration-apply") {
		t.Fatal("migration-apply does not use the result envelope")
	}
	var out bytes.Buffer
	code, err := runMigrationApplyCommand([]string{"-h"}, &out)
	if err != nil || code != 0 {
		t.Fatalf("-h did not answer: code=%d err=%v", code, err)
	}
	text := out.String()
	for _, flag := range []string{"-plan", "-dsn", "-apply", "-allow-destructive", "-confirm"} {
		if !strings.Contains(text, flag) {
			t.Fatalf("the help does not name %s:\n%s", flag, text)
		}
	}
}

// The destructive classification reads each statement's kind, so a statement
// that mentions a destructive word inside a string literal or a comment is not
// destructive, while one whose kind removes or overwrites something is —
// whatever its letter case. A statement whose kind the provider cannot read is
// destructive too, because hand-written SQL is never assumed safe.
func TestPlanDestructiveDetection(t *testing.T) {
	for _, trial := range []struct {
		statement string
		want      bool
	}{
		{`CREATE TABLE "public"."t" ("a" text)`, false},
		{`ALTER TABLE "public"."t" ADD COLUMN "b" text`, false},
		{`DROP TABLE "public"."t"`, true},
		{`truncate "public"."t"`, true},
		{`DELETE FROM "public"."t"`, true},
		{`UPDATE "public"."t" SET "a" = 'x'`, true},
		{`INSERT INTO "public"."t" ("a") VALUES ('drop delete update truncate')`, false},
		{`-- DROP TABLE would be destructive here
CREATE TABLE "public"."t" ("a" text)`, false},
		{`SELECT 'delete from nowhere'`, false},
		{`GRANT SELECT ON "public"."t" TO reader`, false},
		{`smash the table somehow`, true},
	} {
		offending, err := migration.DestructiveStatements(environment.ProviderPostgres,
			"classified", []string{trial.statement})
		if err != nil {
			t.Fatal(err)
		}
		got := len(offending) != 0
		if got != trial.want {
			t.Fatalf("%q destructive=%v, want %v", trial.statement, got, trial.want)
		}
	}
	// A version with no statement has nothing to classify.
	offending, err := migration.DestructiveStatements(environment.ProviderPostgres,
		"classified", nil)
	if err != nil || len(offending) != 0 {
		t.Fatalf("an empty version: offending=%+v err=%v", offending, err)
	}
	_ = schemadiff.Diff{}
}

func TestMigrationApplyUnknownCommitDoesNotClaimRollback(t *testing.T) {
	envelope := resultFailureMigrationApply(resultCodeMigrationApplyFailed, migration.ErrCommitOutcomeUnknown, false, 1)
	result := envelope.Result.(map[string]any)
	if result["commitOutcome"] != "unknown" || result["statementCount"] != 1 {
		t.Fatal("missing unknown commit outcome")
	}
	for _, field := range []string{"applied", "databaseChanged"} {
		if value, ok := result[field]; !ok || value != nil {
			t.Fatalf("%s must be explicitly null for an unresolved commit", field)
		}
	}
}
