package sqlite

import (
	"fmt"
	"strings"

	"tei/internal/database/physical"
	"tei/internal/database/schemadiff"
)

// RenderMigrationSQL renders one fully resolved Schema Diff as SQLite DDL.
//
// This renderer is not a translation of the PostgreSQL one. SQLite's ALTER
// TABLE accepts only ADD COLUMN, RENAME COLUMN, RENAME TO and DROP COLUMN
// (measured on 3.46.0). It has no way to add a constraint, drop a constraint,
// change a column's declared type, or add a primary key to an existing table.
// A diff that needs any of those cannot be applied incrementally at all: the
// only faithful form is a table rebuild (create the new table, copy the rows,
// drop the old one, rename), which changes rowids and is not something this
// layer may decide on its own behalf.
//
// So this renderer emits the incremental subset it can prove and refuses the
// rest by name. Refusing is the answer: a caller that needs the refused change
// must rebuild the table itself and say so, rather than receive statements that
// would silently not do it.
func RenderMigrationSQL(diff schemadiff.Diff) ([]string, error) {
	if len(diff.Unresolved) > 0 {
		return nil, fmt.Errorf("migration SQL rendering requires a fully resolved schema diff: %d unresolved comparison(s)", len(diff.Unresolved))
	}
	// A table created by this same diff is empty, so its columns and constraints
	// can be written in one CREATE TABLE. Everything else is an incremental
	// change and goes through the limited ALTER TABLE path below.
	created := createdTables(diff)
	plans, order, err := planCreatedTables(diff, created)
	if err != nil {
		return nil, err
	}

	var incremental []string
	var indexes []string
	for _, change := range diff.Changes {
		if _, ok := created[change.Table]; ok {
			continue
		}
		stmt, err := renderIncrementalChange(change)
		if err != nil {
			return nil, err
		}
		if change.Kind == schemadiff.AddIndex {
			// An index is created after its table exists but needs nothing else.
			indexes = append(indexes, stmt)
			continue
		}
		incremental = append(incremental, stmt)
	}

	var out []string
	// Tables first: an index may name a table this diff creates.
	for _, table := range order {
		stmt, err := plans[table].render()
		if err != nil {
			return nil, err
		}
		out = append(out, stmt)
	}
	out = append(out, incremental...)
	createdIndexes, err := renderCreateIndexStatements(plans, order)
	if err != nil {
		return nil, err
	}
	out = append(out, createdIndexes...)
	out = append(out, indexes...)
	return out, nil
}

// createdTables returns the set of table names this diff creates.
func createdTables(diff schemadiff.Diff) map[string]struct{} {
	out := map[string]struct{}{}
	for _, change := range diff.Changes {
		if change.Kind == schemadiff.CreateTable {
			out[change.Table] = struct{}{}
		}
	}
	return out
}

// planCreatedTables collects every change that belongs to a table this diff
// creates, keeping the diff's own order for the tables.
func planCreatedTables(diff schemadiff.Diff, created map[string]struct{}) (map[string]*createTablePlan, []string, error) {
	var order []string
	byTable := map[string]*createTablePlan{}
	for _, change := range diff.Changes {
		if _, ok := created[change.Table]; !ok {
			continue
		}
		plan, ok := byTable[change.Table]
		if !ok {
			plan = &createTablePlan{table: change.Table}
			byTable[change.Table] = plan
			order = append(order, change.Table)
		}
		switch change.Kind {
		case schemadiff.CreateTable:
			plan.primaryKey = append([]string(nil), change.PrimaryKey...)
		case schemadiff.AddColumn:
			if change.Column == nil {
				return nil, nil, fmt.Errorf("add-column %s has no column", change.Table)
			}
			plan.columns = append(plan.columns, *change.Column)
		case schemadiff.AddUniqueConstraint:
			if change.UniqueConstraint == nil || len(change.UniqueConstraint.Columns) == 0 {
				return nil, nil, fmt.Errorf("add-unique-constraint %s has no columns", change.Table)
			}
			plan.uniqueConstraints = append(plan.uniqueConstraints, *change.UniqueConstraint)
		case schemadiff.AddForeignKey:
			if change.ForeignKey == nil {
				return nil, nil, fmt.Errorf("add-foreign-key %s has no definition", change.Table)
			}
			plan.foreignKeys = append(plan.foreignKeys, *change.ForeignKey)
		case schemadiff.AddIndex:
			if change.Index == nil {
				return nil, nil, fmt.Errorf("add-index %s has no index", change.Table)
			}
			// An index on a table this diff creates is still a separate CREATE
			// INDEX statement: SQLite cannot declare an index inside CREATE
			// TABLE. It is collected here so the caller can order it after every
			// table exists.
			plan.indexes = append(plan.indexes, *change.Index)
		default:
			return nil, nil, fmt.Errorf("sqlite migration SQL rendering does not support schema change kind %q on newly created table %s", change.Kind, change.Table)
		}
	}
	return byTable, order, nil
}

