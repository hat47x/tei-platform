//go:build !tei_order_only && !tei_repair_only

package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	webcomposition "tei/reference/web-composition/go-host"
)

const (
	lineCancelOperation = "order_entry.cancel_line_reference"
	lineCancelRuleID    = "sales.order_line.cancel_when_not_shipped"
	lineShippedOn       = "sales.order_line.shipped_on"
)

// guardScopeWorkspace adds, to the public synthetic composition, a stored line
// state and one fixed transition open -> cancelled on sales.order_line that
// requires the already stored optional attribute shipped_on to be absent.
func guardScopeWorkspace(t *testing.T) string {
	t.Helper()
	root := normalStartTransitionWorkspace(t)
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
	edit("semantic/sales/order.tei", "type OrderStatus from std.code\n", "type OrderStatus from std.code\ntype OrderLineStatus from std.code\n")
	edit("semantic/sales/order.tei", "    attribute shippedOn type std.date\n", "    attribute status type sales.order_line_status\n    attribute shippedOn type std.date\n")
	edit("databases/sales-core/persistence/order-line.tei",
		"    column sales.order_line.shipped_on -> shipped_on storage date optional\n",
		"    column sales.order_line.status -> status storage varchar required\n    column sales.order_line.shipped_on -> shipped_on storage date optional\n")
	edit("databases/sales-core/query-realizations/order-line-find-by-order.tei",
		"        column shipped_on -> sales.order_line.shipped_on\n",
		"        column status -> sales.order_line.status\n        column shipped_on -> sales.order_line.shipped_on\n")
	edit("databases/sales-core/query-realizations/order-line-find-by-order.sql", "    shipped_on,\n", "    status,\n    shipped_on,\n")
	edit("databases/sales-core/contracts/order-line.tei", "    read sales.order_line\n", "    read sales.order_line\n    write sales.order_line.status\n")
	write("semantic/sales/line-cancel-guard.tei.md", "# Line cancellation guard\n\n```tei\nnamespace sales\n\nrule sales.order_line.cancel_when_not_shipped:\n  sales.order_line.shipped_on is sales.line_is_absent\n```\n")
	write("semantic/sales/line-cancel-actions.tei", `namespace sales

capability sales.order_line.cancel_reference {
    input order_line_id sales.order_line_id
    input status sales.order_line_status
    outcome cancelled sales.order_line
    effect update sales.order_line
}
`)
	write("applications/order-entry/patterns/line-cancel-record.tei", `pattern order_entry.line_cancel_record record {
    data sales.order_line
    interaction {
        item sales.order_line.order_line_id
        command sales.order_line.cancel_reference {
            input order_line_id sales.order_line.order_line_id
            input status sales.order_line.status
        }
    }
}
`)
	write("applications/order-entry/patterns/cancel-line-reference.tei", `pattern order_entry.cancel_line_reference command {
    capability sales.order_line.cancel_reference
    transition sales.order_line.status from open -> cancelled requires sales.order_line.cancel_when_not_shipped
    interaction {
        command sales.order_line.cancel_reference {
            input order_line_id sales.order_line.order_line_id
            input status sales.order_line.status
            bind http-api {
                route "/order-lines/cancel-reference"
                method post
                body json
            }
        }
    }
}
`)
	write("applications/order-entry/realizations/cancel-line-reference.tei", "realize sales.order_line.cancel_reference with custom go\n")
	return root
}

