package main

import (
	"fmt"
	"sort"
	"strings"

	"tei/internal/core"
	"tei/internal/environment"
	"tei/internal/workspace"
)

// declaredMigrationIDs returns the names -version accepts, sorted: the
// migration ID, or "database/ID" for an ID more than one database declares. A
// caller that mistyped `-version` cannot recover from "declares no migration"
// alone: the ID is not derivable from what it typed.
func declaredMigrationIDs(loaded workspace.Result) []string {
	ids := make([]string, 0, len(loaded.World.Migrations))
	seen := map[string]bool{}
	for _, definition := range loaded.World.Migrations {
		id := definition.ID
		if len(declaredMigrations(loaded, id)) > 1 {
			id = string(definition.Database) + "/" + id
		}
		if id == "" || seen[id] {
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
		names := make([]string, 0, len(matches))
		for _, definition := range matches {
			names = append(names, string(definition.Database)+"/"+definition.ID)
		}
		sort.Strings(names)
		return fmt.Sprintf("migration %s is declared for more than one database; name one: %s", version, strings.Join(names, ", "))
	}
	ids := declaredMigrationIDs(loaded)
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
