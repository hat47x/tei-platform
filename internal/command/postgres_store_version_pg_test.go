package command

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"tei/internal/core"
	"tei/internal/failure"
	"tei/internal/ir"
	"tei/internal/saveunit"
	"tei/internal/semantic"
	"tei/internal/validation"
	"tei/internal/workspace"
)

const (
	versionTestApplication = core.CanonicalID("order_entry")
	versionTestPattern     = core.CanonicalID("order_entry.order_versioned")
	versionTestUpdate      = core.CanonicalID("sales.update_order_status")
	versionTestCancel      = core.CanonicalID("sales.cancel_order_status")
	versionTestCreate      = core.CanonicalID("sales.create_order_versioned")
	versionTestDelete      = core.CanonicalID("sales.delete_order_versioned")
)

// writesFirst is an Executor that writes on its own before it saves, so a refusal
// from the save proves nothing about the whole call.
type writesFirst struct {
	db   *sql.DB
	save PostgresDataExecutor
}

func (e writesFirst) Execute(ctx context.Context, request Request) (Result, error) {
	if _, err := e.db.ExecContext(ctx, `update public.versioned_order_lines set amount = 301 where order_line_id = 9103`); err != nil {
		return Result{}, err
	}
	return e.save.Execute(ctx, request)
}

