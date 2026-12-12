package settingseed

import (
	"fmt"

	"tei/internal/database/migration"
	"tei/internal/environment"
	"tei/internal/settingsop"
)

// AppendToDefinition prepares the schema and data blocks of a migration
// declaration. The existing schema realization carries CREATE TABLE; data
// steps carry the actual INSERT SQL, not a description or a second copy in
// the schema realization. RenderSource can therefore write one version for
// the existing migration executor (#8284, ADR-0049).
//
// This is preparation of a new version, not an apply operation. IF NOT EXISTS
// does not prove an existing table has the required schema. The version's
// normal observation and apply boundary still owns that check.
//
// A sheet without initial values still needs its table. A design with no
// operation-owned sheets leaves the definition unchanged.
func AppendToDefinition(definition migration.Definition, provider environment.DatabaseProvider, sheets []settingsop.Sheet) (migration.Definition, error) {
	if len(sheets) == 0 {
		return definition, nil
	}
	if len(definition.Realizations) > 1 {
		return definition, fmt.Errorf("settings require a migration for one provider")
	}
	if len(definition.Realizations) == 1 && definition.Realizations[0].Provider != provider {
		return definition, fmt.Errorf("settings provider %q differs from migration provider %q", provider, definition.Realizations[0].Provider)
	}
	for _, step := range definition.Steps {
		if step.SQL != nil && step.SQL.Provider != provider {
			return definition, fmt.Errorf("settings provider %q differs from migration step provider %q", provider, step.SQL.Provider)
		}
	}

	providerName := string(provider)
	var schemaStatements []string
	var dataSteps []migration.Step
	for _, sheet := range sheets {
		ddl, err := GenerateTable(providerName, sheet)
		if err != nil {
			return definition, fmt.Errorf("create the table for %s: %w", sheet.Sheet, err)
		}
		schemaStatements = append(schemaStatements, ddl.SQL)
		if len(RowsFromDeclarations([]settingsop.Sheet{sheet})) == 0 {
			continue
		}
		statement, err := Generate(providerName, sheet)
		if err != nil {
			return definition, fmt.Errorf("seed the sheet %s: %w", sheet.Sheet, err)
		}
		dataSteps = append(dataSteps, migration.Step{
			Kind: migration.StepData,
			SQL: &migration.SQLStep{
				Provider: provider,
				Source:   statement.SQL,
			},
			Description: "insert initial rows for " + string(sheet.Sheet) + ", skipping rows the store already has",
		})
	}

	// Do not mutate the input plan's slices, and keep existing schema
	// statements before the newly generated tables.
	var existing []string
	if len(definition.Realizations) == 1 {
		existing = definition.Realizations[0].Statements
	}
	definition.Realizations = []migration.Realization{{
		Provider:   provider,
		Statements: append(append([]string(nil), existing...), schemaStatements...),
	}}
	definition.Steps = append(append([]migration.Step(nil), definition.Steps...), dataSteps...)
	return definition, nil
}
