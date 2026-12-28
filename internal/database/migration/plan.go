package migration

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"tei/internal/core"
	"tei/internal/database/physical"
	"tei/internal/database/providers/postgres"
	"tei/internal/database/schemadiff"
	"tei/internal/environment"
)

// CompareApplicationSchema compares schemas for migration planning and
// reconciliation. The native PostgreSQL history table has its own lifecycle.
// Keep it in the original observation, including the drift fingerprint.
func CompareApplicationSchema(desired, actual physical.SchemaSnapshot, provider environment.DatabaseProvider) (schemadiff.Diff, error) {
	if provider == environment.ProviderSQLite && slices.ContainsFunc(actual.Tables, isSQLiteHistory) {
		declared := slices.IndexFunc(desired.Tables, func(table physical.Table) bool {
			return strings.EqualFold(table.QualifiedName(), "main."+MigrationHistoryTable)
		})
		if declared < 0 {
			actual.Tables = slices.DeleteFunc(slices.Clone(actual.Tables), isSQLiteHistory)
		} else {
			diff, err := schemadiff.Compare(desired.Normalize(), actual.Normalize())
			if err != nil {
				return schemadiff.Diff{}, err
			}
			if !isSQLiteHistory(desired.Tables[declared]) || slices.ContainsFunc(diff.Changes, func(change schemadiff.Change) bool {
				return strings.EqualFold(change.Table, "main."+MigrationHistoryTable)
			}) {
				return schemadiff.Diff{}, fmt.Errorf("main.%s in the database is the migration history of a generated application, and the model declares that table differently; give the declared table another name, or remove it from the model", MigrationHistoryTable)
			}
			return diff, nil
		}
	}
	if provider != environment.ProviderPostgres {
		return schemadiff.Compare(desired.Normalize(), actual.Normalize())
	}
	isHistory := func(table physical.Table) bool {
		return table.Name == MigrationHistoryTable && (table.Schema == "" || table.Schema == "public")
	}
	for _, table := range desired.Tables {
		if collidesWithHistory(table.QualifiedName()) {
			return schemadiff.Diff{}, fmt.Errorf("public.%s is reserved for migration history: desired table %q collides with it", MigrationHistoryTable, table.QualifiedName())
		}
	}
	tables := make([]physical.Table, 0, len(actual.Tables))
	for _, table := range actual.Tables {
		if !isHistory(table) {
			if collidesWithHistory(table.QualifiedName()) {
				return schemadiff.Diff{}, fmt.Errorf("observed table %q cannot be distinguished from the reserved migration history table by schema comparison", table.QualifiedName())
			}
			tables = append(tables, table)
			continue
		}
		if table.Kind != "" && table.Kind != physical.TableKindTable {
			return schemadiff.Diff{}, fmt.Errorf("public.%s is reserved for the migration history table", MigrationHistoryTable)
		}
	}
	actual.Tables = tables
	return schemadiff.Compare(desired.Normalize(), actual.Normalize())
}

// isSQLiteHistory recognizes a table that a generated SQLite application uses as
// its history (tools/reference-application-binary/templates/migrations.go.tmpl):
// the name and the four columns every such migrate has written, in any case because
// SQLite ignores it. SQLite reserves no name, so a business table may share it.
func isSQLiteHistory(table physical.Table) bool {
	for _, name := range []string{"version", "checksum", "applied_at", "tool"} {
		if !slices.ContainsFunc(table.Columns, func(column physical.Column) bool { return strings.EqualFold(column.Name, name) }) {
			return false
		}
	}
	return table.Schema == "main" && strings.EqualFold(table.Name, MigrationHistoryTable) &&
		(table.Kind == "" || table.Kind == physical.TableKindTable)
}