type createTablePlan struct {
	table             string
	columns           []physical.Column
	primaryKey        []string
	uniqueConstraints []physical.UniqueConstraint
	foreignKeys       []physical.ForeignKey
	indexes           []physical.Index
}

// renderCreateIndexStatements renders the CREATE INDEX statements of the tables
// this diff creates. They are emitted after every CREATE TABLE so an index can
// name a table created later in the same diff.
func renderCreateIndexStatements(byTable map[string]*createTablePlan, order []string) ([]string, error) {
	var out []string
	for _, table := range order {
		for _, index := range byTable[table].indexes {
			statement, err := renderCreateIndex(table, &index)
			if err != nil {
				return nil, err
			}
			out = append(out, statement)
		}
	}
	return out, nil
}

func (p createTablePlan) render() (string, error) {
	if len(p.columns) == 0 {
		return "", fmt.Errorf("cannot render sqlite CREATE TABLE %s: it has no columns", p.table)
	}
	parts := make([]string, 0, len(p.columns)+len(p.uniqueConstraints)+len(p.foreignKeys)+1)
	for _, column := range p.columns {
		part, err := renderColumnDefinition(column)
		if err != nil {
			return "", fmt.Errorf("sqlite CREATE TABLE %s: %w", p.table, err)
		}
		parts = append(parts, part)
	}
	if len(p.primaryKey) > 0 {
		parts = append(parts, "PRIMARY KEY ("+joinIdentifiers(p.primaryKey)+")")
	}
	for _, constraint := range p.uniqueConstraints {
		// SQLite names a UNIQUE constraint with CONSTRAINT, and the resulting
		// index is always reported by PRAGMA as sqlite_autoindex_<table>_<n>.
		// A declared name therefore cannot be observed back, which is why the
		// renderer accepts it only when it was generated by the policy.
		if strings.TrimSpace(constraint.Name) == "" {
			return "", fmt.Errorf("sqlite CREATE TABLE %s: a unique constraint has no name; the realization policy must decide it", p.table)
		}
		parts = append(parts, "CONSTRAINT "+quoteIdentifier(constraint.Name)+" UNIQUE ("+joinIdentifiers(constraint.Columns)+")")
	}
	for _, fk := range p.foreignKeys {
		clause, err := renderForeignKeyClause(p.table, fk)
		if err != nil {
			return "", err
		}
		parts = append(parts, clause)
	}
	reference, err := tableReference(p.table)
	if err != nil {
		return "", err
	}
	return "CREATE TABLE " + reference + " (\n  " + strings.Join(parts, ",\n  ") + "\n);", nil
}

// renderColumnDefinition renders one column of a CREATE TABLE.
func renderColumnDefinition(column physical.Column) (string, error) {
	name := strings.TrimSpace(column.Name)
	if name == "" {
		return "", fmt.Errorf("a column has no name")
	}
	declared := strings.TrimSpace(column.PhysicalType)
	if declared == "" {
		return "", fmt.Errorf("column %s has no declared type", name)
	}
	var b strings.Builder
	b.WriteString(quoteIdentifier(name))
	b.WriteString(" ")
	b.WriteString(declared)
	// SQLite enforces NOT NULL for every column that declares it, including at
	// ordinal 0. There is no ordering special case as there is in the reader's
	// interpretation of the pragma.
	if !column.Nullable {
		b.WriteString(" NOT NULL")
	}
	if strings.TrimSpace(column.Default) != "" {
		b.WriteString(" DEFAULT ")
		b.WriteString(strings.TrimSpace(column.Default))
	}
	return b.String(), nil
}

