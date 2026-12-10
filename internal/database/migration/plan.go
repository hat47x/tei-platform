package migration

import (
	"fmt"
	"strings"

	"tei/internal/core"
	"tei/internal/database/providers/postgres"
	"tei/internal/database/schemadiff"
	"tei/internal/environment"
)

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
