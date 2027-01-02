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
// ID, or else "database/ID". ok is false when another declaration answers both.
func acceptedVersion(loaded workspace.Result, definition migration.Definition) (string, bool) {
	qualified := string(definition.Database) + "/" + definition.ID
	for _, name := range []string{definition.ID, qualified} {
		if len(declaredMigrations(loaded, name)) == 1 {
			return name, true
		}
	}
	return qualified, false
}

// declaredMigrationIDs returns these declarations' values -version accepts, and
// a note naming the ones no value can. The note does not advise renaming: a
// report run cannot tell whether a version is applied, and the history records
// its ID. A caller that mistyped `-version` cannot recover from "declares no
// migration" alone: the ID is not derivable from what it typed.
func declaredMigrationIDs(loaded workspace.Result, declarations []migration.Definition) (string, string) {
	var ids, unnamed []string
	seen := map[string]bool{}
	for _, definition := range declarations {
		id, ok := acceptedVersion(loaded, definition)
		if definition.ID == "" || seen[id] {
			continue
		}
		seen[id] = true
		if ok {
			ids = append(ids, id)
		} else {
			unnamed = append(unnamed, id)
		}
	}
	sort.Strings(ids)
	sort.Strings(unnamed)
	note := ""
	if len(unnamed) != 0 {
		note = fmt.Sprintf("; no -version value names %s alone (do not rename a version that has been applied)", strings.Join(unnamed, ", "))
	}
	return strings.Join(ids, ", "), note
}

// noDeclaredMigrationMessage names the migrations that would have worked.
func noDeclaredMigrationMessage(loaded workspace.Result, version string) string {
	message, label, declarations := "", "declared migrations", loaded.World.Migrations
	if matches := declaredMigrations(loaded, version); len(matches) > 1 {
		message, label, declarations = fmt.Sprintf("-version %s names more than one declared migration", version), "name one", matches
	} else if len(declarations) == 0 {
		return fmt.Sprintf("the Workspace declares no migration %s; it declares no migration at all", version)
	} else {
		message = fmt.Sprintf("the Workspace declares no migration %s", version)
	}
	ids, note := declaredMigrationIDs(loaded, declarations)
	if ids != "" {
		message += "; " + label + ": " + ids
	}
	return message + note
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
