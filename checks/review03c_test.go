package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"tei/internal/command"
	"tei/internal/operations"
	"tei/internal/saveunit"
	"tei/internal/workspace"
	webcomposition "tei/reference/web-composition/go-host"
	display "tei/tools/reference-operation-result-display"
)

// What an Executor passes on after its own committed write must never be answered
// as a refusal that wrote nothing, whichever PR introduced the refusal.
func TestReview03EveryRefusalAfterACommittedWrite(t *testing.T) {
	db := normalStartDB(t)
	loaded, err := workspace.Load(shelfWorkspace(t, shelfShape{statusInput: true}))
	if err != nil {
		t.Fatal(err)
	}
	line, err := operations.DeriveDeclaredUpdate(loaded.World, "order_entry", "order_entry.update.sales.order_line")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`create table if not exists public.review_outbox (id bigserial primary key)`); err != nil {
		t.Fatal(err)
	}
	for name, refusal := range map[string]error{
		"9367 config":         saveunit.DetailDigestUnsupported("driver text"),
		"9406 isolation":      &saveunit.SaveError{Code: "SAVE_TRANSACTION_BEGIN_FAILED", Message: "driver text", Cause: saveunit.ErrIsolationPrerequisite},
		"9406 digest":         &saveunit.SaveError{Code: "SAVE_DETAIL_DIGEST_CONFLICT", Message: "driver text"},
		"9406 parent missing": &saveunit.SaveError{Code: "SAVE_PG_PARENT_MISSING", Message: "driver text"},
		"9391 conflict":       &saveunit.ExpectedStateConflict{},
		"9390 denied":         &command.ExecutionError{Code: "COMMAND_UNAUTHORIZED", Message: "driver text"},
		"9390 unavailable":    fmt.Errorf("driver text: %w", webcomposition.ErrTargetPermissionUnavailable),
		"begin":               &command.ExecutionError{Code: "COMMAND_TRANSACTION_BEGIN_FAILED", Message: "driver text"},
	} {
		for _, marked := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/marked=%v", name, marked), func(t *testing.T) {
				answered := refusal
				if marked {
					answered = command.NewUnknownExecutionError("OUTBOX_WRITTEN", "driver text", refusal)
				}
				host := command.Invoker{World: loaded.World, Authorizer: command.ReferenceAuthorizer{}, Executor: review03bWritesFirst{failingExecutor{answered}, db}, DurableStore: true}
				recorder := httptest.NewRecorder()
				webcomposition.DeclaredUpdateHandler{Update: line, Revision: "r", Invoker: host}.ServeHTTP(recorder, httptest.NewRequest(http.MethodPost, line.Route,
					strings.NewReader(`{"order_line_id":"3","unit_price":"25","expected":{"unit_price":"0"},"expectedVersion":"1","workspaceRevision":"r"}`)))
				var answer webcomposition.DeclaredUpdateAnswer
				raw := strings.TrimSpace(recorder.Body.String())
				if err := json.Unmarshal([]byte(raw), &answer); err != nil {
					t.Fatal(err)
				}
				view, err := display.Classify(display.DeclaredUpdateAnswerEvidence(answer.Status, answer.Code, answer.Conflict, display.ReadOutcome{}))
				if err != nil {
					t.Fatal(err)
				}
				wantStatus, wantWrite := 400, display.WriteNotEstablished
				if marked {
					wantStatus, wantWrite = 502, display.WriteUnknown
				}
				if recorder.Code != wantStatus || view.Write != wantWrite || view.ResendAllowed || strings.Contains(raw, "driver") || strings.Contains(raw, "not saved") {
					t.Errorf("status=%d write=%s resend=%v body=%s", recorder.Code, view.Write, view.ResendAllowed, raw)
				}
				t.Logf("RESULT %s marked=%v | http=%d %s | screen=%s/%s/%s", name, marked, recorder.Code, answer.Code, view.Category, view.Write, view.Resend)
			})
		}
	}
	var written int
	if err := db.QueryRow(`select count(*) from public.review_outbox`).Scan(&written); err != nil || written < 16 {
		t.Errorf("committed writes=%d err=%v, want 16", written, err)
	}
}
