package studiohost_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"tei/internal/driver"
	"tei/internal/operations"
	"tei/internal/realization"
	"tei/internal/semantic/capabilityinvoke"
	"tei/internal/standardadapter"
	"tei/internal/studiohost"
	"tei/internal/workspace"
)

// This is the END-TO-END evidence the long-running goal asks for: the Studio
// entrance a screen calls, through the driver chain a CLI also uses, into a real
// PostgreSQL database, using a copy of the reference workspace's declarations.
// The unmodified fixture cannot run ExecuteDerivedOperation: sales.order has two
// persistence targets, so no write scope can be derived (issue #8872,
// https://github.com/hat47x/tei-platform/issues/8872). To test the update entrance
// this test uses a copy without that ambiguity (see executionWorkspaceRoot).
//
// Every earlier piece was tested on its own:
//   - standardadapter wrote rows (SQLite, then real PostgreSQL);
//   - driver.Resolver.InvokeCapability reached the adapter;
//   - studiohost.ExecuteDerivedOperation refused and ran against a stand-in.
//
// None of them proved the three hold TOGETHER. A test that only exercises the
// pieces in isolation cannot notice an entrance that resolves a different
// binding than the adapter writes, or an outcome vocabulary that the entrance
// echoes but the contract rejects. This test starts at the entrance and ends at
// a row in PostgreSQL.
//
// It is opt-in: it creates and drops public.orders in the named database.

func referenceWorkspaceRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "..", "reference", "standard-crud", "workspace"))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// executionWorkspaceRoot copies the standard-crud negative fixture and edits the
// copy into a workspace a write can run against. The fixture itself stays the
// negative it documents: it stores sales.order in two databases (the second is a
// write-only archive) and declares no Contract, so no update scope can derive.
// The copy drops the archive alias and requires a Contract that writes only the
// attributes this test updates.
func executionWorkspaceRoot(t *testing.T) string {
	t.Helper()
	src := referenceWorkspaceRoot(t)
	dst := filepath.Join(t.TempDir(), "workspace")
	err := filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
	if err != nil {
		t.Fatalf("copy fixture: %v", err)
	}

	appPath := filepath.Join(dst, "applications", "ledger", "application.tei")
	raw, err := os.ReadFile(appPath)
	if err != nil {
		t.Fatal(err)
	}
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	archive := "\n    database archive {\n        target sales_archive\n        access write\n    }\n"
	salesAccess := "        target sales_core\n        access read-write\n"
	if strings.Count(text, archive) != 1 || strings.Count(text, salesAccess) != 1 {
		t.Fatalf("the fixture's ledger application no longer has the shape this test edits:\n%s", text)
	}
	text = strings.Replace(text, archive, "", 1)
	text = strings.Replace(text, salesAccess,
		salesAccess+"        requires {\n            contract sales_core.order ^1\n        }\n", 1)
	if err := os.WriteFile(appPath, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}

	contracts := filepath.Join(dst, "databases", "sales-core", "contracts")
	if err := os.MkdirAll(contracts, 0o755); err != nil {
		t.Fatal(err)
	}
	contract := "contract sales_core.order v1.0 {\n    write sales.order.status\n}\n"
	if err := os.WriteFile(filepath.Join(contracts, "order.tei"), []byte(contract), 0o644); err != nil {
		t.Fatal(err)
	}
	return dst
}

