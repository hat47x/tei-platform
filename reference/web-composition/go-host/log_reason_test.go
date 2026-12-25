package webcomposition

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"tei/internal/saveunit"
)

func TestLogReasonNamesTheFailureWithoutItsValues(t *testing.T) {
	stored := &pgconn.PgError{
		Severity: "ERROR", Code: "23505", Message: `duplicate key value "ACME-secret"`,
		Detail: "Key (name)=(ACME-secret) already exists.", Hint: "ACME-secret", Where: "ACME-secret",
		SchemaName: "public", TableName: "customers", ConstraintName: "customers_name_key",
	}
	const named = "SQLSTATE 23505 schema=public table=customers constraint=customers_name_key"
	saved := &saveunit.SaveError{Code: "SAVE_PG_WRITE_FAILED", Message: stored.Error(), Cause: stored}
	for _, c := range []struct {
		name string
		err  error
		want string
	}{
		{"database", stored, named},
		{"save", saved, "SAVE_PG_WRITE_FAILED: " + named},
		{"wrapped with text", fmt.Errorf("write ACME-secret: %w", saved), "SAVE_PG_WRITE_FAILED: " + named},
		{"joined", errors.Join(saved, context.DeadlineExceeded), "SAVE_PG_WRITE_FAILED: " + named + ": context deadline exceeded"},
		{"text alone", errors.New("ACME-secret"), "*errors.errorString"},
		{"nothing", nil, ""},
	} {
		got := LogReason(c.err)
		if got != c.want || strings.Contains(got, "ACME-secret") {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}
