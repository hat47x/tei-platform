package postgres

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"tei/internal/database/physical"
	"tei/internal/database/schemadiff"
)

// foreignKeyTypePairs lists, as {referencing, referenced}, the different types
// a TEI declaration can state that PostgreSQL still joins in a foreign key.
// Direction matters: int8 may refer to numeric, and numeric may not refer to
// int8. Not a map: its init code would stay in binaries that never use it.
var foreignKeyTypePairs = [][2]string{
	{"pg_catalog.varchar", "pg_catalog.text"},
	{"pg_catalog.text", "pg_catalog.varchar"},
	{"pg_catalog.date", "pg_catalog.timestamptz"},
	{"pg_catalog.timestamptz", "pg_catalog.date"},
	{"pg_catalog.int8", "pg_catalog.numeric"},
}

// RefuseForeignKeyTypes refuses a diff that adds a foreign key whose declared
// column types PostgreSQL cannot join, or that changes a column of a declared
// foreign key to such a type. Whatever the rows hold, that statement
// fails with 42804, so it is reported while the plan is made (#5877).
func RefuseForeignKeyTypes(desired physical.SchemaSnapshot, diff schemadiff.Diff) error {
	types := map[string]string{}
	key := func(table, column string) string { return strings.ToLower(table) + "\x00" + column }
	for _, table := range desired.Tables {
		for _, column := range table.Columns {
			types[key(table.QualifiedName(), column.Name)] = column.PhysicalType
		}
	}
	var judged []schemadiff.Change
	retyped := map[string]bool{}
	for _, change := range diff.Changes {
		switch {
		case change.Kind == schemadiff.AddForeignKey && change.ForeignKey != nil:
			judged = append(judged, change)
		case change.Kind == schemadiff.AlterColumn && change.Column != nil && change.BeforeColumn != nil:
			if !strings.EqualFold(change.Column.PhysicalType, change.BeforeColumn.PhysicalType) {
				retyped[key(change.Table, change.Column.Name)] = true
			}
		}
	}
	// PostgreSQL checks a foreign key it already has again when a column changes type.
	for _, table := range desired.Tables {
		for _, fk := range table.ForeignKeys {
			referenced := physical.Table{Schema: fk.ReferencedSchema, Name: fk.ReferencedTable}.QualifiedName()
			if slices.ContainsFunc(fk.Columns, func(column string) bool { return retyped[key(table.QualifiedName(), column)] }) ||
				slices.ContainsFunc(fk.ReferencedColumns, func(column string) bool { return retyped[key(referenced, column)] }) {
				judged = append(judged, schemadiff.Change{Table: table.QualifiedName(), ForeignKey: &fk})
			}
		}
	}
	for _, change := range judged {
		fk := change.ForeignKey
		if len(fk.Columns) != len(fk.ReferencedColumns) {
			continue
		}
		referencedTable := physical.Table{Schema: fk.ReferencedSchema, Name: fk.ReferencedTable}.QualifiedName()
		for i, column := range fk.Columns {
			from, to := types[key(change.Table, column)], types[key(referencedTable, fk.ReferencedColumns[i])]
			// The width of varchar(n) and numeric(p,s) does not decide this.
			if foreignKeyJoins(from, to) {
				continue
			}
			return fmt.Errorf("foreign key %s on %s: column %s is declared %s and refers to %s.%s, which is declared %s. PostgreSQL cannot join these types in a foreign key (42804), so the statement would fail whatever the rows hold. Declare both columns with one storage type",
				fk.Name, change.Table, column, from, referencedTable, fk.ReferencedColumns[i], to)
		}
	}
	return refuseForeignKeyTypesBetweenStatements(desired, diff, types, key)
}

// refuseForeignKeyTypesBetweenStatements follows the plan statement by statement.
// PostgreSQL checks a key the database has after each column change, when one of
// its columns may have the new type and the other still the old one. Keys the
// plan adds are left out because their statements come last.
func refuseForeignKeyTypesBetweenStatements(desired physical.SchemaSnapshot, diff schemadiff.Diff, types map[string]string, key func(table, column string) string) error {
	present := map[string]schemadiff.Change{}
	for _, table := range desired.Tables {
		for _, fk := range table.ForeignKeys {
			present[key(table.QualifiedName(), fk.Name)] = schemadiff.Change{Table: table.QualifiedName(), ForeignKey: &fk}
		}
	}
	for _, change := range diff.Changes {
		if change.Kind == schemadiff.AddForeignKey && change.ForeignKey != nil {
			delete(present, key(change.Table, change.ForeignKey.Name))
		}
		if change.Kind == schemadiff.AlterColumn && change.Column != nil && change.BeforeColumn != nil {
			types[key(change.Table, change.Column.Name)] = change.BeforeColumn.PhysicalType
		}
	}
	for _, change := range diff.Changes {
		if change.Kind == schemadiff.DropForeignKey && change.ForeignKey != nil {
			present[key(change.Table, change.ForeignKey.Name)] = change
		}
	}
	for _, change := range diff.Changes {
		if change.Kind == schemadiff.DropForeignKey && change.ForeignKey != nil {
			delete(present, key(change.Table, change.ForeignKey.Name))
		}
		if change.Kind != schemadiff.AlterColumn || change.Column == nil || change.BeforeColumn == nil || strings.EqualFold(change.Column.PhysicalType, change.BeforeColumn.PhysicalType) {
			continue
		}
		changed := key(change.Table, change.Column.Name)
		types[changed] = change.Column.PhysicalType
		for _, name := range slices.Sorted(maps.Keys(present)) {
			table, fk := present[name].Table, present[name].ForeignKey
			if len(fk.Columns) != len(fk.ReferencedColumns) {
				continue
			}
			referencedTable := physical.Table{Schema: fk.ReferencedSchema, Name: fk.ReferencedTable}.QualifiedName()
			for i, column := range fk.Columns {
				from, to := key(table, column), key(referencedTable, fk.ReferencedColumns[i])
				if (changed != from && changed != to) || foreignKeyJoins(types[from], types[to]) {
					continue
				}
				return fmt.Errorf("foreign key %s on %s: when the plan has changed %s.%s to %s, column %s (%s) still refers to %s.%s (%s). PostgreSQL cannot join these types in a foreign key (42804), so the plan would fail whatever the rows hold. Drop the foreign key in an earlier version of its own, change the types, and add the key again afterwards",
					fk.Name, table, change.Table, change.Column.Name, change.Column.PhysicalType, column, types[from], referencedTable, fk.ReferencedColumns[i], types[to])
			}
		}
	}
	return nil
}

// declarableTypes are the types foreignKeyTypePairs is complete for. A database
// may hold others, and PostgreSQL joins many of them (int8 and int4, varchar
// and bpchar).
var declarableTypes = []string{
	"pg_catalog.bool", "pg_catalog.date", "pg_catalog.int8", "pg_catalog.jsonb",
	"pg_catalog.numeric", "pg_catalog.text", "pg_catalog.timestamptz", "pg_catalog.varchar",
}

// foreignKeyJoins says whether PostgreSQL joins the two types in a foreign key.
// A type a declaration cannot state is not judged.
func foreignKeyJoins(from, to string) bool {
	fromBase, _, _ := strings.Cut(from, "(")
	toBase, _, _ := strings.Cut(to, "(")
	return !slices.Contains(declarableTypes, fromBase) || !slices.Contains(declarableTypes, toBase) || fromBase == toBase ||
		slices.Contains(foreignKeyTypePairs, [2]string{fromBase, toBase})
}
