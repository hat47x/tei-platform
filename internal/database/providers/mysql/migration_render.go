package mysql

import (
	"fmt"
	"strings"

	"tei/internal/database/physical"
)

type createTablePlan struct {
	table             string
	columns           []physical.Column
	primaryKey        []string
	uniqueConstraints []physical.UniqueConstraint
	foreignKeys       []physical.ForeignKey
	indexes           []physical.Index
}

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
		return "", fmt.Errorf("cannot render mysql CREATE TABLE %s: it has no columns", p.table)
	}
	parts := make([]string, 0, len(p.columns)+len(p.uniqueConstraints)+len(p.foreignKeys)+1)
	for _, column := range p.columns {
		part, err := renderColumnDefinition(column)
		if err != nil {
			return "", fmt.Errorf("mysql CREATE TABLE %s: %w", p.table, err)
		}
		parts = append(parts, part)
	}
	if len(p.primaryKey) > 0 {
		parts = append(parts, "PRIMARY KEY ("+joinIdentifiers(p.primaryKey)+")")
	}
	for _, uc := range p.uniqueConstraints {
		// MySQL stores a unique constraint as its backing index: the inline
		// UNIQUE KEY is what information_schema.STATISTICS reports back, so
		// the desired name and the observed name are the same name.
		parts = append(parts, "UNIQUE KEY "+quoteIdentifier(strings.TrimSpace(uc.Name))+" ("+joinIdentifiers(uc.Columns)+")")
	}
	// A foreign key is not part of the CREATE TABLE: MySQL fails a CREATE
	// TABLE whose FOREIGN KEY names a table that does not exist yet (measured
	// on 8.4.11: error 1824), and the desired schema creates referencing and
	// referenced tables in one diff. The keys are added after every table
	// exists, by RenderMigrationSQL.
	reference, err := tableReference(p.table)
	if err != nil {
		return "", err
	}
	return "CREATE TABLE " + reference + " (\n  " + strings.Join(parts, ",\n  ") + "\n);", nil
}

func renderColumnDefinition(column physical.Column) (string, error) {
	name := strings.TrimSpace(column.Name)
	if name == "" {
		return "", fmt.Errorf("a column has no name")
	}
	physicalType := strings.TrimSpace(column.PhysicalType)
	if physicalType == "" {
		return "", fmt.Errorf("column %s has no physical type", name)
	}
	parts := []string{quoteIdentifier(name), physicalType}
	if !column.Nullable {
		parts = append(parts, "NOT NULL")
	}
	if strings.TrimSpace(column.Default) != "" {
		parts = append(parts, "DEFAULT "+strings.TrimSpace(column.Default))
	}
	return strings.Join(parts, " "), nil
}

// renderForeignKeyClause renders one foreign key inside the CREATE TABLE.
//
// The on-delete policy renders through the effective action: an unstated
// policy and the database's NO ACTION are the same enforcement, and both
// render no clause. SET NULL and SET DEFAULT are refused — the foreign-key
// declaration language does not offer them, so a declared policy outside
// cascade/restrict cannot be carried honestly.
func renderForeignKeyClause(table string, fk physical.ForeignKey) (string, error) {
	switch physical.EffectiveForeignKeyAction(fk.OnDelete) {
	case physical.OnDeleteNoAction:
	case physical.OnDeleteCascade:
	case physical.OnDeleteRestrict:
	case physical.OnDeleteSetNull, physical.OnDeleteSetDefault:
		return "", fmt.Errorf("foreign key %s on %s states on-delete %q, which the foreign-key declaration language does not offer: declare cascade or restrict, or leave the column's nullability to say what a removed reference means",
			fk.Name, table, fk.OnDelete)
	default:
		return "", fmt.Errorf("foreign key %s on %s states on-delete %q, which is not one of cascade, restrict, no-action, set-null, set-default",
			fk.Name, table, fk.OnDelete)
	}
	action := ""
	switch physical.EffectiveForeignKeyAction(fk.OnDelete) {
	case physical.OnDeleteCascade:
		action = " ON DELETE CASCADE"
	case physical.OnDeleteRestrict:
		action = " ON DELETE RESTRICT"
	}
	referenced := strings.TrimSpace(fk.ReferencedTable)
	if referenced == "" {
		return "", fmt.Errorf("foreign key %s on %s names no referenced table", fk.Name, table)
	}
	if strings.TrimSpace(fk.Name) == "" {
		return "", fmt.Errorf("foreign key on %s has no name: MySQL names an unnamed key itself, and the observation would report a name the declaration never decided", table)
	}
	tableRef, err := tableReference(table)
	if err != nil {
		return "", err
	}
	// MySQL resolves an unqualified reference inside the foreign key's own
	// database, which is where a TEI database's tables live; a qualified
	// reference renders with its schema.
	ref, err := tableReference(fk.ReferencedSchema + "." + referenced)
	if err != nil {
		return "", err
	}
	return "ALTER TABLE " + tableRef + " ADD CONSTRAINT " + quoteIdentifier(strings.TrimSpace(fk.Name)) +
		" FOREIGN KEY (" + joinIdentifiers(fk.Columns) + ") REFERENCES " + ref + " (" + joinIdentifiers(fk.ReferencedColumns) + ")" + action + ";", nil
}

