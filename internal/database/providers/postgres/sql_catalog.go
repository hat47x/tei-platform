package postgres

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"tei/internal/database/physical"
)

// SQLCatalogReader is the standard-library adapter for a PostgreSQL connection.
// TEI does not choose the concrete database/sql driver; applications/editor
// assembly may use pgx/stdlib or another compatible driver.
// Queryer is the query surface the catalog reader needs. A connection and a
// transaction both carry it, so the same reader observes a database from
// outside a migration's transaction and from inside it — the observation a
// version's based-on is checked against must see the same snapshot the
// statements will run on (ADR-0049, decision 4).
type Queryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

type SQLCatalogReader struct{ DB Queryer }

func (r SQLCatalogReader) Tables(ctx context.Context) ([]TableMeta, error) {
	rows, err := r.DB.QueryContext(ctx, `
SELECT n.nspname, c.relname,
       CASE c.relkind WHEN 'v' THEN 'view' WHEN 'm' THEN 'materialized view' ELSE 'table' END
FROM pg_catalog.pg_class c
JOIN pg_catalog.pg_namespace n ON n.oid = c.relnamespace
WHERE c.relkind IN ('r','p','v','m')
  AND n.nspname NOT IN ('pg_catalog','information_schema')
  AND n.nspname !~ '^pg_toast'
ORDER BY n.nspname, c.relname`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TableMeta
	for rows.Next() {
		var v TableMeta
		if err := rows.Scan(&v.Schema, &v.Name, &v.Kind); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (r SQLCatalogReader) Columns(ctx context.Context) ([]ColumnMeta, error) {
	// The physical type must carry the declared decimal width.
	// pg_type.typname alone reports "numeric" for both numeric and
	// numeric(12,3), so a column created with a declared width was observed as
	// a bare type and never converged with the Desired Schema that declared the
	// width: the diff kept proposing to change the column it had already
	// created. pg_attribute.atttypmod carries the modifier, and format_type
	// renders it the way the declaration spells it.
	//
	// The width is appended only for the decimal family, because a declared
	// width is only expressible in TEI's persistence mapping for a decimal
	// column (StorageDecimal's Precision and Scale). Appending "(20)" to a
	// varchar, whose width TEI cannot declare, would make every hand-written
	// "pg_catalog.varchar" desired column drift against the database it had
	// just created. The base name keeps the namespace prefix the rest of the
	// provider's output uses.
	rows, err := r.DB.QueryContext(ctx, `
SELECT ns.nspname, cls.relname, att.attname,
       typ_ns.nspname || '.' || typ.typname ||
         CASE
           WHEN typ.typname IN ('numeric', 'decimal') AND att.atttypmod >= 0
           THEN substring(pg_catalog.format_type(att.atttypid, att.atttypmod)
                          FROM position('(' IN pg_catalog.format_type(att.atttypid, att.atttypmod)))
           ELSE ''
         END,
       NOT att.attnotnull,
       COALESCE(pg_catalog.pg_get_expr(def.adbin, def.adrelid), ''),
       att.attnum
FROM pg_catalog.pg_class cls
JOIN pg_catalog.pg_namespace ns ON ns.oid = cls.relnamespace
JOIN pg_catalog.pg_attribute att ON att.attrelid = cls.oid
JOIN pg_catalog.pg_type typ ON typ.oid = att.atttypid
JOIN pg_catalog.pg_namespace typ_ns ON typ_ns.oid = typ.typnamespace
LEFT JOIN pg_catalog.pg_attrdef def
  ON def.adrelid = cls.oid AND def.adnum = att.attnum
WHERE cls.relkind IN ('r','p','v','m')
  AND ns.nspname NOT IN ('pg_catalog','information_schema')
  AND ns.nspname !~ '^pg_toast'
  AND att.attnum > 0
  AND NOT att.attisdropped
ORDER BY ns.nspname, cls.relname, att.attnum`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ColumnMeta
	for rows.Next() {
		var v ColumnMeta
		if err := rows.Scan(&v.Schema, &v.Table, &v.Name, &v.PhysicalType, &v.Nullable, &v.Default, &v.Ordinal); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (r SQLCatalogReader) PrimaryKeys(ctx context.Context) ([]PrimaryKeyMeta, error) {
	rows, err := r.DB.QueryContext(ctx, `
SELECT ns.nspname, cls.relname, att.attname
FROM pg_catalog.pg_constraint con
JOIN pg_catalog.pg_class cls ON cls.oid = con.conrelid
JOIN pg_catalog.pg_namespace ns ON ns.oid = cls.relnamespace
JOIN generate_subscripts(con.conkey, 1) AS pos(i) ON true
JOIN pg_catalog.pg_attribute att
  ON att.attrelid = cls.oid AND att.attnum = con.conkey[pos.i]
WHERE con.contype = 'p' AND con.conparentid = 0
ORDER BY ns.nspname, cls.relname, pos.i`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PrimaryKeyMeta
	byKey := map[string]int{}
	for rows.Next() {
		var schema, table, column string
		if err := rows.Scan(&schema, &table, &column); err != nil {
			return nil, err
		}
		k := schema + "." + table
		i, ok := byKey[k]
		if !ok {
			out = append(out, PrimaryKeyMeta{Schema: schema, Table: table})
			i = len(out) - 1
			byKey[k] = i
		}
		out[i].Columns = append(out[i].Columns, column)
	}
	return out, rows.Err()
}

func (r SQLCatalogReader) UniqueConstraints(ctx context.Context) ([]UniqueConstraintMeta, error) {
	rows, err := r.DB.QueryContext(ctx, `
SELECT ns.nspname, cls.relname, con.conname, att.attname, ind.indnullsnotdistinct
FROM pg_catalog.pg_constraint con
JOIN pg_catalog.pg_class cls ON cls.oid = con.conrelid
JOIN pg_catalog.pg_namespace ns ON ns.oid = cls.relnamespace
JOIN pg_catalog.pg_index ind ON ind.indexrelid = con.conindid
JOIN generate_subscripts(con.conkey, 1) AS pos(i) ON true
JOIN pg_catalog.pg_attribute att
  ON att.attrelid = cls.oid AND att.attnum = con.conkey[pos.i]
WHERE con.contype = 'u' AND con.conparentid = 0
ORDER BY ns.nspname, cls.relname, con.conname, pos.i`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []UniqueConstraintMeta
	byKey := map[string]int{}
	for rows.Next() {
		var schema, table, name, column string
		var nullsNotDistinct bool
		if err := rows.Scan(&schema, &table, &name, &column, &nullsNotDistinct); err != nil {
			return nil, err
		}
		if nullsNotDistinct {
			return nil, fmt.Errorf("unique constraint %s.%s.%s uses NULLS NOT DISTINCT, which M0.28 does not model", schema, table, name)
		}
		k := schema + "." + table + "." + name
		i, ok := byKey[k]
		if !ok {
			out = append(out, UniqueConstraintMeta{Schema: schema, Table: table, Name: name})
			i = len(out) - 1
			byKey[k] = i
		}
		out[i].Columns = append(out[i].Columns, column)
	}
	return out, rows.Err()
}

func (r SQLCatalogReader) ForeignKeys(ctx context.Context) ([]ForeignKeyMeta, error) {
	rows, err := r.DB.QueryContext(ctx, `
SELECT src_ns.nspname, src.relname, con.conname, src_att.attname,
       dst_ns.nspname, dst.relname, dst_att.attname,
       con.confdeltype::text, con.confupdtype::text
FROM pg_catalog.pg_constraint con
JOIN pg_catalog.pg_class src ON src.oid = con.conrelid
JOIN pg_catalog.pg_namespace src_ns ON src_ns.oid = src.relnamespace
JOIN pg_catalog.pg_class dst ON dst.oid = con.confrelid
JOIN pg_catalog.pg_namespace dst_ns ON dst_ns.oid = dst.relnamespace
JOIN generate_subscripts(con.conkey, 1) AS pos(i) ON true
JOIN pg_catalog.pg_attribute src_att
  ON src_att.attrelid = src.oid AND src_att.attnum = con.conkey[pos.i]
JOIN pg_catalog.pg_attribute dst_att
  ON dst_att.attrelid = dst.oid AND dst_att.attnum = con.confkey[pos.i]
WHERE con.contype = 'f' AND con.conparentid = 0
ORDER BY src_ns.nspname, src.relname, con.conname, pos.i`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ForeignKeyMeta
	byKey := map[string]int{}
	for rows.Next() {
		var schema, table, name, column, refSchema, refTable, refColumn, deleteAction, updateAction string
		if err := rows.Scan(&schema, &table, &name, &column, &refSchema, &refTable, &refColumn, &deleteAction, &updateAction); err != nil {
			return nil, err
		}
		k := schema + "." + table + "." + name
		i, ok := byKey[k]
		if !ok {
			out = append(out, ForeignKeyMeta{Schema: schema, Table: table, Name: name, ReferencedSchema: refSchema, ReferencedTable: refTable, OnDelete: actionFromPgActionCode(deleteAction), OnUpdate: actionFromPgActionCode(updateAction)})
			i = len(out) - 1
			byKey[k] = i
		}
		out[i].Columns = append(out[i].Columns, column)
		out[i].ReferencedColumns = append(out[i].ReferencedColumns, refColumn)
	}
	return out, rows.Err()
}

func (r SQLCatalogReader) Indexes(ctx context.Context) ([]IndexMeta, error) {
	rows, err := r.DB.QueryContext(ctx, `
SELECT ns.nspname,
       tbl.relname,
       idx.relname,
       ind.indisunique,
       ind.indnullsnotdistinct,
       am.amname,
       ind.indisvalid,
       ind.indisready,
       ind.indislive,
       COALESCE(pg_catalog.pg_get_expr(ind.indpred, ind.indrelid, true), ''),
       k.pos,
       k.pos <= ind.indnkeyatts AS is_key,
       k.attnum,
       COALESCE(att.attname, ''),
       CASE
         WHEN k.pos <= ind.indnkeyatts AND k.attnum = 0
           THEN pg_catalog.pg_get_indexdef(ind.indexrelid, k.pos::integer, true)
         ELSE ''
       END,
       CASE
         WHEN coll.oid = 0 OR (coll_ns.nspname = 'pg_catalog' AND coll.collname = 'default') THEN ''
         ELSE COALESCE(coll_ns.nspname || '.' || coll.collname, '')
       END,
       CASE
         WHEN COALESCE(opc.opcdefault, false) THEN ''
         ELSE COALESCE(opc_ns.nspname || '.' || opc.opcname, '')
       END,
       COALESCE(opt.value, 0)
FROM pg_catalog.pg_index ind
JOIN pg_catalog.pg_class tbl ON tbl.oid = ind.indrelid
JOIN pg_catalog.pg_namespace ns ON ns.oid = tbl.relnamespace
JOIN pg_catalog.pg_class idx ON idx.oid = ind.indexrelid
JOIN pg_catalog.pg_am am ON am.oid = idx.relam
CROSS JOIN LATERAL unnest(ind.indkey::smallint[]) WITH ORDINALITY AS k(attnum, pos)
LEFT JOIN pg_catalog.pg_attribute att
  ON att.attrelid = tbl.oid AND att.attnum = k.attnum AND k.attnum <> 0
LEFT JOIN LATERAL unnest(ind.indcollation::oid[]) WITH ORDINALITY AS coll_oid(oid, pos)
  ON coll_oid.pos = k.pos AND k.pos <= ind.indnkeyatts
LEFT JOIN pg_catalog.pg_collation coll ON coll.oid = coll_oid.oid
LEFT JOIN pg_catalog.pg_namespace coll_ns ON coll_ns.oid = coll.collnamespace
LEFT JOIN LATERAL unnest(ind.indclass::oid[]) WITH ORDINALITY AS opc_oid(oid, pos)
  ON opc_oid.pos = k.pos AND k.pos <= ind.indnkeyatts
LEFT JOIN pg_catalog.pg_opclass opc ON opc.oid = opc_oid.oid
LEFT JOIN pg_catalog.pg_namespace opc_ns ON opc_ns.oid = opc.opcnamespace
LEFT JOIN LATERAL unnest(ind.indoption::smallint[]) WITH ORDINALITY AS opt(value, pos)
  ON opt.pos = k.pos AND k.pos <= ind.indnkeyatts
WHERE ns.nspname NOT IN ('pg_catalog','information_schema')
  AND ns.nspname !~ '^pg_toast'
  AND NOT EXISTS (
      SELECT 1
      FROM pg_catalog.pg_constraint con
      WHERE con.conindid = ind.indexrelid
        AND con.contype IN ('p','u')
  )
ORDER BY ns.nspname, tbl.relname, idx.relname, k.pos`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []IndexMeta
	byKey := map[string]int{}
	for rows.Next() {
		var schema, table, name, method, predicate string
		var unique, nullsNotDistinct, valid, ready, live bool
		var position int
		var isKey bool
		var attnum int
		var column, expression, collation, operatorClass string
		var option int
		if err := rows.Scan(
			&schema,
			&table,
			&name,
			&unique,
			&nullsNotDistinct,
			&method,
			&valid,
			&ready,
			&live,
			&predicate,
			&position,
			&isKey,
			&attnum,
			&column,
			&expression,
			&collation,
			&operatorClass,
			&option,
		); err != nil {
			return nil, err
		}

		k := schema + "." + table + "." + name
		i, ok := byKey[k]
		if !ok {
			out = append(out, IndexMeta{
				Schema:           schema,
				Table:            table,
				Name:             name,
				Predicate:        strings.TrimSpace(predicate),
				Unique:           unique,
				NullsNotDistinct: nullsNotDistinct,
				Method:           method,
				Valid:            valid,
				Ready:            ready,
				Live:             live,
			})
			i = len(out) - 1
			byKey[k] = i
		}

		if isKey {
			keyMeta := IndexKeyMeta{
				Column:        column,
				Expression:    strings.TrimSpace(expression),
				Collation:     collation,
				OperatorClass: operatorClass,
			}
			if attnum == 0 {
				keyMeta.Column = ""
				if keyMeta.Expression == "" {
					return nil, fmt.Errorf("index %s.%s.%s key %d is an expression but PostgreSQL returned no expression", schema, table, name, position)
				}
			} else {
				keyMeta.Expression = ""
			}
			keyMeta.Order, keyMeta.NullsOrder = normalizeIndexOrder(method, option)
			out[i].Keys = append(out[i].Keys, keyMeta)
			continue
		}
		if attnum == 0 || column == "" {
			return nil, fmt.Errorf("index %s.%s.%s INCLUDE position %d does not resolve to a column", schema, table, name, position)
		}
		out[i].IncludedColumns = append(out[i].IncludedColumns, column)
	}
	return out, rows.Err()
}

func normalizeIndexOrder(method string, option int) (string, string) {
	if !strings.EqualFold(strings.TrimSpace(method), "btree") {
		return "default", "default"
	}
	const (
		indOptionDesc       = 0x0001
		indOptionNullsFirst = 0x0002
	)
	desc := option&indOptionDesc != 0
	nullsFirst := option&indOptionNullsFirst != 0

	order := "default"
	if desc {
		order = "desc"
	}
	nullsOrder := "default"
	// PostgreSQL defaults are ASC NULLS LAST and DESC NULLS FIRST. Keep those
	// effective defaults as "default" so simple Desired indexes still converge.
	if !desc && nullsFirst {
		nullsOrder = "first"
	} else if desc && !nullsFirst {
		nullsOrder = "last"
	}
	return order, nullsOrder
}

// actionFromPgActionCode maps pg_constraint.confdeltype or confupdtype to the
// physical vocabulary. PostgreSQL uses one set of five codes for both events; an
// unknown code is returned as-is so a reader sees it rather than mistaking it
// for no action.
func actionFromPgActionCode(code string) string {
	switch strings.TrimSpace(code) {
	case "a":
		return physical.OnDeleteNoAction
	case "r":
		return physical.OnDeleteRestrict
	case "c":
		return physical.OnDeleteCascade
	case "n":
		return physical.OnDeleteSetNull
	case "d":
		return physical.OnDeleteSetDefault
	default:
		return strings.TrimSpace(code)
	}
}