// KeepUnmapped leaves out of a plan every removal of a table, a view or a column
// the Workspace does not map, with the unique constraints, foreign keys and
// indexes on such a column and the foreign keys to such a table or column, and of
// a mapped column's default. A unique constraint or index a kept foreign key
// references is kept too: without it SQLite refuses every later write to that
// key's table. A mapping that replaces such a constraint or index under its own
// name, without another unique key on the same columns and collation, is refused.
// It returns what it kept.
//
// Do not render the result with RenderWithDesired: a SQLite table rebuild takes
// only what the mapping declares, so whatever is kept here would be lost.
//
// Neither the version Source nor the applied history records which tables and
// columns TEI created, so "the mapping no longer names it" cannot be told from
// "TEI never owned it". An unknown origin is not removed; a person who means the removal
// writes the DROP in the version (#6964).
//
// The observation does not list the columns an index expression or predicate
// reads, so on a table with an unmapped column such an index is kept too.
func KeepUnmapped(diff schemadiff.Diff, actual physical.SchemaSnapshot) (schemadiff.Diff, []string, error) {
	key := func(parts ...string) string { return strings.ToLower(strings.Join(parts, "\x1f")) }
	unmapped, unmappedIn, declared := map[string]bool{}, map[string]bool{}, map[string]bool{}
	unmappedTable, droppedKey := map[string]bool{}, map[string]bool{}
	for _, change := range diff.Changes {
		if change.Kind == schemadiff.DropTable {
			unmappedTable[key(change.Table)] = true
		}
		if change.Kind == schemadiff.DropForeignKey {
			droppedKey[key(change.Table, change.ForeignKey.Name)] = true
		}
		if change.Kind == schemadiff.DropColumn && change.BeforeColumn != nil {
			unmapped[key(change.Table, change.BeforeColumn.Name)] = true
			unmappedIn[key(change.Table)] = true
		}
		// A removal followed by an addition of the same name is a replacement the
		// mapping declares, so it stays in the plan. A foreign key and an index may
		// share a name without replacing each other.
		if change.Kind == schemadiff.AddUniqueConstraint || change.Kind == schemadiff.AddForeignKey || change.Kind == schemadiff.AddIndex {
			_, name, _ := constraintOrIndex(change)
			declared[key(change.Table, name, strconv.FormatBool(change.ForeignKey != nil))] = true
		}
	}
	// A dropped table's own foreign keys are not in the diff, so they are read from
	// the observation. A key's columns may be listed in any order.
	uniqueKey := func(table string, columns []string) string {
		columns = slices.Clone(columns)
		for i := range columns {
			columns[i] = strings.ToLower(columns[i])
		}
		slices.Sort(columns)
		return key(append([]string{table}, columns...)...)
	}
	referencedByKept := map[string]bool{}
	for _, table := range actual.Tables {
		name := table.QualifiedName()
		for _, fk := range table.ForeignKeys {
			referenced := referencedTable(name, fk)
			if !droppedKey[key(name, fk.Name)] || slices.ContainsFunc(fk.Columns, func(column string) bool { return unmapped[key(name, column)] }) ||
				slices.ContainsFunc(fk.ReferencedColumns, func(column string) bool { return unmapped[key(referenced, column)] }) {
				referencedByKept[uniqueKey(referenced, fk.ReferencedColumns)] = true
			}
		}
	}
	// SQLite accepts only a key with its column's own collation. That collation is
	// not observed, so a replacement states none, which inherits it, or the same
	// one as the key it replaces.
	collatedKey := func(change schemadiff.Change) string {
		columns := slices.Clone(uniqueColumns(change))
		for i := range columns {
			if change.Index != nil && change.Index.Keys[i].Collation != "" {
				columns[i] += "\x1e" + change.Index.Keys[i].Collation
			}
		}
		return uniqueKey(change.Table, columns)
	}
	added := map[string]bool{}
	for _, change := range diff.Changes {
		if change.Kind == schemadiff.AddUniqueConstraint || change.Kind == schemadiff.AddIndex {
			added[collatedKey(change)] = true
		}
	}
	var changes []schemadiff.Change
	var kept []string
	for _, change := range diff.Changes {
		switch change.Kind {
		case schemadiff.DropTable:
			kept = append(kept, change.Table)
			continue
		case schemadiff.DropColumn:
			if change.BeforeColumn != nil {
				kept = append(kept, change.Table+"."+change.BeforeColumn.Name)
				continue
			}
		case schemadiff.DropUniqueConstraint, schemadiff.DropForeignKey, schemadiff.DropIndex:
			kind, name, columns := constraintOrIndex(change)
			item := kind + " " + name + " on " + change.Table
			keep := slices.ContainsFunc(columns, func(column string) bool { return unmapped[key(change.Table, column)] })
			if fk := change.ForeignKey; fk != nil {
				referenced := referencedTable(change.Table, *fk)
				keep = keep || unmappedTable[key(referenced)] ||
					slices.ContainsFunc(fk.ReferencedColumns, func(column string) bool { return unmapped[key(referenced, column)] })
			}
			if !keep && referencedByKept[uniqueKey(change.Table, uniqueColumns(change))] {
				keep = true
				item += " (a foreign key that is kept references it)"
			}
			if !keep && unmappedIn[key(change.Table)] && readsUnlistedColumns(change.Index) {
				keep = true
				item += " (which columns its expression or predicate reads was not observed)"
			}
			if keep && !declared[key(change.Table, name, strconv.FormatBool(change.ForeignKey != nil))] {
				kept = append(kept, item)
				continue
			}
			if referenced := uniqueKey(change.Table, uniqueColumns(change)); referencedByKept[referenced] && !added[referenced] && !added[collatedKey(change)] {
				return schemadiff.Diff{}, nil, fmt.Errorf("%s %s on %s: the mapping replaces it, but a foreign key that is kept references it. Give the mapped index or constraint another name", kind, name, change.Table)
			}
		case schemadiff.AlterColumn:
			// A mapping has no way to state a default, so its absence is not a
			// request to drop the one the database has.
			if change.Column != nil && change.BeforeColumn != nil && change.Column.Default == "" && change.BeforeColumn.Default != "" {
				kept = append(kept, "default of "+change.Table+"."+change.BeforeColumn.Name)
				column := *change.Column
				column.Default = change.BeforeColumn.Default
				change.Column = &column
				if strings.EqualFold(column.PhysicalType, change.BeforeColumn.PhysicalType) && column.Nullable == change.BeforeColumn.Nullable {
					continue
				}
			}
		}
		changes = append(changes, change)
	}
	diff.Changes = changes
	return diff, kept, nil
}

