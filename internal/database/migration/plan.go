package migration

import (
	"fmt"
	"strings"

	"tei/internal/core"
	"tei/internal/database/physical"
	"tei/internal/database/providers/postgres"
	"tei/internal/database/schemadiff"
	"tei/internal/environment"
)

// CompareApplicationSchema compares schemas for migration planning and
// reconciliation. The native PostgreSQL history table has its own lifecycle.
// Keep it in the original observation, including the drift fingerprint.
func CompareApplicationSchema(desired, actual physical.SchemaSnapshot, provider environment.DatabaseProvider) (schemadiff.Diff, error) {
	if provider != environment.ProviderPostgres {
		return schemadiff.Compare(desired.Normalize(), actual.Normalize())
	}
	isHistory := func(table physical.Table) bool {
		return table.Name == MigrationHistoryTable && (table.Schema == "" || table.Schema == "public")
	}
	for _, table := range desired.Tables {
		if isHistory(table) {
			return schemadiff.Diff{}, fmt.Errorf("public.%s is reserved for migration history", MigrationHistoryTable)
		}
	}
	tables := make([]physical.Table, 0, len(actual.Tables))
	for _, table := range actual.Tables {
		if !isHistory(table) {
			tables = append(tables, table)
			continue
		}
		if table.Kind != "" && table.Kind != physical.TableKindTable {
			return schemadiff.Diff{}, fmt.Errorf("public.%s is reserved for the migration history table", MigrationHistoryTable)
		}
	}
	actual.Tables = tables
	return schemadiff.Compare(desired.Normalize(), actual.Normalize())
}

// KeepUnmappedColumns leaves out of a plan every removal of a column the
// Workspace does not map, and returns the columns it kept as table.column.
//
// Neither the version Source nor the applied history records which columns TEI
// created, so "the mapping no longer names it" cannot be told from "TEI never
// owned it". An unknown origin is not removed; a person who means the removal
// writes DROP COLUMN in the version (#6964).
func KeepUnmappedColumns(diff schemadiff.Diff) (schemadiff.Diff, []string) {
	var changes []schemadiff.Change
	var kept []string
	for _, change := range diff.Changes {
		if change.Kind == schemadiff.DropColumn && change.BeforeColumn != nil {
			kept = append(kept, change.Table+"."+change.BeforeColumn.Name)
			continue
		}
		changes = append(changes, change)
	}
	diff.Changes = changes
	return diff, kept
}

func Plan(id string, database core.CanonicalID, actualFingerprint string, diff schemadiff.Diff, provider environment.DatabaseProvider) (Definition, error) {
	return planWithRenderer(id, database, actualFingerprint, diff, provider, func() ([]string, error) {
		return Render(provider, diff)
	})
}

// PlanPostgresWithObservation is the PostgreSQL planning entry point for a
// diff that may contain destructive table removal. The provider observation is
// required to prove partition readiness before DROP TABLE reaches SQL
// rendering. Non-destructive callers may continue to use Plan.
func PlanPostgresWithObservation(id string, database core.CanonicalID, actualFingerprint string, diff schemadiff.Diff, observation postgres.SchemaObservation) (Definition, error) {
	return planWithRenderer(id, database, actualFingerprint, diff, environment.ProviderPostgres, func() ([]string, error) {
		return postgres.RenderMigrationSQLWithObservation(diff, observation)
	})
}

// planWithRenderer builds a Definition from a diff and a renderer.
//
// Two kinds of step appear here, and they are different things:
//
//   - A schema step carries the change. The apply boundary renders it again
//     and compares the result with the planned SQL.
//   - A trailing verify step states, in prose, what the caller must do after
//     applying: re-introspect and compare. It carries no SQL because the plan
//     does not know a query for it, so it is a StepInstruction, not a StepVerify.
//
// The distinction matters: StepVerify means "run this query and compare the
// measured number with a declared expectation", and ApplyDataSteps refuses a
// verify step with no SQL. Emitting StepVerify here made every model-first plan
// carry a step that its own apply boundary would refuse.
func planWithRenderer(id string, database core.CanonicalID, actualFingerprint string, diff schemadiff.Diff, provider environment.DatabaseProvider, render func() ([]string, error)) (Definition, error) {
	if strings.TrimSpace(id) == "" {
		return Definition{}, fmt.Errorf("migration id is required")
	}
	if diff.Database != string(database) {
		return Definition{}, fmt.Errorf("migration database %s differs from diff database %s", database, diff.Database)
	}
	m := Definition{ID: id, Database: database, BasedOnActualFingerprint: actualFingerprint, Recovery: RecoveryForwardFix}
	for i := range diff.Changes {
		c := diff.Changes[i]
		m.Steps = append(m.Steps, Step{Kind: StepSchema, Change: &c})
	}
	stmts, err := render()
	if err != nil {
		return Definition{}, err
	}
	m.Realizations = []Realization{{Provider: provider, Statements: stmts}}
	m.Steps = append(m.Steps, Step{
		Kind:        StepInstruction,
		Description: "re-introspect database and compare with desired physical schema",
	})
	return m, nil
}
