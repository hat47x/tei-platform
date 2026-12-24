package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tei/internal/command"
	"tei/internal/operations"
	"tei/internal/saveunit"
	"tei/internal/sourceindex"
	"tei/internal/workspace"
	webcomposition "tei/reference/web-composition/go-host"
)

const review03Line = "order_entry.update.sales.order_line"

// review03Wrapper is an embedding's Executor: it commits its own row, then runs
// the standard save.
type review03Wrapper struct {
	inner  command.Executor
	db     *sql.DB
	writes bool
	mark   bool
}

func (w review03Wrapper) Execute(ctx context.Context, request command.Request) (command.Result, error) {
	if w.writes {
		if _, err := w.db.ExecContext(ctx, `insert into public.review_outbox default values`); err != nil {
			return command.Result{}, err
		}
	}
	result, err := w.inner.Execute(ctx, request)
	if err != nil && w.mark {
		return command.Result{}, command.NewUnknownExecutionError("OUTBOX_WRITTEN", "the outbox row is committed", err)
	}
	return result, err
}

func TestReview03WrappedRefusalAfterACommittedWrite(t *testing.T) {
	db := normalStartDB(t)
	root := shelfWorkspace(t, shelfShape{statusInput: true})
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	line, err := operations.DeriveDeclaredUpdate(loaded.World, "order_entry", review03Line)
	if err != nil {
		t.Fatal(err)
	}
	mappings, err := command.PostgresMappingsFromWorld(loaded.World)
	if err != nil {
		t.Fatal(err)
	}
	store, err := saveunit.NewPostgresStore(db, command.WorldSemantics{World: loaded.World}, mappings)
	if err != nil {
		t.Fatal(err)
	}
	scope, err := declaredUpdateScopeValues(loaded.World, line, "1001")
	if err != nil {
		t.Fatal(err)
	}
	standard := command.PostgresDataExecutor{World: loaded.World, Store: store, ScopeValues: scope}
	exec := func(q string) {
		t.Helper()
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { _, _ = db.Exec(`drop table if exists public.review_outbox`) })
	refuse := `create function public.review_fail() returns trigger language plpgsql as $$ begin raise exception 'driver text' using errcode = '23514'; end $$;
		create trigger review_fail before update on public.order_lines for each row execute function public.review_fail()`
	for _, c := range []struct {
		name     string
		executor command.Executor
		version  string
		install  string
		outbox   int
		// what the answer must say
		status int
		code   string
		answer string
	}{
		{"standard/stale", standard, "7", "", 0, 409, "SAVE_EXPECTED_STATE_CONFLICT", "rejected"},
		{"standard/constraint", standard, "1", refuse, 0, 400, "COMMAND_BUSINESS_DENIED", "rejected"},
		{"marked/stale", review03Wrapper{standard, db, true, true}, "7", "", 1, 502, "COMMAND_EFFECT_UNKNOWN", "unknown"},
		{"marked/constraint", review03Wrapper{standard, db, true, true}, "1", refuse, 1, 502, "COMMAND_EFFECT_UNKNOWN", "unknown"},
		// Unmarked: the PR answers 400 COMMAND_EXECUTION_FAILED. The claims are judged below.
		{"unmarked/stale", review03Wrapper{standard, db, true, false}, "7", "", 1, 400, "COMMAND_EXECUTION_FAILED", "rejected"},
		{"unmarked/constraint", review03Wrapper{standard, db, true, false}, "1", refuse, 1, 400, "COMMAND_EXECUTION_FAILED", "rejected"},
		{"pass-through/stale", review03Wrapper{standard, db, false, false}, "7", "", 0, 400, "COMMAND_EXECUTION_FAILED", "rejected"},
	} {
		t.Run(c.name, func(t *testing.T) {
			normalStartLineTables(t, db)
			exec(`drop function if exists public.review_fail() cascade; drop table if exists public.review_outbox; create table public.review_outbox (id bigserial primary key)`)
			if c.install != "" {
				exec(c.install)
				defer exec(`drop function public.review_fail() cascade`)
			}
			before := normalStartSnapshot(t, db)
			var sent command.Request
			host := command.Invoker{World: loaded.World, Authorizer: review03Requests{&sent}, Executor: c.executor, DurableStore: true}
			server := httptest.NewServer(webcomposition.DeclaredUpdateHandler{Update: line, Revision: "r", Invoker: host})
			defer server.Close()
			body := `{"order_line_id":"3","unit_price":"25","expected":{"unit_price":"0"},"expectedVersion":"` + c.version + `","workspaceRevision":"r"}`
			response, err := http.Post(server.URL+line.Route, "application/json", strings.NewReader(body))
			if err != nil {
				t.Fatal(err)
			}
			defer response.Body.Close()
			var raw bytes.Buffer
			_, _ = raw.ReadFrom(response.Body)
			var answer webcomposition.DeclaredUpdateAnswer
			_ = json.Unmarshal(raw.Bytes(), &answer)
			var written int
			if err := db.QueryRow(`select count(*) from public.review_outbox`).Scan(&written); err != nil {
				t.Fatal(err)
			}
			t.Logf("RESULT %s status=%d committed-outbox=%d body=%s", c.name, response.StatusCode, written, strings.TrimSpace(raw.String()))
			if written != c.outbox {
				t.Errorf("outbox=%d, want %d", written, c.outbox)
			}
			if after := normalStartSnapshot(t, db); strings.Join(after, ";") != strings.Join(before, ";") {
				t.Errorf("the business rows changed: %v", after)
			}
			if response.StatusCode != c.status || answer.Code != c.code || answer.Status != c.answer {
				t.Errorf("status=%d body=%s, want %d %s %s", response.StatusCode, raw.String(), c.status, c.code, c.answer)
			}
			if strings.Contains(raw.String(), "driver text") {
				t.Errorf("driver text leaked: %s", raw.String())
			}
			t.Run("claim", func(t *testing.T) {
				if written > 0 && strings.Contains(answer.Message, "was not saved") {
					t.Errorf("CLAIM a committed write is answered as %q", answer.Message)
				}
			})
			t.Run("retry", func(t *testing.T) {
				_, err := host.Invoke(context.Background(), sent)
				var execution *command.ExecutionError
				if !errors.As(err, &execution) {
					t.Fatalf("no ExecutionError: %v", err)
				}
				t.Logf("AXES %s code=%s kind=%v retry=%v unknown=%v", c.name, execution.Code, execution.Kind(), execution.Retryable(), command.EffectMayBeUnknown(err))
			})
		})
	}
}