func referencedTable(table string, fk physical.ForeignKey) string {
	schema := fk.ReferencedSchema
	if schema == "" { // SQLite observes none: the table is in the same schema.
		schema, _, _ = strings.Cut(table, ".")
	}
	return schema + "." + fk.ReferencedTable
}

// uniqueColumns returns the columns a foreign key can reference through the
// changed constraint or index, or nil when it cannot.
func uniqueColumns(change schemadiff.Change) (columns []string) {
	if change.UniqueConstraint != nil {
		return change.UniqueConstraint.Columns
	}
	if change.Index != nil && change.Index.Unique && change.Index.Predicate == nil {
		for _, indexKey := range change.Index.Keys {
			columns = append(columns, indexKey.Column)
		}
	}
	return columns
}

func readsUnlistedColumns(index *physical.Index) bool {
	return index != nil && (index.Predicate != nil ||
		slices.ContainsFunc(index.Keys, func(key physical.IndexKey) bool { return key.Expression != nil }))
}

func constraintOrIndex(change schemadiff.Change) (kind, name string, columns []string) {
	switch {
	case change.UniqueConstraint != nil:
		return "unique constraint", change.UniqueConstraint.Name, change.UniqueConstraint.Columns
	case change.ForeignKey != nil:
		return "foreign key", change.ForeignKey.Name, change.ForeignKey.Columns
	case change.Index != nil:
		columns = slices.Clone(change.Index.IncludedColumns)
		for _, indexKey := range change.Index.Keys {
			columns = append(columns, indexKey.Column)
		}
		return "index", change.Index.Name, columns
	}
	return "", "", nil
}

