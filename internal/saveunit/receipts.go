package saveunit

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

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
	return r.insertReceipt(ctx, r.db, receipt, nil, "")
}

type receiptWriter interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

func (r *ReceiptableStore) insertReceipt(ctx context.Context, db receiptWriter, receipt SaveReceipt, resume []byte, pendingOwner string) error {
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
	args := []any{receipt.OperationID, receipt.Owner, receipt.Generation, string(receipt.Application), string(receipt.Pattern), string(applied)}
	query := fmt.Sprintf(
		`INSERT INTO %s (operation_id, owner, generation, application, pattern, applied) VALUES ($1,$2,$3,$4,$5,$6)`,
		r.table)
	if pendingOwner != "" {
		query = fmt.Sprintf(`INSERT INTO %s (operation_id, owner, generation, application, pattern, applied, resume_request, pending_owner) VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`, r.table)
		args = append(args, resume, pendingOwner)
	} else if resume != nil {
		query = fmt.Sprintf(`INSERT INTO %s (operation_id, owner, generation, application, pattern, applied, resume_request) VALUES ($1,$2,$3,$4,$5,$6,$7)`, r.table)
		args = append(args, resume)
	}
	result, err := db.ExecContext(ctx, query, args...)
	if err != nil {
		if resume != nil {
			// A database error could contain the failed row, including the request.
			return &SaveError{Code: "SAVE_RECEIPT_WRITE_FAILED", Message: "the resumable receipt was not recorded"}
		}
		return &SaveError{Code: "SAVE_RECEIPT_WRITE_FAILED", Message: err.Error(), Cause: err}
	}
	if count, err := result.RowsAffected(); err != nil || count != 1 {
		return &SaveError{Code: "SAVE_RECEIPT_WRITE_FAILED", Message: "expected one recorded receipt"}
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
	pendingOwner       string
	resume             []byte
	journal            *ReceiptableStore
	operationID, owner string
	generation         int
}

func (a *transactionReceipt) record(ctx context.Context, tx *sql.Tx, unit *SaveUnit, applied []AppliedChange) error {
	return a.journal.insertReceipt(ctx, tx, SaveReceipt{
		OperationID: a.operationID, Owner: a.owner, Generation: a.generation,
		Application: unit.Application, Pattern: unit.Pattern, Applied: applied,
	}, a.resume, a.pendingOwner)
}

// ForResumableAttempt is the explicit opt-in to retaining what the Host needs
// to look the attempt up again, in the same receipt row. The Host decides what
// that is; it should be no more than its checks read. The deployment must have added a nullable
// resume_request bytea column. Check it before the caller starts the command;
// a schema change after this check still aborts the transaction at INSERT.
func (r *ReceiptableStore) ForResumableAttempt(ctx context.Context, operationID, owner string, generation int, request []byte) (*PostgresStore, error) {
	return r.forResumableAttempt(ctx, operationID, owner, generation, request, "")
}

// ForPendingAttempt opts in to discovery after login on another device. The
// candidate index is stored on the same row as the resumable request.
func (r *ReceiptableStore) ForPendingAttempt(ctx context.Context, operationID, owner string, generation int, request []byte, pendingOwner string) (*PostgresStore, error) {
	if pendingOwner == "" {
		return nil, &SaveError{Code: "SAVE_RECEIPT_INVALID", Message: "no pending owner"}
	}
	return r.forResumableAttempt(ctx, operationID, owner, generation, request, pendingOwner)
}

func (r *ReceiptableStore) forResumableAttempt(ctx context.Context, operationID, owner string, generation int, request []byte, pendingOwner string) (*PostgresStore, error) {
	store, err := r.ForAttempt(operationID, owner, generation)
	if err != nil {
		return nil, err
	}
	var enabled bool
	err = r.db.QueryRowContext(ctx, `SELECT EXISTS (
		SELECT 1 FROM pg_catalog.pg_attribute WHERE attrelid=pg_catalog.to_regclass($1)
		AND attname='resume_request' AND NOT attisdropped AND atttypid='pg_catalog.bytea'::regtype
	) AND (NOT $2::boolean OR EXISTS (
		SELECT 1 FROM pg_catalog.pg_attribute WHERE attrelid=pg_catalog.to_regclass($1)
		AND attname='pending_owner' AND NOT attisdropped AND NOT attnotnull AND atttypid='pg_catalog.text'::regtype
	))`, r.table, pendingOwner != "").Scan(&enabled)
	if err != nil || !enabled || len(request) == 0 {
		return nil, &SaveError{Code: "SAVE_RECEIPT_UNAVAILABLE", Message: "a resumable receipt requires a request and a configured journal", Cause: err}
	}
	store.attempt.pendingOwner = pendingOwner
	store.attempt.resume = append([]byte(nil), request...)
	return store, nil
}

// ResumeRequest returns private lookup material only. It does not establish
// an outcome. The Host must validate the owner binding before using the key,
// reauthorize, and match the actual confirmed receipt before disclosure.
func (r *ReceiptableStore) ResumeRequest(ctx context.Context, operationID string, maxBytes int) (string, []byte, error) {
	var owner string
	var request []byte
	query := fmt.Sprintf(`SELECT owner,resume_request FROM %s WHERE operation_id=$1 AND pg_catalog.octet_length(resume_request) BETWEEN 1 AND $2`, r.table)
	err := r.db.QueryRowContext(ctx, query, operationID, maxBytes).Scan(&owner, &request)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil, nil
	}
	if err != nil {
		return "", nil, &SaveError{Code: "SAVE_PG_READ_FAILED", Message: "the receipt request could not be read", Cause: err}
	}
	return owner, request, nil
}

