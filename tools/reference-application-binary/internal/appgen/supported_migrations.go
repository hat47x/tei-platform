package appgen

import (
	"fmt"
	"regexp"
	"strings"

	"tei/internal/core"
	"tei/internal/database"
	"tei/internal/database/migration"
	"tei/internal/environment"
	"tei/internal/ir"
	"tei/tools/reference-application-binary/internal/teiparse"
)

// refuseUnsupportedMigrations stops the generation when the generated migrate
// would run a declared version differently from what it says. The generated
// migrate opens one database, keeps one schema, one data and one verify step,
// runs them in that order, and reads neither parent nor based-on. A version with
// no SQLite step is left alone: the generated migrate names and refuses it.
// carried is what goes into the generated migrate. It comes from another reader
// than the Source checked here, so the two must say the same. It returns the
// database of the SQLite versions, or no ID when there is no such version.
func refuseUnsupportedMigrations(world ir.World, applicationID string, carried []*teiparse.Migration) (core.CanonicalID, error) {
	uses := map[core.CanonicalID]bool{}
	for _, app := range world.Applications {
		if strings.EqualFold(string(app.ID), applicationID) {
			for _, required := range app.Databases {
				uses[required.TargetDatabase] = true
			}
		}
	}
	managed := map[core.CanonicalID]bool{}
	for _, db := range world.Databases {
		managed[db.ID] = db.Ownership == database.OwnershipManagedHere
	}
	order := map[migration.StepKind]int{migration.StepSchema: 1, migration.StepData: 2, migration.StepVerify: 3}
	carriedByID := map[string]*teiparse.Migration{}
	for _, c := range carried {
		if effectiveDialect(c) != string(environment.ProviderSQLite) && !mixedDialects(c) {
			continue
		}
		if carriedByID[c.ID] != nil {
			return "", fmt.Errorf("migration %s: the generator reads more than one SQLite version with this ID under databases/", c.ID)
		}
		carriedByID[c.ID] = c
	}
	var first *migration.Definition
	for i, m := range world.Migrations {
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
		refuse := func(reason string) (core.CanonicalID, error) {
			return "", fmt.Errorf("migration %s of database %s: %s", m.ID, m.Database, reason)
		}
		switch {
		case !ordered:
			return refuse("the generated migrate runs at most one schema, one data and one verify step, in that order; split the version")
		case len(m.Parents) != 0:
			return refuse("the generated migrate does not check parent")
		case m.BasedOnActualFingerprint != "":
			return refuse("the generated migrate does not check based-on, the state of the database the version was planned against (plan-migration writes it). No TEI command applies a SQLite version with that check, and removing the line only drops the check. For a new, empty database, write a version from the output of `tei desired-schema -provider sqlite -format sql`")
		case !uses[m.Database]:
			return refuse(fmt.Sprintf("application %s does not use this database", applicationID))
		case first != nil && first.Database != m.Database:
			return refuse(fmt.Sprintf("the generated migrate opens one database, and version %s is for database %s", first.ID, first.Database))
		case !managed[m.Database]:
			return refuse("this Source only observes the database; its owner changes it")
		}
		if c := carriedByID[m.ID]; c == nil || !carriesTheDeclaredSteps(c, m) {
			return refuse("the generator does not read the same steps as TEI does; write each step header as `data sql sqlite {` on its own line, and no SQL line that starts with a word of the declaration such as database or recovery")
		}
		delete(carriedByID, m.ID)
		if first == nil {
			first = &world.Migrations[i]
		}
	}
	for _, c := range carried {
		if carriedByID[c.ID] != nil {
			return "", fmt.Errorf("migration %s: the generator reads this SQLite version, but TEI does not; keep a version in databases/<database>/migrations/<version>/migration.tei and write its dialect as sqlite, in lower case", c.ID)
		}
	}
	if first == nil {
		return "", nil
	}
	return first.Database, nil
}

// carriesTheDeclaredSteps compares a version the generated migrate would run
// with the declared one. The caller has checked there is one step of a kind.
func carriesTheDeclaredSteps(c *teiparse.Migration, declared migration.Definition) bool {
	var want teiparse.Migration
	for _, step := range declared.Steps {
		if step.SQL == nil {
			continue
		}
		dialect, sql := string(step.SQL.Provider), comparableSQL(step.SQL.Source)
		switch step.Kind {
		case migration.StepSchema:
			want.SchemaDialect, want.SchemaSQL = dialect, sql
		case migration.StepData:
			want.DataDialect, want.DataSQL = dialect, sql
		case migration.StepVerify:
			want.VerifyDialect, want.VerifySQL, want.VerifyExpectation = dialect, sql, step.Description
		}
	}
	return want == teiparse.Migration{
		SchemaDialect: c.SchemaDialect, SchemaSQL: comparableSQL(c.SchemaSQL),
		DataDialect: c.DataDialect, DataSQL: comparableSQL(c.DataSQL),
		VerifyDialect: c.VerifyDialect, VerifySQL: comparableSQL(c.VerifySQL), VerifyExpectation: c.VerifyExpectation,
	}
}

// The generator's reader trims lines and drops blank ones. That changes nothing
// between SQL tokens, but it does change a quoted text that spans lines.
var sqlQuotedOrBlank = regexp.MustCompile("'[^']*'|\"[^\"]*\"|`[^`]*`|\\[[^\\]]*\\]|(?:--[^\n]*|(?s:/\\*.*?\\*/)|\\s)+")

// comparableSQL is the SQL with each run of space and comments as one space.
func comparableSQL(sql string) string {
	return strings.TrimSpace(sqlQuotedOrBlank.ReplaceAllStringFunc(sql, func(part string) string {
		if strings.ContainsRune("'\"`[", rune(part[0])) {
			return part
		}
		return " "
	}))
}
