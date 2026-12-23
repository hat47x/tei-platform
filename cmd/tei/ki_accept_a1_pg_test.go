package main

// Independent acceptance tests for A1 and the CLI A control. Expected values
// come only from the handwritten expectations fixed before the repair. Synthetic data, database ki_a only.

import (
	"database/sql"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func kiCLIDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TEI_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TEI_TEST_POSTGRES_DSN unset")
	}
	if os.Getenv("TEI_TEST_POSTGRES_CONFIRM_ISOLATED") != "ki_a" {
		t.Fatal("confirmation must be ki_a")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	var name string
	if err := db.QueryRow(`select current_database()`).Scan(&name); err != nil || name != "ki_a" {
		t.Fatalf("database=%q err=%v", name, err)
	}
	for _, statement := range []string{
		`drop table if exists public.order_lines`, `drop table if exists public.orders`,
		`create table public.orders (order_id bigint primary key, customer_id bigint not null, ordered_at timestamptz not null, status varchar not null, total_amount numeric not null, external_id varchar, ordered_on date, row_version bigint not null default 1)`,
		`insert into public.orders (order_id, customer_id, ordered_at, status, total_amount, row_version) values (1001, 11, '2026-09-18T09:30:00Z', 'draft', 12500.00, 1), (1002, 12, '2026-09-18T08:15:00Z', 'draft', 8300.00, 1)`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	t.Cleanup(func() { _, _ = db.Exec(`drop table if exists public.orders`) })
	return db
}

// kiSnapshot is every column of every row, over the test's own connection.
func kiSnapshot(t *testing.T, db *sql.DB) string {
	t.Helper()
	var out string
	if err := db.QueryRow(`select coalesce(string_agg(row_to_json(o)::text, E'\n' order by order_id),'') from public.orders o`).Scan(&out); err != nil {
		t.Fatal(err)
	}
	return out
}

func kiSetState(t *testing.T, db *sql.DB, status string) {
	t.Helper()
	if _, err := db.Exec(`update public.orders set status=$1, row_version=1 where order_id=1001`, status); err != nil {
		t.Fatal(err)
	}
}

// kiTwoAppWorkspace: application order_entry declares the transition on
// sales.order.approve_reference; application order_other uses the same
// capability and declares no transition. set_status_reference is unrelated.
func kiTwoAppWorkspace(t *testing.T, versioned bool) string {
	t.Helper()
	var root string
	if versioned {
		root = kiBaseTransitionWorkspace(t)
	} else {
		root = kiBaseTransitionWorkspace(t)
		strip := func(path, line string) {
			full := filepath.Join(root, filepath.FromSlash(path))
			raw, err := os.ReadFile(full)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Count(string(raw), line) != 1 {
				t.Fatalf("%s does not hold %q once", path, line)
			}
			if err := os.WriteFile(full, []byte(strings.Replace(string(raw), line, "", 1)), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		strip("semantic/sales/order.tei", "    attribute version type std.integer\n")
		strip("databases/sales-core/persistence/order.tei", "    column sales.order.version -> row_version storage int64 required\n")
		strip("databases/sales-core/persistence/order.tei", "    version sales.order.version\n")
	}
	write := func(path, content string) {
		full := filepath.Join(root, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	application, err := os.ReadFile(filepath.Join(root, "applications", "order-entry", "application.tei"))
	if err != nil {
		t.Fatal(err)
	}
	write("applications/order-other/application.tei", strings.Replace(string(application), "application order_entry", "application order_other", 1))
	for _, p := range []struct{ name, capability string }{
		{"approve_plain", "sales.order.approve_reference"},
		{"set_status_plain", "sales.order.set_status_reference"},
	} {
		write("applications/order-other/patterns/"+p.name+"-record.tei", `pattern order_other.`+p.name+`_record record {
    data sales.order
    interaction {
        item sales.order.order_id
        command `+p.capability+` {
            input order_id sales.order.order_id
            input status sales.order.status
        }
    }
}
`)
		write("applications/order-other/patterns/"+p.name+".tei", `pattern order_other.`+p.name+` command {
    capability `+p.capability+`
    interaction {
        command `+p.capability+` {
            input order_id sales.order.order_id
            input status sales.order.status
        }
    }
}
`)
		write("applications/order-other/realizations/"+p.name+".tei", "realize "+p.capability+" with custom go\n")
	}
	if !versioned {
		// run-plan picks the pattern by capability, so each application must hold
		// exactly one command pattern per capability.
		for _, record := range []string{
			"order-entry/patterns/order-transition-record.tei", "order-entry/patterns/order-direct-record.tei",
			"order-other/patterns/approve_plain-record.tei", "order-other/patterns/set_status_plain-record.tei",
		} {
			if err := os.Remove(filepath.Join(root, "applications", filepath.FromSlash(record))); err != nil {
				t.Fatal(err)
			}
		}
	}
	write("semantic/sales/ki-plans.tei", `namespace sales

run-plan ki_approve {
    operation sales.order.approve_reference
    key sales.order.order_id
    resume checkpoint
    autonomy attended
}

run-plan ki_set_status {
    operation sales.order.set_status_reference
    key sales.order.order_id
    resume checkpoint
    autonomy attended
}
`)
	return root
}

func kiBuildTei(t *testing.T) string {
	t.Helper()
	binary := filepath.Join(t.TempDir(), "tei")
	build := exec.Command("go", "build", "-o", binary, "./cmd/tei")
	build.Dir = filepath.Join("..", "..")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build tei: %v\n%s", err, out)
	}
	return binary
}

func kiRun(t *testing.T, binary string, args ...string) (int, string) {
	t.Helper()
	command := exec.Command(binary, args...)
	command.Env = append(os.Environ(), "TEI_COMMAND_STORE_PG_DSN="+os.Getenv("TEI_TEST_POSTGRES_DSN"))
	out, err := command.CombinedOutput()
	code := 0
	if err != nil {
		exit, ok := err.(*exec.ExitError)
		if !ok {
			t.Fatal(err)
		}
		code = exit.ExitCode()
	}
	t.Logf("tei %s\n -> exit %d: %s", strings.Join(args, " "), code, out)
	return code, string(out)
}

func kiView(t *testing.T, binary, root, app, pattern, capability, status string, extra ...string) (int, string) {
	t.Helper()
	args := []string{"view", "-workspace", root, "-application", app, "-pattern", pattern, "-command", capability,
		"-input", "order_id=1001", "-input", "status=" + status}
	for _, input := range extra {
		args = append(args, "-input", input)
	}
	args = append(args, "-execute", "-postgres-store", "-format", "json")
	return kiRun(t, binary, args...)
}

func TestKiA1ViewThroughAnApplicationWithoutTheTransition(t *testing.T) {
	db := kiCLIDB(t)
	binary := kiBuildTei(t)
	root := kiTwoAppWorkspace(t, true)

	for _, tc := range []struct{ name, stored, stated string }{
		{"wrong source state to the fixed target", "cancelled", "approved"},
		{"declared source to the fixed target", "draft", "approved"},
		{"declared source to another target", "draft", "cancelled"},
	} {
		t.Run("A1_other_app "+tc.name, func(t *testing.T) {
			kiSetState(t, db, tc.stored)
			before := kiSnapshot(t, db)
			code, out := kiView(t, binary, root, "order_other", "order_other.approve_plain", "sales.order.approve_reference", tc.stated, "expectedVersion=1")
			after := kiSnapshot(t, db)
			if after != before {
				t.Errorf("A1: DB changed by the other application (exit %d)\nbefore %s\nafter  %s\nout %s", code, before, after, out)
			}
			if code == 0 {
				t.Errorf("A1: not refused (exit 0)")
			}
		})
	}
	t.Run("A1_declaring_app control still refused", func(t *testing.T) {
		kiSetState(t, db, "cancelled")
		before := kiSnapshot(t, db)
		code, out := kiView(t, binary, root, "order_entry", "order_entry.approve_order_reference", "sales.order.approve_reference", "approved", "expectedVersion=1")
		if after := kiSnapshot(t, db); after != before || code == 0 {
			t.Fatalf("declaring application: exit=%d before=%s after=%s out=%s", code, before, after, out)
		}
	})
}

func TestKiAControlViewOrdinaryUpdateOfAnUnrelatedCapability(t *testing.T) {
	db := kiCLIDB(t)
	binary := kiBuildTei(t)
	root := kiTwoAppWorkspace(t, true)
	for _, tc := range []struct{ app, pattern string }{
		{"order_entry", "order_entry.set_status_direct"},
		{"order_other", "order_other.set_status_plain"},
	} {
		t.Run(tc.app, func(t *testing.T) {
			kiSetState(t, db, "draft")
			var want string
			// The expected row set is the stored one with only status and version of 1001 changed.
			if err := db.QueryRow(`select string_agg(row_to_json(o)::text, E'\n' order by order_id) from (select order_id, customer_id, ordered_at, case when order_id=1001 then 'approved'::varchar else status end as status, total_amount, external_id, ordered_on, case when order_id=1001 then 2::bigint else row_version end as row_version from public.orders) o`).Scan(&want); err != nil {
				t.Fatal(err)
			}
			code, out := kiView(t, binary, root, tc.app, tc.pattern, "sales.order.set_status_reference", "approved", "expectedVersion=1")
			if got := kiSnapshot(t, db); code != 0 || got != want {
				t.Fatalf("ordinary update: exit=%d\ngot  %s\nwant %s\nout %s", code, got, want, out)
			}
		})
	}
}

type kiPlanAnswer struct {
	Result struct {
		Run *struct {
			Durability string `json:"durability"`
			Steps      []struct {
				Operation string `json:"operation"`
				Status    string `json:"status"`
				Detail    string `json:"detail"`
			} `json:"steps"`
		} `json:"run"`
	} `json:"result"`
}

func kiRunPlan(t *testing.T, binary, root, app, plan, status string) kiPlanAnswer {
	t.Helper()
	_, out := kiRun(t, binary, "run-plan", "-workspace", root, "-run-plan", plan, "-application", app,
		"-input", "order_id=1001", "-operation-input", "order_id=1001", "-operation-input", "status="+status,
		"-execute", "-run-log", filepath.Join(t.TempDir(), "run.jsonl"),
		"-store-dsn", os.Getenv("TEI_TEST_POSTGRES_DSN"), "-store-confirm", "ki_a")
	var answer kiPlanAnswer
	if err := json.Unmarshal([]byte(out), &answer); err != nil {
		t.Fatalf("not an envelope: %v %s", err, out)
	}
	// A plan that never reached its step is a fixture error, not a refusal.
	if answer.Result.Run == nil || len(answer.Result.Run.Steps) != 1 || answer.Result.Run.Durability != "real-postgres" {
		t.Fatalf("the run did not reach one real-database step: %s", out)
	}
	if strings.Contains(answer.Result.Run.Steps[0].Detail, "declared command patterns") {
		t.Fatalf("fixture error, the plan could not pick a pattern: %s", out)
	}
	return answer
}

func TestKiA1RunPlan(t *testing.T) {
	db := kiCLIDB(t)
	binary := kiBuildTei(t)
	root := kiTwoAppWorkspace(t, false) // run-plan cannot state a row version
	t.Run("control unrelated capability writes", func(t *testing.T) {
		kiSetState(t, db, "draft")
		answer := kiRunPlan(t, binary, root, "order_other", "ki_set_status", "approved")
		var status string
		if err := db.QueryRow(`select status from public.orders where order_id=1001`).Scan(&status); err != nil {
			t.Fatal(err)
		}
		if status != "approved" {
			t.Fatalf("step=%+v status=%q", answer.Result.Run.Steps[0], status)
		}
	})
	for _, tc := range []struct{ name, app string }{
		{"A1_other_app", "order_other"},
		{"control declaring_app refused", "order_entry"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			kiSetState(t, db, "cancelled")
			before := kiSnapshot(t, db)
			answer := kiRunPlan(t, binary, root, tc.app, "ki_approve", "approved")
			step := answer.Result.Run.Steps[0]
			t.Logf("step=%+v", step)
			if after := kiSnapshot(t, db); after != before {
				t.Errorf("A1 run-plan via %s changed the DB; step=%+v\nbefore %s\nafter  %s", tc.app, step, before, after)
			}
			if step.Status == "resolved" {
				t.Errorf("A1 run-plan via %s: step reports success: %+v", tc.app, step)
			}
		})
	}
}

func kiBaseTransitionWorkspace(t *testing.T) string {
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
	edit("semantic/sales/order.tei",
		"    attribute orderedOn type std.date\n    relation customer",
		"    attribute orderedOn type std.date\n    attribute version type std.integer\n    relation customer")
	edit("databases/sales-core/persistence/order.tei",
		"    column sales.order.ordered_on -> ordered_on storage date optional\n",
		"    column sales.order.ordered_on -> ordered_on storage date optional\n    column sales.order.version -> row_version storage int64 required\n")
	edit("databases/sales-core/persistence/order.tei",
		"    primary-key sales.order.order_id\n",
		"    primary-key sales.order.order_id\n    version sales.order.version\n")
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
	return root
}
