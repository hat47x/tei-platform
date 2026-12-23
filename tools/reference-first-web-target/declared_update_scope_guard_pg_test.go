//go:build !tei_order_only && !tei_repair_only

package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tei/internal/core"
	"tei/internal/operations"
	"tei/internal/workspace"
	webcomposition "tei/reference/web-composition/go-host"
)

const (
	scopeGuardOperation = "order_entry.cancel_line_reference"
	scopeGuardAction    = "order_entry.cancel_line_reference"
	scopeGuardRoute     = "/order-lines/cancel-reference"
	scopeGuardRule      = "sales.order_line.cancel_without_payment_instruction"
	scopeGuardPayment   = "sales.order_line.payment_instruction_no"
	scopeGuardStatus    = "sales.order_line.status"
)

// normalStartLineGuardedWorkspace adds a public-model transition on the
// already relation-stored order line: approved -> cancelled, fixed target from
// the transition, and one Requires guard on a nullable line column. The key is
// order_line_id and the order scope remains the existing relation storage
// sales.order.order_id -> order_id. No new declaration syntax is introduced.
func normalStartLineGuardedWorkspace(t *testing.T) string {
	t.Helper()
	root := normalStartWorkspace(t)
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
		"    attribute version type std.integer\n}",
		"    attribute version type std.integer\n    attribute status type sales.order_status\n    attribute payment_instruction_no type std.code\n}")
	edit("databases/sales-core/persistence/order-line.tei",
		"    column sales.order_line.version -> row_version storage int64 required\n",
		"    column sales.order_line.version -> row_version storage int64 required\n    column sales.order_line.status -> line_status storage varchar required\n    column sales.order_line.payment_instruction_no -> payment_instruction_no storage varchar optional\n")
	edit("databases/sales-core/contracts/order-line.tei",
		"    write sales.order_line.unit_price\n",
		"    write sales.order_line.unit_price\n    write sales.order_line.status\n")
	write("semantic/sales/line-guard.tei.md", "# Order line cancellation guard\n\n```tei\nnamespace sales\n\nrule "+scopeGuardRule+":\n    "+scopeGuardPayment+" is sales.line_is_absent\n```\n")
	write("semantic/sales/line-cancel-actions.tei", `namespace sales

capability sales.order_line.cancel_reference {
    input order_line_id sales.order_line_id
    input status sales.order_status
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
    transition sales.order_line.status from approved -> cancelled requires `+scopeGuardRule+`
    interaction {
        command sales.order_line.cancel_reference {
            input order_line_id sales.order_line.order_line_id
            input status sales.order_line.status
            bind http-api {
                route "`+scopeGuardRoute+`"
                method post
                body json
            }
        }
    }
}
`)
	write("applications/order-entry/realizations/cancel-line-reference.tei",
		"realize sales.order_line.cancel_reference with custom go\n")
	return root
}

