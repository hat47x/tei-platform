package validation

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/database"
	"tei/internal/database/migration"
	"tei/internal/database/release"
	"tei/internal/ir"
	"tei/internal/releaseplan"
)

// The migration and release-plan vocabulary batch (#4094).
func TestMigrationAndReleaseVocabularyDiagnosticsNameTheirValues(t *testing.T) {
	cases := []struct {
		name   string
		world  ir.World
		code   string
		values []string
	}{
		{
			name: "migration recovery",
			world: ir.World{
				Databases: []database.Database{{ID: "sales_core", Kind: "relational", Ownership: database.OwnershipManagedHere}},
				Migrations: []migration.Definition{{
					ID: "probe", Database: "sales_core", Recovery: migration.RecoveryStrategy("gibberish"),
				}},
			},
			code:   "INVALID_MIGRATION_RECOVERY",
			values: []string{"forward-fix", "explicit-rollback", "not-reversible"},
		},
		{
			name: "migration step kind",
			world: ir.World{
				Databases: []database.Database{{ID: "sales_core", Kind: "relational", Ownership: database.OwnershipManagedHere}},
				Migrations: []migration.Definition{{
					ID: "probe", Database: "sales_core", Recovery: migration.RecoveryForwardFix,
					Steps: []migration.Step{{Kind: migration.StepKind("gibberish")}},
				}},
			},
			code:   "INVALID_MIGRATION_STEP_KIND",
			values: []string{"schema", "data", "verify", "instruction"},
		},

		{
			name: "data readiness",
			world: ir.World{
				Databases: []database.Database{{ID: "sales_core", Kind: "relational", Ownership: database.OwnershipManagedHere}},
				DatabaseReleases: []release.Definition{{
					Database: "sales_core", Version: "9.9.9",
					DataReadiness: release.DataReadiness("gibberish"),
				}},
			},
			code:   "INVALID_DATABASE_RELEASE_DATA_READINESS",
			values: []string{"ready", "preparing", "not-ready", "unknown"},
		},
		{
			name: "solution release step kind",
			world: ir.World{SolutionReleases: []releaseplan.Definition{{
				ID: "probe", Version: "1.0.0",
				Steps: []releaseplan.Step{{
					ID: core.LocalName("one"), Kind: releaseplan.StepKind("gibberish"), Phase: releaseplan.PhaseExpand,
				}},
			}}},
			code:   "INVALID_SOLUTION_RELEASE_STEP_KIND",
			values: []string{"database-release", "application-release", "application-retire", "database-gate"},
		},
		{
			name: "solution release phase",
			world: ir.World{SolutionReleases: []releaseplan.Definition{{
				ID: "probe", Version: "1.0.0",
				Steps: []releaseplan.Step{{
					ID: core.LocalName("one"), Kind: releaseplan.StepDatabaseGate, Phase: releaseplan.Phase("gibberish"),
				}},
			}}},
			code:   "INVALID_SOLUTION_RELEASE_PHASE",
			values: []string{"expand", "populate", "transition", "rollout", "contract", "verify", "other"},
		},
		{
			name: "rollout strategy",
			world: ir.World{SolutionReleases: []releaseplan.Definition{{
				ID: "probe", Version: "1.0.0",
				Steps: []releaseplan.Step{{
					ID: core.LocalName("one"), Kind: releaseplan.StepDatabaseGate, Phase: releaseplan.PhaseExpand,
					RolloutStrategy: releaseplan.RolloutStrategy("gibberish"),
				}},
			}}},
			code:   "INVALID_ROLLOUT_STRATEGY",
			values: []string{"direct", "canary", "blue-green", "gradual"},
		},
	}
	for _, c := range cases {
		message := diagnosticMessage(t, c.world, c.code)
		for _, value := range c.values {
			if !strings.Contains(message, value) {
				t.Errorf("%s: message does not name %q: %s", c.name, value, message)
			}
		}
		if !strings.Contains(message, "valid values are") {
			t.Errorf("%s: message does not introduce the list: %s", c.name, message)
		}
	}
}

// The empty rollout strategy is accepted, so the message must not imply that only
// the listed values work.
func TestRolloutStrategyDiagnosticSaysTheStrategyMayBeOmitted(t *testing.T) {
	message := diagnosticMessage(t, ir.World{SolutionReleases: []releaseplan.Definition{{
		ID: "probe", Version: "1.0.0",
		Steps: []releaseplan.Step{{
			ID: core.LocalName("one"), Kind: releaseplan.StepDatabaseGate, Phase: releaseplan.PhaseExpand,
			RolloutStrategy: releaseplan.RolloutStrategy("gibberish"),
		}},
	}}}, "INVALID_ROLLOUT_STRATEGY")
	if !strings.Contains(message, "omit") {
		t.Errorf("message does not say the strategy may be omitted, although the empty strategy is accepted: %s", message)
	}
}

