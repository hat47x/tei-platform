package appgen

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"

	"tei/internal/core"
	"tei/internal/database/migration"
	"tei/internal/database/physical"
	provider "tei/internal/database/providers/sqlite"
	"tei/internal/database/realization"
	"tei/internal/database/schemadiff"
	"tei/internal/environment"
	"tei/internal/ir"
)

// versionsRunLimit ends a version that would never end. A slow version is not a
// wrong one, so reaching the limit leaves the comparison undone.
const versionsRunLimit = time.Minute

// versionsPageLimit holds what the versions store to 256 MiB, at 4 KiB a page.
// The database is in memory, so a version that inserts without end would use up
// the memory of the machine long before the time limit. Temporary tables are in
// files of the machine, and are held to the same size apart.
const versionsPageLimit = 65536

// refuseVersionsThatMissTheModel stops the generation when the versions, run in
// order from an empty database as the generated migrate runs them, do not make
// the tables the model states. A comparison that cannot be made is not a
// difference: the generation goes on, and notCompared says why. What the versions
// make and the model does not state is no difference either; unstated lists it.
// shape is what the generated migrate compares with, and is nil unless the
// comparison was made and found no difference.
func refuseVersionsThatMissTheModel(world ir.World, database core.CanonicalID, versions []MigrationView, limit time.Duration) (unstated []string, shape *ModelShape, notCompared string, err error) {
	desired, err := realization.RealizeDesired(
		realization.WithSemanticVarcharWidths(world.Persistence, realization.SemanticAttributeIndex(world)),
		string(database), environment.ProviderSQLite)
	if err != nil {
		return nil, nil, fmt.Sprintf("the model cannot be stated for SQLite: %v", err), nil
	}
	actual, rows, err := schemaAfter(database, versions, limit)
	if err != nil {
		return nil, nil, err.Error(), nil
	}
	diff, err := migration.CompareApplicationSchema(desired, actual, environment.ProviderSQLite)
	if err != nil {
		return nil, nil, err.Error(), nil
	}
	if err := schemadiff.RequireResolved(diff); err != nil {
		return nil, nil, err.Error(), nil
	}
	required := map[string]bool{}
	for _, change := range diff.Changes {
		if c := change.BeforeColumn; change.Kind == schemadiff.DropColumn && c != nil && !c.Nullable && (c.Default == "" || strings.EqualFold(c.Default, "NULL")) {
			required[change.Table+"."+c.Name] = true
		}
	}
	diff, kept, err := migration.KeepUnmapped(diff, actual)
	if err != nil {
		return nil, nil, err.Error(), nil
	}
	for _, item := range kept {
		// SQLite makes these itself, for AUTOINCREMENT and ANALYZE, and lets
		// nobody else use the prefix.
		if strings.HasPrefix(item, "main.sqlite_") {
			continue
		}
		if required[item] {
			item += " (NOT NULL without a default: an INSERT that leaves it out fails, unless the column is generated)"
		}
		unstated = append(unstated, item)
	}
	for _, action := range diff.Undeclared {
		unstated = append(unstated, fmt.Sprintf("%s %s of the foreign key on %s (%s)", action.FieldPath, action.ActualValue, action.Table, strings.Join(action.Columns, ", ")))
	}
	if len(diff.Changes) == 0 {
		return unstated, &ModelShape{Rows: rows, Names: modelNames(desired)}, "", nil
	}
	lines := make([]string, len(diff.Changes))
	for i, change := range diff.Changes {
		lines[i] = describeChange(change)
	}
	return nil, nil, "", fmt.Errorf("the versions of database %s do not make the tables the model states. After every version has run, these changes are still missing:\n%s\nAdd a version with them, or correct the model",
		database, strings.Join(lines, "\n"))
}