// Check the two fixture meanings without PostgreSQL credentials. The real
// database test below additionally observes the effect through the Studio entrance.
func TestExecutionWorkspaceDerivesOnlyTheDeclaredStatusWrite(t *testing.T) {
	const application = "ledger"
	const operation = "ledger.update.sales.order"
	original := referenceWorkspaceRoot(t)
	appPath := filepath.Join(original, "applications", "ledger", "application.tei")
	before, err := os.ReadFile(appPath)
	if err != nil {
		t.Fatal(err)
	}
	root := executionWorkspaceRoot(t)
	if root == original {
		t.Fatal("execution workspace must be a separate copy")
	}
	after, err := os.ReadFile(appPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatal("building the execution workspace changed the reference application")
	}

	negative, err := workspace.Load(original)
	if err != nil {
		t.Fatalf("load reference fixture: %v", err)
	}
	if _, err := operations.BuildOperationContract(negative.World, application, operation); err == nil ||
		!strings.Contains(err.Error(), "more than one persistence mapping reachable") {
		t.Fatalf("reference fixture must still refuse ambiguous storage: %v", err)
	}

	execution, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("load execution fixture: %v", err)
	}
	contract, err := operations.BuildOperationContract(execution.World, application, operation)
	if err != nil {
		t.Fatalf("derive execution contract: %v", err)
	}
	scope := contract.UpdateScope
	if scope == nil || !scope.Derived || len(scope.Attributes) != 1 ||
		scope.Attributes[0] != "sales.order.status" {
		t.Fatalf("update scope = %+v, want only sales.order.status", scope)
	}
}

// singleAdapter hands one adapter to every binding, which is what a Host with a
// single writable database composes.
type singleAdapter struct{ adapter *standardadapter.Adapter }

func (s singleAdapter) ResolveAdapter(_ context.Context, _ realization.CustomGoBinding) (capabilityinvoke.Adapter, error) {
	return s.adapter, nil
}

// TestTheStudioEntranceRunsADerivedWriteAgainstRealPostgres is the whole vertical
// slice in one test.
func TestTheStudioEntranceRunsADerivedWriteAgainstRealPostgres(t *testing.T) {
	dsn := os.Getenv("TEI_STUDIO_PG_DSN")
	if dsn == "" {
		t.Skip("end-to-end PostgreSQL evidence unavailable: TEI_STUDIO_PG_DSN unset")
	}
	if os.Getenv("TEI_STUDIO_PG_CONFIRM_ISOLATED") != "tei_studio_e2e" {
		t.Fatal("refusing to create public.orders without the explicit disposable database confirmation")
	}

	// Keep the established parent test name used by the PostgreSQL CI selector.
	// The two cases run sequentially and each creates its own disposable table.
	t.Run("original_fixture_refuses_ambiguous_storage", func(t *testing.T) {
		testDerivedWriteAgainstRealPostgres(t, dsn, referenceWorkspaceRoot(t), false)
	})
	t.Run("execution_fixture_applies_and_refuses_stale_write", func(t *testing.T) {
		testDerivedWriteAgainstRealPostgres(t, dsn, executionWorkspaceRoot(t), true)
	})
	t.Run("a_day_read_back_is_accepted_as_the_expected_value", func(t *testing.T) {
		// A row with a version is compared by its own statement before the update.
		t.Run("without_a_version", func(t *testing.T) { testReadDayAsExpectedValue(t, dsn, false) })
		t.Run("with_a_version", func(t *testing.T) { testReadDayAsExpectedValue(t, dsn, true) })
	})
}

