package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Measurement for #8607 (DSH-02 table U1, U2, U4, U7): a table without any
// unique constraint holds one composite key twice.
func TestMeasure8607DuplicateKeyThroughCLIView(t *testing.T) {
	for _, versioned := range []bool{true, false} {
		t.Run(fmt.Sprintf("versioned=%v", versioned), func(t *testing.T) { measure8607(t, versioned) })
	}
}

func measure8607(t *testing.T, versioned bool) {
	root := cliViewTransitionWorkspace(t, versioned)
	edit := func(path, old, replacement string) {
		t.Helper()
		full := filepath.Join(root, filepath.FromSlash(path))
		raw, err := os.ReadFile(full)
		if err != nil {
			t.Fatal(err)
		}
		text := strings.ReplaceAll(string(raw), "\r\n", "\n")
		if strings.Count(text, old) != 1 {
			t.Fatalf("%s does not hold %q exactly once", path, old)
		}
		if err := os.WriteFile(full, []byte(strings.Replace(text, old, replacement, 1)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	edit("semantic/sales/order.tei",
		"    attribute orderedOn type std.date\n",
		"    attribute orderedOn type std.date\n    attribute lineNo type std.integer\n")
	edit("databases/sales-core/persistence/order.tei",
		"    primary-key sales.order.order_id\n",
		"    column sales.order.line_no -> line_no storage int64 required\n    primary-key sales.order.order_id\n    primary-key sales.order.line_no\n")
	edit("semantic/sales/order-approval-actions.tei",
		"capability sales.order.set_status_reference {\n    input order_id sales.order_id\n",
		"capability sales.order.remove_reference {\n    input order_id sales.order_id\n    input line_no std.integer\n    output sales.order\n    effect delete sales.order\n}\n\ncapability sales.order.set_status_reference {\n    input order_id sales.order_id\n    input line_no std.integer\n")
	edit("applications/order-entry/patterns/order-direct-record.tei",
		"        command sales.order.set_status_reference {\n            input order_id sales.order.order_id\n",
		"        command sales.order.remove_reference {\n            input order_id sales.order.order_id\n            input line_no sales.order.line_no\n        }\n        command sales.order.set_status_reference {\n            input order_id sales.order.order_id\n            input line_no sales.order.line_no\n")
	edit("applications/order-entry/patterns/set-status-direct.tei",
		"            input order_id sales.order.order_id\n",
		"            input order_id sales.order.order_id\n            input line_no sales.order.line_no\n")
	for path, content := range map[string]string{
		"applications/order-entry/patterns/remove-line.tei": `pattern order_entry.remove_line command {
    capability sales.order.remove_reference
    interaction {
        command sales.order.remove_reference {
            input order_id sales.order.order_id
            input line_no sales.order.line_no
            bind http-api {
                route "/orders/remove-line"
                method post
                body json
            }
        }
    }
}
`,
		"applications/order-entry/realizations/remove-line.tei": "realize sales.order.remove_reference with custom go\n",
	} {
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(path)), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run := func(pattern, command string, execute bool, inputs ...string) (int, string) {
		t.Helper()
		args := []string{"-workspace", root, "-application", "order_entry", "-pattern", pattern, "-command", command, "-format", "json"}
		for _, input := range inputs {
			args = append(args, "-input", input)
		}
		if execute {
			args = append(args, "-execute", "-postgres-store")
		}
		var out strings.Builder
		code, err := runViewCommand(args, &out)
		if err != nil {
			t.Logf("view returned error: %v", err)
		}
		return code, out.String()
	}
	update := func(execute bool, inputs ...string) (int, string) {
		return run("order_entry.set_status_direct", "sales.order.set_status_reference", execute, inputs...)
	}
	remove := func(execute bool, inputs ...string) (int, string) {
		return run("order_entry.remove_line", "sales.order.remove_reference", execute, inputs...)
	}
	// The edited workspace must plan before any database is involved.
	if code, out := update(false, "order_id=70", "line_no=1", "status=approved"); code != 0 {
		t.Fatalf("update does not plan: %d %s", code, out)
	}
	if code, out := remove(false, "order_id=70", "line_no=1"); code != 0 {
		t.Fatalf("delete does not plan: %d %s", code, out)
	}

	db := cliViewGuardDB(t)
	t.Setenv("TEI_COMMAND_STORE_PG_DSN", os.Getenv("TEI_TEST_POSTGRES_DSN"))
	seed := func(t *testing.T, secondVersion int) {
		t.Helper()
		for _, statement := range []string{
			`drop table if exists public.orders`,
			`create table public.orders (order_id bigint not null, line_no bigint not null, customer_id bigint not null, ordered_at timestamptz not null, status varchar not null, total_amount numeric not null, external_id varchar, ordered_on date, row_version bigint not null)`,
			`insert into public.orders (order_id, line_no, customer_id, ordered_at, status, total_amount, row_version) values (70,1,11,'2026-09-18T09:30:00Z','draft',1,1), (70,1,12,'2026-09-18T09:30:00Z','draft',2,1), (70,2,13,'2026-09-18T09:30:00Z','draft',3,1), (71,1,14,'2026-09-18T09:30:00Z','draft',4,1)`,
		} {
			if _, err := db.Exec(statement); err != nil {
				t.Fatalf("%s: %v", statement, err)
			}
		}
		if _, err := db.Exec(`update public.orders set row_version=$1 where customer_id=12`, secondVersion); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { _, _ = db.Exec(`drop table if exists public.orders`) })
	rows := func(t *testing.T) string {
		t.Helper()
		var text string
		if err := db.QueryRow(`select string_agg(concat_ws(':', order_id, line_no, customer_id, status, row_version), ',' order by customer_id) from public.orders`).Scan(&text); err != nil {
			t.Fatal(err)
		}
		return text
	}
	dup := []string{"order_id=70", "line_no=1"}
	with := func(extra ...string) []string { return append(append([]string{}, dup...), extra...) }
	for _, tc := range []struct {
		name    string
		version int
		act     func() (int, string)
	}{
		{"U1 update", 1, func() (int, string) { return update(true, with("status=approved")...) }},
		{"U4 update expected version matches both", 1, func() (int, string) { return update(true, with("status=approved", "expectedVersion=1")...) }},
		{"U4 update expected version matches one", 2, func() (int, string) { return update(true, with("status=approved", "expectedVersion=1")...) }},
		{"U2 delete", 1, func() (int, string) { return remove(true, dup...) }},
		{"U2 delete expected version matches one", 2, func() (int, string) { return remove(true, with("expectedVersion=1")...) }},
		{"U7 update unique key", 1, func() (int, string) {
			return update(true, versionedInputs(versioned, "order_id=70", "line_no=2", "status=approved")...)
		}},
		{"U7 delete unique key", 1, func() (int, string) { return remove(true, versionedInputs(versioned, "order_id=70", "line_no=2")...) }},
	} {
		if !versioned && strings.Contains(tc.name, "ersion") {
			continue
		}
		t.Run(tc.name, func(t *testing.T) {
			seed(t, tc.version)
			before := rows(t)
			code, out := tc.act()
			t.Logf("MEASURE %s: exit=%d\nbefore=%s\nafter =%s\n%s", tc.name, code, before, rows(t), out)
		})
	}
}

func versionedInputs(versioned bool, inputs ...string) []string {
	if versioned {
		return append(inputs, "expectedVersion=1")
	}
	return inputs
}