// TestCommandVersionAndStatePreconditionsReachRealPostgres exercises the
// existing Command -> PostgresDataExecutor -> saveunit path against a real
// PostgreSQL database. The workspace declares a business version column (the
// UPDCOUNTER shape) and a nullable payment-instruction column. A command states
// the version and read-time state separately from the fields it changes; the
// Store compares them in the same UPDATE that advances the version.
//
// The test is opt-in and needs the dedicated database named by
// TEI_COMMAND_STORE_PG_CONFIRM_ISOLATED. It creates and removes only its own
// public.versioned_orders and public.versioned_order_lines tables. The DSN is
// never printed in a failure message.
func TestCommandVersionAndStatePreconditionsReachRealPostgres(t *testing.T) {
	const databaseName = "tei_command_pg_e2e"
	dsn := os.Getenv("TEI_COMMAND_STORE_PG_DSN")
	if dsn == "" {
		t.Skip("real PostgreSQL evidence unavailable: TEI_COMMAND_STORE_PG_DSN unset")
	}
	if os.Getenv("TEI_COMMAND_STORE_PG_CONFIRM_ISOLATED") != databaseName {
		t.Fatal("refusing to create public.versioned_orders without the explicit disposable database confirmation")
	}

	ctx := context.Background()
	writeDB, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open write connection: %v", err)
	}
	t.Cleanup(func() { _ = writeDB.Close() })
	writeDB.SetMaxOpenConns(4)

	readDB, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open independent read connection: %v", err)
	}
	t.Cleanup(func() { _ = readDB.Close() })
	readDB.SetMaxOpenConns(1)

	var actual string
	if err := readDB.QueryRowContext(ctx, "select current_database()").Scan(&actual); err != nil || actual != databaseName {
		t.Fatalf("isolated database check failed: actual=%q err=%v", actual, err)
	}
	reset := func() error {
		if _, err := writeDB.ExecContext(ctx, `drop table if exists public.versioned_order_lines cascade`); err != nil {
			return err
		}
		_, err := writeDB.ExecContext(ctx, `drop table if exists public.versioned_orders cascade`)
		return err
	}
	if err := reset(); err != nil {
		t.Fatalf("reset version tables: %v", err)
	}
	t.Cleanup(func() {
		_ = reset()
	})
	if _, err := writeDB.ExecContext(ctx, `create table public.versioned_orders (
		order_id bigint primary key,
		status varchar(32) not null,
		order_date date not null,
		payment_instruction text,
		revision bigint not null
	)`); err != nil {
		t.Fatalf("create versioned_orders: %v", err)
	}
	if _, err := writeDB.ExecContext(ctx, `create table public.versioned_order_lines (
		order_line_id bigint primary key,
		order_id bigint not null,
		quantity numeric not null,
		amount numeric
	)`); err != nil {
		t.Fatalf("create versioned_order_lines: %v", err)
	}
	if _, err := writeDB.ExecContext(ctx, `insert into public.versioned_orders
		(order_id, status, order_date, payment_instruction, revision) values
		(9001, 'open', '2026-12-07', null, 7),
		(9002, 'open', '2026-12-07', 'PAY-9002', 3),
		(9003, 'open', '2026-12-07', null, 5),
		(9004, 'open', '2026-12-07', null, 1),
		(9005, 'open', '2026-12-07', null, 2)`); err != nil {
		t.Fatalf("seed versioned_orders: %v", err)
	}
	if _, err := writeDB.ExecContext(ctx, `insert into public.versioned_order_lines
		(order_line_id, order_id, quantity, amount) values
		(9101, 9001, 2, 100),
		(9102, 9001, 5, 250),
		(9103, 9002, 1, 300)`); err != nil {
		t.Fatalf("seed versioned_order_lines: %v", err)
	}

	world := loadVersionedStoreWorld(t)
	mappings, err := PostgresMappingsFromWorld(world)
	if err != nil {
		t.Fatalf("derive mappings: %v", err)
	}
	store, err := saveunit.NewPostgresStore(writeDB, WorldSemantics{World: world}, mappings)
	if err != nil {
		t.Fatalf("create the store: %v", err)
	}
	periods := NewMemoryPeriodState()
	invoker := Invoker{
		World:      world,
		Executor:   PostgresDataExecutor{World: world, Store: store},
		UnitOfWork: &MemoryUnitOfWork{},
		Periods:    periods,
		Authorizer: AllowListAuthorizer{versionTestUpdate, versionTestCancel, versionTestCreate, versionTestDelete},
		Recorder:   nil,
	}
	invoker.DurableStore = true
	invoker.PersistenceObserver = PostgresPersistenceObserver{World: world, Store: store}

	invoke := func(request Request) (Result, error) {
		return invoker.Invoke(ctx, request)
	}
	readOrder := func(orderID int64) (status, orderDate, paymentInstruction string, revision int64) {
		t.Helper()
		var payment sql.NullString
		if err := readDB.QueryRowContext(ctx, `select status, order_date::text, payment_instruction, revision
			from public.versioned_orders where order_id = $1`, orderID).Scan(&status, &orderDate, &payment, &revision); err != nil {
			t.Fatalf("independent read of order %d: %v", orderID, err)
		}
		if payment.Valid {
			paymentInstruction = payment.String
		}
		return
	}
	readLines := func() string {
		t.Helper()
		var rows string
		if err := readDB.QueryRowContext(ctx, `select coalesce(string_agg(
			order_line_id::text || ':' || order_id::text || ':' || quantity::text || ':' || coalesce(amount::text, ''),
			',' order by order_line_id), '') from public.versioned_order_lines`).Scan(&rows); err != nil {
			t.Fatalf("independent read of lines: %v", err)
		}
		return rows
	}
	initialLines := readLines()

	t.Run("a matching business version is written once and the version advances", func(t *testing.T) {
		version := "7"
		result, err := invoke(Request{
			Application: versionTestApplication,
			Pattern:     versionTestPattern,
			Capability:  versionTestUpdate,
			Inputs: map[string]string{
				"order_id": "9001", "status": "closed",
				"expected:status": "open",
			},
			ExpectedVersion: &version,
		})
		if err != nil {
			t.Fatalf("the versioned update failed: %v", err)
		}
		if result.Persistence != PersistenceResourceObserved {
			t.Fatalf("persistence=%q, expected the observer to see the row", result.Persistence)
		}
		status, orderDate, payment, revision := readOrder(9001)
		if status != "closed" || orderDate != "2026-12-07" || payment != "" || revision != 8 {
			t.Fatalf("9001 after the write: status=%q orderDate=%q payment=%q revision=%d", status, orderDate, payment, revision)
		}
		status, orderDate, payment, revision = readOrder(9002)
		if status != "open" || orderDate != "2026-12-07" || payment != "PAY-9002" || revision != 3 {
			t.Fatalf("9002 changed though it was outside the write: status=%q orderDate=%q payment=%q revision=%d", status, orderDate, payment, revision)
		}
		if got := readLines(); got != initialLines {
			t.Fatalf("detail rows changed though the command named no detail row: got=%q", got)
		}
	})

	t.Run("a failed save says whether it was refused, failed or unknown", func(t *testing.T) {
		install := func(statement string) {
			t.Helper()
			if _, err := writeDB.ExecContext(ctx, `drop trigger if exists fail_save on public.versioned_orders;
				create or replace function public.fail_save() returns trigger language plpgsql as $$
				begin raise exception 'synthetic' using errcode = tg_argv[0]; end $$;`+statement); err != nil {
				t.Fatal(err)
			}
		}
		t.Cleanup(func() { _, _ = writeDB.ExecContext(ctx, `drop function if exists public.fail_save() cascade`) })
		const statement = `create trigger fail_save before update on public.versioned_orders for each row execute function public.fail_save('%s')`
		const commit = `create constraint trigger fail_save after update on public.versioned_orders deferrable initially deferred for each row execute function public.fail_save('%s')`
		direct := PostgresDataExecutor{World: world, Store: store}
		denied := direct
		denied.ConfirmInTransaction = func(context.Context, *sql.Tx, Request) error {
			return &ExecutionError{Code: "COMMAND_UNAUTHORIZED", Message: "revoked"}
		}
		unreadable := direct
		unreadable.ConfirmInTransaction = func(ctx context.Context, tx *sql.Tx, _ Request) error {
			_, err := tx.ExecContext(ctx, `do $$ begin raise exception 'synthetic' using errcode = '55P03'; end $$`)
			return err
		}
		replaced := direct
		replaced.Saver = saveunit.NewSaver(saveunit.WithStore(store), saveunit.WithUnitOfWork(store.UnitOfWork()), saveunit.WithWorld(WorldSemantics{World: world}))
		for _, c := range []struct {
			name, trigger, version string
			executor               Executor
			code                   string
			kind                   failure.Kind
			retry                  failure.RetryPolicy
			amount                 string // line 9103, written only by writesFirst
		}{
			{"stale version", "", "4", direct, "COMMAND_RESOURCE_CONFLICT", failure.BusinessRejection, failure.NotRetryable, "300"},
			{"denied in the transaction", "", "5", denied, "COMMAND_UNAUTHORIZED", failure.BusinessRejection, failure.NotRetryable, "300"},
			{"permission unreadable", "", "5", unreadable, "COMMAND_TRANSACTION_BEGIN_FAILED", failure.TechnicalFailure, failure.Retryable, "300"},
			{"unnamed integrity error", fmt.Sprintf(statement, "23000"), "5", direct, "COMMAND_EXECUTION_FAILED", failure.TechnicalFailure, failure.Retryable, "300"},
			{"written before the check failed", "", "5", writesFirst{writeDB, unreadable}, "COMMAND_EXECUTION_FAILED", failure.TechnicalFailure, failure.Retryable, "301"},
			{"foreign key", fmt.Sprintf(statement, "23503"), "5", direct, "COMMAND_BUSINESS_DENIED", failure.BusinessRejection, failure.NotRetryable, "300"},
			{"check", fmt.Sprintf(statement, "23514"), "5", direct, "COMMAND_BUSINESS_DENIED", failure.BusinessRejection, failure.NotRetryable, "300"},
			{"serialization", fmt.Sprintf(statement, "40001"), "5", direct, "COMMAND_EXECUTION_FAILED", failure.TechnicalFailure, failure.Retryable, "300"},
			{"lock not available", fmt.Sprintf(statement, "55P03"), "5", direct, "COMMAND_EXECUTION_FAILED", failure.TechnicalFailure, failure.Retryable, "300"},
			{"foreign key at commit", fmt.Sprintf(commit, "23503"), "5", direct, "COMMAND_EXECUTION_FAILED", failure.TechnicalFailure, failure.LookupFirst, "300"},
			{"replaced saver", "", "4", replaced, "COMMAND_EXECUTION_FAILED", failure.TechnicalFailure, failure.Retryable, "300"},
			{"written before the conflict", "", "4", writesFirst{writeDB, direct}, "COMMAND_EXECUTION_FAILED", failure.TechnicalFailure, failure.Retryable, "301"},
			{"written before the denial", "", "5", writesFirst{writeDB, denied}, "COMMAND_EXECUTION_FAILED", failure.TechnicalFailure, failure.Retryable, "301"},
		} {
			install(c.trigger)
			if _, err := writeDB.ExecContext(ctx, `update public.versioned_order_lines set amount = 300 where order_line_id = 9103`); err != nil {
				t.Fatal(err)
			}
			failing := invoker
			failing.Executor = c.executor
			_, err := failing.Invoke(ctx, Request{
				Application: versionTestApplication, Pattern: versionTestPattern, Capability: versionTestUpdate,
				Inputs:          map[string]string{"order_id": "9003", "status": "closed", "expected:status": "open"},
				ExpectedVersion: &c.version,
			})
			var got *ExecutionError
			if !errors.As(err, &got) || got.Code != c.code || got.Kind() != c.kind || got.Retryable() != c.retry {
				t.Errorf("%s: err=%v, want %s %s %s", c.name, err, c.code, c.kind, c.retry)
			}
			if status, _, _, revision := readOrder(9003); status != "open" || revision != 5 {
				t.Errorf("%s changed 9003: status=%q revision=%d", c.name, status, revision)
			}
			if lines := readLines(); !strings.HasSuffix(lines, ":"+c.amount) {
				t.Errorf("%s: lines %s, want 9103 amount %s", c.name, lines, c.amount)
			}
		}
		install("")
		if _, err := writeDB.ExecContext(ctx, `update public.versioned_order_lines set amount = 300 where order_line_id = 9103`); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("the same old version from a second actor is a conflict with no write", func(t *testing.T) {
		version := "7"
		_, err := invoke(Request{
			Application: versionTestApplication,
			Pattern:     versionTestPattern,
			Capability:  versionTestUpdate,
			Inputs: map[string]string{
				"order_id": "9001", "status": "reopened",
				"expected:status": "closed",
			},
			ExpectedVersion: &version,
		})
		var conflict *saveunit.ExpectedStateConflict
		if !errors.As(err, &conflict) {
			t.Fatalf("err=%v, expected SAVE_EXPECTED_STATE_CONFLICT", err)
		}
		if conflict.FailureCode() != "SAVE_EXPECTED_STATE_CONFLICT" {
			t.Fatalf("failure code=%s", conflict.FailureCode())
		}
		status, _, _, revision := readOrder(9001)
		if status != "closed" || revision != 8 {
			t.Fatalf("a stale version changed 9001: status=%q revision=%d", status, revision)
		}
		if got := readLines(); got != initialLines {
			t.Fatalf("a stale version wrote detail rows: got=%q", got)
		}
	})

	t.Run("an update that states no version is refused before the write", func(t *testing.T) {
		_, err := invoke(Request{
			Application: versionTestApplication,
			Pattern:     versionTestPattern,
			Capability:  versionTestUpdate,
			Inputs: map[string]string{
				"order_id": "9002", "status": "closed",
				"expected:status": "open",
			},
		})
		if err == nil || !strings.Contains(err.Error(), "must state the version") {
			t.Fatalf("err=%v, expected a refusal that names the missing business version", err)
		}
		status, _, payment, revision := readOrder(9002)
		if status != "open" || payment != "PAY-9002" || revision != 3 {
			t.Fatalf("refused update changed 9002: status=%q payment=%q revision=%d", status, payment, revision)
		}
	})

	t.Run("a paid cancel refuses on the read-time NULL state and writes nothing", func(t *testing.T) {
		_, err := invoke(Request{
			Application: versionTestApplication,
			Pattern:     versionTestPattern,
			Capability:  versionTestCancel,
			Inputs: map[string]string{
				"order_id": "9002", "status": "cancelled",
				"expected_version": "3",
			},
			ExpectedState: map[string]*string{
				"payment_instruction": nil,
			},
		})
		var conflict *saveunit.ExpectedStateConflict
		if !errors.As(err, &conflict) {
			t.Fatalf("err=%v, expected the paid row to be a conflict", err)
		}
		status, _, payment, revision := readOrder(9002)
		if status != "open" || payment != "PAY-9002" || revision != 3 {
			t.Fatalf("paid cancel changed 9002: status=%q payment=%q revision=%d", status, payment, revision)
		}
	})

	t.Run("a read-time value expectation refuses a different stored value and then matches", func(t *testing.T) {
		version := "2"
		_, err := invoke(Request{
			Application: versionTestApplication,
			Pattern:     versionTestPattern,
			Capability:  versionTestUpdate,
			Inputs: map[string]string{
				"order_id": "9005", "status": "cancelled",
				"expected:status": "closed",
			},
			ExpectedVersion: &version,
		})
		var conflict *saveunit.ExpectedStateConflict
		if !errors.As(err, &conflict) {
			t.Fatalf("err=%v, expected the mismatched expected state to be a conflict", err)
		}
		status, _, _, revision := readOrder(9005)
		if status != "open" || revision != 2 {
			t.Fatalf("mismatched expectation changed 9005: status=%q revision=%d", status, revision)
		}
		_, err = invoke(Request{
			Application: versionTestApplication,
			Pattern:     versionTestPattern,
			Capability:  versionTestUpdate,
			Inputs: map[string]string{
				"order_id": "9005", "status": "closed",
				"expected:status": "open",
			},
			ExpectedVersion: &version,
		})
		if err != nil {
			t.Fatalf("the matching value expectation failed: %v", err)
		}
		status, _, _, revision = readOrder(9005)
		if status != "closed" || revision != 3 {
			t.Fatalf("9005 after matching expectation: status=%q revision=%d", status, revision)
		}
	})

	t.Run("a cancel whose read-time payment instruction is still NULL succeeds", func(t *testing.T) {
		_, err := invoke(Request{
			Application: versionTestApplication,
			Pattern:     versionTestPattern,
			Capability:  versionTestCancel,
			Inputs: map[string]string{
				"order_id": "9001", "status": "cancelled",
				"expected_version": "8",
			},
			ExpectedState: map[string]*string{
				"payment_instruction": nil,
			},
		})
		if err != nil {
			t.Fatalf("the un-paid cancel failed: %v", err)
		}
		status, _, payment, revision := readOrder(9001)
		if status != "cancelled" || payment != "" || revision != 9 {
			t.Fatalf("9001 after cancel: status=%q payment=%q revision=%d", status, payment, revision)
		}
	})

	t.Run("two actors using the same version produce one success and one conflict", func(t *testing.T) {
		version := "1"
		requests := []Request{
			{Application: versionTestApplication, Pattern: versionTestPattern, Capability: versionTestUpdate,
				Inputs: map[string]string{"order_id": "9004", "status": "won-a", "expected:status": "open"}, ExpectedVersion: &version},
			{Application: versionTestApplication, Pattern: versionTestPattern, Capability: versionTestUpdate,
				Inputs: map[string]string{"order_id": "9004", "status": "won-b", "expected:status": "open"}, ExpectedVersion: &version},
		}
		start := make(chan struct{})
		errorsByActor := make([]error, len(requests))
		var wg sync.WaitGroup
		for i := range requests {
			wg.Add(1)
			go func(index int) {
				defer wg.Done()
				<-start
				_, errorsByActor[index] = invoke(requests[index])
			}(i)
		}
		close(start)
		wg.Wait()

		successes, conflicts := 0, 0
		for i, err := range errorsByActor {
			if err == nil {
				successes++
				continue
			}
			var conflict *saveunit.ExpectedStateConflict
			if errors.As(err, &conflict) {
				conflicts++
				continue
			}
			t.Fatalf("actor %d failed with a non-conflict error: %v", i+1, err)
		}
		if successes != 1 || conflicts != 1 {
			t.Fatalf("successes=%d conflicts=%d, want 1/1", successes, conflicts)
		}
		status, _, _, revision := readOrder(9004)
		if revision != 2 || (status != "won-a" && status != "won-b") {
			t.Fatalf("9004 after the pair: status=%q revision=%d", status, revision)
		}
		// Neither losing actor may have written a status of its own.
	})

	t.Run("an unauthorized actor cannot write the versioned row", func(t *testing.T) {
		denied := invoker
		denied.Authorizer = AllowListAuthorizer{versionTestCancel} // update is not allowed here
		version := "5"
		_, err := denied.Invoke(ctx, Request{
			Application:     versionTestApplication,
			Pattern:         versionTestPattern,
			Capability:      versionTestUpdate,
			Inputs:          map[string]string{"order_id": "9003", "status": "closed", "expected:status": "open"},
			ExpectedVersion: &version,
		})
		var execution *ExecutionError
		if !errors.As(err, &execution) || execution.Code != "COMMAND_UNAUTHORIZED" {
			t.Fatalf("err=%v, expected COMMAND_UNAUTHORIZED before any write", err)
		}
		status, _, payment, revision := readOrder(9003)
		if status != "open" || payment != "" || revision != 5 {
			t.Fatalf("denied update changed 9003: status=%q payment=%q revision=%d", status, payment, revision)
		}
	})

	t.Run("a create starts the business version at one", func(t *testing.T) {
		_, err := invoke(Request{
			Application: versionTestApplication,
			Pattern:     versionTestPattern,
			Capability:  versionTestCreate,
			Inputs: map[string]string{
				"order_id":   "9006",
				"status":     "open",
				"order_date": "2026-12-07",
			},
		})
		if err != nil {
			t.Fatalf("the versioned create failed: %v", err)
		}
		status, orderDate, payment, revision := readOrder(9006)
		if status != "open" || orderDate != "2026-12-07" || payment != "" || revision != 1 {
			t.Fatalf("9006 after create: status=%q orderDate=%q payment=%q revision=%d", status, orderDate, payment, revision)
		}
	})

	// Rows 9011 to 9015 belong to the delete cases only.
	if _, err := writeDB.ExecContext(ctx, `insert into public.versioned_orders
		(order_id, status, order_date, payment_instruction, revision) values
		(9011, 'open', '2026-12-07', null, 4),
		(9012, 'open', '2026-12-07', 'PAY-9012', 4),
		(9013, 'open', '2026-12-07', null, 4),
		(9014, 'open', '2026-12-07', null, 4),
		(9015, 'open', '2026-12-07', null, 4)`); err != nil {
		t.Fatalf("seed the delete rows: %v", err)
	}
	allOrders := func() string {
		t.Helper()
		var rows string
		if err := readDB.QueryRowContext(ctx, `select coalesce(string_agg(order_id::text || ':' || status || ':' ||
			coalesce(payment_instruction, 'NULL') || ':' || revision::text, ',' order by order_id), '')
			from public.versioned_orders`).Scan(&rows); err != nil {
			t.Fatalf("independent read of all orders: %v", err)
		}
		return rows
	}
	remove := func(by Invoker, state map[string]*string, inputs ...string) error {
		request := Request{Application: versionTestApplication, Pattern: versionTestPattern,
			Capability: versionTestDelete, Inputs: map[string]string{}, ExpectedState: state}
		for i := 0; i < len(inputs); i += 2 {
			request.Inputs[inputs[i]] = inputs[i+1]
		}
		_, err := by.Invoke(ctx, request)
		return err
	}
	if _, err := writeDB.ExecContext(ctx, `update public.versioned_orders
		set status = 'changed-by-another', revision = 5 where order_id = 9011`); err != nil {
		t.Fatalf("advance 9011 as another actor: %v", err)
	}
	deniedDelete := invoker
	deniedDelete.Authorizer = AllowListAuthorizer{versionTestUpdate}
	isConflict := func(err error) bool {
		var conflict *saveunit.ExpectedStateConflict
		return errors.As(err, &conflict)
	}
	hasCode := func(code string) func(error) bool {
		return func(err error) bool {
			var execution *ExecutionError
			return errors.As(err, &execution) && execution.Code == code
		}
	}
	for _, refusal := range []struct {
		name   string
		by     Invoker
		state  map[string]*string
		inputs []string
		want   func(error) bool
	}{
		{"the version read before another actor's change", invoker, nil, []string{"order_id", "9011", "expected_version", "4"}, isConflict},
		{"a value that is no longer stored", invoker, nil, []string{"order_id", "9011", "expected_version", "5", "expected:status", "open"}, isConflict},
		{"an instruction expected NULL that is present", invoker, map[string]*string{"payment_instruction": nil},
			[]string{"order_id", "9012", "expected_version", "4"}, isConflict},
		{"a versioned row that does not exist", invoker, nil, []string{"order_id", "9099", "expected_version", "4"}, func(err error) bool {
			var conflict *saveunit.ExpectedStateConflict
			return errors.As(err, &conflict) && conflict.Missing
		}},
		{"the key alone", invoker, nil, []string{"order_id", "9012"}, hasCode("INVALID_COMMAND_INPUT")},
		{"a value without the version", invoker, nil, []string{"order_id", "9012", "expected:status", "open"}, hasCode("INVALID_COMMAND_INPUT")},
		{"a version that is not a counter", invoker, nil, []string{"order_id", "9012", "expected_version", "four"}, hasCode("INVALID_COMMAND_INPUT")},
		{"an actor without permission", deniedDelete, nil, []string{"order_id", "9012", "expected_version", "4"}, hasCode("COMMAND_UNAUTHORIZED")},
	} {
		t.Run("a delete is refused and removes nothing: "+refusal.name, func(t *testing.T) {
			before := allOrders()
			if err := remove(refusal.by, refusal.state, refusal.inputs...); !refusal.want(err) {
				t.Fatalf("err=%v", err)
			}
			if after := allOrders(); after != before {
				t.Fatalf("a refused delete changed the table:\nbefore %s\nafter  %s", before, after)
			}
		})
	}
	for _, accepted := range []struct {
		name, row string
		state     map[string]*string
		inputs    []string
	}{
		{"the current version", "9012:open:PAY-9012:4", nil, []string{"order_id", "9012", "expected_version", "4"}},
		{"the current version and a NULL instruction", "9013:open:NULL:4", map[string]*string{"payment_instruction": nil},
			[]string{"order_id", "9013", "expected_version", "4"}},
		{"the version read after another actor's change", "9011:changed-by-another:NULL:5", nil, []string{"order_id", "9011", "expected_version", "5"}},
	} {
		t.Run("a delete removes only its row: "+accepted.name, func(t *testing.T) {
			before := allOrders()
			if err := remove(invoker, accepted.state, accepted.inputs...); err != nil {
				t.Fatalf("the delete failed: %v", err)
			}
			want := strings.Replace(","+before, ","+accepted.row, "", 1)
			if after := "," + allOrders(); after != want || len(want) == len(before)+1 {
				t.Fatalf("rows after the delete:\nwant %s\ngot  %s", want, after)
			}
		})
	}
	t.Run("a delete that waits for another actor's update compares the committed version", func(t *testing.T) {
		tx, err := writeDB.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback() }()
		if _, err := tx.ExecContext(ctx, `update public.versioned_orders set revision = 5 where order_id = 9014`); err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { done <- remove(invoker, nil, "order_id", "9014", "expected_version", "4") }()
		waiting := false
		for i := 0; i < 200 && !waiting; i++ {
			if err := readDB.QueryRowContext(ctx, `select exists(select 1 from pg_stat_activity
				where datname = current_database() and wait_event_type = 'Lock' and query like 'delete from %versioned_orders%')`).Scan(&waiting); err != nil {
				t.Fatal(err)
			}
			time.Sleep(25 * time.Millisecond)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		if err := <-done; !waiting || !isConflict(err) {
			t.Fatalf("waiting=%v err=%v, want a delete that waited and then conflicted", waiting, err)
		}
		if _, _, _, revision := readOrder(9014); revision != 5 {
			t.Fatalf("9014 revision=%d, want the other actor's 5", revision)
		}
	})

	t.Run("a guarded header save confirms the permission, then locks the header, then compares the lines", func(t *testing.T) {
		guardedWorld := loadVersionedStoreWorld(t)
		for n := range guardedWorld.Semantics {
			for c := range guardedWorld.Semantics[n].Capabilities {
				if capability := &guardedWorld.Semantics[n].Capabilities[c]; capability.ID == versionTestUpdate {
					capability.DetailGuard = semantic.DetailGuardDigest
				}
			}
			for d := range guardedWorld.Semantics[n].Data {
				for r := range guardedWorld.Semantics[n].Data[d].Relations {
					if relation := &guardedWorld.Semantics[n].Data[d].Relations[r]; relation.ID == "sales.order.lines" {
						relation.Keys = []semantic.RelationKey{{SourceAttribute: "sales.order.order_id", TargetAttribute: "sales.order_line.order_id"}}
					}
				}
			}
		}
		guardedMappings := append([]saveunit.PostgresStoreMapping(nil), mappings...)
		for i := range guardedMappings {
			if guardedMappings[i].Mapping.SemanticData == "sales.order_line" {
				guardedMappings[i].Mapping.Table = "public.versioned_order_lines"
			}
		}
		// The connection is named so that a wait is attributed to this save, and the
		// second store's connections come with a raised default isolation.
		open := func(key, value string) *saveunit.PostgresStore {
			t.Helper()
			parsed, err := url.Parse(dsn)
			if err != nil {
				t.Fatal("the DSN is not a URL")
			}
			query := parsed.Query()
			query.Set(key, value)
			parsed.RawQuery = query.Encode()
			db, err := sql.Open("pgx", parsed.String())
			if err != nil {
				t.Fatal("cannot open the named connection")
			}
			t.Cleanup(func() { _ = db.Close() })
			store, err := saveunit.NewPostgresStore(db, WorldSemantics{World: guardedWorld}, guardedMappings)
			if err != nil {
				t.Fatal(err)
			}
			return store
		}
		saving, raised := open("application_name", "guarded-save"), open("default_transaction_isolation", "repeatable read")
		if _, err := writeDB.ExecContext(ctx, `insert into public.versioned_orders (order_id, status, order_date, payment_instruction, revision) values
			(9030, 'open', '2026-12-07', null, 1), (9031, 'permission', '2026-12-07', null, 1)`); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			_, _ = writeDB.ExecContext(ctx, `delete from public.versioned_order_lines where order_id = 9030`)
			_, _ = writeDB.ExecContext(ctx, `delete from public.versioned_orders where order_id in (9030, 9031)`)
		})
		seed := func() {
			t.Helper()
			if _, err := writeDB.ExecContext(ctx, `delete from public.versioned_order_lines where order_id = 9030;
				insert into public.versioned_order_lines (order_line_id, order_id, quantity, amount) values (9131, 9030, 1, 10), (9132, 9030, 1, 20);
				update public.versioned_orders set status = 'open', revision = 1 where order_id = 9030;
				update public.versioned_order_lines set amount = 300 where order_line_id = 9103`); err != nil {
				t.Fatal(err)
			}
		}
		// Row 9031 stands for the permission row the confirmation locks.
		confirm := func(ctx context.Context, tx *sql.Tx, _ Request) error {
			_, err := tx.ExecContext(ctx, `select 1 from public.versioned_orders where order_id = 9031 for update`)
			return err
		}
		plain := PostgresDataExecutor{World: guardedWorld, Store: saving}
		confirmed, raisedConfirmed, replaced := plain, plain, plain
		confirmed.ConfirmInTransaction = confirm
		raisedConfirmed.Store = raised
		raisedConfirmed.ConfirmInTransaction = func(context.Context, *sql.Tx, Request) error {
			t.Error("the permission was confirmed in a transaction the save cannot use")
			return nil
		}
		replaced.Saver = saveunit.NewSaver(saveunit.WithStore(saving), saveunit.WithUnitOfWork(saving.UnitOfWork()), saveunit.WithWorld(WorldSemantics{World: guardedWorld}))
		save := func(executor Executor, digest string) error {
			guarded := invoker
			guarded.World, guarded.Executor, guarded.PersistenceObserver = guardedWorld, executor, nil
			version := "1"
			_, err := guarded.Invoke(ctx, Request{
				Application: versionTestApplication, Pattern: versionTestPattern, Capability: versionTestUpdate,
				Inputs:          map[string]string{"order_id": "9030", "status": "closed", "expected:status": "open"},
				ExpectedVersion: &version, DetailDigest: digest,
			})
			return err
		}
		for _, c := range []struct {
			name, change, code string
			executor           Executor
			noDigest           bool
		}{
			{"unchanged", "", "", plain, false},
			{"unchanged, confirmed", "", "", confirmed, false},
			{"line removed", `delete from public.versioned_order_lines where order_line_id = 9131`, "COMMAND_RESOURCE_CONFLICT", confirmed, false},
			{"line removed, after an earlier write", `delete from public.versioned_order_lines where order_line_id = 9131`, "COMMAND_EXECUTION_FAILED", writesFirst{writeDB, plain}, false},
			{"raised isolation", "", "COMMAND_TRANSACTION_BEGIN_FAILED", PostgresDataExecutor{World: guardedWorld, Store: raised}, false},
			{"raised isolation, confirmed", "", "COMMAND_TRANSACTION_BEGIN_FAILED", raisedConfirmed, false},
			{"no digest", "", "INVALID_COMMAND_INPUT", plain, true},
			{"replaced saver", "", "UNDECLARED_COMMAND_EFFECT", replaced, false},
		} {
			seed()
			digest, err := saving.ReadDetailDigest(ctx, saveunit.DetailSetRef{Relation: "sales.order.lines", Target: "sales.order_line", Parent: "sales.order", ParentKey: "order_id=9030"})
			if err != nil {
				t.Fatal(err)
			}
			if c.noDigest {
				digest = ""
			}
			if c.change != "" {
				if _, err := writeDB.ExecContext(ctx, c.change); err != nil {
					t.Fatal(err)
				}
			}
			err = save(c.executor, digest)
			var got *ExecutionError
			code, want := "", "open"
			if errors.As(err, &got) {
				code = got.Code
			}
			if c.code == "" {
				want = "closed"
			}
			if status, _, _, _ := readOrder(9030); code != c.code || (err == nil) != (c.code == "") || status != want {
				t.Errorf("%s: err=%v status=%s, want %q and %s", c.name, err, status, c.code, want)
			}
		}

		// While the save waits for the permission row it holds no lock on the
		// header, so a writer that takes header then permission cannot deadlock it.
		seed()
		digest, err := saving.ReadDetailDigest(ctx, saveunit.DetailSetRef{Relation: "sales.order.lines", Target: "sales.order_line", Parent: "sales.order", ParentKey: "order_id=9030"})
		if err != nil {
			t.Fatal(err)
		}
		writer, err := writeDB.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = writer.Rollback() }()
		if _, err := writer.ExecContext(ctx, `select 1 from public.versioned_orders where order_id = 9031 for update`); err != nil {
			t.Fatal(err)
		}
		done := make(chan error, 1)
		go func() { done <- save(confirmed, digest) }()
		waiting := false
		for i := 0; i < 200 && !waiting; i++ {
			if err := readDB.QueryRowContext(ctx, `select exists(select 1 from pg_stat_activity where application_name = 'guarded-save' and wait_event_type = 'Lock')`).Scan(&waiting); err != nil {
				t.Fatal(err)
			}
			time.Sleep(25 * time.Millisecond)
		}
		if !waiting {
			t.Fatal("the save never waited for the permission row")
		}
		if _, err := writer.ExecContext(ctx, `select 1 from public.versioned_orders where order_id = 9030 for update nowait`); err != nil {
			t.Fatalf("the save locked the header before the permission: %v", err)
		}
		if _, err := writer.ExecContext(ctx, `delete from public.versioned_order_lines where order_line_id = 9131`); err != nil {
			t.Fatal(err)
		}
		if err := writer.Commit(); err != nil {
			t.Fatal(err)
		}
		err = <-done
		var got *ExecutionError
		if !errors.As(err, &got) || got.Code != "COMMAND_RESOURCE_CONFLICT" {
			t.Fatalf("err=%v, want the change made while it waited to conflict", err)
		}
		if status, _, _, revision := readOrder(9030); status != "open" || revision != 1 {
			t.Fatalf("9030 status=%s revision=%d after a refused save", status, revision)
		}
	})

	t.Run("a failed delete says whether it was refused, failed or unknown", func(t *testing.T) {
		// 9016 is free to go. 9017 is held by a payment. 9018 is stored twice, and
		// only one of the two rows has the version the caller read.
		if _, err := writeDB.ExecContext(ctx, `
			alter table public.versioned_orders drop constraint versioned_orders_pkey;
			insert into public.versioned_orders (order_id, status, order_date, payment_instruction, revision) values
				(9016, 'open', '2026-12-07', null, 4), (9017, 'open', '2026-12-07', null, 4),
				(9018, 'open', '2026-12-07', null, 4), (9018, 'twin', '2026-12-07', null, 6);
			`); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _, _ = writeDB.ExecContext(ctx, `drop function if exists public.fail_delete() cascade`) })
		const now = `create trigger fail_delete before delete on public.versioned_orders for each row execute function public.fail_delete('%s')`
		const atCommit = `create constraint trigger fail_delete after delete on public.versioned_orders deferrable initially deferred for each row execute function public.fail_delete('%s')`
		direct := PostgresDataExecutor{World: world, Store: store}
		denied := direct
		denied.ConfirmInTransaction = func(context.Context, *sql.Tx, Request) error {
			return &ExecutionError{Code: "COMMAND_UNAUTHORIZED", Message: "revoked"}
		}
		for _, c := range []struct {
			name, trigger, order, version string
			executor                      Executor
			code                          string
			kind                          failure.Kind
			retry                         failure.RetryPolicy
		}{
			{"stale version", "", "9016", "3", direct, "COMMAND_RESOURCE_CONFLICT", failure.BusinessRejection, failure.NotRetryable},
			{"no such row", "", "9099", "4", direct, "COMMAND_RESOURCE_CONFLICT", failure.BusinessRejection, failure.NotRetryable},
			{"no version", "", "9016", "", direct, "INVALID_COMMAND_INPUT", failure.BusinessRejection, failure.NotRetryable},
			{"denied in the transaction", "", "9016", "4", denied, "COMMAND_UNAUTHORIZED", failure.BusinessRejection, failure.NotRetryable},
			{"two stored rows", "", "9018", "4", direct, "COMMAND_BUSINESS_DENIED", failure.BusinessRejection, failure.NotRetryable},
			{"restricted by a reference", "23503", "9017", "4", direct, "COMMAND_BUSINESS_DENIED", failure.BusinessRejection, failure.NotRetryable},
			{"restricted, as PostgreSQL 18 reports it", "23001", "9017", "4", direct, "COMMAND_BUSINESS_DENIED", failure.BusinessRejection, failure.NotRetryable},
			{"serialization", "40001", "9016", "4", direct, "COMMAND_EXECUTION_FAILED", failure.TechnicalFailure, failure.Retryable},
			{"deadlock", "40P01", "9016", "4", direct, "COMMAND_EXECUTION_FAILED", failure.TechnicalFailure, failure.Retryable},
			{"an error nobody classified", "XX000", "9016", "4", direct, "COMMAND_EXECUTION_FAILED", failure.TechnicalFailure, failure.Retryable},
			{"reference checked at commit", "commit 23503", "9016", "4", direct, "COMMAND_EXECUTION_FAILED", failure.TechnicalFailure, failure.LookupFirst},
			{"written before the conflict", "", "9016", "3", writesFirst{writeDB, direct}, "COMMAND_EXECUTION_FAILED", failure.TechnicalFailure, failure.Retryable},
		} {
			statement := ""
			if code, commit := strings.CutPrefix(c.trigger, "commit "); commit {
				statement = fmt.Sprintf(atCommit, code)
			} else if c.trigger != "" {
				statement = fmt.Sprintf(now, c.trigger)
			}
			if _, err := writeDB.ExecContext(ctx, `drop trigger if exists fail_delete on public.versioned_orders;
				create or replace function public.fail_delete() returns trigger language plpgsql as $$
				begin raise exception 'synthetic' using errcode = tg_argv[0]; end $$;`+statement); err != nil {
				t.Fatal(err)
			}
			failing := invoker
			failing.Executor = c.executor
			inputs := []string{"order_id", c.order}
			if c.version != "" {
				inputs = append(inputs, "expected_version", c.version)
			}
			before := allOrders()
			err := remove(failing, nil, inputs...)
			var got *ExecutionError
			if !errors.As(err, &got) || got.Code != c.code || got.Kind() != c.kind || got.Retryable() != c.retry {
				if got != nil {
					t.Errorf("%s: %s %s %s", c.name, got.Code, got.Kind(), got.Retryable())
				}
				t.Errorf("%s: err=%v, want %s %s %s", c.name, err, c.code, c.kind, c.retry)
			}
			if after := allOrders(); after != before {
				t.Errorf("%s changed the orders:\nbefore %s\nafter  %s", c.name, before, after)
			}
		}
		// A real reference, not a raised code.
		if _, err := writeDB.ExecContext(ctx, `drop trigger if exists fail_delete on public.versioned_orders;
			delete from public.versioned_orders where order_id = 9018;
			alter table public.versioned_orders add constraint versioned_orders_pkey primary key (order_id);
			create table public.versioned_payments (order_id bigint references public.versioned_orders (order_id) on delete restrict);
			insert into public.versioned_payments values (9017)`); err != nil {
			t.Fatal(err)
		}
		defer func() { _, _ = writeDB.ExecContext(ctx, `drop table public.versioned_payments`) }()
		before := allOrders()
		var got *ExecutionError
		if err := remove(invoker, nil, "order_id", "9017", "expected_version", "4"); !errors.As(err, &got) || got.Code != "COMMAND_BUSINESS_DENIED" || got.Retryable() != failure.NotRetryable || allOrders() != before {
			t.Errorf("a payment that restricts the delete: err=%v", err)
		}
		if err := remove(invoker, nil, "order_id", "9016", "expected_version", "4"); err != nil || allOrders() == before {
			t.Errorf("the free order was not deleted: %v", err)
		}
	})

	// The rows other than the target remain at their seed values. This is the
	// independent observation the final report relies on, not an in-test
	// comparison of expected values.
	if status, _, payment, revision := readOrder(9003); status != "open" || payment != "" || revision != 5 {
		t.Fatalf("9003 changed: status=%q payment=%q revision=%d", status, payment, revision)
	}
}