// schemaAfter runs the versions in a database that exists only in memory, and
// observes what they leave. The verify steps check rows, so they do not run.
func schemaAfter(database core.CanonicalID, versions []MigrationView, limit time.Duration) (physical.SchemaSnapshot, []ShapeRow, error) {
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		return physical.SchemaSnapshot{}, nil, err
	}
	defer db.Close()
	// Every connection to :memory: is a database of its own.
	db.SetMaxOpenConns(1)
	conn, err := db.Conn(ctx)
	if err != nil {
		return physical.SchemaSnapshot{}, nil, err
	}
	// ATTACH is refused before this by reading the SQL. Should that miss one, the
	// connection itself opens no file of the machine that generates.
	_, err = sqlite.Limit(conn, sqlite3.SQLITE_LIMIT_ATTACHED, 0)
	if closeErr := conn.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return physical.SchemaSnapshot{}, nil, fmt.Errorf("keep the versions from opening files: %w", err)
	}
	if _, err := db.ExecContext(ctx, fmt.Sprintf("PRAGMA main.max_page_count = %d; PRAGMA temp.max_page_count = %[1]d", versionsPageLimit)); err != nil {
		return physical.SchemaSnapshot{}, nil, fmt.Errorf("limit what the versions store: %w", err)
	}
	for _, v := range versions {
		if err := runVersion(ctx, db, v); err != nil {
			return physical.SchemaSnapshot{}, nil, fmt.Errorf("migration %s did not run in an empty SQLite database: %w", v.ID, err)
		}
	}
	snapshot, err := provider.Provider{Catalog: provider.SQLCatalogReader{DB: db}}.Introspect(ctx,
		environment.DatabaseInstance{Definition: database, Provider: environment.ProviderSQLite})
	if err != nil {
		return physical.SchemaSnapshot{}, nil, err
	}
	shape, err := readShape(ctx, db)
	if err != nil {
		return physical.SchemaSnapshot{}, nil, fmt.Errorf("read the shape the versions make: %w", err)
	}
	return snapshot, shape, nil
}

// runVersion runs the steps in one transaction, as the generated migrate does.
// In a transaction SQLite also refuses VACUUM INTO, which writes a file.
func runVersion(ctx context.Context, db *sql.DB, v MigrationView) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, step := range []string{v.SchemaSQL, v.DataSQL} {
		if strings.TrimSpace(step) == "" {
			continue
		}
		if _, err := tx.ExecContext(ctx, step); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// describeChange names one change without SQL: SQLite cannot make every change
// with a statement, and a person has to choose how.
func describeChange(change schemadiff.Change) string {
	text := string(change.Kind) + " " + change.Table
	column := func(c *physical.Column) string {
		if c.Nullable {
			return c.PhysicalType
		}
		return c.PhysicalType + " NOT NULL"
	}
	switch {
	case change.Column != nil && change.BeforeColumn != nil:
		return fmt.Sprintf("%s.%s: %s, the model states %s", text, change.Column.Name, column(change.BeforeColumn), column(change.Column))
	case change.Column != nil:
		return fmt.Sprintf("%s.%s: %s", text, change.Column.Name, column(change.Column))
	case change.BeforeColumn != nil:
		return text + "." + change.BeforeColumn.Name
	case change.UniqueConstraint != nil:
		return fmt.Sprintf("%s (%s)", text, strings.Join(change.UniqueConstraint.Columns, ", "))
	case change.ForeignKey != nil:
		return fmt.Sprintf("%s (%s) to %s (%s)", text, strings.Join(change.ForeignKey.Columns, ", "), change.ForeignKey.ReferencedTable, strings.Join(change.ForeignKey.ReferencedColumns, ", ")) +
			", on delete " + physical.EffectiveForeignKeyAction(change.ForeignKey.OnDelete)
	case change.Index != nil:
		keys := make([]string, len(change.Index.Keys))
		for i, key := range change.Index.Keys {
			keys[i] = key.Column
			if key.Order == physical.IndexOrderDesc {
				keys[i] += " desc"
			}
		}
		unique := ""
		if change.Index.Unique {
			unique = " unique"
		}
		return fmt.Sprintf("%s %s%s (%s)", text, change.Index.Name, unique, strings.Join(keys, ", "))
	case change.Kind == schemadiff.ChangePrimaryKey:
		return fmt.Sprintf("%s: (%s), the model states (%s)", text, strings.Join(change.BeforePrimaryKey, ", "), strings.Join(change.PrimaryKey, ", "))
	}
	return text
}
