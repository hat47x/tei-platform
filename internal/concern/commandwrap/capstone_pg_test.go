package commandwrap

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"tei/internal/command"
	"tei/internal/concern"
	"tei/internal/concern/notifyoutbox"
	"tei/internal/concern/pgunit"
	"tei/internal/concern/sinkjsonl"
	"tei/internal/failure"
	"tei/internal/semantic"
)

// The real-PostgreSQL capstone runs the same seven concerns through the existing
// command.Invoker on a real transaction. An independent connection reads the
// probe table, so the database row — not the records — is the evidence that the
// transaction committed or rolled back.
const capstoneDatabaseName = "tei_concern_e2e"

func openCapstoneDatabase(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TEI_CONCERN_PG_DSN")
	if dsn == "" {
		t.Skip("real PostgreSQL evidence unavailable: TEI_CONCERN_PG_DSN unset")
	}
	if os.Getenv("TEI_CONCERN_PG_CONFIRM_ISOLATED") != capstoneDatabaseName {
		t.Fatalf("refusing to create public.concern_capstone_probe without the explicit disposable database confirmation %q", capstoneDatabaseName)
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
	if actual != capstoneDatabaseName {
		t.Fatalf("connected to %q, want the isolated database %q", actual, capstoneDatabaseName)
	}
	if _, err := db.ExecContext(ctx, `drop table if exists public.concern_capstone_probe cascade`); err != nil {
		t.Fatalf("reset the probe table: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), `drop table if exists public.concern_capstone_probe cascade`)
	})
	if _, err := db.ExecContext(ctx, `create table public.concern_capstone_probe (
		id text primary key,
		note text not null
	)`); err != nil {
		t.Fatalf("create the probe table: %v", err)
	}
	return db
}

func openCapstoneReader(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TEI_CONCERN_PG_DSN")
	reader, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open the independent reader: %v", err)
	}
	t.Cleanup(func() { _ = reader.Close() })
	return reader
}

func capstoneRowCount(t *testing.T, reader *sql.DB, id string) int {
	t.Helper()
	var count int
	if err := reader.QueryRowContext(context.Background(), `select count(*) from public.concern_capstone_probe where id = $1`, id).Scan(&count); err != nil {
		t.Fatalf("read the probe row: %v", err)
	}
	return count
}

// pgCapstoneExecutor is the protected operation. It refuses to run without the
// transaction the plan declared, inserts a probe row on that transaction, and
// returns the declared outcome/effect the existing boundary validates.
type pgCapstoneExecutor struct {
	id string
}

func (e pgCapstoneExecutor) Execute(ctx context.Context, _ command.Request) (command.Result, error) {
	transaction, found := pgunit.TransactionFromContext(ctx)
	if !found {
		return command.Result{}, errors.New("the protected operation was not given the declared transaction")
	}
	if _, err := transaction.ExecContext(ctx, `insert into public.concern_capstone_probe (id, note) values ($1, $2)`, e.id, "written by the capstone"); err != nil {
		return command.Result{}, err
	}
	return command.Result{
		Outcome: &semantic.Outcome{Name: "submitted"},
		Effect:  &semantic.DataEffect{Kind: semantic.DataEffectUpdate, Data: "sales.order"},
	}, nil
}

// capstoneRequest builds a request with the reference authentication inputs.
func capstoneRequest() command.Request {
	request := commandRequest()
	request.Inputs["login"] = "legacy-order-editor"
	request.Inputs["credential"] = "editor-secret"
	return request
}

func TestTheCapstoneCommitsAllConcernsOnARealTransaction(t *testing.T) {
	db := openCapstoneDatabase(t)
	reader := openCapstoneReader(t)
	directory := t.TempDir()
	auditPath := filepath.Join(directory, "audit.jsonl")
	outboxPath := filepath.Join(directory, "outbox.jsonl")
	plan := capstonePlan(t, auditPath, outboxPath)

	engine := concern.Engine{
		Plan:       plan,
		UnitOfWork: pgunit.UnitOfWork{DB: db},
		Sink:       sinkjsonl.Sink{Path: auditPath},
		Now:        func() time.Time { return capstoneFixedNow() },
	}
	inner := command.Invoker{
		World:      commandWorld(),
		Executor:   pgCapstoneExecutor{id: "committed"},
		Authorizer: command.ReferenceAuthorizer{},
	}
	invoke, err := Compose(inner, engine)
	if err != nil {
		t.Fatalf("Compose() error = %v", err)
	}
	if _, runErr := invoke(context.Background(), capstoneRequest()); runErr != nil {
		t.Fatalf("Invoke() error = %v, want nil", runErr)
	}
	if count := capstoneRowCount(t, reader, "committed"); count != 1 {
		t.Fatalf("an independent connection sees %d rows, want the committed row", count)
	}
	records, err := sinkjsonl.Read(auditPath)
	if err != nil {
		t.Fatalf("read the audit sink: %v", err)
	}
	if len(records) != 6 {
		t.Fatalf("audit sink holds %d records, want 6", len(records))
	}
	for _, record := range records {
		if record.Status != concern.StatusApplied {
			t.Fatalf("record %s status = %q, want applied", record.Contribution, record.Status)
		}
	}
	notifications, err := notifyoutbox.Read(outboxPath)
	if err != nil {
		t.Fatalf("read the notification outbox: %v", err)
	}
	if len(notifications) != 1 || notifications[0].Delivery != concern.DeliveryNotAttempted {
		t.Fatalf("outbox = %+v, want one not-attempted intent", notifications)
	}
}