func renderForeignKeyClause(table string, fk physical.ForeignKey) (string, error) {
	// The same desired physical model must mean the same thing to every
	// provider, so the two renderers read the delete action through the one
	// vocabulary: an unstated policy and an observed no-action both mean NO
	// ACTION, and both render no clause.
	var action string
	switch physical.EffectiveForeignKeyAction(fk.OnDelete) {
	case physical.OnDeleteNoAction:
	case physical.OnDeleteCascade:
		action = " ON DELETE CASCADE"
	case physical.OnDeleteRestrict:
		action = " ON DELETE RESTRICT"
	case physical.OnDeleteSetNull, physical.OnDeleteSetDefault:
		return "", fmt.Errorf("foreign key %s on %s states on-delete %q, which the foreign-key declaration language does not offer: declare cascade or restrict, or leave the column's nullability to say what a removed reference means",
			fk.Name, table, fk.OnDelete)
	default:
		return "", fmt.Errorf("foreign key %s on %s states on-delete %q, which an enforcing foreign key cannot carry: preserve requires keeping the referencing rows while the key enforces their existence; state cascade or restrict, or omit the policy",
			fk.Name, table, fk.OnDelete)
	}
	referenced := strings.TrimSpace(fk.ReferencedTable)
	if strings.TrimSpace(fk.ReferencedSchema) != "" {
		referenced = fk.ReferencedSchema + "." + referenced
	}
	return fmt.Sprintf("FOREIGN KEY (%s) REFERENCES %s (%s)%s",
		joinIdentifiers(fk.Columns), quoteQualifiedName(referenced), joinIdentifiers(fk.ReferencedColumns), action), nil
}

// splitSchema splits a possibly schema-qualified table name.
//
// The Desired snapshot keeps the mapping's table name verbatim, and the
// reference Workspace spells it `public.order_lines`; SQLite's own catalog
// always reports `main.<name>`. Comparing the two without agreeing on the
// schema reports every table as both dropped and created. The renderer keeps
// whatever schema the caller declared, and the introspection and comparison
// sides are responsible for reporting the same one.
func splitSchema(qualified string) (schema, table string) {
	if dot := strings.LastIndex(qualified, "."); dot >= 0 {
		return strings.TrimSpace(qualified[:dot]), strings.TrimSpace(qualified[dot+1:])
	}
	return "", strings.TrimSpace(qualified)
}

// tableReference renders a table for CREATE TABLE / ALTER TABLE / DROP TABLE,
// where SQLite accepts a schema qualifier.
//
// SQLite's only always-present schema is main; any other name must have been
// attached on the connection that runs the statement. Measured on 3.46.0,
// `CREATE TABLE "public"."t"` fails with `unknown database "public"`. The
// renderer cannot see which schemas a later connection will attach, so a
// non-main schema is refused by name rather than emitted as SQL that cannot run.
// (The reference Workspace declares `public.order_lines` for PostgreSQL; that
// name does not transfer to SQLite, and saying so is more useful than a
// statement that fails at apply time.)
func tableReference(qualified string) (string, error) {
	schema, table := splitSchema(qualified)
	if schema == "" {
		return quoteIdentifier(table), nil
	}
	if !strings.EqualFold(schema, "main") {
		return "", fmt.Errorf("sqlite cannot render table %s: SQLite has no schema named %q (its only always-present schema is main), so the name declared for another provider does not transfer", qualified, schema)
	}
	return quoteIdentifier(schema) + "." + quoteIdentifier(table), nil
}

// indexTarget renders the table part of a CREATE INDEX statement.
//
// Measured on 3.46.0, `CREATE INDEX i ON "main"."t"(c)` and
// `CREATE INDEX i ON other.t(c)` are both syntax errors: the table in CREATE
// INDEX takes an unqualified name. The index name may carry the schema instead
// (`CREATE INDEX other.ix ON t(c)` works), so the qualifier moves there.
func indexTarget(qualified string) string {
	_, table := splitSchema(qualified)
	return quoteIdentifier(table)
}

// indexNameReference renders an index name, keeping any schema qualifier. Index
// names are per-schema in SQLite, so the qualifier is meaningful. A non-main
// schema is refused for the same reason as in tableReference.
func indexNameReference(qualifiedTable, indexName string) (string, error) {
	schema, _ := splitSchema(qualifiedTable)
	if schema == "" {
		return quoteIdentifier(indexName), nil
	}
	if !strings.EqualFold(schema, "main") {
		return "", fmt.Errorf("sqlite cannot render index %s on table %s: SQLite has no schema named %q (its only always-present schema is main)", indexName, qualifiedTable, schema)
	}
	return quoteIdentifier(schema) + "." + quoteIdentifier(indexName), nil
}