func scopeGuardLineSnapshot(t *testing.T, db *sql.DB) []string {
	t.Helper()
	rows, err := db.Query(`select order_line_id||'|'||order_id||'|'||line_status||'|'||coalesce(payment_instruction_no,'NULL')||'|v'||row_version from public.order_lines order by order_line_id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			t.Fatal(err)
		}
		out = append(out, line)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

type scopeGuardAnswer struct {
	status int
	answer webcomposition.DeclaredUpdateAnswer
	raw    string
	err    error
}

func scopeGuardRequest(t *testing.T, fixture guardWiringFixture, serverURL string, body map[string]any) *http.Request {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	request, err := http.NewRequest(http.MethodPost, serverURL+fixture.update.Route, bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set(normalStartHostHeader, normalStartToken(t, fixture.sessionKey, "editor"))
	issued, err := fixture.csrfIssuer.Issue(webcomposition.Principal{
		ProviderID: normalStartHostProvider, Issuer: normalStartHostIssuer,
		Subject: "editor", PrincipalID: "principal-editor",
	})
	if err != nil {
		t.Fatal(err)
	}
	request.AddCookie(issued.Cookie)
	request.Header.Set("X-CSRF-Token", issued.Token)
	return request
}

func scopeGuardDo(request *http.Request) scopeGuardAnswer {
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return scopeGuardAnswer{err: err}
	}
	defer response.Body.Close()
	payload, err := io.ReadAll(response.Body)
	out := scopeGuardAnswer{status: response.StatusCode, raw: strings.TrimSpace(string(payload)), err: err}
	_ = json.Unmarshal(payload, &out.answer)
	return out
}

// TestTheOrderLineScopeAndGuardShareTheSameAtomicUpdate builds a guarded,
// versioned transition on sales.order_line through the existing public model.
// Its UPDATE must carry the complete line key, old source state, business
// version, both typed expected-state columns (the NULL guard read and the
// relation-stored order scope), and advance only the fixed transition target.
func TestTheOrderLineScopeAndGuardShareTheSameAtomicUpdate(t *testing.T) {
	db := normalStartDB(t)
	normalStartLineTables(t, db)
	for _, statement := range []string{
		`alter table public.order_lines add column line_status varchar not null default 'approved'`,
		`alter table public.order_lines add column payment_instruction_no varchar`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	root := normalStartLineGuardedWorkspace(t)
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	update, err := operations.DeriveDeclaredUpdate(loaded.World, "order_entry", core.CanonicalID(scopeGuardOperation))
	if err != nil {
		t.Fatal(err)
	}
	if update.Transition == nil || update.Transition.Attribute != scopeGuardStatus ||
		update.Transition.From != "approved" || update.Transition.To != "cancelled" ||
		len(update.Transition.Requires) != 1 || update.Transition.Requires[0] != scopeGuardRule {
		t.Fatalf("derived guarded transition=%+v, want approved -> cancelled with %s", update.Transition, scopeGuardRule)
	}
	if !update.Versioned || len(update.Key) != 1 || update.Key[0] != "order_line_id" ||
		update.Route != scopeGuardRoute {
		t.Fatalf("derived update=%+v, want versioned order_line_id route %s", update, scopeGuardRoute)
	}
	scopeValues, err := declaredUpdateScopeValues(loaded.World, update, "1001")
	if err != nil || len(scopeValues) != 1 || scopeValues[core.CanonicalID("sales.order.order_id")] != "1001" {
		t.Fatalf("derived scope=%v err=%v, want sales.order.order_id=1001", scopeValues, err)
	}

	fixture := buildGuardWiring(t, root, scopeGuardOperation, scopeGuardAction, db, nil)
	if fixture.update.TransitionGuardReads == nil || len(fixture.update.TransitionGuardReads) != 1 ||
		fixture.update.TransitionGuardReads[0] != core.CanonicalID(scopeGuardPayment) {
		t.Fatalf("guard reads=%v, want %s", fixture.update.TransitionGuardReads, scopeGuardPayment)
	}
	server := httptest.NewServer(fixture.wiring.Handler)
	t.Cleanup(server.Close)
	independent := guardIndependentDB(t)

	reset := func(t *testing.T) {
		t.Helper()
		if _, err := db.Exec(`update public.order_lines set order_id=1001, line_status='approved', payment_instruction_no=null, row_version=1 where order_line_id=3`); err != nil {
			t.Fatal(err)
		}
	}
	body := func(version string) map[string]any {
		return map[string]any{"order_line_id": "3", "expectedVersion": version, "workspaceRevision": fixture.revision}
	}
	unchanged := func(t *testing.T, label string, want []string) {
		t.Helper()
		got := scopeGuardLineSnapshot(t, db)
		if strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Fatalf("%s changed the wrong rows:\n got:\n%s\nwant:\n%s", label, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	}
	replacedLine := func(before []string, line string) []string {
		want := append([]string(nil), before...)
		want[2] = line
		return want
	}

	t.Run("positive control applies once and advances the fixed target", func(t *testing.T) {
		reset(t)
		before := scopeGuardLineSnapshot(t, db)
		got := scopeGuardDo(scopeGuardRequest(t, fixture, server.URL, body("1")))
		if got.err != nil {
			t.Fatal(got.err)
		}
		if got.status != http.StatusOK || got.answer.Status != "applied" {
			t.Fatalf("positive guarded scoped transition: status=%d body=%s", got.status, got.raw)
		}
		unchanged(t, "positive guarded scoped transition", replacedLine(before, "3|1001|cancelled|NULL|v2"))
	})

	t.Run("old version conflicts before guard or scope can write", func(t *testing.T) {
		reset(t)
		before := scopeGuardLineSnapshot(t, db)
		got := scopeGuardDo(scopeGuardRequest(t, fixture, server.URL, body("0")))
		if got.err != nil {
			t.Fatal(got.err)
		}
		if got.status != http.StatusConflict || got.answer.Conflict != webcomposition.ConflictRowVersion {
			t.Fatalf("old version: status=%d body=%s, want 409 row-version", got.status, got.raw)
		}
		unchanged(t, "old version", before)
	})

	blocker := func(t *testing.T, blockerSQL, version string) (scopeGuardAnswer, string) {
		t.Helper()
		reset(t)
		before := scopeGuardLineSnapshot(t, db)
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		tx, err := independent.BeginTx(ctx, nil)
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
			t.Fatalf("blocker changed %d rows, want 1", n)
		}
		done := make(chan scopeGuardAnswer, 1)
		request := scopeGuardRequest(t, fixture, server.URL, body(version))
		go func() { done <- scopeGuardDo(request) }()

		var pid int
		var query, waitType, waitEvent string
		deadline := time.Now().Add(20 * time.Second)
		for {
			err := db.QueryRow(`select pid, query, coalesce(wait_event_type,''), coalesce(wait_event,'')
				from pg_stat_activity where datname = current_database() and $1::int = any(pg_blocking_pids(pid))`,
				blockerPID).Scan(&pid, &query, &waitType, &waitEvent)
			if err == nil {
				break
			}
			if err != sql.ErrNoRows {
				t.Fatal(err)
			}
			select {
			case early := <-done:
				t.Fatalf("the save answered before its UPDATE blocked: status=%d body=%s err=%v", early.status, early.raw, early.err)
			default:
			}
			if time.Now().After(deadline) {
				t.Fatal("no update became blocked by the blocker")
			}
			time.Sleep(20 * time.Millisecond)
		}
		if !strings.HasPrefix(strings.ToLower(query), "update ") {
			t.Fatalf("the blocked statement is not an UPDATE: %s", query)
		}
		select {
		case early := <-done:
			t.Fatalf("the save answered while its UPDATE was blocked: status=%d body=%s", early.status, early.raw)
		case <-time.After(300 * time.Millisecond):
		}
		unchanged(t, "blocked save before the blocker commits", before)
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		got := <-done
		if got.err != nil {
			t.Fatal(got.err)
		}
		return got, query
	}

	checkConditions := func(t *testing.T, query string) {
		t.Helper()
		compact := strings.Join(strings.Fields(query), " ")
		for _, condition := range []string{
			`"order_line_id" = $`,
			`"order_id" = $`,
			`"payment_instruction_no" is null`,
			`"line_status" = $`,
			`"row_version" = $`,
		} {
			if !strings.Contains(compact, condition) {
				t.Fatalf("the waiting guarded/scoped UPDATE lacks %s: %s", condition, query)
			}
		}
	}

	t.Run("guard-only change by another connection cannot be overwritten", func(t *testing.T) {
		reset(t)
		before := scopeGuardLineSnapshot(t, db)
		got, query := blocker(t, `update public.order_lines set payment_instruction_no='PI-100' where order_line_id=3`, "1")
		checkConditions(t, query)
		if got.status != http.StatusConflict || got.answer.Conflict != webcomposition.ConflictExpectedState {
			t.Fatalf("guard-only change: status=%d body=%s, want 409 expected-state", got.status, got.raw)
		}
		unchanged(t, "guard-only change", replacedLine(before, "3|1001|approved|PI-100|v1"))
	})

	t.Run("stored source-state change by another connection cannot be overwritten", func(t *testing.T) {
		reset(t)
		before := scopeGuardLineSnapshot(t, db)
		got, query := blocker(t, `update public.order_lines set line_status='draft' where order_line_id=3`, "1")
		checkConditions(t, query)
		if got.status != http.StatusConflict || got.answer.Conflict != webcomposition.ConflictExpectedState {
			t.Fatalf("source-state change: status=%d body=%s, want 409 expected-state", got.status, got.raw)
		}
		unchanged(t, "source-state change", replacedLine(before, "3|1001|draft|NULL|v1"))
	})

	t.Run("scope-only change by another connection cannot be overwritten", func(t *testing.T) {
		reset(t)
		before := scopeGuardLineSnapshot(t, db)
		got, query := blocker(t, `update public.order_lines set order_id=1002 where order_line_id=3`, "1")
		checkConditions(t, query)
		if got.status != http.StatusConflict || got.answer.Conflict != webcomposition.ConflictExpectedState {
			t.Fatalf("scope-only change: status=%d body=%s, want 409 expected-state", got.status, got.raw)
		}
		unchanged(t, "scope-only change", replacedLine(before, "3|1002|approved|NULL|v1"))
	})

	t.Run("both guard and scope changes by another connection cannot be overwritten", func(t *testing.T) {
		reset(t)
		before := scopeGuardLineSnapshot(t, db)
		got, query := blocker(t, `update public.order_lines set payment_instruction_no='PI-100', order_id=1002 where order_line_id=3`, "1")
		checkConditions(t, query)
		if got.status != http.StatusConflict || got.answer.Conflict != webcomposition.ConflictExpectedState {
			t.Fatalf("guard and scope change: status=%d body=%s, want 409 expected-state", got.status, got.raw)
		}
		unchanged(t, "guard and scope change", replacedLine(before, "3|1002|approved|PI-100|v1"))
	})

	t.Run("version-only change by another connection cannot be overwritten", func(t *testing.T) {
		reset(t)
		before := scopeGuardLineSnapshot(t, db)
		got, query := blocker(t, `update public.order_lines set row_version=2 where order_line_id=3`, "1")
		checkConditions(t, query)
		if got.status != http.StatusConflict || got.answer.Conflict != webcomposition.ConflictRowVersion {
			t.Fatalf("version-only change: status=%d body=%s, want 409 row-version", got.status, got.raw)
		}
		unchanged(t, "version-only change", replacedLine(before, "3|1001|approved|NULL|v2"))
	})
}
