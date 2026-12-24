package appgen

import (
	"fmt"

	"tei/internal/core"
	"tei/internal/database/migration"
	"tei/internal/environment"
	"tei/internal/workspace"
)

// refuseUnsupportedMigrations stops the generation when the generated migrate
// would run a declared version differently from what it says. The generated
// migrate opens one database, keeps one schema, one data and one verify step,
// runs them in that order, and reads neither parent nor based-on. A version with
// no SQLite step is left alone: the generated migrate names and refuses it.
func refuseUnsupportedMigrations(workspaceRoot, applicationID string) error {
	loaded, err := workspace.Load(workspaceRoot)
	if err != nil {
		return err
	}
	uses := map[core.CanonicalID]bool{}
	for _, app := range loaded.World.Applications {
		if string(app.ID) == applicationID {
			for _, required := range app.Databases {
				uses[required.TargetDatabase] = true
			}
		}
	}
	order := map[migration.StepKind]int{migration.StepSchema: 1, migration.StepData: 2, migration.StepVerify: 3}
	var first *migration.Definition
	for i, m := range loaded.World.Migrations {
		sqlite, ordered, last := false, true, 0
		for _, step := range m.Steps {
			if step.SQL == nil {
				continue
			}
			sqlite = sqlite || step.SQL.Provider == environment.ProviderSQLite
			ordered = ordered && order[step.Kind] > last
			last = order[step.Kind]
		}
		if !sqlite {
			continue
		}
		refuse := func(reason string) error {
			return fmt.Errorf("migration %s of database %s: %s", m.ID, m.Database, reason)
		}
		switch {
		case !ordered:
			return refuse("the generated migrate runs at most one schema, one data and one verify step, in that order; split the version")
		case len(m.Parents) != 0:
			return refuse("the generated migrate does not check parent")
		case m.BasedOnActualFingerprint != "":
			return refuse("the generated migrate does not check based-on")
		case !uses[m.Database]:
			return refuse(fmt.Sprintf("application %s does not use this database", applicationID))
		case first != nil && first.Database != m.Database:
			return refuse(fmt.Sprintf("the generated migrate opens one database, and version %s is for database %s", first.ID, first.Database))
		}
		if first == nil {
			first = &loaded.World.Migrations[i]
		}
	}
	return nil
}