// testReadDayAsExpectedValue sends a stored day back in the form a reader got
// it, and looks at the rows on a connection whose DateStyle reads day first.
func testReadDayAsExpectedValue(t *testing.T, dsn string, versioned bool) {
	root := executionWorkspaceRoot(t)
	edits := []struct{ file, old, new string }{
		{"semantic/sales/order.tei", "attribute status type std.code", "attribute status type std.date"},
		{"databases/sales-core/persistence/order.tei", "-> status storage varchar required", "-> status storage date optional"},
		{"databases/sales-archive/persistence/order-archive.tei", "-> status storage varchar required", "-> status storage date optional"},
	}
	if versioned {
		edits = append(edits, []struct{ file, old, new string }{
			{"semantic/sales/order.tei", "attribute status type std.date", "attribute status type std.date\n    attribute revision type std.integer"},
			{"databases/sales-core/persistence/order.tei", "    primary-key sales.order.order_id", "    column sales.order.revision -> revision storage int64 required\n    version sales.order.revision\n    primary-key sales.order.order_id"},
		}...)
	}
	for _, edit := range edits {
		path := filepath.Join(root, filepath.FromSlash(edit.file))
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Count(string(raw), edit.old) != 1 {
			t.Fatalf("%s no longer has the shape this test edits", edit.file)
		}
		if err := os.WriteFile(path, []byte(strings.Replace(string(raw), edit.old, edit.new, 1)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("load workspace with a date: %v", err)
	}
	writer, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { writer.Close() })
	writer.SetMaxOpenConns(1) // so that the DateStyle below is the adapter's own
	must := func(statement string, args ...any) {
		t.Helper()
		if _, err := writer.ExecContext(t.Context(), statement, args...); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	must(`DROP TABLE IF EXISTS public.orders`)
	t.Cleanup(func() { _, _ = writer.ExecContext(context.Background(), `DROP TABLE IF EXISTS public.orders`) })
	must(`CREATE TABLE public.orders (order_id bigint PRIMARY KEY, status date, revision bigint NOT NULL DEFAULT 3)`)
	must(`SET DateStyle = 'SQL, DMY'`)

	adapter, err := standardadapter.New(loaded.World, writer, standardadapter.PostgresDialect(), "sales_core")
	if err != nil {
		t.Fatal(err)
	}
	adapter.OutcomeWords = standardadapter.Outcomes{Created: "created", Updated: "cancelled", Conflict: "conflict"}
	host, err := studiohost.NewReadOnly([]string{root})
	if err != nil {
		t.Fatal(err)
	}
	host.Execution = studiohost.DriverExecutionService{
		Resolver: driver.NewResolver(loaded.World), Adapters: singleAdapter{adapter: adapter},
		StandardWriteProvenance: studiohost.StandardWriteProof, // as writeentry composes it
	}

	reader, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { reader.Close() })
	rows := func() string {
		t.Helper()
		var state string
		if err := reader.QueryRowContext(t.Context(),
			`SELECT string_agg(order_id || '=' || coalesce(status::text, 'null') || '/' || revision, ' ' ORDER BY order_id) FROM public.orders`).Scan(&state); err != nil {
			t.Fatal(err)
		}
		return state
	}
	// Every write of a row, even of the same values, gives it another xmin.
	lastWrite := func() (xmin string) {
		t.Helper()
		if err := reader.QueryRowContext(t.Context(), `SELECT xmin::text FROM public.orders WHERE order_id = 1`).Scan(&xmin); err != nil {
			t.Fatal(err)
		}
		return xmin
	}
	const asRead = "as read" // the value as a JSON reader of the row receives it
	for _, test := range []struct {
		name     string
		stored   any
		expected any
		answer   string // outcome, or the kind of a refusal
	}{
		{"as read through JSON", "2026-11-05", asRead, "cancelled"},
		{"as a day", "2026-11-05", "2026-11-05", "cancelled"},
		{"no value", nil, asRead, "cancelled"},
		{"after the writable years", "10000-01-02", "10000-01-02T00:00:00Z", "cancelled"},
		{"the last day a date holds", "5874897-12-31", "5874897-12-31", "cancelled"},
		{"infinity", "infinity", "infinity", "cancelled"},
		{"the value already stored", "2026-12-25", asRead, "cancelled"},
		{"another day", "2026-11-05", "2026-11-06T00:00:00Z", "conflict"},
		{"ambiguous", "2026-11-05", "05/11/2026", "business_rejection"},
		{"impossible", "2026-11-05", "2026-99-99", "business_rejection"},
		{"a moment", "2026-11-05", "2026-11-05T09:00:00Z", "business_rejection"},
		{"after the last day", "2026-11-05", "5874898-01-01", "business_rejection"},
	} {
		t.Run(test.name, func(t *testing.T) {
			must(`TRUNCATE public.orders`)
			must(`INSERT INTO public.orders (order_id, status) VALUES (1, $1::text::date), (2, '2026-11-05'::date)`, test.stored)
			expected := test.expected
			if expected == asRead {
				var read any
				if err := reader.QueryRowContext(t.Context(), `SELECT status FROM public.orders WHERE order_id = 1`).Scan(&read); err != nil {
					t.Fatal(err)
				}
				encoded, err := json.Marshal(read)
				if err != nil {
					t.Fatal(err)
				}
				expected = nil
				if err := json.Unmarshal(encoded, &expected); err != nil {
					t.Fatal(err)
				}
				t.Logf("read back as %s", encoded)
			}
			before, written := rows(), lastWrite()
			inputs := map[string]any{"sales.order.order_id": "1", "sales.order.status": "2026-12-25", "expected:sales.order.status": expected}
			if versioned {
				inputs["expectedVersion"] = "3"
			}
			response := host.ExecuteDerivedOperation("workspace-1", "ledger", "ledger.update.sales.order", inputs)
			answer := ""
			if response.Failure != nil {
				answer = response.Failure.Kind
				if sent, _ := expected.(string); response.Failure.EffectUnknown || strings.Contains(response.Failure.Message, sent) {
					t.Errorf("the refusal calls its effect unknown or repeats the value: %+v", response.Failure)
				}
			} else if response.Value != nil {
				answer = string(response.Value.Outcome)
			}
			want := before
			if test.answer == "cancelled" {
				want = "1=2026-12-25/3 2=2026-11-05/3"
				if versioned && before != want { // writing nothing new keeps the version
					want = "1=2026-12-25/4 2=2026-11-05/3"
				}
			}
			if answer != test.answer || rows() != want {
				t.Fatalf("answer=%q rows=%q, want %q and %q (failure %+v)", answer, rows(), test.answer, want, response.Failure)
			}
			if (versioned || test.answer != "cancelled") && want == before && lastWrite() != written {
				t.Fatal("the row was written although nothing changed")
			}
		})
	}
	// Not a date: whatever value PostgreSQL refuses to compare, nothing was written.
	t.Run("a key the column cannot hold", func(t *testing.T) {
		before := rows()
		inputs := map[string]any{"sales.order.order_id": "99999999999999999999", "sales.order.status": "2026-12-25", "expected:sales.order.status": "2026-11-05"}
		if versioned {
			inputs["expectedVersion"] = "3"
		}
		response := host.ExecuteDerivedOperation("workspace-1", "ledger", "ledger.update.sales.order", inputs)
		if response.Failure == nil || response.Failure.Kind != "business_rejection" || response.Failure.EffectUnknown || rows() != before {
			t.Fatalf("failure=%+v rows=%q, want a business rejection with a known effect and %q", response.Failure, rows(), before)
		}
	})
}

func testDerivedWriteAgainstRealPostgres(t *testing.T, dsn, root string, wantWrite bool) {
	t.Helper()
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("load standard-crud test workspace: %v", err)
	}

	writer, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open writer: %v", err)
	}
	t.Cleanup(func() { writer.Close() })
	// A second pool is the independent observation: the entrance never sees it.
	reader, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open reader: %v", err)
	}
	t.Cleanup(func() { reader.Close() })

	ctx := t.Context()
	if _, err := writer.ExecContext(ctx, `DROP TABLE IF EXISTS public.orders`); err != nil {
		t.Fatalf("drop leftover table: %v", err)
	}
	t.Cleanup(func() {
		_, _ = writer.ExecContext(context.Background(), `DROP TABLE IF EXISTS public.orders`)
	})
	// The DDL is written by this test, not generated, so a change to the
	// generator cannot silently change what this test proves. The columns mirror
	// the fixture's persistence mapping.
	if _, err := writer.ExecContext(ctx, `CREATE TABLE public.orders (
		order_id bigint PRIMARY KEY,
		status text NOT NULL
	)`); err != nil {
		t.Fatalf("create table: %v", err)
	}

	// The adapter is configured with the vocabulary the fixture DECLARES for
	// sales.order.cancel (`cancelled`), not the adapter's default `updated`.
	adapter, err := standardadapter.New(loaded.World, writer, standardadapter.PostgresDialect(), "sales_core")
	if err != nil {
		t.Fatalf("compose adapter: %v", err)
	}
	adapter.OutcomeWords = standardadapter.Outcomes{
		Created:  "created",
		Updated:  "cancelled",
		Conflict: "conflict",
	}

	// The host the Studio builds: the same allowlist, the same derivation, and
	// a write service that is the real driver chain.
	host, err := studiohost.NewReadOnly([]string{root})
	if err != nil {
		t.Fatalf("compose host: %v", err)
	}
	host.Execution = studiohost.DriverExecutionService{
		Resolver: driver.NewResolver(loaded.World),
		Adapters: singleAdapter{adapter: adapter},
	}

	// Seed the row the update will change. The seed is written directly so the
	// create path is not what this test is about; the update path is.
	if _, err := writer.ExecContext(ctx,
		`INSERT INTO public.orders (order_id, status) VALUES (1, 'open')`); err != nil {
		t.Fatalf("seed row: %v", err)
	}

	// The entrance the screen calls. The operation ID is the one the derivation
	// exposes; the caller supplies no capability, so the binding comes from the
	// derivation the screen showed.
	response := host.ExecuteDerivedOperation("workspace-1", "ledger", "ledger.update.sales.order", map[string]any{
		"sales.order.order_id":        "1",
		"sales.order.status":          "cancelled",
		"expected:sales.order.status": "open",
	})
	if !wantWrite {
		// The original fixture has no unambiguous writable scope (#8872).
		// Reject before invocation. The row must also be unchanged.
		f := response.Failure
		if response.OK || response.Value != nil || f == nil ||
			f.Code != "OPERATION_NOT_DERIVED" || f.EffectUnknown || f.Retryable != "not_retryable" {
			t.Fatalf("ambiguous storage must refuse the update: %+v", response)
		}
		var status string
		if err := reader.QueryRowContext(ctx,
			`SELECT status FROM public.orders WHERE order_id = 1`).Scan(&status); err != nil {
			t.Fatalf("independent read after refusal: %v", err)
		}
		if status != "open" {
			t.Fatalf("the refused write changed the row: status=%q, want open", status)
		}
		return
	}
	if !response.OK || response.Value == nil || response.Failure != nil {
		t.Fatalf("the entrance did not complete the derived update: failure=%+v", response.Failure)
	}
	// The answer echoes the identity the derivation named and the word the
	// contract declares.
	if response.Value.Binding != "sales.order.cancel" {
		t.Fatalf("binding=%q, want sales.order.cancel", response.Value.Binding)
	}
	if response.Value.Outcome != "cancelled" {
		t.Fatalf("outcome=%q, want the declared word cancelled", response.Value.Outcome)
	}

	// The observation that makes this evidence: an independent connection sees
	// the row the entrance changed.
	var status string
	if err := reader.QueryRowContext(ctx,
		`SELECT status FROM public.orders WHERE order_id = 1`).Scan(&status); err != nil {
		t.Fatalf("independent read after the entrance ran: %v", err)
	}
	if status != "cancelled" {
		t.Fatalf("stored status=%q, want cancelled", status)
	}

	// The stale path through the same entrance: a caller that states a value no
	// longer stored must be refused, and the row must keep the other value.
	if _, err := writer.ExecContext(ctx,
		`UPDATE public.orders SET status = 'shipped' WHERE order_id = 1`); err != nil {
		t.Fatalf("second writer: %v", err)
	}
	stale := host.ExecuteDerivedOperation("workspace-1", "ledger", "ledger.update.sales.order", map[string]any{
		"sales.order.order_id":        "1",
		"sales.order.status":          "cancelled",
		"expected:sales.order.status": "open", // the caller still believes it read open
	})
	if !stale.OK || stale.Value == nil {
		t.Fatalf("a stale expectation must be an answered business result, not a failure: %+v", stale.Failure)
	}
	if stale.Value.Outcome != "conflict" {
		t.Fatalf("stale outcome=%q, want the declared word conflict", stale.Value.Outcome)
	}
	if err := reader.QueryRowContext(ctx,
		`SELECT status FROM public.orders WHERE order_id = 1`).Scan(&status); err != nil {
		t.Fatalf("independent read after the stale attempt: %v", err)
	}
	if status != "shipped" {
		t.Fatalf("a refused stale write changed the row: status=%q, want shipped", status)
	}

}
