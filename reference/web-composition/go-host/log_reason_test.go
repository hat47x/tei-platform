package webcomposition

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"strings"
	"syscall"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"tei/internal/saveunit"
)

func TestLogReasonNamesTheFailureWithoutItsValues(t *testing.T) {
	stored := &pgconn.PgError{
		Severity: "ERROR", Code: "23505", Message: `duplicate key value "ACME-secret"`,
		Detail: "Key (name)=(ACME-secret) already exists.", Hint: "ACME-secret", Where: "ACME-secret",
		SchemaName: "public", TableName: "customers", ConstraintName: "customers_name_key", File: "nbtinsert.c",
	}
	const named = "SQLSTATE 23505 schema=public table=customers constraint=customers_name_key"
	// What a trigger's RAISE sends with USING ERRCODE, SCHEMA, TABLE, COLUMN, CONSTRAINT.
	raised := &pgconn.PgError{
		Code: "23505", SchemaName: "ACME-secret", TableName: "ACME-secret", ColumnName: "ACME-secret",
		ConstraintName: "ACME-secret", File: "pl_exec.c",
	}
	unlisted := *raised
	unlisted.File = "execMain.c" // reports no unique violation
	saved := &saveunit.SaveError{Code: "SAVE_PG_WRITE_FAILED", Message: stored.Error(), Cause: stored}
	for _, c := range []struct {
		name string
		err  error
		want string
	}{
		{"database", stored, named},
		{"raised by a trigger", raised, "SQLSTATE 23505"},
		{"unlisted origin", &unlisted, "SQLSTATE 23505"},
		{"save", saved, "SAVE_PG_WRITE_FAILED: " + named},
		{"wrapped with text", fmt.Errorf("write ACME-secret: %w", saved), "SAVE_PG_WRITE_FAILED: " + named},
		{"joined", errors.Join(saved, context.DeadlineExceeded), "SAVE_PG_WRITE_FAILED: " + named + ": context deadline exceeded"},
		{"refused connection", fmt.Errorf("ACME-secret: %w", &net.OpError{Op: "dial", Net: "tcp", Err: syscall.ECONNREFUSED}), syscall.ECONNREFUSED.Error()},
		{"finished transaction", fmt.Errorf("ACME-secret: %w", sql.ErrTxDone), sql.ErrTxDone.Error()},
		{"undetermined permission", fmt.Errorf("%w: %w", ErrTargetPermissionUnavailable, stored), ErrTargetPermissionUnavailable.Error() + ": " + named},
		{"text alone", errors.New("ACME-secret"), "*errors.errorString"},
		{"nothing", nil, ""},
	} {
		got := LogReason(c.err)
		if got != c.want || strings.Contains(got, "ACME-secret") {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}