// review03Requests keeps the request the Host built, to ask the Invoker the same.
type review03Requests struct{ sent *command.Request }

func (r review03Requests) Authorize(ctx context.Context, request command.Request) error {
	*r.sent = request
	return command.ReferenceAuthorizer{}.Authorize(ctx, request)
}

// A normal Host start: while a save waits for the business row, a revocation has
// to wait for that save, because the check locked the permission row in the same
// transaction. The control asks on another connection and must not hold it.
func TestReview03RevocationWaitsForTheSaveThatWasConfirmed(t *testing.T) {
	db := normalStartDB(t)
	root := shelfWorkspace(t, shelfShape{statusInput: true})
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	index, err := workspace.BuildSourceIndex(root, loaded)
	if err != nil {
		t.Fatal(err)
	}
	revision := sourceindex.ModelRevision(index)
	shelfPath, authzPath, sessionKey, csrfIssuer := shelfConfig(t, root)
	appendRule(t, authzPath, "ORDER_EDITOR", shelfOperation, shelfResource+"SL-1")
	raw, err := os.ReadFile(shelfPath)
	if err != nil {
		t.Fatal(err)
	}
	linePath := filepath.Join(t.TempDir(), "line.json")
	if err := os.WriteFile(linePath, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	rewriteDeclaredOperation(t, linePath, review03Line, normalStartHostAction)
	setShelfScope(t, linePath, "1001")
	line, err := operations.DeriveDeclaredUpdate(loaded.World, "order_entry", review03Line)
	if err != nil {
		t.Fatal(err)
	}
	const question = `select enabled from public.effect_permission where subject = $1 and resource = $2`
	allow := func(row *sql.Row) error {
		var enabled bool
		if err := row.Scan(&enabled); errors.Is(err, sql.ErrNoRows) || err == nil && !enabled {
			return errHostEffectDenied
		} else if err != nil {
			return err
		}
		return nil
	}
	sameTx := true
	asked := make(chan struct{}, 8)
	address := freeLoopbackAddress(t)
	t.Setenv("TEI_WEB_READ_PG_DSN", os.Getenv("TEI_TEST_POSTGRES_DSN"))
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- runCombinedWebTargetWithHost(ctx, webHostWiring{
			hostEffect: func(ctx context.Context, s, r string) error { return allow(db.QueryRowContext(ctx, question, s, r)) },
			confirmEffect: func(ctx context.Context, tx *sql.Tx, s, r string) error {
				var err error
				if sameTx {
					err = allow(tx.QueryRowContext(ctx, question+` for update`, s, r))
				} else {
					err = allow(db.QueryRowContext(ctx, question+` for update`, s, r))
				}
				asked <- struct{}{}
				return err
			},
		}, []string{
			"-workspace", root, "-application", "order_entry",
			"-baseline-id", testBaselineID, "-baseline-revision", testBaselineRevision,
			"-target-revision", testTargetRevision, "-listen", address,
			"-legacy-users", legacyFixturePath(t, "users.json"), "-legacy-authorization", authzPath,
			"-serve-read-from-db", "-declared-update-config", shelfPath, "-declared-update-config", linePath,
		})
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Error("the Host did not stop")
		}
	})
	var stderr bytes.Buffer
	waitHTTPWithStderr(t, "http://"+address+"/healthz", 25*time.Second, &stderr)

	revoke := func(wait string) error {
		tx, err := db.Begin()
		if err != nil {
			return err
		}
		defer tx.Rollback()
		if _, err := tx.Exec(`set local lock_timeout = '` + wait + `'`); err != nil {
			return err
		}
		if _, err := tx.Exec(`update public.effect_permission set enabled = false`); err != nil {
			return err
		}
		return tx.Commit()
	}
	for _, path := range []struct {
		name, route, lock string
		body              map[string]any
		row               func() string
		after             string
	}{
		{"line", line.Route, `select 1 from public.order_lines where order_line_id = 3 for update`,
			map[string]any{"order_line_id": "3", "unit_price": "25", "expected": map[string]string{"unit_price": "0"}},
			func() string { return normalStartSnapshot(t, db)[2] }, "3|1001|2|C-300|5.00|25.00||v2"},
		{"target", "/shelf-labels/approve", `select 1 from public.shelf_labels where label_code = 'SL-1' for update`,
			map[string]any{"label_code": "SL-1"},
			func() string { return strings.Split(shelfSnapshot(t, db), ";")[0] }, "(SL-1,approved,2,old)"},
	} {
		path.body["expectedVersion"], path.body["workspaceRevision"] = "1", revision
		for _, same := range []bool{true, false} {
			name := path.name + "/same transaction"
			if !same {
				name = path.name + "/control: another connection"
			}
			t.Run(name, func(t *testing.T) {
				normalStartLineTables(t, db)
				shelfTables(t, db)
				for _, q := range []string{`drop table if exists public.effect_permission`,
					`create table public.effect_permission (subject text, resource text, enabled boolean not null, primary key (subject, resource))`,
					`insert into public.effect_permission values ('subject-order-editor', 'order/1001', true), ('subject-order-editor', '` + shelfResource + `SL-1', true)`} {
					if _, err := db.Exec(q); err != nil {
						t.Fatal(err)
					}
				}
				t.Cleanup(func() { _, _ = db.Exec(`drop table if exists public.effect_permission`) })
				sameTx = same
				holder, err := db.Begin()
				if err != nil {
					t.Fatal(err)
				}
				defer holder.Rollback()
				if _, err := holder.Exec(path.lock); err != nil {
					t.Fatal(err)
				}
				answers := make(chan shelfAnswer, 1)
				go func() {
					answers <- shelfPost(t, "http://"+address+path.route, sessionKey, csrfIssuer, "editor", path.body)
				}()
				select {
				case <-asked:
				case got := <-answers:
					t.Fatalf("answered before the check: %d %s", got.status, got.raw)
				case <-time.After(10 * time.Second):
					t.Fatal("the save never asked")
				}
				time.Sleep(200 * time.Millisecond) // let it reach the held row
				blocked := revoke("700ms")
				if same && (blocked == nil || !strings.Contains(blocked.Error(), "55P03")) {
					t.Errorf("the revocation did not wait for the save: %v", blocked)
				}
				if !same && blocked != nil {
					t.Errorf("control: the revocation waited: %v", blocked)
				}
				_ = holder.Rollback()
				got := <-answers
				t.Logf("RESULT %s revocation=%v answer=%d %s row=%s", name, blocked, got.status, strings.TrimSpace(got.raw), path.row())
				if got.status != 200 || path.row() != path.after {
					t.Errorf("status=%d body=%s row=%s", got.status, got.raw, path.row())
				}
				if same {
					if err := revoke("5s"); err != nil {
						t.Fatal(err)
					}
				}
				path.body["expectedVersion"] = "2"
				again := shelfPost(t, "http://"+address+path.route, sessionKey, csrfIssuer, "editor", path.body)
				path.body["expectedVersion"] = "1"
				if again.status != 403 || path.row() != path.after {
					t.Errorf("after the revocation: status=%d body=%s row=%s", again.status, again.raw, path.row())
				}
			})
		}
	}
}