// A verify step is a check: it compares the number its query measures with an
// expectation the author declares. A verify step without one has nothing to
// compare against, so `tei validate` names the step. It is a warning, not an
// error: a Source that validated before must keep validating, and the hard
// refusal stays at the apply boundary.
func TestMigrationVerifyStepWithoutExpectationIsReported(t *testing.T) {
	world := ir.World{
		Databases: []database.Database{{ID: "sales_core", Kind: "relational", Ownership: database.OwnershipManagedHere}},
		Migrations: []migration.Definition{{
			ID: "probe", Database: "sales_core", Recovery: migration.RecoveryForwardFix,
			Steps: []migration.Step{
				{Kind: migration.StepData, SQL: &migration.SQLStep{Provider: "postgres", Source: "UPDATE t SET note = ''"}},
				{Kind: migration.StepVerify, SQL: &migration.SQLStep{Provider: "postgres", Source: "SELECT count(*) FROM t WHERE note IS NULL"}},
			},
		}},
	}
	message := diagnosticMessage(t, world, "MIGRATION_VERIFY_EXPECTATION_UNDECLARED")
	// The message names the step by its 1-based position, so a migration with
	// several steps points at the one that is missing the declaration.
	if !strings.Contains(message, "step 2") {
		t.Errorf("the message does not name the offending step: %s", message)
	}
	if !strings.Contains(message, "expect") {
		t.Errorf("the message does not say how to declare the expectation: %s", message)
	}

	// A verify step that declares one is accepted, so the check narrows the
	// diagnostic instead of refusing every verify step.
	declared := ir.World{
		Databases: []database.Database{{ID: "sales_core", Kind: "relational", Ownership: database.OwnershipManagedHere}},
		Migrations: []migration.Definition{{
			ID: "probe", Database: "sales_core", Recovery: migration.RecoveryForwardFix,
			Steps: []migration.Step{{
				Kind:        migration.StepVerify,
				SQL:         &migration.SQLStep{Provider: "postgres", Source: "SELECT count(*) FROM t WHERE note IS NULL"},
				Description: migration.DeclarationFromExpectedRows(0),
			}},
		}},
	}
	for _, d := range Validate(declared) {
		if string(d.Code) == "MIGRATION_VERIFY_EXPECTATION_UNDECLARED" {
			t.Fatalf("a declared expectation was still refused: %s", d.Message)
		}
	}
}

// The violation-rows declaration is the other expectation the apply boundary
// accepts, so the diagnostic must not warn about it. Warning would tell an
// author to rewrite a declaration the apply boundary already runs.
func TestMigrationViolationRowsDeclarationIsNotReported(t *testing.T) {
	declared := ir.World{
		Databases: []database.Database{{ID: "sales_core", Kind: "relational", Ownership: database.OwnershipManagedHere}},
		Migrations: []migration.Definition{{
			ID: "probe", Database: "sales_core", Recovery: migration.RecoveryForwardFix,
			Steps: []migration.Step{{
				Kind:        migration.StepVerify,
				SQL:         &migration.SQLStep{Provider: "postgres", Source: "SELECT id FROM t WHERE note IS NULL"},
				Description: migration.ViolationRowsDeclaration,
			}},
		}},
	}
	for _, d := range Validate(declared) {
		if string(d.Code) == "MIGRATION_VERIFY_EXPECTATION_UNDECLARED" {
			t.Fatalf("a violations declaration was still reported as undeclared: %s", d.Message)
		}
	}
}

// An instruction step is prose, not a check: it carries no SQL and no
// expectation, and validation must not report it as a broken step.
func TestMigrationInstructionStepIsNotReported(t *testing.T) {
	world := ir.World{
		Databases: []database.Database{{ID: "sales_core", Kind: "relational", Ownership: database.OwnershipManagedHere}},
		Migrations: []migration.Definition{{
			ID: "probe", Database: "sales_core", Recovery: migration.RecoveryForwardFix,
			Steps: []migration.Step{
				{Kind: migration.StepSchema, SQL: &migration.SQLStep{Provider: "postgres", Source: "SELECT 1"}},
				{Kind: migration.StepInstruction, Description: "re-introspect database and compare with desired physical schema"},
			},
		}},
	}
	for _, d := range Validate(world) {
		if d.Severity != Error {
			continue
		}
		t.Fatalf("an instruction step produced an error %s: %s", d.Code, d.Message)
	}
}

// A data step that declares reversible while the Definition's recovery
// strategy says not-reversible contradicts itself: the step claims an undo the
// migration refuses to have. No execution order can make both true, so this is
// an error rather than a warning.
func TestMigrationDataStepReversibilityContradictionIsReported(t *testing.T) {
	world := ir.World{
		Databases: []database.Database{{ID: "sales_core", Kind: "relational", Ownership: database.OwnershipManagedHere}},
		Migrations: []migration.Definition{{
			ID: "probe", Database: "sales_core", Recovery: migration.RecoveryNotReversible,
			Steps: []migration.Step{{
				Kind:         migration.StepData,
				SQL:          &migration.SQLStep{Provider: "postgres", Source: "DELETE FROM t"},
				Declarations: &migration.DataStepDeclarations{Reversible: true},
			}},
		}},
	}
	message := diagnosticMessage(t, world, "MIGRATION_DATA_STEP_REVERSIBILITY_CONTRADICTION")
	for _, must := range []string{"step 1", "not-reversible"} {
		if !strings.Contains(message, must) {
			t.Errorf("the message does not name %q: %s", must, message)
		}
	}

	// A reversible declaration under a recovery strategy that can undo is
	// accepted, so the check narrows instead of refusing every declaration.
	world.Migrations[0].Recovery = migration.RecoveryForwardFix
	for _, d := range Validate(world) {
		if string(d.Code) == "MIGRATION_DATA_STEP_REVERSIBILITY_CONTRADICTION" {
			t.Fatalf("a reversible step under forward-fix was refused: %s", d.Message)
		}
	}
}
