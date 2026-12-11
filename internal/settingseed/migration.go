package settingseed

import (
	"fmt"
	"strings"

	"tei/internal/database/migration"
	"tei/internal/environment"
	"tei/internal/settingsop"
)

// This file joins the table creation and the seed statements to the migration
// definition.
//
// The schema part of a migration plans from a diff; the seed part is not a
// diff at all: it is the design's initial values for a table an operator
// maintains. The store table itself is also not in the diff — the settings
// sheet is not a persisted relation the schema reader knows — so this file
// generates its CREATE TABLE from the declaration and lands it as a schema
// step, before the rows.
//
// The dependency direction is one-way: this package reads migration's
// Definition and environment's provider names; migration never reads back.
// That keeps the seed vocabulary out of the schema-diff vocabulary, and a
// caller that plans a schema-only migration pays nothing for it.

// AppendToDefinition appends, per operation-owned sheet, the CREATE TABLE the
// store needs (schema step) and the seed INSERTs (data step), and extends the
// definition's realizations with both statements in order.
//
// The order is the rule: the table is created first, the rows are inserted
// after. A re-apply cannot clobber either — the table is IF NOT EXISTS and the
// rows are ON CONFLICT DO NOTHING, so a deploy cannot erase what an operator
// has changed.
//
// An empty declaration list appends nothing and returns the definition
// unchanged — a design with no operation-owned settings plans exactly the
// migration it planned before this package existed. A sheet with no initial
// values still creates its table: the maintenance screen needs the store to
// exist even before the operator fills anything.
func AppendToDefinition(definition migration.Definition, provider environment.DatabaseProvider, sheets []settingsop.Sheet) (migration.Definition, error) {
	if len(sheets) == 0 {
		return definition, nil
	}
	providerName := string(provider)
	var schemaStatements []string
	var dataStatements []string
	var touched []string
	for _, sheet := range sheets {
		ddl, err := GenerateTable(providerName, sheet)
		if err != nil {
			return definition, fmt.Errorf("create the table for %s: %w", sheet.Sheet, err)
		}
		schemaStatements = append(schemaStatements, ddl.SQL)
		statement, err := Generate(providerName, sheet)
		if err != nil {
			// A sheet with no initial value has nothing to seed; its table is
			// still created, because the maintenance screen needs the store to
			// exist even before the operator fills anything.
			if strings.Contains(err.Error(), "states no initial value") {
				continue
			}
			return definition, fmt.Errorf("seed the sheet %s: %w", sheet.Sheet, err)
		}
		dataStatements = append(dataStatements, statement.SQL)
		touched = append(touched, string(sheet.Sheet))
	}
	if len(schemaStatements) == 0 {
		return definition, nil
	}
	// The statements land in one realization per append, in order: the table
	// is created before the rows are inserted.
	definition.Realizations = append(definition.Realizations, migration.Realization{
		Provider:   provider,
		Statements: append(schemaStatements, dataStatements...),
	})
	if len(touched) > 0 {
		definition.Steps = append(definition.Steps, migration.Step{
			Kind: migration.StepData,
			SQL: &migration.SQLStep{
				Provider: provider,
				Source:   "seed initial rows for " + strings.Join(touched, ", "),
			},
			Description: "insert the design's initial values for the operation-owned settings, skipping rows the store already has",
		})
	}
	return definition, nil
}
