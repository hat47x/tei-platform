package pgunit

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"tei/internal/concern"
	"tei/internal/failure"
)

// theDatabaseName is the disposable database this suite is allowed to write to.
const theDatabaseName = "tei_concern_e2e"

// openRequiresIsolatedDatabase opens the real database and refuses to touch DDL
// unless the caller explicitly confirmed the isolated database name.
func openRequiresIsolatedDatabase(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TEI_CONCERN_PG_DSN")
	if dsn == "" {
		t.Skip("real PostgreSQL evidence unavailable: TEI_CONCERN_PG_DSN unset")
	}
	if os.Getenv("TEI_CONCERN_PG_CONFIRM_ISOLATED") != theDatabaseName {
		t.Fatalf("refusing to create public.concern_probe without the explicit disposable database confirmation %q", theDatabaseName)
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open the database: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	ctx := context.Background()
	var actual string
	if err := db.QueryRowContext(ctx, "select current_database()").Scan(&actual); err != nil {
		t.Fatalf("read the database name: %v", err)
	}
	if actual != theDatabaseName {
		t.Fatalf("connected to %q, want the isolated database %q", actual, theDatabaseName)
	}
	if _, err := db.ExecContext(ctx, `drop table if exists public.concern_probe cascade`); err != nil {
		t.Fatalf("reset the probe table: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), `drop table if exists public.concern_probe cascade`)
	})
	if _, err := db.ExecContext(ctx, `create table public.concern_probe (
		id text primary key,
		note text not null
	)`); err != nil {
		t.Fatalf("create the probe table: %v", err)
	}
	return db
}

// openReader opens an independent connection pool so a check reads the database
// through a connection the engine never used.
func openReader(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TEI_CONCERN_PG_DSN")
	reader, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open the independent reader: %v", err)
	}
	t.Cleanup(func() { _ = reader.Close() })
	return reader
}

// rowCount reads the probe table through the independent pool.
func rowCount(t *testing.T, reader *sql.DB, id string) int {
	t.Helper()
	var count int
	if err := reader.QueryRowContext(context.Background(), `select count(*) from public.concern_probe where id = $1`, id).Scan(&count); err != nil {
		t.Fatalf("read the probe row: %v", err)
	}
	return count
}

// captureSink records the plan's records.
type captureSink struct{ records []concern.Record }

func (s *captureSink) Emit(_ context.Context, records []concern.Record) error {
	s.records = append(s.records, records...)
	return nil
}

// testHandler reports a fixed answer.
type testHandler struct {
	observation concern.Observation
	err         error
}

func (h testHandler) Handle(context.Context, concern.Operation) (concern.Observation, error) {
	if h.err != nil {
		return h.observation, h.err
	}
	return h.observation, nil
}

func contribution(ID string, kind concern.Kind, join concern.JoinPoint, role concern.Role, order int, required bool, handler concern.Handler) concern.Contribution {
	return concern.Contribution{
		ID:       ID,
		Kind:     kind,
		Join:     join,
		Role:     role,
		Order:    order,
		Required: required,
		Contract: "tei.concern/v1",
		Handler:  handler,
	}
}

// insertInTransaction is the protected operation: it refuses to run without the
// transaction the plan declared, then inserts a row on that transaction.
func insertInTransaction(id string) concern.Base {
	return func(ctx context.Context) (concern.Outcome, error) {
		transaction, found := TransactionFromContext(ctx)
		if !found {
			return concern.Outcome{}, fmt.Errorf("the operation was not given the declared transaction")
		}
		if _, err := transaction.ExecContext(ctx, `insert into public.concern_probe (id, note) values ($1, $2)`, id, "written by the concern chain"); err != nil {
			return concern.Outcome{}, err
		}
		return concern.Outcome{EffectApplied: true}, nil
	}
}

