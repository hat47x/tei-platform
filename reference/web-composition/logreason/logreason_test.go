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
	for _, code := range []string{"25P04", "428C9", "P0004"} {
		if got := Describe(&pgconn.PgError{Code: code, Message: "ACME-secret"}, nil); got != "SQLSTATE "+code {
			t.Errorf("listed code %q: %q", code, got)
		}
	}
	for _, code := range []string{"ACME1", "", " ", "23505\n"} {
		if got := Describe(&pgconn.PgError{Code: code}, nil); got != "SQLSTATE not listed" {
			t.Errorf("code %q: %q", code, got)
		}
	}
	if got := Describe(errors.New("ACME-secret"), nil); got != "*errors.errorString" {
		t.Errorf("text alone: %q", got)
	}
}
