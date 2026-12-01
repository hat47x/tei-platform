package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"

	"tei/internal/failure"
	"tei/internal/numbering"
	numberingprobe "tei/research/tei-numbering-declaration-probe-2026-11"
)

// The confirm operation follows one fixed skeleton. The stages are named so a
// declaration can say where a step belongs; nothing else can be inserted.
//
//	validate -> reserve -> write -> commit
//
// The numbering declaration decides only which commit unit the counter belongs
// to (gaps: not-allowed = the business transaction, gaps: allowed = a separate
// short transaction). It does not decide the order of the stages.
const (
	stageValidated = "validated"
	stageReserved  = "reserved"
	stageWritten   = "written"
)

const (
	commitUnitSame     = "same-as-business"
	commitUnitSeparate = "separate-short"
)

// orderNumberDeclaration is the slice's numbering rule as an author states it.
// Gaps and Reset are required: whether a number may go missing and when the
// counter restarts are business meaning, so they are not filled in from a style
// set or an environment (they are resolved with empty defaults).
func orderNumberDeclaration(gaps, reset string) numberingprobe.Declaration {
	return numberingprobe.Declaration{
		Rule:     "sales.order.number",
		Digits:   4,
		Prefix:   "SO-",
		DatePart: numberingprobe.DatePartMonth,
		Gaps:     numberingprobe.Gaps(gaps),
		Reset:    numberingprobe.Reset(reset),
	}
}

// resolveOrderNumbering resolves the declaration without any default.
func resolveOrderNumbering(gaps, reset string) (numberingprobe.Contract, error) {
	return numberingprobe.Resolve(orderNumberDeclaration(gaps, reset), numberingprobe.Defaults{})
}

var schemaNamePattern = regexp.MustCompile(`^[a-z_][a-z0-9_]{0,40}$`)

// confirmer runs one confirm operation against one fixture schema.
type confirmer struct {
	db       *sql.DB
	schema   string
	contract numberingprobe.Contract
	// afterStage is a test seam: it runs after each named stage inside the
	// business transaction, and an error from it is a simulated technical
	// failure. Production wiring leaves it nil. It cannot change data.
	afterStage func(stage string) error
}

func (c confirmer) table(name string) string { return `"` + c.schema + `".` + name }

func (c confirmer) stage(name string) error {
	if c.afterStage == nil {
		return nil
	}
	return c.afterStage(name)
}

// Confirm moves one pending order to confirmed and gives it a number.
func (c confirmer) Confirm(ctx context.Context, op OperationContext, orderID int64) Result {
	r := newResult()
	r.Input = InputAxis{State: InputAccepted}
	r.OperationContext = op.View()
	unit := commitUnitSame
	if c.contract.GapsRequiresOwnTransaction() {
		unit = commitUnitSeparate
	}
	r.Numbering = &NumberingView{
		Rule:       c.contract.Rule,
		Gaps:       string(c.contract.Gaps),
		Reset:      string(c.contract.Reset),
		CommitUnit: unit,
	}
	r.Business.OrderID = orderID

	tx, err := c.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return technical(r, "begin-failed", err)
	}
	number, key, err := c.confirmInTransaction(ctx, tx, op, orderID)
	if key != "" {
		r.Numbering.StoreKey = key
	}
	if err != nil {
		_ = tx.Rollback()
		if f, ok := failure.AsFailure(err); ok && f.Kind() == failure.BusinessRejection {
			r.Execution = ExecutionAxis{State: ExecutionCompleted}
			r.Business.State = BusinessRejected
			r.Business.Reason = f.FailureCode()
			r.Business.Message = f.FailureMessage()
			return r
		}
		return technical(r, "confirm-failed", err)
	}
	if err := tx.Commit(); err != nil {
		// The commit was sent. Whether it landed is not known from here, so the
		// caller must look the order up before retrying.
		r.Execution = ExecutionAxis{State: ExecutionUnknown, Retry: failure.LookupFirst, Code: "commit-outcome-unknown", Message: err.Error()}
		r.Business.State = BusinessUndetermined
		return r
	}
	r.Execution = ExecutionAxis{State: ExecutionCompleted}
	r.Business.State = BusinessConfirmed
	r.Business.OrderNumber = number
	return r
}

func technical(r Result, code string, err error) Result {
	r.Execution = ExecutionAxis{State: ExecutionTechnicalFailure, Retry: failure.Retryable, Code: code, Message: err.Error()}
	r.Business = BusinessAxis{State: BusinessNotAttempted, OrderID: r.Business.OrderID}
	return r
}