// renderIncrementalChange renders a change to a table that already exists.
//
// Only the four ALTER TABLE forms SQLite implements reach a statement. Every
// other kind is refused with the reason, because SQLite cannot perform it
// incrementally at all.
func renderIncrementalChange(change schemadiff.Change) (string, error) {
	switch change.Kind {
	case schemadiff.AddColumn:
		if change.Column == nil {
			return "", fmt.Errorf("add-column %s has no column", change.Table)
		}
		definition, err := renderColumnDefinition(*change.Column)
		if err != nil {
			return "", fmt.Errorf("add-column %s: %w", change.Table, err)
		}
		// SQLite refuses ADD COLUMN of a NOT NULL column without a default on a
		// table that already has rows ("Cannot add a NOT NULL column with
		// default value NULL"). The renderer cannot see the rows, so it refuses
		// the shape rather than emit a statement that may fail at apply time.
		if !change.Column.Nullable && strings.TrimSpace(change.Column.Default) == "" {
			return "", fmt.Errorf("sqlite cannot add NOT NULL column %s to existing table %s without a default: SQLite refuses the statement when the table has rows, and the renderer cannot observe the rows", change.Column.Name, change.Table)
		}
		reference, err := tableReference(change.Table)
		if err != nil {
			return "", err
		}
		return "ALTER TABLE " + reference + " ADD COLUMN " + definition + ";", nil
	case schemadiff.DropColumn:
		if change.BeforeColumn == nil {
			return "", fmt.Errorf("drop-column %s has no before column", change.Table)
		}
		reference, err := tableReference(change.Table)
		if err != nil {
			return "", err
		}
		return "ALTER TABLE " + reference + " DROP COLUMN " + quoteIdentifier(change.BeforeColumn.Name) + ";", nil
	case schemadiff.DropTable:
		reference, err := tableReference(change.Table)
		if err != nil {
			return "", err
		}
		return "DROP TABLE " + reference + ";", nil
	case schemadiff.AddIndex:
		if change.Index == nil {
			return "", fmt.Errorf("add-index %s has no index", change.Table)
		}
		return renderCreateIndex(change.Table, change.Index)
	case schemadiff.DropIndex:
		if change.Index == nil {
			return "", fmt.Errorf("drop-index %s has no index", change.Table)
		}
		// Index names are per-schema in SQLite, so the qualifier is kept; an
		// unqualified name resolves in the same schema as the table.
		if strings.TrimSpace(change.Index.Name) == "" {
			return "", fmt.Errorf("drop-index %s has no index name", change.Table)
		}
		name, err := indexNameReference(change.Table, change.Index.Name)
		if err != nil {
			return "", err
		}
		return "DROP INDEX " + name + ";", nil
	case schemadiff.AlterColumn:
		return "", fmt.Errorf("sqlite cannot change the declared type or nullability of an existing column on %s: ALTER TABLE ... ALTER COLUMN is not implemented; rebuild the table", change.Table)
	case schemadiff.ChangePrimaryKey:
		return "", fmt.Errorf("sqlite cannot add or replace a primary key on existing table %s: ALTER TABLE ... ADD PRIMARY KEY is not implemented; rebuild the table", change.Table)
	case schemadiff.AddUniqueConstraint:
		return "", fmt.Errorf("sqlite cannot add a unique constraint to existing table %s: ALTER TABLE ... ADD CONSTRAINT is not implemented, and ADD COLUMN cannot carry UNIQUE; rebuild the table", change.Table)
	case schemadiff.DropUniqueConstraint:
		return "", fmt.Errorf("sqlite cannot drop a unique constraint on existing table %s: ALTER TABLE ... DROP CONSTRAINT is not implemented; rebuild the table", change.Table)
	case schemadiff.AddForeignKey:
		return "", fmt.Errorf("sqlite cannot add a foreign key to existing table %s: ALTER TABLE ... ADD CONSTRAINT is not implemented; rebuild the table", change.Table)
	case schemadiff.DropForeignKey:
		return "", fmt.Errorf("sqlite cannot drop a foreign key on existing table %s: ALTER TABLE ... DROP CONSTRAINT is not implemented; rebuild the table", change.Table)
	case schemadiff.RenameConstraint:
		return "", fmt.Errorf("sqlite cannot rename a constraint on table %s: ALTER TABLE ... RENAME CONSTRAINT is not implemented; rebuild the table", change.Table)
	case schemadiff.IndexStateDrift:
		return "", fmt.Errorf("index-state-drift on %s requires an operational recovery decision; migration SQL is not generated automatically", change.Table)
	default:
		return "", fmt.Errorf("sqlite migration SQL rendering does not support schema change kind %q on %s", change.Kind, change.Table)
	}
}

