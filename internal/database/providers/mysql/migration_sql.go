package mysql

import (
	"fmt"
	"strings"

	"tei/internal/database/schemadiff"
)

// RenderMigrationSQL renders one resolved Schema Diff as MySQL DDL.
//
// The statement forms MySQL carries incrementally are the subset this renders:
// CREATE TABLE (with the primary key, unique keys, and foreign keys inside the
// one statement — MySQL applies a FOREIGN KEY clause at table creation and
// every engine in use today stores it), ADD COLUMN, DROP COLUMN, DROP TABLE,
// and CREATE INDEX / DROP INDEX. The forms MySQL does not carry incrementally
// — changing a column's declared type or nullability (MODIFY COLUMN exists,
// but the change is applied as a table rebuild by the engine and can break
// indexes that name the column), adding or dropping a primary key, adding or
// dropping a unique constraint or a foreign key, renaming a constraint — are
// refused by name, the way the SQLite renderer refuses its rebuild-only forms,
// until the rebuild rendering is measured and added.
//
// What is refused is stated rather than hidden: a caller that needs a refused
// change must write the statements itself and say so, rather than receive SQL
// that silently does something else.
func RenderMigrationSQL(diff schemadiff.Diff) ([]string, error) {
	if len(diff.Unresolved) > 0 {
		return nil, fmt.Errorf("migration SQL rendering requires a fully resolved schema diff: %d unresolved comparison(s)", len(diff.Unresolved))
	}
	created := createdTables(diff)
	plans, order, err := planCreatedTables(diff, created)
	if err != nil {
		return nil, err
	}

	// A foreign key is added after every table exists: MySQL fails a CREATE
	// TABLE whose FOREIGN KEY names a table that does not exist yet (measured
	// on 8.4.11: error 1824, Failed to open the referenced table), and the
	// desired schema creates referencing and referenced tables in one diff.
	// The deferred ALTER statements come after the CREATE TABLE statements.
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
			indexes = append(indexes, stmt)
			continue
		}
		incremental = append(incremental, stmt)
	}

	var out []string
	for _, table := range order {
		stmt, err := plans[table].render()
		if err != nil {
			return nil, err
		}
		out = append(out, stmt)
	}
	// The foreign keys come after every table exists: MySQL fails a CREATE
	// TABLE whose FOREIGN KEY names a table that does not exist yet (measured
	// on 8.4.11: error 1824, Failed to open the referenced table), and the
	// desired schema creates referencing and referenced tables in one diff.
	for _, table := range order {
		for _, fk := range plans[table].foreignKeys {
			stmt, err := renderForeignKeyClause(table, fk)
			if err != nil {
				return nil, err
			}
			out = append(out, stmt)
		}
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

func createdTables(diff schemadiff.Diff) map[string]struct{} {
	out := map[string]struct{}{}
	for _, change := range diff.Changes {
		if change.Kind == schemadiff.CreateTable {
			out[change.Table] = struct{}{}
		}
	}
	return out
}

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
			order = append(order, change.Table)
			byTable[change.Table] = plan
		}
		switch change.Kind {
		case schemadiff.CreateTable:
			// The created table's primary key rides on the CreateTable change
			// itself; the columns arrive as the following add-column changes.
			plan.primaryKey = change.PrimaryKey
		case schemadiff.AddColumn:
			if change.Column == nil {
				return nil, nil, fmt.Errorf("add-column %s has no column", change.Table)
			}
			plan.columns = append(plan.columns, *change.Column)
		case schemadiff.ChangePrimaryKey:
			plan.primaryKey = change.PrimaryKey
		case schemadiff.AddUniqueConstraint:
			if change.UniqueConstraint == nil {
				return nil, nil, fmt.Errorf("add-unique-constraint %s has no constraint", change.Table)
			}
			plan.uniqueConstraints = append(plan.uniqueConstraints, *change.UniqueConstraint)
		case schemadiff.AddForeignKey:
			if change.ForeignKey == nil {
				return nil, nil, fmt.Errorf("add-foreign-key %s has no key", change.Table)
			}
			plan.foreignKeys = append(plan.foreignKeys, *change.ForeignKey)
		case schemadiff.AddIndex:
			if change.Index == nil {
				return nil, nil, fmt.Errorf("add-index %s has no index", change.Table)
			}
			plan.indexes = append(plan.indexes, *change.Index)
		}
	}
	return byTable, order, nil
}

