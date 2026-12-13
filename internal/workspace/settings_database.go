package workspace

import (
	"fmt"

	"tei/internal/application"
	"tei/internal/syntax"
)

// OperationDatabase resolves one operation-owned sheet for an already
// selected Application. The caller must establish which Application uses
// the sheet; neither its namespace nor the current deployment selects one.
// The returned requirement is the existing logical DB/alias declaration,
// not a physical connection or migration credential.
func (s SettingsSheet) OperationDatabase(app application.Application) (application.DatabaseRequirement, error) {
	if s.Owner != syntax.SettingOwnerOperation {
		return application.DatabaseRequirement{}, fmt.Errorf("settings sheet %s is not operation-owned", s.Sheet)
	}
	alias := s.DatabaseAlias
	if alias == "" {
		if len(app.Databases) != 1 {
			return application.DatabaseRequirement{}, fmt.Errorf("settings sheet %s requires an unambiguous database in application %s", s.Sheet, app.ID)
		}
		alias = app.Databases[0].Alias
	}
	requirement, ok := app.DatabaseByAliasExact(alias)
	if alias == "" || !ok || requirement.TargetDatabase == "" {
		return application.DatabaseRequirement{}, fmt.Errorf("settings sheet %s names no unique database for alias %q in application %s", s.Sheet, alias, app.ID)
	}
	return requirement, nil
}
