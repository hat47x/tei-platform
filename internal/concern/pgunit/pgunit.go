// Package pgunit provides a PostgreSQL transaction boundary for one concern
// run.
//
// The transaction is the existing database/sql transaction; this package does
// not add a transaction manager, a retry loop or a second statement executor. It
// implements concern.ContextTransaction so the protected operation can run its
// own statements on the same transaction: the engine puts the *sql.Tx on the
// context and the operation reads it with TransactionFromContext.
//
// The package does not prove that a committed row is visible to another
// connection, that a rollback removed it, or that the database enforced a
// constraint. Those are observations a test makes with its own connection.
package pgunit

import (
	"context"
	"database/sql"
	"fmt"

	"tei/internal/concern"
)

// txKey is the context key that carries the open transaction. It is unexported
// so a caller cannot put an unrelated transaction on the context by asserting a
// key name.
type txKey struct{}

// UnitOfWork begins the provider transaction the concern plan declared.
type UnitOfWork struct {
	// DB is the connection pool. A nil pool is refused before anything runs.
	DB *sql.DB
}

// Begin implements concern.UnitOfWork.
func (u UnitOfWork) Begin(ctx context.Context) (concern.Transaction, error) {
	if u.DB == nil {
		return nil, fmt.Errorf("no database is configured for the concern transaction boundary")
	}
	opened, err := u.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	return &transaction{tx: opened}, nil
}

// transaction is one open database/sql transaction.
type transaction struct {
	tx *sql.Tx
}

// Commit commits the transaction. The database/sql Commit is not context
// cancellable; a cancelled context that reaches here fails the commit and the
// engine reports the effect as unknown.
func (t *transaction) Commit(context.Context) error { return t.tx.Commit() }

// Rollback rolls the transaction back.
func (t *transaction) Rollback(context.Context) error { return t.tx.Rollback() }

// TransactionContext implements concern.ContextTransaction: the protected
// operation receives the context that carries this transaction.
func (t *transaction) TransactionContext(ctx context.Context) context.Context {
	return context.WithValue(ctx, txKey{}, t.tx)
}

// TransactionFromContext returns the transaction the engine bound to ctx.
//
// found is false when the operation was not given a transaction (the plan
// declared none, the transaction did not implement ContextTransaction, or the
// caller holds the original context). An operation that needs a transaction
// must refuse to run without one; using the pool instead would silently run
// outside the declared boundary.
func TransactionFromContext(ctx context.Context) (*sql.Tx, bool) {
	if ctx == nil {
		return nil, false
	}
	value, ok := ctx.Value(txKey{}).(*sql.Tx)
	if !ok || value == nil {
		return nil, false
	}
	return value, true
}

// Ensure the boundary implements the optional context contract.
var _ concern.ContextTransaction = (*transaction)(nil)