func (c confirmer) confirmInTransaction(ctx context.Context, tx *sql.Tx, op OperationContext, orderID int64) (string, string, error) {
	// validate: lock the order of this tenant and check it is pending.
	var status string
	err := tx.QueryRowContext(ctx,
		`SELECT status FROM `+c.table("orders")+` WHERE order_id = $1 AND tenant = $2 FOR UPDATE`,
		orderID, op.Tenant()).Scan(&status)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", &rejection{code: "order-not-found", message: fmt.Sprintf("order %d does not exist for tenant %q", orderID, op.Tenant())}
	}
	if err != nil {
		return "", "", fmt.Errorf("read order %d: %w", orderID, err)
	}
	if status != "pending" {
		return "", "", &rejection{code: "order-not-pending", message: fmt.Sprintf("order %d is %s, only a pending order can be confirmed", orderID, status)}
	}
	if err := c.stage(stageValidated); err != nil {
		return "", "", err
	}

	// reserve: the number comes from the counter row of the period the
	// business date falls in, in the commit unit the declaration names.
	key, err := c.contract.StoreKey(op.BusinessDate())
	if err != nil {
		return "", "", err
	}
	var number string
	if c.contract.GapsRequiresOwnTransaction() {
		number, err = c.issueInOwnTransaction(ctx, key, op)
	} else {
		number, err = c.issue(ctx, tx, key, op)
	}
	if err != nil {
		return "", key, err
	}
	if err := c.stage(stageReserved); err != nil {
		return "", key, err
	}

	// write
	res, err := tx.ExecContext(ctx,
		`UPDATE `+c.table("orders")+` SET status = 'confirmed', order_no = $1, business_date = $2, confirmed_by = $3, confirmed_via = $4
		 WHERE order_id = $5 AND tenant = $6 AND status = 'pending'`,
		number, op.BusinessDate().Format("2006-01-02"), op.Actor(), op.Entry(), orderID, op.Tenant())
	if err != nil {
		return "", key, fmt.Errorf("write order %d: %w", orderID, err)
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return "", key, fmt.Errorf("write order %d: expected one row, got %d (%v)", orderID, n, err)
	}
	if err := c.stage(stageWritten); err != nil {
		return "", key, err
	}
	return number, key, nil
}

// issue advances the counter row inside tx. The row of the period is locked
// first, so a concurrent confirm in the same period waits for this transaction
// instead of failing or reusing the number. Only a period with no row yet
// creates one (ON CONFLICT covers two confirms opening the same new period) and
// then locks it.
func (c confirmer) issue(ctx context.Context, tx *sql.Tx, key string, op OperationContext) (string, error) {
	lock := `SELECT current_value FROM ` + c.table("numbering_counters") + ` WHERE store_key = $1 FOR UPDATE`
	var current int
	err := tx.QueryRowContext(ctx, lock, key).Scan(&current)
	if errors.Is(err, sql.ErrNoRows) {
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO `+c.table("numbering_counters")+` (store_key, current_value) VALUES ($1, 0) ON CONFLICT (store_key) DO NOTHING`,
			key); err != nil {
			return "", fmt.Errorf("open counter %q: %w", key, err)
		}
		err = tx.QueryRowContext(ctx, lock, key).Scan(&current)
	}
	if err != nil {
		return "", fmt.Errorf("lock counter %q: %w", key, err)
	}
	number, next, err := c.contract.Next(numbering.State{Current: current}, op.BusinessDate())
	if err != nil {
		// Exhaustion is returned unchanged: it is a business rejection and the
		// counter row was not written.
		return "", err
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE `+c.table("numbering_counters")+` SET current_value = $1 WHERE store_key = $2`,
		next.Current, key); err != nil {
		return "", fmt.Errorf("advance counter %q: %w", key, err)
	}
	return number, nil
}

// issueInOwnTransaction advances the counter in a short transaction of its
// own and commits it at once, so a later rollback of the business transaction
// leaves the number consumed: the gap the declaration allows.
func (c confirmer) issueInOwnTransaction(ctx context.Context, key string, op OperationContext) (string, error) {
	own, err := c.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return "", fmt.Errorf("begin counter transaction: %w", err)
	}
	number, err := c.issue(ctx, own, key, op)
	if err != nil {
		_ = own.Rollback()
		return "", err
	}
	if err := own.Commit(); err != nil {
		return "", fmt.Errorf("commit counter transaction: %w", err)
	}
	return number, nil
}