// renderCreateIndex renders CREATE [UNIQUE] INDEX.
func renderCreateIndex(table string, index *physical.Index) (string, error) {
	name := strings.TrimSpace(index.Name)
	if name == "" {
		return "", fmt.Errorf("index name is empty")
	}
	if len(index.Keys) == 0 {
		return "", fmt.Errorf("index %s has no keys", name)
	}
	if len(index.IncludedColumns) > 0 {
		return "", fmt.Errorf("sqlite cannot render INCLUDE columns for index %s: SQLite has no covering-index INCLUDE clause", name)
	}
	if index.Predicate != nil {
		return "", fmt.Errorf("sqlite cannot render a WHERE predicate for index %s: a partial index is not representable in the physical model", name)
	}
	if index.Method != "" && !strings.EqualFold(index.Method, "sqlite") {
		return "", fmt.Errorf("index %s declares access method %q; SQLite has only its own B-tree", name, index.Method)
	}
	keys := make([]string, 0, len(index.Keys))
	for position, key := range index.Keys {
		rendered, err := renderIndexKey(key)
		if err != nil {
			return "", fmt.Errorf("index %s key %d: %w", name, position+1, err)
		}
		keys = append(keys, rendered)
	}
	var b strings.Builder
	b.WriteString("CREATE ")
	if index.Unique {
		b.WriteString("UNIQUE ")
	}
	b.WriteString("INDEX ")
	nameRef, err := indexNameReference(table, name)
	if err != nil {
		return "", err
	}
	b.WriteString(nameRef)
	b.WriteString(" ON ")
	b.WriteString(indexTarget(table))
	b.WriteString(" (")
	b.WriteString(strings.Join(keys, ", "))
	b.WriteString(");")
	return b.String(), nil
}

func renderIndexKey(key physical.IndexKey) (string, error) {
	column := strings.TrimSpace(key.Column)
	if column == "" {
		return "", fmt.Errorf("an expression key cannot be rendered: SQLite index expressions have no provider-authored form in the physical model")
	}
	var b strings.Builder
	b.WriteString(quoteIdentifier(column))
	if collation := strings.TrimSpace(key.Collation); collation != "" {
		b.WriteString(" COLLATE ")
		b.WriteString(quoteIdentifier(collation))
	}
	switch key.Order {
	case "", physical.IndexOrderDefault:
	case physical.IndexOrderDesc:
		b.WriteString(" DESC")
	case physical.IndexOrderAsc:
		// Ascending is SQLite's default and is folded away by the realization
		// policy; an explicit ASC that reached here would be the same key.
	default:
		return "", fmt.Errorf("unknown index order %q", key.Order)
	}
	// SQLite cannot declare a NULL ordering in an index at all: measured on
	// 3.46.0, `CREATE INDEX ... (x NULLS LAST)` fails with "unsupported use of
	// NULLS LAST". The NULL position follows the direction, so only the two
	// combinations that follow it are the default and were folded by the
	// policy. Anything still explicit here would change the index's ordering.
	switch key.NullsOrder {
	case "", physical.IndexNullsOrderDefault:
	case physical.IndexNullsOrderFirst:
		if key.Order != physical.IndexOrderDesc {
			return "", fmt.Errorf("sqlite cannot render NULLS FIRST on an ascending index key: SQLite sorts NULLs first for ascending keys and no syntax declares otherwise")
		}
		return "", fmt.Errorf("sqlite cannot render an explicit NULL ordering in an index: SQLite rejects NULLS FIRST/LAST in CREATE INDEX")
	case physical.IndexNullsOrderLast:
		if key.Order != physical.IndexOrderDefault && key.Order != physical.IndexOrderAsc {
			return "", fmt.Errorf("sqlite cannot render NULLS LAST on a descending index key: SQLite sorts NULLs last for descending keys and no syntax declares otherwise")
		}
		return "", fmt.Errorf("sqlite cannot render an explicit NULL ordering in an index: SQLite rejects NULLS FIRST/LAST in CREATE INDEX")
	default:
		return "", fmt.Errorf("unknown index NULL ordering %q", key.NullsOrder)
	}
	return b.String(), nil
}

func quoteQualifiedName(value string) string {
	parts := strings.Split(value, ".")
	for i := range parts {
		parts[i] = quoteIdentifier(parts[i])
	}
	return strings.Join(parts, ".")
}

func joinIdentifiers(values []string) string {
	out := make([]string, len(values))
	for i, value := range values {
		out[i] = quoteIdentifier(value)
	}
	return strings.Join(out, ", ")
}