// renderIncrementalChange renders one change to an existing table. The forms
// MySQL does not carry incrementally are refused by name.
func renderIncrementalChange(change schemadiff.Change) (string, error) {
	reference, err := tableReference(change.Table)
	if err != nil {
		return "", err
	}
	switch change.Kind {
	case schemadiff.AddColumn:
		if change.Column == nil {
			return "", fmt.Errorf("add-column %s has no column", change.Table)
		}
		definition, err := renderColumnDefinition(*change.Column)
		if err != nil {
			return "", err
		}
		return "ALTER TABLE " + reference + " ADD COLUMN " + definition + ";", nil
	case schemadiff.DropColumn:
		if change.BeforeColumn == nil {
			return "", fmt.Errorf("drop-column %s has no column", change.Table)
		}
		return "ALTER TABLE " + reference + " DROP COLUMN " + quoteIdentifier(strings.TrimSpace(change.BeforeColumn.Name)) + ";", nil
	case schemadiff.DropTable:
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
		if strings.TrimSpace(change.Index.Name) == "" {
			return "", fmt.Errorf("drop-index %s has no index name", change.Table)
		}
		// MySQL drops an index through ALTER TABLE: DROP INDEX takes no
		// standalone statement (except in MySQL 8.0's DROP INDEX ... ON, which
		// is not MySQL grammar), and the index name is per-table.
		return "ALTER TABLE " + reference + " DROP INDEX " + quoteIdentifier(strings.TrimSpace(change.Index.Name)) + ";", nil
	case schemadiff.AlterColumn:
		return "", fmt.Errorf("mysql cannot change the declared type or nullability of an existing column on %s: MODIFY COLUMN rewrites the column in place and can silently change what the stored values mean; this renderer does not emit it yet", change.Table)
	case schemadiff.ChangePrimaryKey:
		return "", fmt.Errorf("mysql cannot add or replace a primary key on existing table %s: the change is applied as a table rebuild by the engine", change.Table)
	case schemadiff.AddUniqueConstraint:
		return "", fmt.Errorf("mysql cannot add a unique constraint to existing table %s: this renderer does not emit ALTER TABLE ... ADD UNIQUE yet; the constraint belongs to the table's CREATE TABLE in the desired schema flow", change.Table)
	case schemadiff.DropUniqueConstraint:
		return "", fmt.Errorf("mysql cannot drop a unique constraint on existing table %s: the index backing the constraint is dropped with ALTER TABLE ... DROP INDEX, whose effect on the constraint this renderer does not yet model", change.Table)
	case schemadiff.AddForeignKey:
		return "", fmt.Errorf("mysql cannot add a foreign key to existing table %s: ALTER TABLE ... ADD FOREIGN KEY would enforce it without the plan observing the existing rows; the constraint belongs to the table's CREATE TABLE in the desired schema flow", change.Table)
	case schemadiff.DropForeignKey:
		return "", fmt.Errorf("mysql cannot drop a foreign key on existing table %s: this renderer does not emit ALTER TABLE ... DROP FOREIGN KEY yet", change.Table)
	case schemadiff.RenameConstraint:
		return "", fmt.Errorf("mysql cannot rename a constraint on table %s: MySQL names a foreign key at creation and the name is not changeable in place", change.Table)
	default:
		return "", fmt.Errorf("mysql cannot render change kind %q on table %s", change.Kind, change.Table)
	}
}
