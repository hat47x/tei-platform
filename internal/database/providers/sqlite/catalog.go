package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"sort"
	"strings"

	"tei/internal/database/physical"
)

// TableMeta describes one table or view in a SQLite database.
type TableMeta struct {
	Schema string
	Name   string
	Kind   string
}

// ColumnMeta describes one column in a SQLite table.
type ColumnMeta struct {
	Schema       string
	Table        string
	Name         string
	PhysicalType string
	Nullable     bool
	Default      string
	Ordinal      int
}

// PrimaryKeyMeta describes the primary key of a SQLite table.
type PrimaryKeyMeta struct {
	Schema  string
	Table   string
	Columns []string
}

// UniqueConstraintMeta describes a unique constraint in SQLite.
type UniqueConstraintMeta struct {
	Schema  string
	Table   string
	Name    string
	Columns []string
}

// ForeignKeyMeta describes a foreign key in SQLite.
type ForeignKeyMeta struct {
	Schema            string
	Table             string
	Name              string
	Columns           []string
	ReferencedSchema  string
	ReferencedTable   string
	ReferencedColumns []string
	// OnUpdate is the update action, in the same words as OnDelete. The mapping
	// cannot state one, so the comparison reports it instead of comparing it.
	OnUpdate string
	// OnDelete is the on-delete policy the table's foreign key clause states,
	// normalized into the declared vocabulary: cascade, restrict, empty for the
	// database default (NO ACTION), and the raw lowercase value for policies the
	// declared vocabulary does not carry (SET NULL, SET DEFAULT). Carrying the
	// raw value keeps the observation honest: a hand-made table with such a
	// policy is observed as it is, and a declared foreign key that must reach
	// the database surfaces as a policy difference rather than converging
	// silently.
	OnDelete string
}

// IndexKeyMeta describes one key column in a SQLite index.
type IndexKeyMeta struct {
	Column    string
	Collation string
	Order     string
	// Expression is true when the key is an expression rather than a named
	// column. PRAGMA index_xinfo reports cid=-2 for such a key and returns no
	// expression text, so the key cannot be described beyond this fact.
	Expression bool
	NullsOrder string
}

// IndexMeta describes one index in SQLite.
type IndexMeta struct {
	Schema          string
	Table           string
	Name            string
	Keys            []IndexKeyMeta
	IncludedColumns []string
	Unique          bool
	Method          string
	// PartialIndex is PRAGMA index_list's partial flag: the index covers only
	// the rows its WHERE clause keeps. The physical model has no way to describe
	// a partial SQLite index, so a reader must not treat one as an ordinary
	// index.
	PartialIndex bool
}

// CatalogReader isolates SQLite catalog access from TEI's provider model.
// Any database/sql.DB or sqlite3 driver connection can satisfy this interface.
type CatalogReader interface {
	Tables(context.Context) ([]TableMeta, error)
	Columns(context.Context) ([]ColumnMeta, error)
	PrimaryKeys(context.Context) ([]PrimaryKeyMeta, error)
	UniqueConstraints(context.Context) ([]UniqueConstraintMeta, error)
	ForeignKeys(context.Context) ([]ForeignKeyMeta, error)
	Indexes(context.Context) ([]IndexMeta, error)
}

// SQLCatalogReader implements CatalogReader using a database/sql.DB.
type SQLCatalogReader struct {
	DB *sql.DB
}

func (r SQLCatalogReader) Tables(ctx context.Context) ([]TableMeta, error) {
	rows, err := r.DB.QueryContext(ctx, `
		SELECT type, name
		FROM sqlite_master
		WHERE type IN ('table', 'view')
		ORDER BY type, name
	`)
	if err != nil {
		return nil, fmt.Errorf("sqlite tables: %w", err)
	}
	defer rows.Close()

	var out []TableMeta
	for rows.Next() {
		var kind, name string
		if err := rows.Scan(&kind, &name); err != nil {
			return nil, fmt.Errorf("sqlite tables scan: %w", err)
		}
		out = append(out, TableMeta{Schema: "main", Name: name, Kind: kind})
	}
	return out, rows.Err()
}

