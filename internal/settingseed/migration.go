package settingseed

import (
	"fmt"

	"tei/internal/database/migration"
	"tei/internal/environment"
	"tei/internal/settingsop"
)

// AppendToDefinition adds only explicitly selected seed rows to a migration
// declaration. The caller must select the sheets and keys for this version
// from the resolved database placement and the intended data change. It must
// not pass every current declaration on each schema re-plan: an intentionally
// deleted row could otherwise be recreated.
//
// Schema creation belongs to desired-schema realization and the ordinary
// diff plan, not this function (#8284). The only schema-related adjustment
// here is omitting an empty realization when adding a data-only version.
// A version with no selected initial values is unchanged.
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
	var dataSteps []migration.Step
	for _, sheet := range sheets {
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

	if len(dataSteps) == 0 {
		return definition, nil
	}
	// An empty schema realization is not a Source block. Keep a nonempty
	// realization exactly as the ordinary diff plan generated it.
	if len(definition.Realizations) == 1 && len(definition.Realizations[0].Statements) == 0 {
		definition.Realizations = nil
	}
	definition.Steps = append(append([]migration.Step(nil), definition.Steps...), dataSteps...)
	return definition, nil
}
