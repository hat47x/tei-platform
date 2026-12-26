//go:build !tei_order_only && !tei_repair_only

package main

// Review only (not for merge). Negatives of the atomic receipt and its lookup that
// the author's own run does not hold: the answer to COMMIT lost between the Host and
// the database, a lookup while the save is open, the same attempt sent twice at once
// or for another row, the receipt refused only at COMMIT, another signed-in subject
// with the same permission, and a permission revoked between the two lookup steps.

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"tei/internal/saveunit"
	"tei/internal/sourceindex"
	"tei/internal/workspace"
	webcomposition "tei/reference/web-composition/go-host"
)

type review03hHost struct {
	db       *sql.DB
	wire     *review03hWire
	url      string
	writer   string
	revision string
	key      ed25519.PrivateKey
	csrf     webcomposition.CSRFIssuer
	token    func(person string) string // nil: the usual valid session
	headers  map[string]string
}

type review03hAnswer struct {
	status int
	answer webcomposition.DeclaredUpdateAnswer
	raw    string
}

func (a review03hAnswer) String() string {
	return fmt.Sprintf("%d %s %s", a.status, a.answer.Status, a.answer.Code)
}

const review03hReceipts = "public.tei_update_receipts"

func review03hStart(t *testing.T, root, operation, action, route, writer string, wiring webHostWiring, adjust ...func(map[string]any, string)) *review03hHost {
	t.Helper()
	db := normalStartDB(t)
	normalStartLineTables(t, db)
	ddl, err := saveunit.ReceiptTableDDL(review03hReceipts)
	if err != nil {
		t.Fatal(err)
	}
	for _, statement := range []string{"drop table if exists " + review03hReceipts, ddl} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { _, _ = db.Exec("drop table if exists " + review03hReceipts) })
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	index, err := workspace.BuildSourceIndex(root, loaded)
	if err != nil {
		t.Fatal(err)
	}
	configPath, authzPath, key, csrf := normalStartCommandConfig(t, root)
	rewriteDeclaredOperation(t, configPath, operation, action)
	appendAuthorizationRule(t, authzPath, action)
	raw, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	var config map[string]any
	if err := json.Unmarshal(raw, &config); err != nil {
		t.Fatal(err)
	}
	var database, system string
	if err := db.QueryRow(`select current_database(), system_identifier::text from pg_control_system()`).Scan(&database, &system); err != nil {
		t.Fatal(err)
	}
	config["writer"], config["writerDatabase"], config["writerSystemId"] = writer, database, system
	// A second person linked to the same business subject, so with the same permission.
	config["links"] = map[string]string{"editor": "subject-order-editor", "editor2": "subject-order-editor"}
	for _, change := range adjust {
		change(config, authzPath)
	}
	if raw, err = json.Marshal(config); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(configPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	dsn, err := url.Parse(os.Getenv("TEI_TEST_POSTGRES_DSN"))
	if err != nil {
		t.Fatal("the DSN is not a URL")
	}
	wire := &review03hWire{}
	dsn.Host = wire.serve(t, dsn.Host)
	t.Setenv("TEI_WEB_READ_PG_DSN", dsn.String())
	address := freeLoopbackAddress(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- runCombinedWebTargetWithHost(ctx, wiring, []string{
			"-workspace", root, "-application", "order_entry",
			"-baseline-id", testBaselineID, "-baseline-revision", testBaselineRevision,
			"-target-revision", testTargetRevision, "-listen", address,
			"-legacy-users", legacyFixturePath(t, "users.json"), "-legacy-authorization", authzPath,
			"-serve-read-from-db", "-declared-update-config", configPath,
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
	waitHTTPWithStderr(t, "http://"+address+"/healthz", 25*time.Second, &bytes.Buffer{})
	return &review03hHost{db: db, wire: wire, url: "http://" + address + route, writer: writer,
		revision: sourceindex.ModelRevision(index), key: key, csrf: csrf}
}

// post sends one request to the Host. It never fails the test, so it can run in a goroutine.
func (h *review03hHost) post(t *testing.T, person, attempt string, lookup bool, body map[string]any) review03hAnswer {
	sent := map[string]any{"workspaceRevision": h.revision}
	for k, v := range body {
		sent[k] = v
	}
	raw, _ := json.Marshal(sent)
	target := h.url
	if lookup {
		target += "/result"
	}
	request, err := http.NewRequest(http.MethodPost, target, bytes.NewReader(raw))
	if err != nil {
		return review03hAnswer{raw: err.Error()}
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Tei-Writer", h.writer)
	if attempt != "" {
		request.Header.Set("X-Tei-Attempt", attempt)
	}
	if lookup {
		request.Header.Set("X-Tei-Lookup", "1")
	}
	token := normalStartToken(t, h.key, person)
	if h.token != nil {
		token = h.token(person)
	}
	request.Header.Set(normalStartHostHeader, token)
	issued, err := h.csrf.Issue(webcomposition.Principal{
		ProviderID: normalStartHostProvider, Issuer: normalStartHostIssuer, Subject: person, PrincipalID: "principal-" + person,
	})
	if err != nil {
		return review03hAnswer{raw: err.Error()}
	}
	request.AddCookie(issued.Cookie)
	request.Header.Set("X-CSRF-Token", issued.Token)
	for k, v := range h.headers {
		request.Header.Set(k, v)
	}
	response, err := (&http.Client{Timeout: 25 * time.Second}).Do(request)
	if err != nil {
		return review03hAnswer{raw: err.Error()}
	}
	defer response.Body.Close()
	answer := review03hAnswer{status: response.StatusCode}
	content, _ := io.ReadAll(response.Body)
	answer.raw = string(content)
	_ = json.Unmarshal(content, &answer.answer)
	return answer
}

func (h *review03hHost) exec(t *testing.T, statements ...string) {
	t.Helper()
	for _, statement := range statements {
		if _, err := h.db.Exec(statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
}

func (h *review03hHost) one(t *testing.T, query string) string {
	t.Helper()
	var out string
	if err := h.db.QueryRow(query).Scan(&out); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return out
}

func (h *review03hHost) receipts(t *testing.T) string {
	t.Helper()
	return h.one(t, "select count(*)::text from "+review03hReceipts)
}

func (h *review03hHost) line(t *testing.T, id string) string {
	t.Helper()
	return h.one(t, `select unit_price::numeric(12,2)||' v'||row_version from public.order_lines where order_line_id=`+id)
}

func (h *review03hHost) waitLocked(t *testing.T, sessions int) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if h.one(t, `select count(*)::text from pg_stat_activity where wait_event_type='Lock' and datname=current_database()`) == fmt.Sprint(sessions) {
			return
		}
	}
	t.Fatalf("never saw %d sessions waiting for a lock", sessions)
}

func review03hAttempt(n int) string { return fmt.Sprintf("%032x", n) }

func review03hWant(t *testing.T, what string, got review03hAnswer, status int, state, code string) {
	t.Helper()
	t.Logf("RESULT %s: %s", what, got)
	if got.status != status || got.answer.Status != state || got.answer.Code != code {
		t.Errorf("%s: got %s (%s), want %d %s %s", what, got, strings.TrimSpace(got.raw), status, state, code)
	}
}

func TestReview03HReceiptOfAnOrderLine(t *testing.T) {
	var mu sync.Mutex
	permission := func() error { return nil }
	set := func(f func() error) { mu.Lock(); defer mu.Unlock(); permission = f }
	h := review03hStart(t, normalStartWorkspace(t), normalStartOperationID, normalStartHostAction, "/order-lines/unit-price",
		"development/sales/sales_core.order_line", webHostWiring{
			hostEffect: func(context.Context, string, string) error { mu.Lock(); defer mu.Unlock(); return permission() },
		})
	body := func(line, from, to string) map[string]any {
		return map[string]any{"order_line_id": line, "unit_price": to, "expected": map[string]string{"unit_price": from}, "expectedVersion": "1"}
	}
	reset := func(t *testing.T) {
		t.Helper()
		h.wire.arm("", false)
		h.exec(t, `update public.order_lines set unit_price=0, row_version=1`, `delete from `+review03hReceipts)
	}
	confirmed := func(t *testing.T, what, attempt string, b map[string]any) {
		t.Helper()
		review03hWant(t, what, h.post(t, "editor", attempt, true, b), 200, "applied", "LOOKUP_CONFIRMED")
	}
	unrecorded := func(t *testing.T, what, person, attempt string, b map[string]any) {
		t.Helper()
		review03hWant(t, what, h.post(t, person, attempt, true, b), 409, "unknown", "LOOKUP_NOT_RECORDED")
	}
	b := body("3", "0", "25")

	for i, before := range []bool{true, false} {
		t.Run(fmt.Sprintf("COMMIT lost, before the server saw it=%t", before), func(t *testing.T) {
			reset(t)
			id := review03hAttempt(1 + i)
			h.wire.arm("commit", before)
			review03hWant(t, "save", h.post(t, "editor", id, false, b), 502, "unknown", "COMMAND_EFFECT_UNKNOWN")
			if _, cuts := h.wire.seen(); cuts != 1 {
				t.Fatalf("cut %d times, want once", cuts)
			}
			wantLine, wantReceipts := "25.00 v2", "1"
			if before {
				wantLine, wantReceipts = "0.00 v1", "0"
			}
			// A server that never saw COMMIT rolls back when it notices the closed connection.
			for deadline := time.Now().Add(5 * time.Second); h.receipts(t) != wantReceipts && time.Now().Before(deadline); {
				time.Sleep(20 * time.Millisecond)
			}
			h.wire.arm("", false)
			for range 2 {
				if before {
					unrecorded(t, "lookup", "editor", id, b)
				} else {
					confirmed(t, "lookup", id, b)
				}
			}
			statements, _ := h.wire.seen()
			for _, s := range statements {
				if strings.Contains(s, " update ") || strings.Contains(s, " insert ") || strings.Contains(s, " commit") {
					t.Errorf("a lookup wrote: %s", s)
				}
			}
			if h.line(t, "3") != wantLine || h.receipts(t) != wantReceipts {
				t.Errorf("line %s receipts %s, want %s and %s", h.line(t, "3"), h.receipts(t), wantLine, wantReceipts)
			}
		})
	}

	t.Run("a lookup while the save is open stays unknown", func(t *testing.T) {
		reset(t)
		id := review03hAttempt(10)
		holder, err := h.db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = holder.Rollback() }()
		// The receipt insert waits, so the row is already updated in the open transaction.
		if _, err := holder.Exec(`insert into `+review03hReceipts+` (operation_id, owner, generation, application, pattern, applied) values ($1,'x',1,'x','x','[]')`, id); err != nil {
			t.Fatal(err)
		}
		saved := make(chan review03hAnswer, 1)
		go func() { saved <- h.post(t, "editor", id, false, b) }()
		h.waitLocked(t, 1)
		unrecorded(t, "lookup during the save", "editor", id, b)
		if err := holder.Rollback(); err != nil {
			t.Fatal(err)
		}
		review03hWant(t, "save", <-saved, 200, "applied", "")
		confirmed(t, "lookup after the save", id, b)
	})

	t.Run("the same attempt twice at once", func(t *testing.T) {
		reset(t)
		id := review03hAttempt(20)
		holder, err := h.db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = holder.Rollback() }()
		if _, err := holder.Exec(`select 1 from public.order_lines where order_line_id=3 for update`); err != nil {
			t.Fatal(err)
		}
		saved := make(chan review03hAnswer, 2)
		for range 2 {
			go func() { saved <- h.post(t, "editor", id, false, b) }()
		}
		h.waitLocked(t, 2)
		_ = holder.Rollback()
		applied := 0
		for range 2 {
			got := <-saved
			t.Logf("RESULT one of two: %s", got)
			if got.status == 200 {
				applied++
			} else if got.answer.Status != "rejected" || got.status != 409 {
				t.Errorf("the other one answered %s (%s)", got, got.raw)
			}
		}
		if applied != 1 || h.line(t, "3") != "25.00 v2" || h.receipts(t) != "1" {
			t.Errorf("applied %d, line %s, receipts %s", applied, h.line(t, "3"), h.receipts(t))
		}
		confirmed(t, "lookup", id, b)
	})

	t.Run("the same attempt for another row", func(t *testing.T) {
		reset(t)
		id := review03hAttempt(30)
		other := body("2", "0", "77")
		review03hWant(t, "first row", h.post(t, "editor", id, false, b), 200, "applied", "")
		got := h.post(t, "editor", id, false, other)
		t.Logf("RESULT second row: %s %s", got, strings.TrimSpace(got.raw))
		if got.status < 400 || got.answer.Status != "rejected" || h.line(t, "2") != "0.00 v1" || h.receipts(t) != "1" {
			t.Errorf("second row %s, line 2 %s, receipts %s", got, h.line(t, "2"), h.receipts(t))
		}
		unrecorded(t, "lookup of the second row", "editor", id, other)
		confirmed(t, "lookup of the first row", id, b)
	})

	t.Run("the receipt is refused only at COMMIT", func(t *testing.T) {
		reset(t)
		id := review03hAttempt(40)
		h.exec(t, `create or replace function public.review_refuse() returns trigger language plpgsql as $$ begin raise exception 'receipt refused at commit'; end $$`,
			`create constraint trigger review_refuse after insert on `+review03hReceipts+` deferrable initially deferred for each row execute function public.review_refuse()`)
		got := h.post(t, "editor", id, false, b)
		h.exec(t, `drop function public.review_refuse() cascade`)
		t.Logf("RESULT save: %s %s", got, strings.TrimSpace(got.raw))
		if got.status < 400 || got.answer.Status == "applied" || h.line(t, "3") != "0.00 v1" || h.receipts(t) != "0" {
			t.Errorf("save %s, line %s, receipts %s", got, h.line(t, "3"), h.receipts(t))
		}
		unrecorded(t, "lookup", "editor", id, b)
	})

	t.Run("another person with the same permission", func(t *testing.T) {
		reset(t)
		id := review03hAttempt(50)
		review03hWant(t, "save", h.post(t, "editor", id, false, b), 200, "applied", "")
		unrecorded(t, "lookup by the other person", "editor2", id, b)
		stale := body("3", "0", "25")
		stale["workspaceRevision"] = "another"
		got := h.post(t, "editor", id, true, stale)
		t.Logf("RESULT lookup from another revision: %s", got)
		if got.status != 409 || got.answer.Code == "LOOKUP_CONFIRMED" {
			t.Errorf("another revision answered %s", got)
		}
		confirmed(t, "lookup by the same person", id, b)
	})

	t.Run("revoked between the permission check and the receipt read", func(t *testing.T) {
		reset(t)
		defer set(func() error { return nil })
		id := review03hAttempt(60)
		review03hWant(t, "save", h.post(t, "editor", id, false, b), 200, "applied", "")
		holder, err := h.db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = holder.Rollback() }()
		if _, err := holder.Exec(`lock table ` + review03hReceipts + ` in access exclusive mode`); err != nil {
			t.Fatal(err)
		}
		looked := make(chan review03hAnswer, 1)
		go func() { looked <- h.post(t, "editor", id, true, b) }()
		h.waitLocked(t, 1)
		set(func() error { return errHostEffectDenied })
		_ = holder.Rollback()
		t.Logf("RESULT the lookup already past its check: %s", <-looked)
		review03hWant(t, "the next lookup", h.post(t, "editor", id, true, b), 403, "rejected", "TARGET_PERMISSION_DENIED")
	})

	t.Run("no receipt table", func(t *testing.T) {
		reset(t)
		id := review03hAttempt(70)
		h.exec(t, `alter table `+review03hReceipts+` rename to review_moved`)
		save, look := h.post(t, "editor", id, false, b), h.post(t, "editor", id, true, b)
		h.exec(t, `alter table public.review_moved rename to tei_update_receipts`)
		t.Logf("RESULT save %s %s", save, strings.TrimSpace(save.raw))
		if save.status < 400 || h.line(t, "3") != "0.00 v1" {
			t.Errorf("save %s, line %s", save, h.line(t, "3"))
		}
		review03hWant(t, "lookup", look, 503, "unknown", "LOOKUP_UNAVAILABLE")
	})
}

// review03hHeaderWorkspace adds a standard update of the order header that states
// the digest of its lines.
func review03hHeaderWorkspace(t *testing.T) string {
	t.Helper()
	root := normalStartWorkspace(t)
	for path, content := range map[string]string{
		"semantic/sales/header-actions.tei": `namespace sales

capability update_header {
    input order_id sales.order_id
    input status sales.order_status
    output sales.order
    effect update sales.order
    detailGuard digest
}
`,
		"applications/order-entry/patterns/header-update.tei": `pattern order_entry.header_update record {
    data sales.order
    interaction {
        item sales.order.order_id
        item sales.order.status
        command sales.update_header {
            input order_id sales.order.order_id
            input status sales.order.status
        }
    }
}
`,
		"applications/order-entry/patterns/header-update-http.tei": `pattern order_entry.header_update_http command {
    capability sales.update_header
    interaction {
        command sales.update_header {
            input order_id sales.order.order_id
            input status sales.order.status
            bind http-api {
                route "/orders/status"
                method post
                body json
            }
        }
    }
}
`,
		"applications/order-entry/realizations/update-header.tei": "realize sales.update_header with custom go\n",
	} {
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(path)), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}
