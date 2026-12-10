package mysql

import (
	"context"
	"database/sql"
)

// TableMeta describes one table in a MySQL database.
type TableMeta struct {
	Schema string
	Name   string
	Kind   string
}

// ColumnMeta describes one column in a MySQL database.
type ColumnMeta struct {
	Schema string
	Table  string
	Name   string
	// PhysicalType is the declared form information_schema.COLUMNS reports in
	// COLUMN_TYPE: bigint, varchar(5), datetime(6), decimal(6,2). The declared
	// form is what a Desired column must state for the two to compare equal —
	// a Desired BIGINT and an observed bigint compare equal because the schema
	// diff normalizes the spelling case.
	PhysicalType string
	Nullable     bool
	Default      string
	Ordinal      int
}

// PrimaryKeyMeta describes a primary key in a MySQL database.
type PrimaryKeyMeta struct {
	Schema  string
	Table   string
	Columns []string
}

// UniqueConstraintMeta describes a unique constraint in a MySQL database.
type UniqueConstraintMeta struct {
	Schema  string
	Table   string
	Name    string
	Columns []string
}

// ForeignKeyMeta describes a foreign key in a MySQL database.
type ForeignKeyMeta struct {
	Schema            string
	Table             string
	Name              string
	Columns           []string
	ReferencedSchema  string
	ReferencedTable   string
	ReferencedColumns []string
	// OnDelete is the on-delete policy the foreign key states, normalized into
	// the canonical vocabulary the physical model carries: no-action, cascade,
	// restrict, set-null, set-default. REFERENTIAL_CONSTRAINTS.DELETE_RULE
	// reports the same words in uppercase, and the database default NO ACTION
	// is carried as no-action rather than dropped: the stated default and an
	// unstated policy are the same enforcement, and the diff compares them
	// through the effective action.
	OnDelete string
}

// IndexKeyMeta describes one key column in a MySQL index.
type IndexKeyMeta struct {
	Column string
	// SubPart is the indexed prefix length in characters when the index
	// indexes only the leading part of the column, and empty when the whole
	// column is indexed.
	SubPart sql.NullInt64
	Order   string
}

// IndexMeta describes one index in a MySQL database.
type IndexMeta struct {
	Schema string
	Table  string
	Name   string
	Unique bool
	Method string
	Keys   []IndexKeyMeta
}

// CatalogReader reads the catalog of one connected MySQL database.
type CatalogReader interface {
	Tables(context.Context) ([]TableMeta, error)
	Columns(context.Context) ([]ColumnMeta, error)
	PrimaryKeys(context.Context) ([]PrimaryKeyMeta, error)
	UniqueConstraints(context.Context) ([]UniqueConstraintMeta, error)
	ForeignKeys(context.Context) ([]ForeignKeyMeta, error)
	Indexes(context.Context) ([]IndexMeta, error)
}

// SQLCatalogReader is the standard-library adapter for a MySQL connection.
type SQLCatalogReader struct {
	DB *sql.DB
}