// The diff keys tables by a normalized qualified name, which the SQL
// renderer uses as its target. A different observed or declared spelling
// must not become a CREATE or DROP of the real history table.
func collidesWithHistory(name string) bool {
	name = strings.ToLower(strings.TrimSpace(name))
	return name == MigrationHistoryTable || name == "public."+MigrationHistoryTable
}

// Stored structured plans and direct callers may bypass schema comparison.
// Refuse changes to the reserved target before rendering or applying them.
func validateHistoryChangeTargets(diff schemadiff.Diff) error {
	for _, change := range diff.Changes {
		if collidesWithHistory(change.Table) {
			return fmt.Errorf("table %q is reserved for migration history", change.Table)
		}
	}
	return nil
}

func Plan(id string, database core.CanonicalID, actualFingerprint string, diff schemadiff.Diff, provider environment.DatabaseProvider) (Definition, error) {
	return planWithRenderer(id, database, actualFingerprint, diff, provider, func() ([]string, error) {
		return Render(provider, diff)
	})
}

// PlanPostgresWithObservation is the PostgreSQL planning entry point for a
// diff that may contain destructive table removal. The provider observation is
// required to prove partition readiness before DROP TABLE reaches SQL
// rendering. Non-destructive callers may continue to use Plan.
func PlanPostgresWithObservation(id string, database core.CanonicalID, actualFingerprint string, diff schemadiff.Diff, observation postgres.SchemaObservation) (Definition, error) {
	return planWithRenderer(id, database, actualFingerprint, diff, environment.ProviderPostgres, func() ([]string, error) {
		return postgres.RenderMigrationSQLWithObservation(diff, observation)
	})
}

// planWithRenderer builds a Definition from a diff and a renderer.
//
// Two kinds of step appear here, and they are different things:
//
//   - A schema step carries the change. The apply boundary renders it again
//     and compares the result with the planned SQL.
//   - A trailing verify step states, in prose, what the caller must do after
//     applying: re-introspect and compare. It carries no SQL because the plan
//     does not know a query for it, so it is a StepInstruction, not a StepVerify.
//
// The distinction matters: StepVerify means "run this query and compare the
// measured number with a declared expectation", and ApplyDataSteps refuses a
// verify step with no SQL. Emitting StepVerify here made every model-first plan
// carry a step that its own apply boundary would refuse.
func planWithRenderer(id string, database core.CanonicalID, actualFingerprint string, diff schemadiff.Diff, provider environment.DatabaseProvider, render func() ([]string, error)) (Definition, error) {
	if strings.TrimSpace(id) == "" {
		return Definition{}, fmt.Errorf("migration id is required")
	}
	if diff.Database != string(database) {
		return Definition{}, fmt.Errorf("migration database %s differs from diff database %s", database, diff.Database)
	}
	if provider == environment.ProviderPostgres {
		if err := validateHistoryChangeTargets(diff); err != nil {
			return Definition{}, err
		}
	}
	m := Definition{ID: id, Database: database, BasedOnActualFingerprint: actualFingerprint, Recovery: RecoveryForwardFix}
	for i := range diff.Changes {
		c := diff.Changes[i]
		m.Steps = append(m.Steps, Step{Kind: StepSchema, Change: &c})
	}
	stmts, err := render()
	if err != nil {
		return Definition{}, err
	}
	m.Realizations = []Realization{{Provider: provider, Statements: stmts}}
	m.Steps = append(m.Steps, Step{
		Kind:        StepInstruction,
		Description: "re-introspect database and compare with desired physical schema",
	})
	return m, nil
}
