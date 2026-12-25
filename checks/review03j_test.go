//go:build !tei_order_only && !tei_repair_only

package main

// Review only (not for merge). A save that runs into a deadline, a killed backend, a
// lost answer to the receipt insert or a silent connection. Whatever the answer says,
// the row and its receipt agree, and the lookup agrees with both.

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	webcomposition "tei/reference/web-composition/go-host"
)

// leave sends a save and gives up after the given time, like a closed tab.
func (h *review03hHost) leave(t *testing.T, attempt string, body map[string]any, after time.Duration) error {
	sent := map[string]any{"workspaceRevision": h.revision}
	for k, v := range body {
		sent[k] = v
	}
	raw, _ := json.Marshal(sent)
	ctx, cancel := context.WithTimeout(context.Background(), after)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, h.url, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Tei-Writer", h.writer)
	request.Header.Set("X-Tei-Attempt", attempt)
	request.Header.Set(normalStartHostHeader, normalStartToken(t, h.key, "editor"))
	issued, err := h.csrf.Issue(webcomposition.Principal{
		ProviderID: normalStartHostProvider, Issuer: normalStartHostIssuer, Subject: "editor", PrincipalID: "principal-editor",
	})
	if err != nil {
		return err
	}
	request.AddCookie(issued.Cookie)
	request.Header.Set("X-CSRF-Token", issued.Token)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	_, _ = io.ReadAll(response.Body)
	return nil
}