func (r SQLCatalogReader) Tables(ctx context.Context) ([]TableMeta, error) {
	rows, err := r.DB.QueryContext(ctx, `
SELECT TABLE_SCHEMA, TABLE_NAME
FROM information_schema.TABLES
WHERE TABLE_SCHEMA = DATABASE() AND TABLE_TYPE = 'BASE TABLE'
ORDER BY TABLE_SCHEMA, TABLE_NAME`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TableMeta
	for rows.Next() {
		var v TableMeta
		if err := rows.Scan(&v.Schema, &v.Name); err != nil {
			return nil, err
		}
		v.Kind = "table"
		out = append(out, v)
	}
	return out, rows.Err()
}

func (r SQLCatalogReader) Columns(ctx context.Context) ([]ColumnMeta, error) {
	rows, err := r.DB.QueryContext(ctx, `
SELECT TABLE_SCHEMA, TABLE_NAME, COLUMN_NAME, COLUMN_TYPE, IS_NULLABLE,
       COALESCE(COLUMN_DEFAULT, ''), ORDINAL_POSITION
FROM information_schema.COLUMNS
WHERE TABLE_SCHEMA = DATABASE()
ORDER BY TABLE_SCHEMA, TABLE_NAME, ORDINAL_POSITION`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ColumnMeta
	for rows.Next() {
		var v ColumnMeta
		var nullable string
		if err := rows.Scan(&v.Schema, &v.Table, &v.Name, &v.PhysicalType, &nullable, &v.Default, &v.Ordinal); err != nil {
			return nil, err
		}
		v.Nullable = nullable == "YES"
		out = append(out, v)
	}
	return out, rows.Err()
}

func (r SQLCatalogReader) PrimaryKeys(ctx context.Context) ([]PrimaryKeyMeta, error) {
	rows, err := r.DB.QueryContext(ctx, `
SELECT TABLE_SCHEMA, TABLE_NAME, COLUMN_NAME, ORDINAL_POSITION
FROM information_schema.KEY_COLUMN_USAGE
WHERE TABLE_SCHEMA = DATABASE() AND CONSTRAINT_NAME = 'PRIMARY'
ORDER BY TABLE_SCHEMA, TABLE_NAME, ORDINAL_POSITION`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []PrimaryKeyMeta
	byKey := map[string]int{}
	for rows.Next() {
		var schema, table, column string
		var pos int
		if err := rows.Scan(&schema, &table, &column, &pos); err != nil {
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
SELECT kcu.TABLE_SCHEMA, kcu.TABLE_NAME, kcu.CONSTRAINT_NAME, kcu.COLUMN_NAME, kcu.ORDINAL_POSITION
FROM information_schema.TABLE_CONSTRAINTS tc
JOIN information_schema.KEY_COLUMN_USAGE kcu
  ON kcu.CONSTRAINT_SCHEMA = tc.CONSTRAINT_SCHEMA
 AND kcu.TABLE_SCHEMA = tc.TABLE_SCHEMA
 AND kcu.TABLE_NAME = tc.TABLE_NAME
 AND kcu.CONSTRAINT_NAME = tc.CONSTRAINT_NAME
WHERE tc.TABLE_SCHEMA = DATABASE() AND tc.CONSTRAINT_TYPE = 'UNIQUE'
ORDER BY kcu.TABLE_SCHEMA, kcu.TABLE_NAME, kcu.CONSTRAINT_NAME, kcu.ORDINAL_POSITION`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []UniqueConstraintMeta
	byKey := map[string]int{}
	for rows.Next() {
		var schema, table, name, column string
		var pos int
		if err := rows.Scan(&schema, &table, &name, &column, &pos); err != nil {
			return nil, err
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
SELECT rc.CONSTRAINT_SCHEMA, rc.TABLE_NAME, rc.CONSTRAINT_NAME,
       kcu.COLUMN_NAME, rc.UNIQUE_CONSTRAINT_SCHEMA, rc.REFERENCED_TABLE_NAME,
       kcu.REFERENCED_COLUMN_NAME, rc.DELETE_RULE, kcu.ORDINAL_POSITION
FROM information_schema.REFERENTIAL_CONSTRAINTS rc
JOIN information_schema.KEY_COLUMN_USAGE kcu
  ON kcu.CONSTRAINT_SCHEMA = rc.CONSTRAINT_SCHEMA
 AND kcu.CONSTRAINT_NAME = rc.CONSTRAINT_NAME
WHERE rc.CONSTRAINT_SCHEMA = DATABASE()
ORDER BY rc.TABLE_NAME, rc.CONSTRAINT_NAME, kcu.ORDINAL_POSITION`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ForeignKeyMeta
	byKey := map[string]int{}
	for rows.Next() {
		var schema, table, name, column, refSchema, refTable, refColumn, deleteRule string
		var pos int
		if err := rows.Scan(&schema, &table, &name, &column, &refSchema, &refTable, &refColumn, &deleteRule, &pos); err != nil {
			return nil, err
		}
		k := schema + "." + table + "." + name
		i, ok := byKey[k]
		if !ok {
			out = append(out, ForeignKeyMeta{Schema: schema, Table: table, Name: name, ReferencedSchema: refSchema, ReferencedTable: refTable, OnDelete: normalizeOnDeleteRule(deleteRule)})
			i = len(out) - 1
			byKey[k] = i
		}
		out[i].Columns = append(out[i].Columns, column)
		out[i].ReferencedColumns = append(out[i].ReferencedColumns, refColumn)
	}
	return out, rows.Err()
}

// normalizeOnDeleteRule maps the DELETE_RULE word REFERENTIAL_CONSTRAINTS
// reports into the canonical vocabulary the physical model carries. NO ACTION
// is carried as no-action rather than dropped: the stated default and an
// unstated policy are the same enforcement, and the diff compares them through
// the effective action. An unrecognized word is returned unchanged.
func normalizeOnDeleteRule(rule string) string {
	switch rule {
	case "CASCADE":
		return "cascade"
	case "RESTRICT":
		return "restrict"
	case "NO ACTION":
		return "no-action"
	case "SET NULL":
		return "set-null"
	case "SET DEFAULT":
		return "set-default"
	default:
		return rule
	}
}

func (r SQLCatalogReader) Indexes(ctx context.Context) ([]IndexMeta, error) {
	rows, err := r.DB.QueryContext(ctx, `
SELECT TABLE_SCHEMA, TABLE_NAME, INDEX_NAME, NON_UNIQUE, SEQ_IN_INDEX,
       COLUMN_NAME, SUB_PART, COLLATION, INDEX_TYPE
FROM information_schema.STATISTICS
WHERE TABLE_SCHEMA = DATABASE() AND INDEX_NAME <> 'PRIMARY'
ORDER BY TABLE_NAME, INDEX_NAME, SEQ_IN_INDEX`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []IndexMeta
	byKey := map[string]int{}
	for rows.Next() {
		var schema, table, name, column, collation, indexType string
		var nonUnique int
		var pos int
		var subPart sql.NullInt64
		if err := rows.Scan(&schema, &table, &name, &nonUnique, &pos, &column, &subPart, &collation, &indexType); err != nil {
			return nil, err
		}
		k := schema + "." + table + "." + name
		i, ok := byKey[k]
		if !ok {
			out = append(out, IndexMeta{Schema: schema, Table: table, Name: name, Unique: nonUnique == 0, Method: indexType})
			i = len(out) - 1
			byKey[k] = i
		}
		order := ""
		switch collation {
		case "A":
			order = "asc"
		case "D":
			order = "desc"
		}
		out[i].Keys = append(out[i].Keys, IndexKeyMeta{Column: column, SubPart: subPart, Order: order})
	}
	return out, rows.Err()
}
