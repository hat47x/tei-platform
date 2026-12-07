package settingseed

import (
	"fmt"
	"strings"

	"tei/internal/database/migration"
	"tei/internal/environment"
	"tei/internal/settingsop"
)

// This file joins the seed statements to the migration definition.
//
// The schema part of a migration plans from a diff; the seed part is not a
// diff at all: it is the design's initial values for a table an operator
// maintains. The two land in one definition because a deployment applies them
// together — creating the table and filling its first rows is one step of the
// deploy — but the seed does not come from the schema diff, so this file takes
// the definitions the startup input carries and appends a data step.
//
// The dependency direction is one-way: this package reads migration's
// Definition and environment's provider names; migration never reads back.
// That keeps the seed vocabulary out of the schema-diff vocabulary, and a
// caller that plans a schema-only migration pays nothing for it.

// AppendToDefinition appends one data step per operation-owned sheet that has
// initial values, and extends the definition's realizations with the seed
// statements.
//
// The statements are appended after the schema statements the definition
// already carries: a row cannot be inserted before its table exists. An empty
// declaration list appends nothing and returns the definition unchanged — a
// design with no operation-owned settings plans exactly the migration it
// planned before this package existed.
func AppendToDefinition(definition migration.Definition, provider environment.DatabaseProvider, sheets []settingsop.Sheet) (migration.Definition, error) {
	if len(sheets) == 0 {
		return definition, nil
	}
	providerName := string(provider)
	var statements []string
	var seeded []string
	for _, sheet := range sheets {
		statement, err := Generate(providerName, sheet)
		if err != nil {
			// A sheet with no initial value has nothing to seed; skip it rather
			// than fail the migration, because the other sheets may still seed.
			if strings.Contains(err.Error(), "states no initial value") {
				continue
			}
			return definition, fmt.Errorf("seed the sheet %s: %w", sheet.Sheet, err)
		}
		statements = append(statements, statement.SQL)
		seeded = append(seeded, string(sheet.Sheet))
	}
	if len(statements) == 0 {
		return definition, nil
	}
	definition.Realizations = append(definition.Realizations, migration.Realization{
		Provider:   provider,
		Statements: statements,
	})
	definition.Steps = append(definition.Steps, migration.Step{
		Kind: migration.StepData,
		SQL: &migration.SQLStep{
			Provider: provider,
			Source:   "seed initial rows for " + strings.Join(seeded, ", "),
		},
		Description: "insert the design's initial values for the operation-owned settings, skipping rows the store already has",
	})
	return definition, nil
}
