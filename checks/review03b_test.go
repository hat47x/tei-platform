package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"tei/internal/command"
	"tei/internal/core"
	sqlgenpostgres "tei/internal/database/sqlgen/postgres"
	"tei/internal/failure"
	"tei/internal/operations"
	"tei/internal/saveunit"
	"tei/internal/workspace"
	webcomposition "tei/reference/web-composition/go-host"
	display "tei/tools/reference-operation-result-display"
)

type review03bRequests struct{ sent *command.Request }

func (r review03bRequests) Authorize(ctx context.Context, request command.Request) error {
	*r.sent = request
	return command.ReferenceAuthorizer{}.Authorize(ctx, request)
}

type review03bNoBegin struct{}

func (review03bNoBegin) Begin(context.Context) (command.Transaction, error) {
	return nil, errors.New("synthetic: no transaction")
}

func TestReview03WhatAFailureSaysAboutSendingItAgain(t *testing.T) {
	db := normalStartDB(t)
	db.SetMaxIdleConns(0) // a case changes a column type; no prepared statement may outlive it
	root := shelfWorkspace(t, shelfShape{statusInput: true, caption: true})
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	derive := func(id string) operations.DeclaredUpdate {
		update, err := operations.DeriveDeclaredUpdate(loaded.World, "order_entry", core.CanonicalID(id))
		if err != nil {
			t.Fatal(err)
		}
		return update
	}
	line, shelf := derive("order_entry.update.sales.order_line"), derive(shelfOperation)
	mappings, err := command.PostgresMappingsFromWorld(loaded.World)
	if err != nil {
		t.Fatal(err)
	}
	on := func(db *sql.DB) command.PostgresDataExecutor {
		store, err := saveunit.NewPostgresStore(db, command.WorldSemantics{World: loaded.World}, mappings)
		if err != nil {
			t.Fatal(err)
		}
		return command.PostgresDataExecutor{World: loaded.World, Store: store}
	}
	good := on(db)
	gone, err := sql.Open("pgx", "postgres://nobody@127.0.0.1:1/none?sslmode=disable&connect_timeout=2")
	if err != nil {
		t.Fatal(err)
	}
	defer gone.Close()
	unconfirmed := good
	unconfirmed.ConfirmInTransaction = func(ctx context.Context, tx *sql.Tx, _ command.Request) error {
		_, err := tx.ExecContext(ctx, `do $$ begin raise exception 'driver text' using errcode = '55P03'; end $$`)
		return err
	}
	unavailable := good
	unavailable.ConfirmInTransaction = func(context.Context, *sql.Tx, command.Request) error {
		return fmt.Errorf("%w: driver text", webcomposition.ErrTargetPermissionUnavailable)
	}
	exec := func(q string) {
		t.Helper()
		if q == "" {
			return
		}
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	raise := func(code string) string {
		return `create function public.review_fail() returns trigger language plpgsql as $$ begin raise exception 'driver text' using errcode = '` + code + `'; end $$;
		create trigger review_fail before update on public.shelf_labels for each row execute function public.review_fail()`
	}
	atCommit := func(code string) string {
		return `create function public.review_fail() returns trigger language plpgsql as $$ begin raise exception 'driver text' using errcode = '` + code + `'; end $$;
		create constraint trigger review_fail after update on public.shelf_labels deferrable initially deferred for each row execute function public.review_fail()`
	}
	const drop = `drop function if exists public.review_fail() cascade`
	caption := func(v string) map[string]any {
		return map[string]any{"label_code": "SL-1", "caption": v, "expected": map[string]any{"caption": "old"}}
	}
	price := func(key, v, was string) map[string]any {
		return map[string]any{"order_line_id": key, "unit_price": v, "expected": map[string]any{"unit_price": was}}
	}
	for _, c := range []struct {
		name     string
		update   operations.DeclaredUpdate
		body     map[string]any
		install  string
		executor command.Executor
		unit     command.UnitOfWork
		recover  string           // undone before the resend: the fault passes
		after    command.Executor // the resend's Executor, when the fault was in it
		status   int
		code     string
		resend   int // the same request once more
	}{
		// the value is wrong, whatever the database's state is
		{name: "22001 too long", update: shelf, body: caption("123456"), install: `alter table public.shelf_labels alter column caption type varchar(5)`, status: 400, code: "COMMAND_EXECUTION_FAILED", resend: 400},
		{name: "22003 too large", update: line, body: price("3", "123456789", "0"), install: `alter table public.order_lines alter column unit_price type numeric(6,2)`, status: 400, code: "COMMAND_EXECUTION_FAILED", resend: 400},
		{name: "not a number", update: line, body: price("3", "abc", "0"), status: 400, code: "INVALID_COMMAND_INPUT", resend: 400},
		{name: "22P02 expected value", update: line, body: price("3", "25", "abc"), status: 400, code: "COMMAND_EXECUTION_FAILED", resend: 400},
		{name: "22021 NUL character", update: shelf, body: caption("a\u0000b"), status: 400, code: "COMMAND_EXECUTION_FAILED", resend: 400},
		{name: "key not an integer", update: line, body: price("abc", "25", "0"), status: 400, code: "COMMAND_EXECUTION_FAILED", resend: 400},
		{name: "key beyond int64", update: line, body: price("99999999999999999999", "25", "0"), status: 400, code: "COMMAND_EXECUTION_FAILED", resend: 400},
		// the same SQLSTATE, but at COMMIT
		{name: "22001 at commit", update: shelf, body: caption("new"), install: atCommit("22001"), recover: drop, status: 502, code: "COMMAND_EFFECT_UNKNOWN", resend: 200},
		// controls: the fault passes
		{name: "40001 in the update", update: shelf, body: caption("new"), install: raise("40001"), recover: drop, status: 400, code: "COMMAND_EXECUTION_FAILED", resend: 200},
		{name: "55P03 in the update", update: shelf, body: caption("new"), install: raise("55P03"), recover: drop, status: 400, code: "COMMAND_EXECUTION_FAILED", resend: 200},
		{name: "42501 no privilege", update: shelf, body: caption("new"), install: raise("42501"), recover: drop, status: 400, code: "COMMAND_EXECUTION_FAILED", resend: 200},
		// nothing started
		{name: "save cannot begin", update: shelf, body: caption("new"), executor: on(gone), after: good, status: 400, code: "COMMAND_EXECUTION_FAILED", resend: 200},
		{name: "check cannot answer", update: shelf, body: caption("new"), executor: unconfirmed, after: good, status: 400, code: "COMMAND_TRANSACTION_BEGIN_FAILED", resend: 200},
		{name: "permission unavailable", update: shelf, body: caption("new"), executor: unavailable, after: good, status: 503, code: "TARGET_PERMISSION_UNAVAILABLE", resend: 200},
		{name: "unit of work cannot begin", update: shelf, body: caption("new"), unit: review03bNoBegin{}, status: 400, code: "COMMAND_TRANSACTION_BEGIN_FAILED", resend: 400},
		// refused before the Command
		{name: "version not a number", update: shelf, body: map[string]any{"label_code": "SL-1", "caption": "new", "expected": map[string]any{"caption": "old"}, "expectedVersion": "x"}, status: 400, code: "INVALID_COMMAND_INPUT", resend: 400},
	} {
		t.Run(c.name, func(t *testing.T) {
			exec(drop)
			normalStartLineTables(t, db)
			shelfTables(t, db)
			exec(c.install)
			defer exec(drop)
			rows := func() string { return strings.Join(normalStartSnapshot(t, db), ";") + shelfSnapshot(t, db) }
			before := rows()
			if c.executor == nil {
				c.executor = good
			}
			if _, ok := c.body["expectedVersion"]; !ok {
				c.body["expectedVersion"] = "1"
			}
			c.body["workspaceRevision"] = "r"
			raw, _ := json.Marshal(c.body)
			var sent command.Request
			// what the normal Host binds for a declared transition
			bind := func(executor command.Executor) command.Executor {
				bound := executor.(command.PostgresDataExecutor)
				bound.FixedValues = map[core.CanonicalID]string{}
				for _, input := range c.update.FixedInputs {
					bound.FixedValues[input.Attribute] = input.Value
				}
				return bound
			}
			c.executor = bind(c.executor)
			invoker := command.Invoker{World: loaded.World, Authorizer: review03bRequests{&sent}, Executor: c.executor, UnitOfWork: c.unit, DurableStore: true}
			post := func(invoker command.Invoker) (int, webcomposition.DeclaredUpdateAnswer, string) {
				recorder := httptest.NewRecorder()
				webcomposition.DeclaredUpdateHandler{Update: c.update, Revision: "r", Invoker: invoker}.
					ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, c.update.Route, bytes.NewReader(raw)))
				var answer webcomposition.DeclaredUpdateAnswer
				_ = json.Unmarshal(recorder.Body.Bytes(), &answer)
				return recorder.Code, answer, strings.TrimSpace(recorder.Body.String())
			}
			status, answer, text := post(invoker)
			if status != c.status || answer.Code != c.code {
				t.Errorf("status=%d body=%s, want %d %s", status, text, c.status, c.code)
			}
			if strings.Contains(text, "driver") || strings.Contains(text, "SQLSTATE") {
				t.Errorf("driver text leaked: %s", text)
			}
			if got := rows(); got != before {
				t.Errorf("rows changed: %s", got)
			}
			screen, err := display.Classify(display.DeclaredUpdateAnswerEvidence(answer.Status, answer.Code, answer.Conflict, display.ReadOutcome{}))
			if err != nil {
				t.Fatal(err)
			}
			chain, general := "(not invoked)", "-"
			if sent.Capability != "" {
				_, failed := invoker.Invoke(context.Background(), sent)
				chain = ""
				for current := failed; current != nil; current = errors.Unwrap(current) {
					if f, ok := current.(failure.Failure); ok {
						chain += fmt.Sprintf(" > %s/%s/%s/unknown=%v", f.FailureCode(), f.Kind(), f.Retryable(), f.HasEffectUnknown())
					}
				}
				if table, ok := sqlgenpostgres.FailureOf(failed).(failure.Failure); ok {
					if _, same := failed.(failure.Failure); !same || table.FailureCode() != failed.(failure.Failure).FailureCode() {
						chain += fmt.Sprintf(" | table %s/%s/%s/unknown=%v", table.FailureCode(), table.Kind(), table.Retryable(), table.HasEffectUnknown())
					}
				}
				view, err := display.Classify(display.Evidence{Error: failed})
				if err != nil {
					t.Fatal(err)
				}
				general = fmt.Sprintf("%s/%s/%s", view.Category, view.Write, view.Resend)
			}
			exec(c.recover)
			again := invoker
			if c.after != nil {
				again.Executor = bind(c.after)
			}
			resent, _, resentText := post(again)
			if resent != c.resend {
				t.Errorf("resend: status=%d body=%s, want %d", resent, resentText, c.resend)
			}
			t.Logf("RESULT %s | http=%d %s %s | chain%s | screen=%s/%s/%s | general=%s | resend=%d",
				c.name, status, answer.Status, answer.Code, chain, screen.Category, screen.Write, screen.Resend, general, resent)
		})
	}
}
