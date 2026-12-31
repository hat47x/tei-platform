package main

import (
	"fmt"
	"sort"
	"strings"

	"tei/internal/core"
	"tei/internal/database/migration"
	"tei/internal/environment"
	"tei/internal/workspace"
)

// acceptedVersion is the -version value that names this declaration alone: its
// ID, or "database/ID" when the ID also names another one.
func acceptedVersion(loaded workspace.Result, definition migration.Definition) string {
	if len(declaredMigrations(loaded, definition.ID)) == 1 {
		return definition.ID
	}
	return string(definition.Database) + "/" + definition.ID
}

// declaredMigrationIDs returns the values -version accepts for these
// declarations, sorted. A caller that mistyped `-version` cannot recover from
// "declares no migration" alone: the ID is not derivable from what it typed.
func declaredMigrationIDs(loaded workspace.Result, declarations []migration.Definition) []string {
	ids := make([]string, 0, len(declarations))
	seen := map[string]bool{}
	for _, definition := range declarations {
		id := acceptedVersion(loaded, definition)
		if definition.ID == "" || seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// noDeclaredMigrationMessage names the migrations that would have worked.
func noDeclaredMigrationMessage(loaded workspace.Result, version string) string {
	if matches := declaredMigrations(loaded, version); len(matches) > 1 {
		return fmt.Sprintf("-version %s names more than one declared migration; name one: %s", version, strings.Join(declaredMigrationIDs(loaded, matches), ", "))
	}
	ids := declaredMigrationIDs(loaded, loaded.World.Migrations)
	if len(ids) == 0 {
		return fmt.Sprintf("the Workspace declares no migration %s; it declares no migration at all", version)
	}
	return fmt.Sprintf("the Workspace declares no migration %s; declared migrations: %s", version, strings.Join(ids, ", "))
}

// instanceAlternatives names the database instances of the migration's database,
// as "id (environment)". When the database declares none, every declared
// instance is named instead, so the caller can see which databases do have one.
func instanceAlternatives(environments []environment.Environment, versionDatabase core.CanonicalID) []string {
	var matching, all []string
	for _, env := range environments {
		for _, instance := range env.Instances {
			entry := fmt.Sprintf("%s (%s)", instance.ID, env.ID)
			all = append(all, entry)
			if instance.Definition == versionDatabase {
				matching = append(matching, entry)
			}
		}
	}
	sort.Strings(matching)
	sort.Strings(all)
	if len(matching) != 0 {
		return matching
	}
	return all
}

// noInstanceMessage names the instances that would have worked.
func noInstanceMessage(environments []environment.Environment, versionDatabase core.CanonicalID, namedInstance string) string {
	alternatives := instanceAlternatives(environments, versionDatabase)
	if len(alternatives) == 0 {
		return fmt.Sprintf("no database-instance named %s for %s; the Workspace declares no database-instance", namedInstance, versionDatabase)
	}
	return fmt.Sprintf("no database-instance named %s for %s; declared database-instances: %s", namedInstance, versionDatabase, strings.Join(alternatives, ", "))
}