func (r SQLCatalogReader) Columns(ctx context.Context) ([]ColumnMeta, error) {
	tables, err := r.Tables(ctx)
	if err != nil {
		return nil, err
	}

	var out []ColumnMeta
	for _, t := range tables {
		if t.Kind != "table" {
			continue
		}
		columns, err := r.tableInfo(ctx, t)
		if err != nil {
			return nil, err
		}
		for _, c := range columns {
			out = append(out, ColumnMeta{
				Schema:       t.Schema,
				Table:        t.Name,
				Name:         c.name,
				PhysicalType: c.declaredType,
				Nullable:     c.effectivelyNullable,
				Default:      c.defaultValue,
				Ordinal:      c.ordinal,
			})
		}
	}
	return out, nil
}

// tableInfoColumn is one row of PRAGMA table_info together with the two facts
// SQLite reports that the physical model needs interpreted.
type tableInfoColumn struct {
	ordinal      int
	name         string
	declaredType string
	// notNull is PRAGMA's notnull flag: 1 only when the declaration said
	// NOT NULL. It is 0 for a primary key that did not say NOT NULL.
	notNull        bool
	primaryKeyRank int
	defaultValue   string
	hasDefault     bool
	// effectivelyNullable is what the database actually allows. SQLite accepts
	// a NULL in a column it reports as notnull=0, except for a WITHOUT ROWID
	// primary key and for the INTEGER PRIMARY KEY that aliases the rowid.
	effectivelyNullable bool
}