func TestTheCapstoneWritesNoRowWhenAuthenticationRefuses(t *testing.T) {
	db := openCapstoneDatabase(t)
	reader := openCapstoneReader(t)
	directory := t.TempDir()
	auditPath := filepath.Join(directory, "audit.jsonl")
	outboxPath := filepath.Join(directory, "outbox.jsonl")
	plan := capstonePlan(t, auditPath, outboxPath)

	beginCounter := &capstoneBeginningUnitOfWork{next: pgunit.UnitOfWork{DB: db}}
	engine := concern.Engine{
		Plan:       plan,
		UnitOfWork: beginCounter,
		Sink:       sinkjsonl.Sink{Path: auditPath},
		Now:        func() time.Time { return capstoneFixedNow() },
	}
	inner := command.Invoker{
		World:      commandWorld(),
		Executor:   pgCapstoneExecutor{id: "refused"},
		Authorizer: command.ReferenceAuthorizer{},
	}
	invoke, err := Compose(inner, engine)
	if err != nil {
		t.Fatalf("Compose() error = %v", err)
	}
	request := capstoneRequest()
	request.Inputs["credential"] = "wrong"
	_, runErr := invoke(context.Background(), request)
	if runErr == nil {
		t.Fatal("Invoke() error = nil, want the authentication refusal")
	}
	if beginCounter.begins != 0 {
		t.Fatalf("the transaction began %d times after a refused guard, want 0", beginCounter.begins)
	}
	if count := capstoneRowCount(t, reader, "refused"); count != 0 {
		t.Fatalf("an independent connection sees %d rows, want 0", count)
	}
	if notifications, _ := notifyoutbox.Read(outboxPath); len(notifications) != 0 {
		t.Fatalf("outbox holds %d intents after a refused run, want 0", len(notifications))
	}
}

func TestTheCapstoneKeepsTheCommittedRowWhenTheRequiredAuditRecordCannotBeStored(t *testing.T) {
	db := openCapstoneDatabase(t)
	reader := openCapstoneReader(t)
	// A directory cannot be opened as a records file, so the required sink write
	// fails after the commit.
	badAuditPath := t.TempDir()
	outboxPath := filepath.Join(t.TempDir(), "outbox.jsonl")
	plan := capstonePlan(t, filepath.Join(t.TempDir(), "audit.jsonl"), outboxPath)

	engine := concern.Engine{
		Plan:       plan,
		UnitOfWork: pgunit.UnitOfWork{DB: db},
		Sink:       sinkjsonl.Sink{Path: badAuditPath},
		Now:        func() time.Time { return capstoneFixedNow() },
	}
	inner := command.Invoker{
		World:      commandWorld(),
		Executor:   pgCapstoneExecutor{id: "committed-unaudited"},
		Authorizer: command.ReferenceAuthorizer{},
	}
	invoke, err := Compose(inner, engine)
	if err != nil {
		t.Fatalf("Compose() error = %v", err)
	}
	_, runErr := invoke(context.Background(), capstoneRequest())
	if runErr == nil {
		t.Fatal("Invoke() error = nil, want the required record failure")
	}
	// The existing boundary wraps the failure; the record failure is the reported
	// code and the commit is not undone.
	classified, ok := failure.AsFailure(runErr)
	if !ok {
		t.Fatalf("error %v implements no failure contract", runErr)
	}
	if classified.FailureCode() != "COMMAND_EXECUTION_FAILED" {
		t.Fatalf("outer code = %q, want COMMAND_EXECUTION_FAILED from the existing boundary", classified.FailureCode())
	}
	causeFailure, causeClassified := failure.AsFailure(errors.Unwrap(runErr))
	if !causeClassified {
		t.Fatalf("the record failure is not in the cause chain: %v", runErr)
	}
	if causeFailure.FailureCode() != "CONCERN_RECORD_FAILED" {
		t.Fatalf("cause code = %q, want CONCERN_RECORD_FAILED", causeFailure.FailureCode())
	}
	if failure.EffectMayBeUnknown(runErr) {
		t.Fatal("EffectMayBeUnknown = true, want false: the transaction committed")
	}
	// A resend would write the committed row twice.
	if classified.Retryable() != failure.LookupFirst {
		t.Fatalf("retryable = %q, want %q", classified.Retryable(), failure.LookupFirst)
	}
	// The Command boundary returns only an error, so the records come with it.
	var recordFailure *concern.Error
	if !errors.As(runErr, &recordFailure) || len(recordFailure.Records) != len(plan.Contributions()) {
		t.Fatalf("the records that could not be stored are lost: %v", runErr)
	}
	if count := capstoneRowCount(t, reader, "committed-unaudited"); count != 1 {
		t.Fatalf("an independent connection sees %d rows, want the committed row even though the record was not stored", count)
	}
}

// capstoneBeginningUnitOfWork counts Begin calls around the real unit of work.
type capstoneBeginningUnitOfWork struct {
	next   concern.UnitOfWork
	begins int
}

func (u *capstoneBeginningUnitOfWork) Begin(ctx context.Context) (concern.Transaction, error) {
	u.begins++
	return u.next.Begin(ctx)
}
