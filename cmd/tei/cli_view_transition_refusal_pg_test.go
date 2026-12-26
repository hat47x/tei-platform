package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// cliViewTransitionWorkspace is a temporary copy of the public reference
// workspace with one explicit state transition and one ordinary direct update.
// Both write sales.order.status; only the transition carries Transition.
// order_desk declares no transition but invokes the same capabilities.
// A run-plan states no expected version, so its tests pass versioned=false.
func cliViewTransitionWorkspace(t *testing.T, versioned bool) string {
	t.Helper()
	root := t.TempDir()
	copyTreeForDestination(t, referenceWorkspaceForPlacement(t), root)
	edit := func(path, old, replacement string) {
		t.Helper()
		full := filepath.Join(root, filepath.FromSlash(path))
		raw, err := os.ReadFile(full)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Count(string(raw), old) != 1 {
			t.Fatalf("%s does not hold %q exactly once", path, old)
		}
		if err := os.WriteFile(full, []byte(strings.Replace(string(raw), old, replacement, 1)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write := func(path, content string) {
		t.Helper()
		full := filepath.Join(root, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if versioned {
		edit("semantic/sales/order.tei",
			"    attribute orderedOn type std.date\n    relation customer",
			"    attribute orderedOn type std.date\n    attribute version type std.integer\n    relation customer")
		edit("databases/sales-core/persistence/order.tei",
			"    column sales.order.ordered_on -> ordered_on storage date optional\n",
			"    column sales.order.ordered_on -> ordered_on storage date optional\n    column sales.order.version -> row_version storage int64 required\n")
		edit("databases/sales-core/persistence/order.tei",
			"    primary-key sales.order.order_id\n",
			"    primary-key sales.order.order_id\n    version sales.order.version\n")
	}
	write("semantic/sales/order-approval-actions.tei", `namespace sales

capability sales.order.approve_reference {
    input order_id sales.order_id
    input status sales.order_status
    outcome approved sales.order
    effect update sales.order
}

capability sales.order.set_status_reference {
    input order_id sales.order_id
    input status sales.order_status
    output sales.order
    effect update sales.order
}
`)
	write("applications/order-entry/patterns/order-transition-record.tei", `pattern order_entry.order_transition_record record {
    data sales.order
    interaction {
        item sales.order.order_id
        command sales.order.approve_reference {
            input order_id sales.order.order_id
            input status sales.order.status
        }
    }
}
`)
	write("applications/order-entry/patterns/approve-order-reference.tei", `pattern order_entry.approve_order_reference command {
    capability sales.order.approve_reference
    transition sales.order.status from draft -> approved
    interaction {
        command sales.order.approve_reference {
            input order_id sales.order.order_id
            input status sales.order.status
            bind http-api {
                route "/orders/approve-reference"
                method post
                body json
            }
        }
    }
}
`)
	write("applications/order-entry/realizations/approve-order-reference.tei", "realize sales.order.approve_reference with custom go\n")
	write("applications/order-entry/patterns/order-direct-record.tei", `pattern order_entry.order_direct_record record {
    data sales.order
    interaction {
        item sales.order.order_id
        command sales.order.set_status_reference {
            input order_id sales.order.order_id
            input status sales.order.status
        }
    }
}
`)
	write("applications/order-entry/patterns/set-status-direct.tei", `pattern order_entry.set_status_direct command {
    capability sales.order.set_status_reference
    interaction {
        command sales.order.set_status_reference {
            input order_id sales.order.order_id
            input status sales.order.status
            bind http-api {
                route "/orders/set-status-direct"
                method post
                body json
            }
        }
    }
}
`)
	write("applications/order-entry/realizations/set-status-direct.tei", "realize sales.order.set_status_reference with custom go\n")
	write("applications/order-desk/application.tei", `application order_desk {
    uses semantic sales
    uses semantic customer

    database sales {
        target sales_core
        access read-write
        requires {
            contract sales_core.order ^4
        }
    }
}
`)
	write("applications/order-desk/patterns/order-record.tei", `pattern order_desk.order_record record {
    data sales.order
    interaction {
        item sales.order.order_id
        command sales.order.approve_reference {
            input order_id sales.order.order_id
            input status sales.order.status
        }
        command sales.order.set_status_reference {
            input order_id sales.order.order_id
            input status sales.order.status
        }
    }
}
`)
	write("semantic/sales/order-run-plans.tei", `namespace sales

run-plan sales.order.approve_batch {
    operation sales.order.approve_reference
    key sales.order.order_id
    resume checkpoint
    output sales.order
    autonomy attended
}

run-plan sales.order.set_status_batch {
    operation sales.order.set_status_reference
    key sales.order.order_id
    resume checkpoint
    output sales.order
    autonomy attended
}
`)
	return root
}

func cliViewGuardDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TEI_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TEI_TEST_POSTGRES_DSN is unset; CLI transition refusal evidence not run")
	}
	if os.Getenv("TEI_TEST_POSTGRES_CONFIRM_ISOLATED") != "tei_fixture" {
		t.Fatal("refusing to use PostgreSQL without the disposable tei_fixture confirmation")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.Ping(); err != nil {
		t.Fatal(err)
	}
	return db
}

func cliViewGuardOrderState(t *testing.T, db *sql.DB, status string, version int) {
	t.Helper()
	if _, err := db.Exec(`update public.orders set status=$1, row_version=$2 where order_id=1001`, status, version); err != nil {
		t.Fatal(err)
	}
}

func TestCLIViewCommandCannotWriteADeclaredTransitionWithoutItsFixedBinding(t *testing.T) {
	db := cliViewGuardDB(t)
	t.Setenv("TEI_COMMAND_STORE_PG_DSN", os.Getenv("TEI_TEST_POSTGRES_DSN"))
	for _, statement := range []string{
		`drop table if exists public.orders`,
		`create table public.orders (order_id bigint primary key, customer_id bigint not null, ordered_at timestamptz not null, status varchar not null, total_amount numeric not null, external_id varchar, ordered_on date, row_version bigint not null default 1)`,
		`insert into public.orders (order_id, customer_id, ordered_at, status, total_amount, row_version) values (1001, 11, '2026-09-18T09:30:00Z', 'draft', 12500.00, 1), (1002, 12, '2026-09-18T08:15:00Z', 'draft', 8300.00, 1)`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	t.Cleanup(func() { _, _ = db.Exec(`drop table if exists public.orders`) })
	root := cliViewTransitionWorkspace(t, true)

	readState := func(t *testing.T) (string, int, int) {
		t.Helper()
		var status string
		var version int
		var rows int
		if err := db.QueryRow(`select status, row_version from public.orders where order_id=1001`).Scan(&status, &version); err != nil {
			t.Fatal(err)
		}
		if err := db.QueryRow(`select count(*) from public.orders`).Scan(&rows); err != nil {
			t.Fatal(err)
		}
		return status, version, rows
	}
	allRows := func(t *testing.T) string {
		t.Helper()
		return cliViewGuardAllRows(t, db)
	}
	run := func(args ...string) (int, string) {
		t.Helper()
		var out strings.Builder
		code, err := runViewCommand(args, &out)
		if err != nil {
			t.Logf("view returned error: %v", err)
		}
		return code, out.String()
	}
	view := func(pattern, command string, inputs ...string) (int, string) {
		t.Helper()
		args := []string{"-workspace", root, "-application", "order_entry", "-pattern", pattern, "-command", command}
		for _, input := range inputs {
			args = append(args, "-input", input)
		}
		args = append(args, "-execute", "-postgres-store", "-format", "json")
		return run(args...)
	}

	// Ordinary direct update control: the same CLI view execution path still
	// writes a declared update that is not a transition.
	cliViewGuardOrderState(t, db, "draft", 1)
	code, out := view("order_entry.set_status_direct", "sales.order.set_status_reference",
		"order_id=1001", "status=approved", "expectedVersion=1")
	if code != 0 {
		t.Fatalf("ordinary direct update via CLI view failed: code=%d out=%s", code, out)
	}
	if status, version, rows := readState(t); status != "approved" || version != 2 || rows != 2 {
		t.Fatalf("ordinary direct update state: status=%q version=%d rows=%d, want approved/2/2", status, version, rows)
	}

	// A declared transition through this entry has no FixedValues binding and
	// no Transition source state / guard evaluation. It must be refused before
	// the write, even if the value it states would match the fixed target.
	for _, tc := range []struct {
		name, dbStatus, statedStatus string
	}{
		{"stale source state", "cancelled", "approved"},
		{"caller states the fixed target from the declared source", "draft", "approved"},
		{"caller chooses another target", "draft", "cancelled"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cliViewGuardOrderState(t, db, tc.dbStatus, 1)
			code, out := view("order_entry.approve_order_reference", "sales.order.approve_reference",
				"order_id=1001", "status="+tc.statedStatus)
			if code == 0 {
				t.Fatalf("CLI view wrote through a declared transition without its binding: %s", out)
			}
			if !strings.Contains(out, "INVALID_COMMAND_INPUT") {
				t.Fatalf("CLI view refusal does not name INVALID_COMMAND_INPUT: %s", out)
			}
			if status, version, rows := readState(t); status != tc.dbStatus || version != 1 || rows != 2 {
				t.Fatalf("refused CLI view changed the database: status=%q version=%d rows=%d", status, version, rows)
			}
		})
	}
	// The caller picks -application, so an application that declares no
	// transition must not be a way around the declared one.
	for _, dbStatus := range []string{"cancelled", "approved"} {
		t.Run("another application from "+dbStatus, func(t *testing.T) {
			cliViewGuardOrderState(t, db, dbStatus, 1)
			before := allRows(t)
			stated := "approved"
			if dbStatus == "approved" {
				stated = "cancelled"
			}
			code, out := run("-workspace", root, "-application", "order_desk", "-pattern", "order_desk.order_record",
				"-command", "sales.order.approve_reference",
				"-input", "order_id=1001", "-input", "status="+stated, "-input", "expectedVersion=1",
				"-execute", "-postgres-store", "-format", "json")
			if code == 0 || !strings.Contains(out, "INVALID_COMMAND_INPUT") {
				t.Errorf("want INVALID_COMMAND_INPUT, got code=%d out=%s", code, out)
			}
			if after := allRows(t); after != before {
				t.Fatalf("refused CLI view changed the database:\n got %s\nwant %s", after, before)
			}
		})
	}
}

func cliViewGuardAllRows(t *testing.T, db *sql.DB) string {
	t.Helper()
	var rows string
	if err := db.QueryRow(`select string_agg(row_to_json(o)::text, ',' order by order_id) from public.orders o`).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	return rows
}

func TestRunPlanStepCannotWriteADeclaredTransition(t *testing.T) {
	db := cliViewGuardDB(t)
	for _, statement := range []string{
		`drop table if exists public.orders`,
		`create table public.orders (order_id bigint primary key, customer_id bigint not null, ordered_at timestamptz not null, status varchar not null, total_amount numeric not null, external_id varchar, ordered_on date)`,
		`insert into public.orders (order_id, customer_id, ordered_at, status, total_amount) values (1001, 11, '2026-09-18T09:30:00Z', 'cancelled', 12500.00), (1002, 12, '2026-09-18T08:15:00Z', 'draft', 8300.00)`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	t.Cleanup(func() { _, _ = db.Exec(`drop table if exists public.orders`) })
	root := cliViewTransitionWorkspace(t, false)
	// A plan step needs exactly one pattern per capability in its application.
	for _, name := range []string{"order-transition-record.tei", "order-direct-record.tei"} {
		if err := os.Remove(filepath.Join(root, "applications", "order-entry", "patterns", name)); err != nil {
			t.Fatal(err)
		}
	}

	step := func(t *testing.T, application, plan string, read ...string) (string, string) {
		t.Helper()
		_, envelope := runRunPlan(t, runPlanInputs{
			Workspace:       root,
			Plan:            plan,
			Inputs:          []string{"order_id=1001"},
			Application:     application,
			OperationInputs: append([]string{"order_id=1001", "status=approved"}, read...),
			RunLogPath:      filepath.Join(t.TempDir(), "run.jsonl"),
			StoreDSN:        os.Getenv("TEI_TEST_POSTGRES_DSN"),
			StoreConfirm:    "tei_fixture",
			Execute:         true,
		})
		result, _ := envelope["result"].(map[string]any)
		run, _ := result["run"].(map[string]any)
		steps, _ := run["steps"].([]any)
		if len(steps) != 1 {
			t.Fatalf("want one step: %v", envelope)
		}
		first, _ := steps[0].(map[string]any)
		status, _ := first["status"].(string)
		detail, _ := first["detail"].(string)
		return status, detail
	}

	for _, application := range []string{"order_entry", "order_desk"} {
		t.Run(application, func(t *testing.T) {
			if _, err := db.Exec(`update public.orders set status='cancelled' where order_id=1001`); err != nil {
				t.Fatal(err)
			}
			before := cliViewGuardAllRows(t, db)
			status, detail := step(t, application, "sales.order.approve_batch")
			if status != "rejected" || !strings.Contains(detail, "INVALID_COMMAND_INPUT") {
				t.Errorf("status=%q detail=%q, want rejected INVALID_COMMAND_INPUT", status, detail)
			}
			if after := cliViewGuardAllRows(t, db); after != before {
				t.Fatalf("rejected step changed the database:\n got %s\nwant %s", after, before)
			}
		})
	}

	t.Run("an ordinary update step is applied", func(t *testing.T) {
		if _, err := db.Exec(`update public.orders set status='draft' where order_id=1001`); err != nil {
			t.Fatal(err)
		}
		before := cliViewGuardAllRows(t, db)
		if status, detail := step(t, "order_desk", "sales.order.set_status_batch"); status != "rejected" || !strings.Contains(detail, "does not state the value read") {
			t.Errorf("no read value: status=%q detail=%q, want rejected", status, detail)
		}
		if after := cliViewGuardAllRows(t, db); after != before {
			t.Fatalf("a step without the read value changed the database: %s", after)
		}
		status, detail := step(t, "order_desk", "sales.order.set_status_batch", "expected:status=draft")
		if status != "resolved" {
			t.Fatalf("status=%q detail=%q, want resolved", status, detail)
		}
		// 1001 sorts first, so the first draft status is its own.
		want := strings.Replace(before, `"status":"draft"`, `"status":"approved"`, 1)
		if after := cliViewGuardAllRows(t, db); after != want {
			t.Fatalf("got %s want %s", after, want)
		}
	})
}