func renderCreateIndex(table string, index *physical.Index) (string, error) {
	name := strings.TrimSpace(index.Name)
	if name == "" {
		return "", fmt.Errorf("index name is empty")
	}
	if len(index.Keys) == 0 {
		return "", fmt.Errorf("index %s has no keys", name)
	}
	if len(index.IncludedColumns) > 0 {
		return "", fmt.Errorf("mysql cannot render INCLUDE columns for index %s: MySQL has no covering-index INCLUDE clause", name)
	}
	if index.Predicate != nil {
		return "", fmt.Errorf("mysql cannot render a WHERE predicate for index %s: a partial index is not representable in the physical model", name)
	}
	if index.Method != "" && !strings.EqualFold(index.Method, "BTREE") {
		return "", fmt.Errorf("index %s declares access method %q; MySQL's ordinary index is BTREE (FULLTEXT and SPATIAL are separate kinds the physical model does not carry)", name, index.Method)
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
	b.WriteString(quoteIdentifier(name))
	b.WriteString(" ON ")
	tableRef, err := tableReference(table)
	if err != nil {
		return "", err
	}
	b.WriteString(tableRef)
	b.WriteString(" (")
	b.WriteString(strings.Join(keys, ", "))
	b.WriteString(");")
	return b.String(), nil
}

func renderIndexKey(key physical.IndexKey) (string, error) {
	if key.Expression != nil {
		return "", fmt.Errorf("an expression key is not representable in MySQL rendering: the index key is an expression, and a Desired expression key cannot be carried")
	}
	name := strings.TrimSpace(key.Column)
	if name == "" {
		return "", fmt.Errorf("an index key has no column")
	}
	rendered := quoteIdentifier(name)
	switch key.Order {
	case physical.IndexOrderAsc:
		rendered += " ASC"
	case physical.IndexOrderDesc:
		rendered += " DESC"
	}
	if key.NullsOrder != "" && key.NullsOrder != physical.IndexNullsOrderDefault {
		return "", fmt.Errorf("MySQL has no NULLS FIRST / NULLS LAST in an index: %s %s cannot be carried", name, key.NullsOrder)
	}
	return rendered, nil
}

func joinIdentifiers(names []string) string {
	parts := make([]string, len(names))
	for i, name := range names {
		parts[i] = quoteIdentifier(strings.TrimSpace(name))
	}
	return strings.Join(parts, ", ")
}

func quoteIdentifier(name string) string {
	return "`" + strings.ReplaceAll(name, "`", "``") + "`"
}

// tableReference renders a table name for CREATE TABLE / ALTER TABLE, where
// MySQL accepts a schema qualifier. MySQL's schema is the database itself, so
// a qualifier naming another database renders as written — the connection
// decides whether that database exists. A TEI database's tables live in one
// database, and the introspection reports that database's name as the schema,
// so the qualifier round-trips.
func tableReference(qualified string) (string, error) {
	schema, table := splitSchema(qualified)
	if schema == "" {
		return quoteIdentifier(table), nil
	}
	return quoteIdentifier(schema) + "." + quoteIdentifier(table), nil
}

func splitSchema(qualified string) (schema, table string) {
	if dot := strings.LastIndex(qualified, "."); dot >= 0 {
		return strings.TrimSpace(qualified[:dot]), strings.TrimSpace(qualified[dot+1:])
	}
	return "", strings.TrimSpace(qualified)
}