// PendingAttempts walks a private candidate index newest first. Neither the
// index nor the operation ID authorizes disclosure. Close each page before
// verification so even a single-connection pool can read the actual receipt.
// Only verified attempts count towards the result limit.
func (r *ReceiptableStore) PendingAttempts(ctx context.Context, owner string, verify func(string) (bool, error)) ([]string, error) {
	const page = 100
	query := fmt.Sprintf(`SELECT operation_id, recorded_at FROM %s
		WHERE pending_owner=$1 AND ($2::timestamptz IS NULL OR (recorded_at,operation_id)<($2,$3))
		ORDER BY recorded_at DESC, operation_id DESC LIMIT %d`, r.table, page)
	var before *time.Time
	var last string
	out := []string{}
	for {
		rows, err := r.db.QueryContext(ctx, query, owner, before, last)
		if err != nil {
			return nil, err
		}
		ids := make([]string, 0, page)
		for rows.Next() {
			var at time.Time
			if err := rows.Scan(&last, &at); err != nil {
				rows.Close()
				return nil, err
			}
			ids = append(ids, last)
			before = &at
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
		for _, id := range ids {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			include, err := verify(id)
			if err != nil {
				return nil, err
			}
			if include {
				out = append(out, id)
				if len(out) == page {
					return out, nil
				}
			}
		}
		if len(ids) < page {
			return out, nil
		}
	}
}

// AcknowledgeReceipt clears only the private index. Match all fields checked
// by the caller so a changed receipt cannot be acknowledged by a stale read.
// If the response was lost, the same verified receipt with a cleared index
// already satisfies the request. In particular, a retry performs no UPDATE.
func (r *ReceiptableStore) AcknowledgeReceipt(ctx context.Context, receipt SaveReceipt, request []byte, pendingOwner string) (bool, error) {
	applied, err := json.Marshal(receipt.Applied)
	if err != nil {
		return false, err
	}
	args := []any{receipt.OperationID, receipt.Owner, receipt.Generation, string(receipt.Application), string(receipt.Pattern), string(applied), request}
	const match = `operation_id=$1 AND owner=$2 AND generation=$3 AND application=$4
		AND pattern=$5 AND applied=$6::jsonb AND resume_request=$7`
	q := fmt.Sprintf(`UPDATE %s SET pending_owner=NULL WHERE %s AND pending_owner=$8 RETURNING pending_owner IS NULL`, r.table, match)
	var ok bool
	err = r.db.QueryRowContext(ctx, q, append(args, pendingOwner)...).Scan(&ok)
	if errors.Is(err, sql.ErrNoRows) {
		q = fmt.Sprintf(`SELECT EXISTS(SELECT 1 FROM %s WHERE %s AND pending_owner IS NULL)`, r.table, match)
		err = r.db.QueryRowContext(ctx, q, args...).Scan(&ok)
	}
	return ok, err
}
