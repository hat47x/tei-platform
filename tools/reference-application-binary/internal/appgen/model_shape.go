package appgen

import (
	"context"
	"database/sql"
	"strings"

	"tei/internal/database/physical"
)

// modelShapeQuery reads one row for each column, index, unique constraint and
// foreign key: its table, what the model can state, what it cannot, and the
// columns it reads. The generator runs it on what the versions make, and the
// generated migrate runs the same text on the database it applied them to.
// A foreign key that leaves out the referenced columns refers to the primary key
// of the parent, so it reads the same as one that names them.
const modelShapeQuery = `
WITH t AS (SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite@_%' ESCAPE '@' AND lower(name) <> 'tei_migration_history')
SELECT lower(t.name), 'column ' || lower(c.name) || ' ' || lower(c.type) || ' notnull=' || c."notnull" || ' pk=' || c.pk,
       'default=' || coalesce(c.dflt_value, '-') || ' hidden=' || c.hidden, lower(c.name)
  FROM t, pragma_table_xinfo(t.name) c
UNION ALL
SELECT lower(t.name), CASE i.origin WHEN 'u' THEN 'unique' ELSE 'index ' || lower(i.name) || ' unique=' || i."unique" || ' partial=' || i.partial END
       || (SELECT group_concat(coalesce(' ' || lower(x.name), ' <expression>') || ' desc=' || x."desc" || ' ' || lower(x.coll), ',') FROM (SELECT * FROM pragma_index_xinfo(i.name) WHERE key = 1 ORDER BY seqno) x),
       '', (SELECT group_concat(lower(x.name)) FROM pragma_index_xinfo(i.name) x WHERE x.key = 1)
  FROM t, pragma_index_list(t.name) i WHERE i.origin <> 'pk'
UNION ALL
SELECT lower(f.tbl), 'foreign-key ' || group_concat(lower(f."from") || '>' || lower(coalesce(f."to", (SELECT p.name FROM pragma_table_xinfo(f."table") p WHERE p.pk = f.seq + 1), '')), ',') || ' ' || lower(f."table") || ' on-delete=' || f.on_delete,
       'on-update=' || f.on_update, group_concat(lower(f."from"))
  FROM (SELECT t.name AS tbl, k.* FROM t, pragma_foreign_key_list(t.name) k ORDER BY t.name, k.id, k.seq) f
 GROUP BY f.tbl, f.id
 ORDER BY 1, 2`

// ShapeRow is one row of modelShapeQuery.
type ShapeRow struct{ Table, Stated, Unstated, Columns string }

// ModelShape is what a generated migrate compares its database with: the shape
// the versions make, which the generator found to agree with the model, and the
// tables and columns ("table", "table.column", in lower case) the model names.
type ModelShape struct {
	Rows  []ShapeRow
	Names []string
}

func readShape(ctx context.Context, db *sql.DB) ([]ShapeRow, error) {
	rows, err := db.QueryContext(ctx, modelShapeQuery)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ShapeRow
	for rows.Next() {
		var r ShapeRow
		var columns sql.NullString
		if err := rows.Scan(&r.Table, &r.Stated, &r.Unstated, &columns); err != nil {
			return nil, err
		}
		r.Columns = columns.String
		out = append(out, r)
	}
	return out, rows.Err()
}

func modelNames(desired physical.SchemaSnapshot) []string {
	var names []string
	for _, table := range desired.Tables {
		names = append(names, strings.ToLower(table.Name))
		for _, column := range table.Columns {
			names = append(names, strings.ToLower(table.Name+"."+column.Name))
		}
	}
	return names
}