func TestTheConcernChainCommitsOnRealPostgreSQL(t *testing.T) {
	db := openRequiresIsolatedDatabase(t)
	reader := openReader(t)
	plan, err := concern.Resolve([]concern.Contribution{
		contribution("transaction", concern.KindTransaction, concern.JoinTransaction, concern.RoleBoundary, 0, true, testHandler{}),
		contribution("outcome-audit", concern.KindAudit, concern.JoinAfterEffect, concern.RoleObserver, 0, true, testHandler{observation: concern.Observation{Code: "audited"}}),
	})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	sink := &captureSink{}
	engine := concern.Engine{Plan: plan, UnitOfWork: UnitOfWork{DB: db}, Sink: sink}
	result, runErr := engine.Run(context.Background(), concern.Operation{Name: "pg/insert"}, insertInTransaction("committed"))
	if runErr != nil {
		t.Fatalf("Run() error = %v, want nil", runErr)
	}
	if result.Transaction != concern.TransactionCommitted {
		t.Fatalf("transaction state = %q, want committed", result.Transaction)
	}
	if !result.OperationTransaction {
		t.Fatal("Result.OperationTransaction = false, want true: the operation was given the transaction")
	}
	if count := rowCount(t, reader, "committed"); count != 1 {
		t.Fatalf("an independent connection sees %d rows, want 1 after commit", count)
	}
	for _, ID := range []string{"transaction", "outcome-audit"} {
		found := false
		for _, record := range sink.records {
			if record.Contribution == ID && record.Status == concern.StatusApplied {
				found = true
			}
		}
		if !found {
			t.Fatalf("no applied record for %s: %+v", ID, sink.records)
		}
	}
}

func TestTheConcernChainRollsBackWhenTheOperationFails(t *testing.T) {
	db := openRequiresIsolatedDatabase(t)
	reader := openReader(t)
	plan, err := concern.Resolve([]concern.Contribution{
		contribution("transaction", concern.KindTransaction, concern.JoinTransaction, concern.RoleBoundary, 0, true, testHandler{}),
		contribution("outcome-audit", concern.KindAudit, concern.JoinAfterEffect, concern.RoleObserver, 0, true, testHandler{}),
	})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	failingBase := func(ctx context.Context) (concern.Outcome, error) {
		if _, err := insertInTransaction("rolled-back")(ctx); err != nil {
			return concern.Outcome{}, err
		}
		return concern.Outcome{}, errors.New("the operation failed after its insert")
	}
	engine := concern.Engine{Plan: plan, UnitOfWork: UnitOfWork{DB: db}, Sink: &captureSink{}}
	result, runErr := engine.Run(context.Background(), concern.Operation{Name: "pg/insert"}, failingBase)
	if runErr == nil {
		t.Fatal("Run() error = nil, want the operation failure")
	}
	if result.Transaction != concern.TransactionRolledBack {
		t.Fatalf("transaction state = %q, want rolled-back", result.Transaction)
	}
	if count := rowCount(t, reader, "rolled-back"); count != 0 {
		t.Fatalf("an independent connection sees %d rows, want 0 after rollback", count)
	}
	if failure.EffectMayBeUnknown(runErr) {
		t.Fatal("EffectMayBeUnknown = true, want false: the rollback completed")
	}
}

func TestAGuardRefusalNeverOpensTheTransaction(t *testing.T) {
	db := openRequiresIsolatedDatabase(t)
	reader := openReader(t)
	beginCounter := &countingUnitOfWork{next: UnitOfWork{DB: db}}
	plan, err := concern.Resolve([]concern.Contribution{
		contribution("inspection", concern.KindInspection, concern.JoinBeforeEffect, concern.RoleGuard, 0, true, testHandler{
			err: classifiedRefusal{code: "REFERENCE_INSPECTION_REFUSED"},
		}),
		contribution("transaction", concern.KindTransaction, concern.JoinTransaction, concern.RoleBoundary, 0, true, testHandler{}),
	})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	engine := concern.Engine{Plan: plan, UnitOfWork: beginCounter, Sink: &captureSink{}}
	_, runErr := engine.Run(context.Background(), concern.Operation{Name: "pg/insert"}, insertInTransaction("refused"))
	if runErr == nil {
		t.Fatal("Run() error = nil, want the guard refusal")
	}
	if beginCounter.begins != 0 {
		t.Fatalf("the transaction began %d times after a refused guard, want 0", beginCounter.begins)
	}
	if count := rowCount(t, reader, "refused"); count != 0 {
		t.Fatalf("an independent connection sees %d rows, want 0", count)
	}
	if classified, ok := failure.AsFailure(runErr); !ok || classified.FailureCode() != "CONCERN_GUARD_REFUSED" {
		t.Fatalf("failure = %v, want CONCERN_GUARD_REFUSED", runErr)
	}
}

