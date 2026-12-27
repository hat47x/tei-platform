//go:build !tei_order_only && !tei_repair_only

package main

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"net/http"
	"strings"
	"time"

	"tei/internal/ir"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
)

// A writer is fixed by the Host configuration. The forwarded value is only
// corroboration of the generated route, never authority to choose another DB.
func matchesDeclaredWriter(header http.Header, expected string) bool {
	values := header.Values("X-Tei-Writer")
	if expected == "" {
		return len(values) == 0
	}
	return len(values) == 1 && values[0] == expected
}

// writerTargetMismatch carries a FailureCode because the Host log shows codes,
// not the text of an error it does not know.
type writerTargetMismatch struct{}

func (writerTargetMismatch) FailureCode() string { return "WRITER_TARGET_MISMATCH" }
func (e writerTargetMismatch) Error() string {
	return e.FailureCode() + ": the selected writable PostgreSQL database could not be verified"
}

// A successful startup ping does not cover a replacement connection. Check the
// server on the actual physical connection before first use and every checkout.
// No DSN or discovered identity is returned to the caller.
func openDeclaredWriter(dsn, database, systemID string) (*sql.DB, error) {
	mismatch := writerTargetMismatch{}
	if dsn == "" || database == "" || systemID == "" {
		return nil, mismatch
	}
	config, err := pgx.ParseConfig(dsn)
	if err != nil {
		return nil, mismatch
	}
	check := func(ctx context.Context, c *pgx.Conn) error {
		ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		var actualDB, actualSystem string
		var writable bool
		err := c.QueryRow(ctx, `select pg_catalog.current_database(), system_identifier::text,
   not pg_catalog.pg_is_in_recovery() and pg_catalog.current_setting('transaction_read_only')='off'
   from pg_catalog.pg_control_system()`).Scan(&actualDB, &actualSystem, &writable)
		if err != nil || actualDB != database || actualSystem != systemID || !writable {
			return mismatch
		}
		return nil
	}
	// database/sql discards a reused connection only for driver.ErrBadConn.
	// An ordinary reset error must never allow that session to be handed out.
	reset := func(ctx context.Context, c *pgx.Conn) error {
		if err := check(ctx, c); err != nil {
			return driver.ErrBadConn
		}
		return nil
	}
	config.RuntimeParams["search_path"] = "pg_catalog,public"
	db := stdlib.OpenDB(*config, stdlib.OptionAfterConnect(check), stdlib.OptionResetSession(reset))
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, mismatch
	}
	return db, nil
}

// Resolve the preliminary order-scope read from the same mapping as the
// checked UPDATE. The business relation is fixed by this reference Host.
func orderLineScopeQuery(world ir.World) (string, error) {
	for _, m := range world.Persistence {
		if m.SemanticData != "sales.order_line" {
			continue
		}
		var key, parent string
		for _, c := range m.Columns {
			if c.Attribute == "sales.order_line.order_line_id" {
				key = c.Column
			}
		}
		for _, r := range m.RelationStorage {
			if r.Relation != declaredOrderScopeRelation {
				continue
			}
			for _, c := range r.Components {
				if c.SourceAttribute == declaredOrderScopeAttribute {
					parent = c.Column
				}
			}
		}
		parts := strings.Split(m.Table, ".")
		if len(parts) != 2 || parts[0] == "" || parts[1] == "" || key == "" || parent == "" {
			break
		}
		return "select " + pgx.Identifier{parent}.Sanitize() + "::text from " + pgx.Identifier(parts).Sanitize() + " where " + pgx.Identifier{key}.Sanitize() + "::text = $1", nil
	}
	return "", errors.New("the selected order line requires a qualified table, key and order relation")
}
