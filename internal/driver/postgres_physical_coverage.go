package driver

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"tei/internal/database/persistence"
	"tei/internal/ir"
)

// PostgresPhysicalReadAllowsComplete checks the PostgreSQL physical table in
// the same read-only transaction that ran a selected Contract Query. It is a
// conservative qualification shared by the product CLI and the first Web
// target: RLS, inheritance, views, ambiguous names and catalog uncertainty
// prevent a claim that the entire relation was read.
func PostgresPhysicalReadAllowsComplete(
	ctx context.Context,
	tx *sql.Tx,
	world ir.World,
	resolution ResolvedHeaderDetailContractQuery,
) (bool, string) {
	var physicalTable string
	matches := 0
	for _, mapping := range world.Persistence {
		if mapping.Database != resolution.Binding.Target.Database ||
			mapping.SemanticData != resolution.Relation.Target.ID {
			continue
		}
		matches++
		if matches != 1 {
			return false, "the PostgreSQL persistence table is ambiguous"
		}
		physicalTable = mapping.Table
	}
	if matches != 1 || physicalTable == "" {
		return false, "the PostgreSQL persistence table was not identified"
	}
	// A name resolved through search_path can refer to a different table
	// than the one the SQL execution actually read. Require an explicit
	// schema and compare names via pg_namespace instead of to_regclass.
	schema, name, qualified := strings.Cut(physicalTable, ".")
	if !qualified || schema == "" || name == "" || strings.Contains(name, ".") {
		return false, "the PostgreSQL persistence table needs an unambiguous schema-qualified name"
	}
	var kind string
	var rlsEnabled, rlsForced, hasChildren bool
	err := tx.QueryRowContext(ctx, `SELECT c.relkind::text, c.relrowsecurity,
		c.relforcerowsecurity, c.relhassubclass
		FROM pg_catalog.pg_class AS c
		JOIN pg_catalog.pg_namespace AS n ON n.oid = c.relnamespace
		WHERE n.nspname = $1 AND c.relname = $2`, schema, name).
		Scan(&kind, &rlsEnabled, &rlsForced, &hasChildren)
	if err != nil {
		return false, "the physical PostgreSQL table could not be verified"
	}
	if kind != "r" || hasChildren {
		return false, "the physical PostgreSQL source is not a plain table without inherited rows"
	}
	if rlsEnabled || rlsForced {
		return false, "the PostgreSQL table enables row-level security and may hide relation rows"
	}
	// The table's columns must be the ones the persistence mapping declares.
	// A statement that reads `column = :parameter` proves which rows it asks
	// for only if those columns are the ones the mapping stores the attributes
	// in; a same-named table with different columns is a different relation
	// (decision section 6, "表の中身が永続化の定義どおりであること").
	physicalColumns, err := postgresTableColumns(ctx, tx, schema, name)
	if err != nil {
		return false, "the physical PostgreSQL table columns could not be verified"
	}
	var declared persistence.Mapping
	for _, mapping := range world.Persistence {
		if mapping.Database == resolution.Binding.Target.Database &&
			mapping.SemanticData == resolution.Relation.Target.ID {
			declared = mapping
		}
	}
	if missing := missingDeclaredColumns(declared, physicalColumns); len(missing) != 0 {
		return false, fmt.Sprintf("the PostgreSQL table does not hold the declared column(s) %s", strings.Join(missing, ", "))
	}
	return true, ""
}

// postgresTableColumns lists a table's columns in catalog order.
func postgresTableColumns(ctx context.Context, tx *sql.Tx, schema, name string) (map[string]bool, error) {
	rows, err := tx.QueryContext(ctx, `SELECT a.attname::text
		FROM pg_catalog.pg_attribute AS a
		JOIN pg_catalog.pg_class AS c ON c.oid = a.attrelid
		JOIN pg_catalog.pg_namespace AS n ON n.oid = c.relnamespace
		WHERE n.nspname = $1 AND c.relname = $2 AND a.attnum > 0 AND NOT a.attisdropped
		ORDER BY a.attnum`, schema, name)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	columns := map[string]bool{}
	for rows.Next() {
		var column string
		if err := rows.Scan(&column); err != nil {
			return nil, err
		}
		columns[column] = true
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return columns, nil
}

// missingDeclaredColumns names the columns the persistence mapping declares that
// the physical table does not hold, in declaration order.
func missingDeclaredColumns(mapping persistence.Mapping, physical map[string]bool) []string {
	var missing []string
	for _, column := range mapping.Columns {
		if column.Column == "" || physical[column.Column] {
			continue
		}
		missing = append(missing, column.Column)
	}
	return missing
}
