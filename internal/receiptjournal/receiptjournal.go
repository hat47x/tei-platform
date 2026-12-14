// Package receiptjournal stores the confirmed result of one operation in the
// SAME transaction as its effect (#8096, Owner decision of 2026-12-12). A
// record written after the commit always leaves a window where the rows are
// confirmed and the record is missing, and a lookup during that window answers
// "unknown" - so the write does not create that window at all.
//
// The table is deployment infrastructure, not a business declaration: the
// composition names it from the generated application's startup settings, this
// package never creates it, and a deployment that has not created it is refused
// before any effect runs.
package receiptjournal

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// Table is the confirmed-result table a composition was given. The zero value
// means no table was configured, and a capability that requires a receipt must
// be refused rather than run without one.
type Table string

// New validates the table name and returns it. It refuses a name that is not a
// plain (optionally schema-qualified) identifier, because the name is spliced
// into statements: the deployment chooses the name, and a name this package
// cannot state safely is a configuration error rather than a guess.
func New(name string) (Table, error) {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return "", fmt.Errorf("receipt journal needs a table name; the deployment states it from the application's startup settings")
	}
	parts := strings.Split(trimmed, ".")
	if len(parts) > 2 {
		return "", fmt.Errorf("receipt journal table %q must be a table name or one schema-qualified name", trimmed)
	}
	for _, part := range parts {
		if part == "" {
			return "", fmt.Errorf("receipt journal table %q has an empty part", trimmed)
		}
		for _, r := range part {
			if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' {
				continue
			}
			return "", fmt.Errorf("receipt journal table %q is not a plain identifier: %q", trimmed, part)
		}
	}
	return Table(trimmed), nil
}

// DDL is the table the deployment runs before the application serves writes. It
// is returned instead of executed: a composition that created schema would be
// inventing a structure no declaration names.
func (t Table) DDL() string {
	name := string(t)
	return "CREATE TABLE IF NOT EXISTS " + name + " (" +
		"operation_id text PRIMARY KEY, " +
		"request_digest text NOT NULL, " +
		"outcome text NOT NULL, " +
		"recorded_at timestamptz NOT NULL DEFAULT now())"
}

// Receipt is one confirmed result.
type Receipt struct {
	OperationID   string
	RequestDigest string
	Outcome       string
}

// Execer is what this package needs: the transaction the effect is written in.
type Execer interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// Find reads the record for one operation inside the caller's transaction. A
// missing record is a state (false), not an error: the caller must be able to
// tell "no record" from "this answer is not known yet".
func (t Table) Find(ctx context.Context, tx Execer, operationID string) (Receipt, bool, error) {
	if operationID == "" {
		return Receipt{}, false, fmt.Errorf("a receipt lookup needs an operation identity")
	}
	var receipt Receipt
	err := tx.QueryRowContext(ctx,
		"SELECT operation_id, request_digest, outcome FROM "+string(t)+" WHERE operation_id = $1",
		operationID).Scan(&receipt.OperationID, &receipt.RequestDigest, &receipt.Outcome)
	if err == sql.ErrNoRows {
		return Receipt{}, false, nil
	}
	if err != nil {
		return Receipt{}, false, err
	}
	return receipt, true, nil
}

// Record writes the confirmed result. It is called with the same transaction the
// effect is written in, so a failure here fails the effect too: the two are one
// outcome.
func (t Table) Record(ctx context.Context, tx Execer, receipt Receipt) error {
	if receipt.OperationID == "" {
		return fmt.Errorf("a receipt needs an operation identity")
	}
	if receipt.RequestDigest == "" {
		return fmt.Errorf("a receipt needs the digest of the request it confirms, so a replay can be told from a different request")
	}
	if receipt.Outcome == "" {
		return fmt.Errorf("a receipt needs the outcome word the operation answered")
	}
	if _, err := tx.ExecContext(ctx,
		"INSERT INTO "+string(t)+" (operation_id, request_digest, outcome) VALUES ($1, $2, $3)",
		receipt.OperationID, receipt.RequestDigest, receipt.Outcome); err != nil {
		return err
	}
	return nil
}
