// Package execution: a RowReader that counts rows for a declared output.
//
// `ProjectOutputs`/`RenderOutputs` in outputs.go describe what a report body
// should say, but nothing implemented `RowReader`, so a declared run-plan
// `output` could never actually be counted: the projection had tests and no
// production caller.
//
// The reader here is deliberately narrow. It answers one question - "how many
// rows does this declared output have right now" - by mapping the semantic data
// to its declared table and running `SELECT count(*)`. It does not read the rows
// themselves, does not apply the run's rules, and does not claim the count is the
// run's result. A report that needs values, not a count, needs a different
// reader and a different contract.
package execution

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"tei/internal/core"
	"tei/internal/database/persistence"
)

// TableRowCounter counts rows in one physical table. The execution package does
// not own a database handle; the caller supplies the query function, so this
// stays a projection over a read the caller authorized.
type TableRowCounter func(ctx context.Context, table string) (int, error)

// MappedRowReader implements RowReader by resolving each declared output's
// semantic data to its declared table and counting the rows there.
//
// A data with no persistence mapping is refused rather than skipped: "I cannot
// find this output's table" must not read as "this output has no rows". A data
// mapped to two tables is refused too, because the count would then be one of
// two answers and picking one would be an ordering accident.
type MappedRowReader struct {
	// Mappings is the Workspace's persistence declaration (World.Persistence).
	Mappings []persistence.Mapping
	// Count runs the count. A nil Count makes every read fail rather than
	// reporting zero.
	Count TableRowCounter
}

// ReadRows implements RowReader.
func (r MappedRowReader) ReadRows(ctx context.Context, data core.CanonicalID) (int, error) {
	if r.Count == nil {
		return 0, fmt.Errorf("output %s: no row counter is configured", data)
	}
	table, err := r.tableFor(data)
	if err != nil {
		return 0, err
	}
	rows, err := r.Count(ctx, table)
	if err != nil {
		return 0, fmt.Errorf("output %s (table %s): %w", data, table, err)
	}
	return rows, nil
}

// tableFor resolves one semantic data to its declared physical table.
//
// The mapping carries one entry per mapped data. Zero entries means the data is
// not persisted (there is nothing to count); more than one entry for the same
// data is ambiguous and is refused, because two tables would give two counts and
// picking one would be an ordering accident.
func (r MappedRowReader) tableFor(data core.CanonicalID) (string, error) {
	var tables []string
	for _, mapping := range r.Mappings {
		if mapping.SemanticData != data {
			continue
		}
		table := strings.TrimSpace(mapping.Table)
		if table == "" {
			return "", fmt.Errorf("output %s has a persistence mapping with no table", data)
		}
		tables = append(tables, table)
	}
	switch len(tables) {
	case 0:
		return "", fmt.Errorf("output %s has no persistence mapping, so it has no table to count", data)
	case 1:
		return tables[0], nil
	default:
		return "", fmt.Errorf("output %s is mapped to %d tables (%s); the count would be one of %d answers",
			data, len(tables), strings.Join(tables, ", "), len(tables))
	}
}

// SQLTableRowCounter builds a TableRowCounter over an open connection.
//
// The table name comes from the Workspace's persistence declaration, not from a
// caller's argument, and it is still checked before it reaches SQL: an identifier
// that could carry a statement is refused rather than quoted. The count is a
// read; the connection is expected to be opened read-only by the caller.
func SQLTableRowCounter(db *sql.DB) TableRowCounter {
	return func(ctx context.Context, table string) (int, error) {
		if err := validTableIdentifier(table); err != nil {
			return 0, err
		}
		var rows int
		// #nosec G201 -- the identifier is checked by validTableIdentifier,
		// which refuses anything but schema.table of plain lowercase parts.
		query := "SELECT count(*) FROM " + table
		if err := db.QueryRowContext(ctx, query).Scan(&rows); err != nil {
			return 0, err
		}
		return rows, nil
	}
}

// validTableIdentifier accepts `table` or `schema.table`, each part a plain
// lowercase identifier. Anything else (quotes, spaces, semicolons, comments,
// leading digits) is refused: the value comes from a declaration, but a
// declaration is not a reason to interpolate unchecked text into SQL.
func validTableIdentifier(table string) error {
	parts := strings.Split(table, ".")
	if len(parts) < 1 || len(parts) > 2 {
		return fmt.Errorf("table %q is not table or schema.table", table)
	}
	for _, part := range parts {
		if !plainLowerIdentifier(part) {
			return fmt.Errorf("table %q has a part %q that is not a plain lowercase identifier", table, part)
		}
	}
	return nil
}

// plainLowerIdentifier reports whether value is [a-z_][a-z0-9_]*.
func plainLowerIdentifier(value string) bool {
	if value == "" {
		return false
	}
	for i, r := range value {
		switch {
		case r >= 'a' && r <= 'z':
		case r == '_':
		case r >= '0' && r <= '9':
			if i == 0 {
				return false
			}
		default:
			return false
		}
	}
	return true
}
