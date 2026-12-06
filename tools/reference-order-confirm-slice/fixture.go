package main

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

const (
	// dsnEnv names the dedicated PostgreSQL database for this slice. The
	// database name is part of the contract: a connection to any other
	// database is refused before a DDL runs.
	dsnEnv               = "TEI_ORDER_CONFIRM_SLICE_PG_DSN"
	expectedDatabaseName = "tei_order_confirm_slice"
	ownershipMarker      = "tei:reference-order-confirm-slice"
	defaultSchema        = "order_confirm_slice"
	fixtureTenant        = "tenant-a"
)

// fixtureOrders are pending orders of fixtureTenant with the customer each
// belongs to; the customer is the group key of a per-customer batch. Order
// 9001 belongs to another tenant, so a confirm under fixtureTenant must not see
// it, even though it has the same customer as 1001.
var fixtureOrders = []struct {
	id       int64
	customer string
}{
	{1001, "cust-a"}, {1002, "cust-a"},
	{1003, "cust-b"}, {1004, "cust-b"},
	{1005, "cust-c"}, {1006, "cust-c"},
}

func checkDedicatedDatabase(ctx context.Context, db *sql.DB) error {
	var name string
	if err := db.QueryRowContext(ctx, `SELECT current_database()`).Scan(&name); err != nil {
		return fmt.Errorf("read database name: %w", err)
	}
	if name != expectedDatabaseName {
		return fmt.Errorf("refusing to touch database %q: this slice runs only in a dedicated database named %q", name, expectedDatabaseName)
	}
	return nil
}

func checkSchemaName(schema string) error {
	if !schemaNamePattern.MatchString(schema) {
		return fmt.Errorf("schema name %q must match %s", schema, schemaNamePattern.String())
	}
	return nil
}

// prepare creates the fixture schema, its two tables, and pending orders. It
// refuses a schema that already exists, so it never adopts someone else's data.
func prepare(ctx context.Context, db *sql.DB, schema string) error {
	if err := checkSchemaName(schema); err != nil {
		return err
	}
	if err := checkDedicatedDatabase(ctx, db); err != nil {
		return err
	}
	var exists bool
	if err := db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM pg_namespace WHERE nspname = $1)`, schema).Scan(&exists); err != nil {
		return fmt.Errorf("check schema: %w", err)
	}
	if exists {
		return fmt.Errorf("schema %q already exists; prepare only creates a new one", schema)
	}
	q := `"` + schema + `"`
	statements := []string{
		`CREATE SCHEMA ` + q,
		`COMMENT ON SCHEMA ` + q + ` IS '` + ownershipMarker + `'`,
		`CREATE TABLE ` + q + `.orders (
			order_id bigint PRIMARY KEY,
			tenant text NOT NULL,
			customer text NOT NULL,
			status text NOT NULL CHECK (status IN ('pending', 'confirmed')),
			order_no text UNIQUE,
			business_date date,
			confirmed_by text,
			confirmed_via text
		)`,
		`CREATE TABLE ` + q + `.numbering_counters (
			store_key text PRIMARY KEY,
			current_value integer NOT NULL CHECK (current_value >= 0)
		)`,
	}
	var values []string
	for _, o := range fixtureOrders {
		values = append(values, fmt.Sprintf("(%d, '%s', '%s', 'pending')", o.id, fixtureTenant, o.customer))
	}
	values = append(values, "(9001, 'tenant-b', 'cust-a', 'pending')")
	statements = append(statements, `INSERT INTO `+q+`.orders (order_id, tenant, customer, status) VALUES `+strings.Join(values, ", "))
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	for _, statement := range statements {
		if _, err := tx.ExecContext(ctx, statement); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("prepare fixture: %w", err)
		}
	}
	return tx.Commit()
}

// cleanup drops the fixture schema only when it carries this slice's marker.
func cleanup(ctx context.Context, db *sql.DB, schema string) error {
	if err := checkSchemaName(schema); err != nil {
		return err
	}
	if err := checkDedicatedDatabase(ctx, db); err != nil {
		return err
	}
	var marker sql.NullString
	err := db.QueryRowContext(ctx, `SELECT obj_description(oid, 'pg_namespace') FROM pg_namespace WHERE nspname = $1`, schema).Scan(&marker)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read schema marker: %w", err)
	}
	if marker.String != ownershipMarker {
		return fmt.Errorf("schema %q is not owned by this slice; not dropping it", schema)
	}
	if _, err := db.ExecContext(ctx, `DROP SCHEMA "`+schema+`" CASCADE`); err != nil {
		return fmt.Errorf("drop fixture schema: %w", err)
	}
	return nil
}

// orderRow is what an independent read sees.
type orderRow struct {
	Status       string `json:"status"`
	OrderNumber  string `json:"orderNumber,omitempty"`
	BusinessDate string `json:"businessDate,omitempty"`
	ConfirmedBy  string `json:"confirmedBy,omitempty"`
	ConfirmedVia string `json:"confirmedVia,omitempty"`
}

func readOrder(ctx context.Context, db *sql.DB, schema string, orderID int64) (orderRow, error) {
	var row orderRow
	var number, date, by, via sql.NullString
	err := db.QueryRowContext(ctx,
		`SELECT status, order_no, to_char(business_date, 'YYYY-MM-DD'), confirmed_by, confirmed_via FROM "`+schema+`".orders WHERE order_id = $1`,
		orderID).Scan(&row.Status, &number, &date, &by, &via)
	row.OrderNumber, row.BusinessDate, row.ConfirmedBy, row.ConfirmedVia = number.String, date.String, by.String, via.String
	return row, err
}

// readCounter returns the counter of one store key and whether the row exists.
func readCounter(ctx context.Context, db *sql.DB, schema, key string) (int, bool, error) {
	var value int
	err := db.QueryRowContext(ctx, `SELECT current_value FROM "`+schema+`".numbering_counters WHERE store_key = $1`, key).Scan(&value)
	if err == sql.ErrNoRows {
		return 0, false, nil
	}
	return value, err == nil, err
}

// setCounter writes a counter directly. It exists for fixtures (a counter
// near its limit, a previous period) and is reachable only from the
// seed-counter mode and tests.
func setCounter(ctx context.Context, db *sql.DB, schema, key string, value int) error {
	if err := checkDedicatedDatabase(ctx, db); err != nil {
		return err
	}
	_, err := db.ExecContext(ctx,
		`INSERT INTO "`+schema+`".numbering_counters (store_key, current_value) VALUES ($1, $2)
		 ON CONFLICT (store_key) DO UPDATE SET current_value = EXCLUDED.current_value`, key, value)
	return err
}

// insertPendingOrder adds one pending order. Tests use it to add an order after
// a batch has fixed its target set.
func insertPendingOrder(ctx context.Context, db *sql.DB, schema string, id int64, tenant, customer string) error {
	if err := checkDedicatedDatabase(ctx, db); err != nil {
		return err
	}
	_, err := db.ExecContext(ctx,
		`INSERT INTO "`+schema+`".orders (order_id, tenant, customer, status) VALUES ($1, $2, $3, 'pending')`,
		id, tenant, customer)
	return err
}
