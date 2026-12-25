package logreason

import (
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestDescribeLeavesTheDatabasesTextOut(t *testing.T) {
	stored := &pgconn.PgError{Code: "23505", Message: "ACME-secret", Detail: "ACME-secret", TableName: "ACME-secret", ConstraintName: "ACME-secret"}
	if got := Describe(fmt.Errorf("ACME-secret: %w", stored), nil); got != "SQLSTATE 23505" {
		t.Errorf("database: %q", got)
	}
	if got := Describe(errors.New("ACME-secret"), nil); got != "*errors.errorString" {
		t.Errorf("text alone: %q", got)
	}
}