// Every expectation below was written before the first run.
func TestDeclaredLineGuardAndOrderScopeShareOneUpdate(t *testing.T) {
	db := normalStartDB(t)
	normalStartLineTables(t, db)
	if _, err := db.Exec(`alter table public.order_lines add column status varchar not null default 'open'`); err != nil {
		t.Fatal(err)
	}
	independent := guardIndependentDB(t)
	root := guardScopeWorkspace(t)
	fixture := buildGuardWiring(t, root, lineCancelOperation, lineCancelOperation, db, nil)
	u := fixture.update
	if u.Transition == nil || u.Transition.From != "open" || u.Transition.To != "cancelled" ||
		len(u.Transition.Requires) != 1 || string(u.Transition.Requires[0]) != lineCancelRuleID ||
		len(u.TransitionGuardReads) != 1 || string(u.TransitionGuardReads[0]) != lineShippedOn ||
		len(u.Key) != 1 || u.Key[0] != "order_line_id" {
		t.Fatalf("derived declaration: key=%v transition=%+v reads=%v", u.Key, u.Transition, u.TransitionGuardReads)
	}
	chain := startNormalGuardChain(t, fixture, root)
	t.Cleanup(func() {
		if t.Failed() {
			t.Logf("host/app stderr:\n%s", chain.hostStderr.String())
		}
	})

	send := func(lineID string) guardScopeRaceAnswer {
		raw, err := json.Marshal(map[string]any{"order_line_id": lineID, "expectedVersion": "1"})
		if err != nil {
			return guardScopeRaceAnswer{err: err}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		request, err := http.NewRequestWithContext(ctx, http.MethodPost, chain.appURL+u.Route, bytes.NewReader(raw))
		if err != nil {
			return guardScopeRaceAnswer{err: err}
		}
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set(normalStartHostHeader, normalStartToken(t, fixture.sessionKey, "editor"))
		issued, err := fixture.csrfIssuer.Issue(webcomposition.Principal{
			ProviderID: normalStartHostProvider, Issuer: normalStartHostIssuer,
			Subject: "editor", PrincipalID: "principal-editor",
		})
		if err != nil {
			return guardScopeRaceAnswer{err: err}
		}
		request.AddCookie(issued.Cookie)
		request.Header.Set("X-CSRF-Token", issued.Token)
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			return guardScopeRaceAnswer{err: err}
		}
		defer response.Body.Close()
		body, err := io.ReadAll(response.Body)
		got := guardScopeRaceAnswer{status: response.StatusCode, raw: strings.TrimSpace(string(body)), err: err}
		_ = json.Unmarshal(body, &got.answer)
		return got
	}

	reset := func(t *testing.T) map[string]map[string]any {
		t.Helper()
		if _, err := db.Exec(`delete from public.order_lines; delete from public.orders`); err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"seed-orders.sql", "seed.sql"} {
			content, err := os.ReadFile(filepath.Join(referenceWorkspacePath(t), "..", "..", "testdata", "destination-order-change", name))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(string(content)); err != nil {
				t.Fatal(err)
			}
		}
		rows := guardRows(t, independent)
		line := rows["line|3"]
		if len(rows) != 8 || line["order_id"] != float64(1001) || line["status"] != "open" ||
			line["shipped_on"] != nil || line["row_version"] != float64(1) || rows["line|4"]["order_id"] != float64(1002) {
			t.Fatalf("unexpected seed: %v", rows)
		}
		return rows
	}

	// check compares the answer and ALL columns of ALL rows.
	check := func(t *testing.T, got guardScopeRaceAnswer, status int, code, conflict string, want map[string]map[string]any, line string) {
		t.Helper()
		if got.err != nil {
			t.Fatal(got.err)
		}
		after := guardRows(t, independent)
		shown, _ := json.Marshal(after[line])
		t.Logf("RESULT HTTP %d status=%q code=%q conflict=%q %s=%s", got.status, got.answer.Status, got.answer.Code, got.answer.Conflict, line, shown)
		if got.status != status || got.answer.Code != code || got.answer.Conflict != conflict {
			t.Errorf("answer %d code=%q conflict=%q, want %d code=%q conflict=%q; body=%s",
				got.status, got.answer.Code, got.answer.Conflict, status, code, conflict, got.raw)
		}
		if status == http.StatusOK && got.answer.Status != "applied" {
			t.Errorf("status %q, want applied", got.answer.Status)
		}
		if !reflect.DeepEqual(after, want) {
			t.Errorf("UNEXPECTED rows:\n got %v\nwant %v", after, want)
		}
	}

	assertWhere := func(t *testing.T, query string) {
		t.Helper()
		lower := strings.ToLower(strings.TrimSpace(query))
		if !strings.HasPrefix(lower, "update ") || strings.Count(lower, " where ") != 1 || strings.Contains(lower, ";") {
			t.Fatalf("the blocked statement is not one UPDATE with one WHERE: %s", query)
		}
		_, where, _ := strings.Cut(lower, " where ")
		for name, pattern := range map[string]string{
			"key":          `\border_line_id"?\s*=\s*(\$\d+|'3')`,
			"source state": `\bstatus"?\s*=\s*(\$\d+|'open')`,
			"guard":        `\bshipped_on"?\s+is\s+null`,
			"order_id":     `\border_id"?\s*=\s*(\$\d+|'1001')`,
			"row_version":  `\brow_version"?\s*=\s*(\$\d+|'1')`,
		} {
			if !regexp.MustCompile(pattern).MatchString(where) {
				t.Errorf("WHERE lacks the %s condition: %s", name, where)
			}
		}
	}

	// blocked runs one save of line 3 while another transaction holds its row lock.
	blocked := func(t *testing.T, before map[string]map[string]any, blockerSQL string, commit bool) guardScopeRaceAnswer {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		tx, err := db.BeginTx(ctx, &sql.TxOptions{})
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback() }()
		var blockerPID int
		if err := tx.QueryRow(`select pg_backend_pid()`).Scan(&blockerPID); err != nil {
			t.Fatal(err)
		}
		result, err := tx.Exec(blockerSQL)
		if err != nil {
			t.Fatal(err)
		}
		if n, _ := result.RowsAffected(); n != 1 {
			t.Fatalf("blocker changed %d rows", n)
		}
		done := make(chan guardScopeRaceAnswer, 1)
		go func() { done <- send("3") }()

		var queries []string
		deadline := time.Now().Add(20 * time.Second)
		for len(queries) == 0 {
			rows, err := independent.Query(`select query from pg_stat_activity
				where datname = current_database() and $1::int = any(pg_blocking_pids(pid))`, blockerPID)
			if err != nil {
				t.Fatal(err)
			}
			for rows.Next() {
				var query string
				if err := rows.Scan(&query); err != nil {
					t.Fatal(err)
				}
				queries = append(queries, query)
			}
			if err := rows.Err(); err != nil {
				t.Fatal(err)
			}
			rows.Close()
			select {
			case early := <-done:
				t.Fatalf("the save answered before anything blocked: %d %s %v", early.status, early.raw, early.err)
			default:
			}
			if time.Now().After(deadline) {
				t.Fatal("no statement became blocked by the blocker")
			}
			time.Sleep(20 * time.Millisecond)
		}
		if len(queries) != 1 {
			t.Fatalf("%d blocked statements: %q", len(queries), queries)
		}
		t.Logf("BLOCKED SQL: %s", queries[0])
		assertWhere(t, queries[0])
		select {
		case early := <-done:
			t.Fatalf("the save answered while its UPDATE should be blocked: %d %s", early.status, early.raw)
		case <-time.After(300 * time.Millisecond):
		}
		if during := guardRows(t, independent); !reflect.DeepEqual(during, before) {
			t.Fatalf("committed state while blocked differs: %v", during)
		}
		if commit {
			err = tx.Commit()
		} else {
			err = tx.Rollback()
		}
		if err != nil {
			t.Fatal(err)
		}
		return <-done
	}

	applied := func(before map[string]map[string]any) map[string]map[string]any {
		want := guardCopyRows(before)
		want["line|3"]["status"] = "cancelled"
		want["line|3"]["row_version"] = float64(2)
		return want
	}
	const conflictCode = "SAVE_EXPECTED_STATE_CONFLICT"
	const move = `update public.order_lines set order_id = 1002 where order_line_id = 3`
	const fill = `update public.order_lines set shipped_on = date '2026-12-01' where order_line_id = 3`

	t.Run("G1_satisfied_in_scope", func(t *testing.T) {
		before := reset(t)
		check(t, send("3"), http.StatusOK, "", "", applied(before), "line|3")
	})
	t.Run("G2_moved_while_blocked", func(t *testing.T) {
		before := reset(t)
		got := blocked(t, before, move, true)
		want := guardCopyRows(before)
		want["line|3"]["order_id"] = float64(1002)
		check(t, got, http.StatusConflict, conflictCode, webcomposition.ConflictExpectedState, want, "line|3")
	})
	t.Run("G3_guard_filled_while_blocked", func(t *testing.T) {
		before := reset(t)
		got := blocked(t, before, fill, true)
		want := guardCopyRows(before)
		want["line|3"]["shipped_on"] = "2026-12-01"
		check(t, got, http.StatusConflict, conflictCode, webcomposition.ConflictExpectedState, want, "line|3")
	})
	t.Run("G4_moved_and_filled_while_blocked", func(t *testing.T) {
		before := reset(t)
		got := blocked(t, before, `update public.order_lines set order_id = 1002, shipped_on = date '2026-12-01' where order_line_id = 3`, true)
		want := guardCopyRows(before)
		want["line|3"]["order_id"] = float64(1002)
		want["line|3"]["shipped_on"] = "2026-12-01"
		check(t, got, http.StatusConflict, conflictCode, webcomposition.ConflictExpectedState, want, "line|3")
	})
	t.Run("G5_blocker_rolls_back", func(t *testing.T) {
		before := reset(t)
		got := blocked(t, before, move, false)
		check(t, got, http.StatusOK, "", "", applied(before), "line|3")
	})
	t.Run("G6_other_order", func(t *testing.T) {
		before := reset(t)
		check(t, send("4"), http.StatusForbidden, "TARGET_OUT_OF_SCOPE", "", before, "line|4")
	})
	t.Run("G7_guard_already_filled", func(t *testing.T) {
		reset(t)
		if _, err := db.Exec(fill); err != nil {
			t.Fatal(err)
		}
		before := guardRows(t, independent)
		check(t, send("3"), http.StatusUnprocessableEntity, "TRANSITION_GUARD_NOT_SATISFIED", "", before, "line|3")
	})
	t.Run("G8_moved_and_version_raised_while_blocked", func(t *testing.T) {
		before := reset(t)
		got := blocked(t, before, `update public.order_lines set order_id = 1002, row_version = row_version + 1 where order_line_id = 3`, true)
		want := guardCopyRows(before)
		want["line|3"]["order_id"] = float64(1002)
		want["line|3"]["row_version"] = float64(2)
		check(t, got, http.StatusConflict, conflictCode, webcomposition.ConflictRowVersion, want, "line|3")
	})
}

type guardScopeRaceAnswer struct {
	status int
	answer webcomposition.DeclaredUpdateAnswer
	raw    string
	err    error
}