// tableInfo reads PRAGMA table_xinfo once per table and interprets the flags.
// table_info would leave out generated columns, and a plan would add them again.
//
// The interpretation is not a restatement of the pragma: SQLite reports
// notnull=0 for `x INTEGER PRIMARY KEY` even though the column can never hold
// NULL (a NULL insert is replaced by the next rowid), and reports notnull=0 for
// a WITHOUT ROWID primary key even though that one really is enforced. A
// reader that copied the flag would call both columns nullable and a Desired
// schema derived from that answer would never converge.
func (r SQLCatalogReader) tableInfo(ctx context.Context, t TableMeta) ([]tableInfoColumn, error) {
	rows, err := r.DB.QueryContext(ctx, fmt.Sprintf(`PRAGMA table_xinfo(%s)`, quotePragmaArgument(t.Name)))
	if err != nil {
		return nil, fmt.Errorf("sqlite columns %s: %w", t.Name, err)
	}
	defer rows.Close()

	var out []tableInfoColumn
	for rows.Next() {
		var cid int
		var name, typ string
		var notnull int
		var dflt sql.NullString
		var pk, hidden int
		if err := rows.Scan(&cid, &name, &typ, &notnull, &dflt, &pk, &hidden); err != nil {
			return nil, fmt.Errorf("sqlite columns scan %s: %w", t.Name, err)
		}
		if hidden == 1 { // a virtual table's own column; 2 and 3 are generated ones
			continue
		}
		out = append(out, tableInfoColumn{
			// PRAGMA's cid is 0-based, but physical.Column.Ordinal reserves 0
			// for "no ordering observed" and every other provider reports a
			// 1-based position (PostgreSQL's attnum). Reporting the raw cid left
			// the first column of every table with Ordinal 0, so normalization
			// fell back to sorting that column by name and a table whose first
			// column was not alphabetically first came back in the wrong order.
			ordinal:        cid + 1,
			name:           name,
			declaredType:   typ,
			notNull:        notnull != 0,
			primaryKeyRank: pk,
			defaultValue:   dflt.String,
			hasDefault:     dflt.Valid,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	withoutRowid, err := r.withoutRowid(ctx, t.Name)
	if err != nil {
		return nil, err
	}
	entries, err := r.indexList(ctx, t)
	if err != nil {
		return nil, err
	}
	// A rowid alias is not decided by the declared type alone. Measured on
	// 3.46.0, `INT PRIMARY KEY`, `INT PRIMARY KEY DESC` and a table-constraint
	// `INTEGER, PRIMARY KEY (x)` all store a real NULL, while
	// `INTEGER PRIMARY KEY`, `INTEGER PRIMARY KEY ASC` and
	// `INTEGER, PRIMARY KEY (x)` replace the NULL with the next rowid. The one
	// catalog fact that separates them is whether SQLite had to build an index
	// for the primary key: a rowid alias needs none, so no origin "pk" index
	// exists.
	primaryKeys := 0
	for i := range out {
		if out[i].primaryKeyRank > 0 {
			primaryKeys++
		}
	}
	indexesPrimaryKey := false
	for _, entry := range entries {
		if entry.origin == "pk" {
			indexesPrimaryKey = true
			break
		}
	}
	rowidAlias := primaryKeys == 1 && !withoutRowid && !indexesPrimaryKey
	for i := range out {
		switch {
		case out[i].notNull:
			out[i].effectivelyNullable = false
		case out[i].primaryKeyRank > 0 && rowidAlias:
			out[i].effectivelyNullable = false
		case out[i].primaryKeyRank > 0 && withoutRowid:
			out[i].effectivelyNullable = false
		default:
			out[i].effectivelyNullable = true
		}
	}
	return out, nil
}

// withoutRowid reports whether the table was declared WITHOUT ROWID. The
// sqlite_master text is the only place SQLite records it.
func (r SQLCatalogReader) withoutRowid(ctx context.Context, table string) (bool, error) {
	var ddl sql.NullString
	err := r.DB.QueryRowContext(ctx,
		`SELECT sql FROM sqlite_master WHERE type = 'table' AND name = ?`, table).Scan(&ddl)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("sqlite table options %s: %w", table, err)
	}
	return strings.Contains(strings.ToUpper(ddl.String), "WITHOUT ROWID"), nil
}

func (r SQLCatalogReader) PrimaryKeys(ctx context.Context) ([]PrimaryKeyMeta, error) {
	tables, err := r.Tables(ctx)
	if err != nil {
		return nil, err
	}

	var out []PrimaryKeyMeta
	for _, t := range tables {
		if t.Kind != "table" {
			continue
		}
		columns, err := r.tableInfo(ctx, t)
		if err != nil {
			return nil, err
		}
		// PRAGMA reports the primary key position in pk, so the declaration
		// order is recovered without assuming the columns are contiguous.
		var pk []tableInfoColumn
		for _, c := range columns {
			if c.primaryKeyRank > 0 {
				pk = append(pk, c)
			}
		}
		if len(pk) == 0 {
			continue
		}
		sort.SliceStable(pk, func(i, j int) bool { return pk[i].primaryKeyRank < pk[j].primaryKeyRank })
		names := make([]string, 0, len(pk))
		for _, c := range pk {
			names = append(names, c.name)
		}
		out = append(out, PrimaryKeyMeta{Schema: t.Schema, Table: t.Name, Columns: names})
	}
	return out, nil
}

// indexEntry is one row of PRAGMA index_list.
//
// origin distinguishes how the index came to exist: "c" for CREATE INDEX, "u"
// for a UNIQUE constraint in CREATE TABLE, "pk" for the primary key. Only the
// origin says whether the thing is a declared constraint or an index.
type indexEntry struct {
	name    string
	unique  bool
	origin  string
	partial bool
}

// indexList reads PRAGMA index_list for one table.
func (r SQLCatalogReader) indexList(ctx context.Context, t TableMeta) ([]indexEntry, error) {
	rows, err := r.DB.QueryContext(ctx, fmt.Sprintf(`PRAGMA index_list(%s)`, quotePragmaArgument(t.Name)))
	if err != nil {
		return nil, fmt.Errorf("sqlite index list %s: %w", t.Name, err)
	}
	defer rows.Close()

	var out []indexEntry
	for rows.Next() {
		var seq int
		var name, origin string
		var unique int
		var partial string
		if err := rows.Scan(&seq, &name, &unique, &origin, &partial); err != nil {
			return nil, fmt.Errorf("sqlite index list scan %s: %w", t.Name, err)
		}
		out = append(out, indexEntry{
			name:    name,
			unique:  unique != 0,
			origin:  origin,
			partial: partial == "1",
		})
	}
	return out, rows.Err()
}

func (r SQLCatalogReader) UniqueConstraints(ctx context.Context) ([]UniqueConstraintMeta, error) {
	tables, err := r.Tables(ctx)
	if err != nil {
		return nil, err
	}

	var out []UniqueConstraintMeta
	for _, t := range tables {
		if t.Kind != "table" {
			continue
		}
		entries, err := r.indexList(ctx, t)
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			// Only origin "u" is a UNIQUE constraint declared inside CREATE
			// TABLE. A CREATE UNIQUE INDEX (origin "c") is an index, not a
			// constraint: counting it here as well made the same object appear
			// as both a UniqueConstraint and an Index, so a Desired schema that
			// declared one unique index produced a diff that could never
			// converge.
			if entry.origin != "u" || !entry.unique {
				continue
			}
			keys, err := r.indexColumns(ctx, t.Schema, entry.name)
			if err != nil {
				return nil, err
			}
			columns := make([]string, 0, len(keys))
			for _, k := range keys {
				columns = append(columns, k.column)
			}
			out = append(out, UniqueConstraintMeta{
				Schema:  t.Schema,
				Table:   t.Name,
				Name:    entry.name,
				Columns: columns,
			})
		}
	}
	return out, nil
}

func (r SQLCatalogReader) ForeignKeys(ctx context.Context) ([]ForeignKeyMeta, error) {
	tables, err := r.Tables(ctx)
	if err != nil {
		return nil, err
	}

	type fkKey struct {
		schema string
		table  string
		id     int
	}
	type fkData struct {
		onUpdate string
		fromCols []string
		toCols   []string
		toTable  string
		onDelete string
		// REFERENCES parent, without columns: the parent's primary key is meant.
		implied bool
	}

	groups := make(map[fkKey]*fkData)

	for _, t := range tables {
		if t.Kind != "table" {
			continue
		}
		query := fmt.Sprintf(`PRAGMA foreign_key_list(%s)`, quotePragmaArgument(t.Name))
		rows, err := r.DB.QueryContext(ctx, query)
		if err != nil {
			return nil, fmt.Errorf("sqlite foreign keys %s: %w", t.Name, err)
		}
		for rows.Next() {
			var id, seq int
			var fromCol, toTable string
			var toCol, onUpdate, onDelete, match sql.NullString
			if err := rows.Scan(&id, &seq, &toTable, &fromCol, &toCol, &onUpdate, &onDelete, &match); err != nil {
				rows.Close()
				return nil, fmt.Errorf("sqlite foreign keys scan %s: %w", t.Name, err)
			}
			key := fkKey{schema: t.Schema, table: t.Name, id: id}
			data, ok := groups[key]
			if !ok {
				data = &fkData{}
				groups[key] = data
			}
			for len(data.fromCols) <= seq {
				data.fromCols = append(data.fromCols, "")
				data.toCols = append(data.toCols, "")
			}
			data.fromCols[seq] = fromCol
			data.toCols[seq] = toCol.String
			data.implied = !toCol.Valid
			data.toTable = toTable
			if seq == 0 {
				data.onDelete = normalizeOnDelete(onDelete.String)
				data.onUpdate = normalizeOnDelete(onUpdate.String)
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}

	// Build the final result
	var out []ForeignKeyMeta
	for key, data := range groups {
		if data.implied {
			if data.toCols, err = r.primaryKeyColumns(ctx, data.toTable); err != nil {
				return nil, err
			}
			if len(data.toCols) != len(data.fromCols) {
				return nil, fmt.Errorf("sqlite foreign key on %s (%s) references %s without naming columns, but the primary key of %s has %d column(s), not %d", key.table, strings.Join(data.fromCols, ", "), data.toTable, data.toTable, len(data.toCols), len(data.fromCols))
			}
		}
		out = append(out, ForeignKeyMeta{
			Schema:            key.schema,
			Table:             key.table,
			Name:              fmt.Sprintf("fk_%s_%d", key.table, key.id),
			Columns:           data.fromCols,
			ReferencedSchema:  "",
			ReferencedTable:   data.toTable,
			ReferencedColumns: data.toCols,
			OnDelete:          data.onDelete,
			OnUpdate:          data.onUpdate,
		})
	}
	return out, nil
}

// primaryKeyColumns returns the table's primary key in the key's own order, or
// nothing when the table or its primary key does not exist.
func (r SQLCatalogReader) primaryKeyColumns(ctx context.Context, table string) ([]string, error) {
	rows, err := r.DB.QueryContext(ctx, `SELECT name FROM pragma_table_info(?, 'main') WHERE pk > 0 ORDER BY pk`, table)
	if err != nil {
		return nil, fmt.Errorf("sqlite primary key %s: %w", table, err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return nil, fmt.Errorf("sqlite primary key scan %s: %w", table, err)
		}
		out = append(out, name)
	}
	return out, rows.Err()
}

func (r SQLCatalogReader) Indexes(ctx context.Context) ([]IndexMeta, error) {
	tables, err := r.Tables(ctx)
	if err != nil {
		return nil, err
	}

	var out []IndexMeta
	for _, t := range tables {
		if t.Kind != "table" {
			continue
		}
		entries, err := r.indexList(ctx, t)
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			// The primary key's index is the primary key itself, and an origin
			// "u" index is a declared UNIQUE constraint reported by
			// UniqueConstraints. Only origin "c" is an index a mapping declares.
			if entry.origin != "c" {
				continue
			}
			keys, err := r.indexColumns(ctx, t.Schema, entry.name)
			if err != nil {
				return nil, err
			}
			physicalKeys := make([]IndexKeyMeta, 0, len(keys))
			for _, k := range keys {
				physicalKeys = append(physicalKeys, IndexKeyMeta{
					Column:    k.column,
					Collation: k.collation,
					Order:     indexOrderOf(k.descending),
					// SQLite's NULL position follows the direction and cannot be
					// declared, so the catalog reports no explicit ordering.
					NullsOrder: "default",
					Expression: k.expression,
				})
			}
			out = append(out, IndexMeta{
				Schema:       t.Schema,
				Table:        t.Name,
				Name:         entry.name,
				Keys:         physicalKeys,
				Unique:       entry.unique,
				Method:       indexMethod,
				PartialIndex: entry.partial,
			})
		}
	}
	return out, nil
}

// indexMethod is the access method every SQLite index uses. It is a constant
// rather than a catalog lookup because SQLite has exactly one.
const indexMethod = "sqlite"

// indexOrderOf renders a key's direction the way the physical model spells it.
// An ascending key is the default, so it is not physical information.
func indexOrderOf(descending bool) string {
	if descending {
		return "desc"
	}
	return "default"
}

// observedIndexKey is one key column as SQLite reports it.
type observedIndexKey struct {
	column string
	// expression is true when the key is an expression rather than a named
	// column. PRAGMA index_xinfo reports cid=-2 for such a key and does not
	// return the expression text, so the key cannot be described.
	expression bool
	descending bool
	collation  string
}

// indexColumns reads PRAGMA index_xinfo for one index.
//
// index_xinfo is used instead of index_info because index_info omits a
// descending key's direction and the collation, so an index with DESC would
// have been read back as ASC and a Desired index would never converge.
func (r SQLCatalogReader) indexColumns(ctx context.Context, schema, indexName string) ([]observedIndexKey, error) {
	query := fmt.Sprintf(`PRAGMA %s.index_xinfo(%s)`, pragmaSchema(schema), quotePragmaArgument(indexName))
	rows, err := r.DB.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("sqlite index columns %s.%s: %w", schema, indexName, err)
	}
	defer rows.Close()

	type ranked struct {
		position int
		key      observedIndexKey
		isKey    bool
	}
	var collected []ranked
	for rows.Next() {
		var seqno, cid int
		var name sql.NullString
		var desc int
		var coll string
		var key int
		if err := rows.Scan(&seqno, &cid, &name, &desc, &coll, &key); err != nil {
			return nil, fmt.Errorf("sqlite index columns scan %s.%s: %w", schema, indexName, err)
		}
		entry := ranked{position: seqno, isKey: key != 0}
		entry.key.descending = desc != 0
		// BINARY is SQLite's default collation, so an explicit BINARY is not
		// physical information and is reported as no collation.
		if !strings.EqualFold(strings.TrimSpace(coll), "BINARY") {
			entry.key.collation = strings.TrimSpace(coll)
		}
		switch {
		case cid == -2:
			// A -2 cid marks an expression key, which the physical model
			// cannot represent as a column. The caller refuses it.
			entry.key.expression = true
		case cid >= 0 && name.Valid:
			entry.key.column = name.String
		}
		collected = append(collected, entry)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.SliceStable(collected, func(i, j int) bool { return collected[i].position < collected[j].position })

	out := make([]observedIndexKey, 0, len(collected))
	for _, entry := range collected {
		// Rows with key=0 are the appended rowid, not a declared key.
		if !entry.isKey {
			continue
		}
		out = append(out, entry.key)
	}
	return out, nil
}

// pragmaSchema renders the schema qualifier for a PRAGMA. SQLite has one
// attached schema in TEI's use (main), and an empty schema means main.
func pragmaSchema(schema string) string {
	if strings.TrimSpace(schema) == "" {
		return "main"
	}
	return quoteIdentifier(schema)
}

// quotePragmaArgument renders a table or index name as a PRAGMA argument.
//
// PRAGMA table_info(name) takes an identifier, so a name containing a space or a
// keyword made the statement a syntax error. A quoted string literal is accepted
// by every PRAGMA that takes a name; verified on 3.46.0 with a table named
// `my table` and an index named `ix one`.
func quotePragmaArgument(name string) string {
	return "'" + strings.ReplaceAll(name, "'", "''") + "'"
}

// quoteIdentifier renders a SQL identifier by doubling embedded quotes.
func quoteIdentifier(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

// normalizeOnDelete maps the on-delete value PRAGMA foreign_key_list reports
// into the declared vocabulary the physical model carries.
//
// CASCADE and RESTRICT map to the declared forms. NO ACTION is the database's
// default, which the declaration states as an empty policy, so it maps to
// empty. The remaining policies (SET NULL, SET DEFAULT) have no declared write
// path, so they are reported as the raw lowercase value: the observation stays
// as the database states it, and a declared foreign key whose policy must
// reach such a table surfaces as a policy difference instead of converging
// silently.
func normalizeOnDelete(raw string) string {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "", "NO ACTION":
		return physical.OnDeleteNoAction
	case "CASCADE":
		return physical.OnDeleteCascade
	case "RESTRICT":
		return physical.OnDeleteRestrict
	case "SET NULL":
		return physical.OnDeleteSetNull
	case "SET DEFAULT":
		return physical.OnDeleteSetDefault
	default:
		return strings.ToLower(strings.TrimSpace(raw))
	}
}