// loadVersionedStoreWorld copies the public X-TEA example and adds the narrow
// declarations this test needs: a business version attribute, a nullable payment
// instruction, their persistence columns, and two explicitly named commands.
func loadVersionedStoreWorld(t *testing.T) ir.World {
	t.Helper()
	_, filename, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate the test file")
	}
	source := filepath.Clean(filepath.Join(filepath.Dir(filename), "..", "..", "examples", "xtea-lowcode"))
	target := t.TempDir()
	if err := os.CopyFS(target, os.DirFS(source)); err != nil {
		t.Fatalf("copy the X-TEA example workspace: %v", err)
	}

	semanticPath := filepath.Join(target, "semantic", "sales", "order.tei")
	semantic, err := os.ReadFile(semanticPath)
	if err != nil {
		t.Fatalf("read the example semantic source: %v", err)
	}
	semanticText := string(semantic)
	// The example's open-month period requires a business date input. This
	// test isolates the store preconditions, so it removes the period rather
	// than adding an unrelated date field to the update.
	if start := strings.Index(semanticText, "period sales.month {"); start >= 0 {
		if end := strings.Index(semanticText[start:], "\ncapability close_period {"); end >= 0 {
			semanticText = semanticText[:start] + semanticText[start+end:]
		}
	}
	const anchor = "    attribute orderDate type std.date display \"受注日\"\n"
	if !strings.Contains(semanticText, anchor) {
		t.Fatalf("the example semantic source no longer has the anchor attribute")
	}
	semanticText = strings.Replace(semanticText, anchor, anchor+
		"    attribute revision type std.integer\n"+
		"    attribute paymentInstruction type std.text\n", 1)
	semantic = []byte(semanticText)
	semantic = append(semantic, []byte(`
capability update_order_status {
    input order_id std.identifier
    input status std.code
    outcome updated sales.order
    effect update sales.order
}

capability cancel_order_status {
    input order_id std.identifier
    input status std.code
    outcome cancelled sales.order
    effect update sales.order
}

capability create_order_versioned {
    input order_id std.identifier
    input status std.code
    input order_date std.date
    outcome created sales.order
    effect create sales.order
}

capability delete_order_versioned {
    input order_id std.identifier
    outcome deleted sales.order
    effect delete sales.order
}
`)...)
	if err := os.WriteFile(semanticPath, semantic, 0o644); err != nil {
		t.Fatalf("write the semantic source: %v", err)
	}

	persistencePath := filepath.Join(target, "databases", "sales-core", "persistence", "order.tei")
	persistence := "persist sales_core.order {\n" +
		"    database sales_core\n" +
		"    semantic sales.order\n" +
		"    table public.versioned_orders\n" +
		"\n" +
		"    column sales.order.order_id -> order_id storage int64 required\n" +
		"    column sales.order.status -> status storage varchar required\n" +
		"    column sales.order.order_date -> order_date storage date required\n" +
		"    column sales.order.payment_instruction -> payment_instruction storage text optional\n" +
		"    column sales.order.revision -> revision storage int64 required\n" +
		"\n" +
		"    version sales.order.revision\n" +
		"    primary-key sales.order.order_id\n" +
		"}\n"
	if err := os.WriteFile(persistencePath, []byte(persistence), 0o644); err != nil {
		t.Fatalf("write the persistence mapping: %v", err)
	}

	patternPath := filepath.Join(target, "applications", "order-entry", "patterns", "order-versioned.tei")
	pattern := "pattern order_entry.order_versioned record {\n" +
		"    data sales.order\n" +
		"    interaction {\n" +
		"        item sales.order.order_id\n" +
		"        item sales.order.status\n" +
		"        item sales.order.order_date\n" +
		"        command sales.update_order_status {\n" +
		"            input order_id sales.order.order_id\n" +
		"            input status sales.order.status\n" +
		"        }\n" +
		"        command sales.cancel_order_status {\n" +
		"            input order_id sales.order.order_id\n" +
		"            input status sales.order.status\n" +
		"        }\n" +
		"        command sales.create_order_versioned {\n" +
		"            input order_id sales.order.order_id\n" +
		"            input status sales.order.status\n" +
		"            input order_date sales.order.order_date\n" +
		"        }\n" +
		"        command sales.delete_order_versioned {\n" +
		"            input order_id sales.order.order_id\n" +
		"        }\n" +
		"    }\n" +
		"}\n"
	if err := os.WriteFile(patternPath, []byte(pattern), 0o644); err != nil {
		t.Fatalf("write the command pattern: %v", err)
	}

	loaded, err := workspace.Load(target)
	if err != nil {
		t.Fatalf("load the versioned workspace: %v", err)
	}
	if diagnostics := validation.Validate(loaded.World); validation.HasErrors(diagnostics) {
		t.Fatalf("the versioned workspace is invalid: %+v", diagnostics)
	}
	return loaded.World
}
