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
		if collidesWithHistory(table.QualifiedName()) {
			return schemadiff.Diff{}, fmt.Errorf("public.%s is reserved for migration history: desired table %q collides with it", MigrationHistoryTable, table.QualifiedName())
		}
	}
	tables := make([]physical.Table, 0, len(actual.Tables))
	for _, table := range actual.Tables {
		if !isHistory(table) {
			if collidesWithHistory(table.QualifiedName()) {
				return schemadiff.Diff{}, fmt.Errorf("observed table %q cannot be distinguished from the reserved migration history table by schema comparison", table.QualifiedName())
			}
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

// The diff keys tables by a normalized qualified name, which the SQL
// renderer uses as its target. A different observed or declared spelling
// must not become a CREATE or DROP of the real history table.
func collidesWithHistory(name string) bool {
	name = strings.ToLower(strings.TrimSpace(name))
	return name == MigrationHistoryTable || name == "public."+MigrationHistoryTable
}

// Stored structured plans and direct callers may bypass schema comparison.
// Refuse changes to the reserved target before rendering or applying them.
func validateHistoryChangeTargets(diff schemadiff.Diff) error {
	for _, change := range diff.Changes {
		if collidesWithHistory(change.Table) {
			return fmt.Errorf("table %q is reserved for migration history", change.Table)
		}
	}
	return nil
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
	if provider == environment.ProviderPostgres {
		if err := validateHistoryChangeTargets(diff); err != nil {
			return Definition{}, err
		}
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
