package postgres

import (
	"fmt"
	"slices"
	"strings"

	"tei/internal/database/physical"
	"tei/internal/database/schemadiff"
)

// foreignKeyTypePairs lists, as {referencing, referenced}, the different types
// a TEI declaration can state that PostgreSQL still joins in a foreign key.
// Direction matters: int8 may refer to numeric, and numeric may not refer to
// int8.
var foreignKeyTypePairs = map[[2]string]bool{
	{"pg_catalog.varchar", "pg_catalog.text"}:     true,
	{"pg_catalog.text", "pg_catalog.varchar"}:     true,
	{"pg_catalog.date", "pg_catalog.timestamptz"}: true,
	{"pg_catalog.timestamptz", "pg_catalog.date"}: true,
	{"pg_catalog.int8", "pg_catalog.numeric"}:     true,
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
			fromBase, _, _ := strings.Cut(from, "(")
			toBase, _, _ := strings.Cut(to, "(")
			if from == "" || to == "" || fromBase == toBase || foreignKeyTypePairs[[2]string{fromBase, toBase}] {
				continue
			}
			return fmt.Errorf("foreign key %s on %s: column %s is declared %s and refers to %s.%s, which is declared %s. PostgreSQL cannot join these types in a foreign key (42804), so the statement would fail whatever the rows hold. Declare both columns with one storage type",
				fk.Name, change.Table, column, from, referencedTable, fk.ReferencedColumns[i], to)
		}
	}
	return nil
}
