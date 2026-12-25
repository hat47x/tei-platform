package saveunit

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"tei/internal/core"
)

// ReceiptTable is the table a confirmed-result record is written to.
//
// It is a composition-time choice, not a business declaration: the receipt
// journal is infrastructure (it records which operation committed, for retry
// lookup), and deriving a table for it from the model would be inventing schema
// the application never stated. A store built without a receipt table therefore
// does not claim the capability at all, and the Saver refuses a unit that
// carries an operation identity before writing anything.
type ReceiptTable string

// ReceiptTableDDL returns the smallest table the recorder writes to, so a
// composition creates the journal explicitly instead of the store creating DDL
// behind the caller's back. `operation_id` is the primary key: one operation
// identity has one confirmed result, and a replay of the same operation cannot
// record a second one.
func ReceiptTableDDL(table ReceiptTable) (string, error) {
	name, err := receiptTableName(table)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %s (
	operation_id text PRIMARY KEY,
	owner text NOT NULL,
	generation integer NOT NULL,
	application text NOT NULL,
	pattern text NOT NULL,
	applied jsonb NOT NULL,
	recorded_at timestamptz NOT NULL DEFAULT now()
)`, name), nil
}

// receiptTableName validates the table as a plain (optionally qualified) name.
// It refuses anything that is not two dotted identifier parts, so a configured
// value cannot smuggle SQL into the statement.
func receiptTableName(table ReceiptTable) (string, error) {
	raw := strings.TrimSpace(string(table))
	if raw == "" {
		return "", &ConfigError{Code: "SAVE_RECEIPT_NO_TABLE", Message: "no receipt table was configured"}
	}
	parts := strings.Split(raw, ".")
	if len(parts) > 2 {
		return "", &ConfigError{Code: "SAVE_RECEIPT_TABLE_INVALID", Message: fmt.Sprintf("%q is not a table name", raw)}
	}
	for _, part := range parts {
		if part == "" {
			return "", &ConfigError{Code: "SAVE_RECEIPT_TABLE_INVALID", Message: fmt.Sprintf("%q is not a table name", raw)}
		}
		for _, r := range part {
			if !((r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' || r == '"') {
				return "", &ConfigError{Code: "SAVE_RECEIPT_TABLE_INVALID", Message: fmt.Sprintf("%q is not a table name", raw)}
			}
		}
	}
	return raw, nil
}

// ReceiptableStore is a store that can record confirmed results. It is a
// separate type so that a store without a receipt table never advertises the
// capability: the Saver's pre-write check then refuses instead of discovering
// after the commit that the record cannot be written.
type ReceiptableStore struct {
	*PostgresStore
	table string
}

// WithReceipts returns a store that records confirmed results in table. The
// table must already exist (see ReceiptTableDDL); the store does not create
// schema.
func (s *PostgresStore) WithReceipts(table ReceiptTable) (*ReceiptableStore, error) {
	name, err := receiptTableName(table)
	if err != nil {
		return nil, err
	}
	return &ReceiptableStore{PostgresStore: s, table: name}, nil
}

// RecordReceipt writes the confirmed result. It runs in its own transaction,
// because the save's transaction has already committed by the time a confirmed
// result exists.
func (r *ReceiptableStore) RecordReceipt(ctx context.Context, receipt SaveReceipt) error {
	return r.insertReceipt(ctx, r.db, receipt)
}

type receiptWriter interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

func (r *ReceiptableStore) insertReceipt(ctx context.Context, db receiptWriter, receipt SaveReceipt) error {
	if receipt.OperationID == "" {
		return &SaveError{Code: "SAVE_RECEIPT_NO_IDENTITY", Message: "a confirmed result needs an operation identity"}
	}
	applied, err := json.Marshal(receipt.Applied)
	if err != nil {
		// Encoding the applied list cannot fail for the values this package
		// holds, but a nil or malformed value must still not be written as a
		// blank record: refuse and say the record was not written.
		return &SaveError{Code: "SAVE_RECEIPT_WRITE_FAILED", Message: err.Error(), Cause: err}
	}
	query := fmt.Sprintf(
		`INSERT INTO %s (operation_id, owner, generation, application, pattern, applied) VALUES ($1,$2,$3,$4,$5,$6)`,
		r.table)
	if _, err := db.ExecContext(ctx, query,
		receipt.OperationID, receipt.Owner, receipt.Generation, string(receipt.Application), string(receipt.Pattern), string(applied),
	); err != nil {
		return &SaveError{Code: "SAVE_RECEIPT_WRITE_FAILED", Message: err.Error(), Cause: err}
	}
	return nil
}

// LookupReceipt reads the confirmed result of one operation. The second return
// value says whether one exists: a missing record is a state a caller must be
// able to tell apart from a read failure, because "no record" means "look
// further" and an error means "this answer is not known yet".
//
// The record is read-only: a caller that retries an operation looks it up here
// instead of applying it again.
func (r *ReceiptableStore) LookupReceipt(ctx context.Context, operationID string) (SaveReceipt, bool, error) {
	if operationID == "" {
		return SaveReceipt{}, false, &SaveError{Code: "SAVE_RECEIPT_NO_IDENTITY", Message: "a lookup needs an operation identity"}
	}
	db, _ := r.PostgresStore.database()
	query := fmt.Sprintf(
		`SELECT owner, generation, application, pattern, applied::text FROM %s WHERE operation_id = $1`, r.table)
	var owner, application, pattern, applied string
	var generation int
	err := db.QueryRowContext(ctx, query, operationID).Scan(&owner, &generation, &application, &pattern, &applied)
	if errors.Is(err, sql.ErrNoRows) {
		return SaveReceipt{}, false, nil
	}
	if err != nil {
		return SaveReceipt{}, false, &SaveError{Code: "SAVE_PG_READ_FAILED", Message: err.Error(), Cause: err}
	}
	receipt := SaveReceipt{
		OperationID: operationID,
		Owner:       owner,
		Generation:  generation,
		Application: core.CanonicalID(application),
		Pattern:     core.CanonicalID(pattern),
	}
	if err := json.Unmarshal([]byte(applied), &receipt.Applied); err != nil {
		return SaveReceipt{}, false, &SaveError{Code: "SAVE_PG_READ_FAILED", Message: err.Error(), Cause: err}
	}
	return receipt, true, nil
}

// database exposes the underlying connection for the recorder.
func (s *PostgresStore) database() (*sql.DB, bool) {
	if s == nil || s.db == nil {
		return nil, false
	}
	return s.db, true
}

// ForAttempt binds a single request to a private copy of the store. Unlike the
// post-commit ReceiptRecorder contract, this journal entry is visible only if
// the same transaction commits both the changes and the entry. A duplicate
// operation ID aborts the transaction instead of replacing the first result.
func (r *ReceiptableStore) ForAttempt(operationID, owner string, generation int) (*PostgresStore, error) {
	if operationID == "" || owner == "" || generation < 1 || r.attempt != nil {
		return nil, &SaveError{Code: "SAVE_RECEIPT_INVALID", Message: "a transaction needs one bound attempt"}
	}
	store := *r.PostgresStore
	store.attempt = &transactionReceipt{journal: r, operationID: operationID, owner: owner, generation: generation}
	return &store, nil
}

type transactionReceipt struct {
	journal            *ReceiptableStore
	operationID, owner string
	generation         int
}

func (a *transactionReceipt) record(ctx context.Context, tx *sql.Tx, unit *SaveUnit, applied []AppliedChange) error {
	return a.journal.insertReceipt(ctx, tx, SaveReceipt{
		OperationID: a.operationID, Owner: a.owner, Generation: a.generation,
		Application: unit.Application, Pattern: unit.Pattern, Applied: applied,
	})
}