func TestARequiredObserverFailureKeepsTheCommittedRow(t *testing.T) {
	db := openRequiresIsolatedDatabase(t)
	reader := openReader(t)
	plan, err := concern.Resolve([]concern.Contribution{
		contribution("transaction", concern.KindTransaction, concern.JoinTransaction, concern.RoleBoundary, 0, true, testHandler{}),
		contribution("outcome-audit", concern.KindAudit, concern.JoinAfterEffect, concern.RoleObserver, 0, true, testHandler{
			err: classifiedTechnicalFailure{code: "REFERENCE_AUDIT_UNAVAILABLE"},
		}),
	})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	engine := concern.Engine{Plan: plan, UnitOfWork: UnitOfWork{DB: db}, Sink: &captureSink{}}
	result, runErr := engine.Run(context.Background(), concern.Operation{Name: "pg/insert"}, insertInTransaction("committed-but-unaudited"))
	if runErr == nil {
		t.Fatal("Run() error = nil, want the required observer failure")
	}
	if result.Transaction != concern.TransactionCommitted {
		t.Fatalf("transaction state = %q, want committed: a failed observer does not undo the commit", result.Transaction)
	}
	if count := rowCount(t, reader, "committed-but-unaudited"); count != 1 {
		t.Fatalf("an independent connection sees %d rows, want the committed row", count)
	}
	classified, ok := failure.AsFailure(runErr)
	if !ok {
		t.Fatalf("error %v implements no failure contract", runErr)
	}
	if classified.FailureCode() != "CONCERN_OBSERVER_FAILED" || classified.Retryable() != failure.LookupFirst {
		t.Fatalf("failure = %q/%q, want CONCERN_OBSERVER_FAILED/lookup_first", classified.FailureCode(), classified.Retryable())
	}
	if classified.HasEffectUnknown() {
		t.Fatal("EffectMayBeUnknown = true, want false: the transaction committed")
	}
}

func TestWithoutADeclaredBoundaryTheOperationIsRefused(t *testing.T) {
	db := openRequiresIsolatedDatabase(t)
	plan, err := concern.Resolve([]concern.Contribution{
		contribution("metrics", concern.KindMetrics, concern.JoinAfterEffect, concern.RoleObserver, 0, false, testHandler{}),
	})
	if err != nil {
		t.Fatalf("Resolve() error = %v", err)
	}
	engine := concern.Engine{Plan: plan}
	_, runErr := engine.Run(context.Background(), concern.Operation{Name: "pg/insert"}, insertInTransaction("no-transaction"))
	if runErr == nil {
		t.Fatal("Run() error = nil, want the operation's own refusal")
	}
	if !contains(runErr.Error(), "not given the declared transaction") {
		t.Fatalf("failure message %q does not state the missing transaction", runErr.Error())
	}
	if db == nil {
		t.Fatal("unreachable")
	}
}

// countingUnitOfWork counts Begin calls around a real unit of work.
type countingUnitOfWork struct {
	next   concern.UnitOfWork
	begins int
}

func (u *countingUnitOfWork) Begin(ctx context.Context) (concern.Transaction, error) {
	u.begins++
	return u.next.Begin(ctx)
}

// classifiedRefusal is a classified clean refusal.
type classifiedRefusal struct{ code string }

func (r classifiedRefusal) Error() string                  { return r.code + ": refused" }
func (r classifiedRefusal) FailureCode() string            { return r.code }
func (r classifiedRefusal) FailureMessage() string         { return "refused" }
func (r classifiedRefusal) FailureCause() error            { return nil }
func (r classifiedRefusal) Kind() failure.Kind             { return failure.BusinessRejection }
func (r classifiedRefusal) Retryable() failure.RetryPolicy { return failure.NotRetryable }
func (r classifiedRefusal) HasEffectUnknown() bool         { return false }

// classifiedTechnicalFailure is a classified technical failure.
type classifiedTechnicalFailure struct{ code string }

func (r classifiedTechnicalFailure) Error() string                  { return r.code + ": unavailable" }
func (r classifiedTechnicalFailure) FailureCode() string            { return r.code }
func (r classifiedTechnicalFailure) FailureMessage() string         { return "unavailable" }
func (r classifiedTechnicalFailure) FailureCause() error            { return nil }
func (r classifiedTechnicalFailure) Kind() failure.Kind             { return failure.TechnicalFailure }
func (r classifiedTechnicalFailure) Retryable() failure.RetryPolicy { return failure.NotRetryable }
func (r classifiedTechnicalFailure) HasEffectUnknown() bool         { return false }

// contains reports whether haystack contains needle.
func contains(haystack, needle string) bool {
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			return true
		}
	}
	return false
}