func TestReview03JReceiptAtADeadline(t *testing.T) {
	dsn, err := url.Parse(os.Getenv("TEI_TEST_POSTGRES_DSN"))
	if err != nil {
		t.Fatal("the DSN is not a URL")
	}
	query := dsn.Query()
	query.Set("statement_timeout", "1500")
	dsn.RawQuery = query.Encode()
	t.Setenv("TEI_TEST_POSTGRES_DSN", dsn.String())
	h := review03hStart(t, normalStartWorkspace(t), normalStartOperationID, normalStartHostAction, "/order-lines/unit-price",
		"development/sales/sales_core.order_line", webHostWiring{
			hostEffect: func(context.Context, string, string) error { return nil },
		})
	b := map[string]any{"order_line_id": "3", "unit_price": "25", "expected": map[string]string{"unit_price": "0"}, "expectedVersion": "1"}
	reset := func(t *testing.T) {
		t.Helper()
		h.wire.arm("", false)
		h.exec(t, `update public.order_lines set unit_price=0, row_version=1`, `delete from `+review03hReceipts)
	}
	agree := func(t *testing.T, id string, written bool) {
		t.Helper()
		line, receipts := "0.00 v1", "0"
		if written {
			line, receipts = "25.00 v2", "1"
		}
		if h.line(t, "3") != line || h.receipts(t) != receipts {
			t.Errorf("line %s receipts %s, want %s and %s", h.line(t, "3"), h.receipts(t), line, receipts)
		}
		if written {
			review03hWant(t, "lookup", h.post(t, "editor", id, true, b), 200, "applied", "LOOKUP_CONFIRMED")
			return
		}
		review03hWant(t, "lookup", h.post(t, "editor", id, true, b), 409, "unknown", "LOOKUP_NOT_RECORDED")
	}
	notApplied := func(t *testing.T, got review03hAnswer) {
		t.Helper()
		t.Logf("RESULT save: %s", got)
		if got.status < 400 || got.answer.Status == "applied" || (got.answer.Status == "rejected" && got.answer.Code != "COMMAND_EXECUTION_FAILED") {
			t.Errorf("save answered %s (%s)", got, got.raw)
		}
	}
	// hold keeps an uncommitted receipt of the same attempt, so the insert waits.
	hold := func(t *testing.T, id string) func() {
		t.Helper()
		tx, err := h.db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tx.Exec(`insert into `+review03hReceipts+` (operation_id, owner, generation, application, pattern, applied) values ($1,'x',1,'x','x','[]')`, id); err != nil {
			t.Fatal(err)
		}
		return func() { _ = tx.Rollback() }
	}

	t.Run("the receipt insert reaches the database deadline", func(t *testing.T) {
		reset(t)
		id := review03hAttempt(201)
		release := hold(t, id)
		defer release()
		notApplied(t, h.post(t, "editor", id, false, b))
		release()
		agree(t, id, false)
	})
	t.Run("the backend is killed while the receipt insert waits", func(t *testing.T) {
		reset(t)
		id := review03hAttempt(202)
		release := hold(t, id)
		defer release()
		saved := make(chan review03hAnswer, 1)
		go func() { saved <- h.post(t, "editor", id, false, b) }()
		h.waitLocked(t, 1)
		h.exec(t, `select pg_terminate_backend(pid) from pg_stat_activity where wait_event_type='Lock' and datname=current_database()`)
		notApplied(t, <-saved)
		release()
		agree(t, id, false)
	})
	t.Run("the answer to the receipt insert is lost", func(t *testing.T) {
		reset(t)
		id := review03hAttempt(203)
		h.wire.arm("insert into "+review03hReceipts, false)
		notApplied(t, h.post(t, "editor", id, false, b))
		if _, cuts := h.wire.seen(); cuts != 1 {
			t.Fatalf("cut %d times", cuts)
		}
		time.Sleep(300 * time.Millisecond)
		agree(t, id, false)
	})
	t.Run("the lookup reaches the database deadline", func(t *testing.T) {
		reset(t)
		id := review03hAttempt(204)
		review03hWant(t, "save", h.post(t, "editor", id, false, b), 200, "applied", "")
		tx, err := h.db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback() }()
		if _, err := tx.Exec(`lock table ` + review03hReceipts + ` in access exclusive mode`); err != nil {
			t.Fatal(err)
		}
		review03hWant(t, "lookup at the deadline", h.post(t, "editor", id, true, b), 503, "unknown", "LOOKUP_UNAVAILABLE")
		_ = tx.Rollback()
		agree(t, id, true)
	})
	t.Run("the person leaves while the save waits", func(t *testing.T) {
		reset(t)
		id := review03hAttempt(205)
		release := hold(t, id)
		defer release()
		t.Logf("RESULT the client saw: %v", h.leave(t, id, b, 500*time.Millisecond) != nil)
		h.waitLocked(t, 0)
		release()
		agree(t, id, false)
	})
	for _, before := range []bool{false, true} {
		name := "COMMIT done, its answer never comes"
		if before {
			name = "COMMIT never reaches the server and nothing breaks"
		}
		t.Run(name, func(t *testing.T) {
			reset(t)
			id := review03hAttempt(206)
			gate := make(chan struct{})
			h.wire.arm("commit", before)
			h.wire.mu.Lock()
			h.wire.hold = gate
			h.wire.mu.Unlock()
			t.Logf("RESULT the client gave up: %v", h.leave(t, id, b, 1200*time.Millisecond) != nil)
			if _, cuts := h.wire.seen(); cuts != 1 {
				t.Fatalf("held %d times", cuts)
			}
			during := h.post(t, "editor", id, true, b)
			t.Logf("RESULT lookup while the connection is silent: %s", during)
			if (during.answer.Code == "LOOKUP_CONFIRMED") == before {
				t.Errorf("lookup while silent: %s", during)
			}
			close(gate)
			h.wire.mu.Lock()
			h.wire.hold = nil
			h.wire.mu.Unlock()
			for deadline := time.Now().Add(5 * time.Second); before && time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
				if h.one(t, `select count(*)::text from pg_stat_activity where state like 'idle in transaction%' and datname=current_database()`) == "0" {
					break
				}
			}
			agree(t, id, !before)
		})
	}
	statements, _ := h.wire.seen()
	if strings.Count(strings.Join(statements, "\n"), "insert into "+review03hReceipts) > 1 {
		t.Errorf("the Host sent a save again: %v", statements)
	}
}
