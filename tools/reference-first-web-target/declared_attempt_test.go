//go:build !tei_order_only && !tei_repair_only

package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"tei/internal/command"
	"tei/internal/saveunit"
	"tei/internal/semantic"
	"tei/internal/sourceindex"
	"tei/internal/workspace"
	webcomposition "tei/reference/web-composition/go-host"
)

// A byte-for-byte journal copy, even under the same login and alias, must
// never certify a different database or a later use of the same business key.
func TestDeclaredReceiptOwnerBindsOriginalAttempt(t *testing.T) {
	cfg := declaredUpdateStartupConfig{
		Writer: "dev/sales/order_line", WriterDatabase: "sales", WriterSystemID: "42",
		OperationID: "update_price", ScopeOrderID: "1001", ActionID: "edit",
	}
	principal := webcomposition.Principal{Issuer: "test", Subject: "user"}
	req := command.Request{Application: "order_entry", Pattern: "edit", Capability: "update",
		Inputs: map[string]string{"line": "3", "price": "35", "expected:price": "25", "expected_version": "2"}}
	owner := func() string { return declaredReceiptOwner(cfg, principal, "linked", "attempt", "rev1", req) }
	original := owner()
	for label, field := range map[string]*string{
		"database": &cfg.WriterDatabase, "cluster": &cfg.WriterSystemID, "writer": &cfg.Writer,
		"scope": &cfg.ScopeOrderID, "action": &cfg.ActionID, "operation": &cfg.OperationID,
		"issuer": &principal.Issuer, "subject": &principal.Subject,
	} {
		saved := *field
		*field += "2"
		if owner() == original {
			t.Errorf("%s change ignored", label)
		}
		*field = saved
	}
	for field, value := range req.Inputs {
		req.Inputs[field] = value + "1"
		if owner() == original {
			t.Errorf("input %s ignored", field)
		}
		req.Inputs[field] = value
	}
	req.DetailDigest = "sha256:other"
	if owner() == original {
		t.Error("detail digest change ignored")
	}
	req.DetailDigest = ""
	if owner() != original {
		t.Fatal("same attempt did not reproduce its identity")
	}
	for _, parts := range [][3]string{{"other", "attempt", "rev1"}, {"linked", "next", "rev1"}, {"linked", "attempt", "rev2"}} {
		if declaredReceiptOwner(cfg, principal, parts[0], parts[1], parts[2], req) == original {
			t.Errorf("ignored subject, attempt or revision change: %v", parts)
		}
	}
}

func TestDeclaredAttemptModeChecksBothPathAndMarker(t *testing.T) {
	for _, c := range []struct {
		path          string
		markers       []string
		lookup, valid bool
	}{
		{"/change", nil, false, true},
		{"/change", []string{"1"}, false, false},
		{"/change", []string{""}, false, false},
		{"/change/result", nil, true, false},
		{"/change/result", []string{"1"}, true, true},
		{"/change/result", []string{"1", "1"}, true, false},
		{"/change/result", []string{"0"}, true, false},
		{"/change%2Fresult", []string{"1"}, false, false},
	} {
		r := httptest.NewRequest("POST", c.path, nil)
		for _, value := range c.markers {
			r.Header.Add("X-Tei-Lookup", value)
		}
		if lookup, valid := declaredAttemptMode(r, "/change"); lookup != c.lookup || valid != c.valid {
			t.Errorf("%+v: lookup=%t valid=%t", c, lookup, valid)
		}
	}
}

const attemptReceiptDrop = `drop table if exists public.tei_update_receipts`

// startAttemptHost serves one operation with an explicit writer. post sends one
// attempt to the save route (path "") or to the lookup route ("/result").
func startAttemptHost(t *testing.T, db *sql.DB, root, operation, writer string, confirm func(*sql.Tx) error) (workspace.Result, func(attempt, path string, body map[string]any) shelfAnswer) {
	t.Helper()
	ddl, err := saveunit.ReceiptTableDDL(declaredReceipts)
	if err != nil {
		t.Fatal(err)
	}
	detailGuardExec(t, db, attemptReceiptDrop, ddl)
	t.Cleanup(func() { _, _ = db.Exec(attemptReceiptDrop) })
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	index, err := workspace.BuildSourceIndex(root, loaded)
	if err != nil {
		t.Fatal(err)
	}
	configPath, authzPath, sessionKey, csrfIssuer := normalStartCommandConfig(t, root)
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
	config["operationId"] = operation
	config["writer"], config["writerDatabase"], config["writerSystemId"] = writer, database, system
	raw, _ = json.Marshal(config)
	if err := os.WriteFile(configPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(readDSNEnv, os.Getenv("TEI_TEST_POSTGRES_DSN"))
	wiring, err := buildDeclaredUpdateWiring(configPath, "order_entry", loaded, root,
		legacyFixturePath(t, "users.json"), authzPath, db,
		func(context.Context, string, string) error { return nil }, nil,
		func(_ context.Context, tx *sql.Tx, _, _ string) error { return confirm(tx) })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(wiring.closeWriter)
	return loaded, func(attempt, path string, body map[string]any) shelfAnswer {
		t.Helper()
		// shelfPost sends no extra headers; the generated application adds these.
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			r.Header.Set("X-Tei-Writer", writer)
			r.Header.Set("X-Tei-Attempt", attempt)
			if path == "" {
				wiring.Handler.ServeHTTP(w, r)
				return
			}
			r.Header.Set("X-Tei-Lookup", "1")
			wiring.resultHandler.ServeHTTP(w, r)
		}))
		defer server.Close()
		body["workspaceRevision"] = sourceindex.ModelRevision(index)
		return shelfPost(t, server.URL+wiring.Route+path, sessionKey, csrfIssuer, "editor", body)
	}
}

func attemptAnswered(t *testing.T, label string, got shelfAnswer, status int, code string) {
	t.Helper()
	if got.status != status || got.answer.Code != code {
		t.Fatalf("%s: status=%d body=%s, want %d %s", label, got.status, got.raw, status, code)
	}
}

// The attempt's receipt and the permission confirmed inside the save belong to
// one transaction: a refused permission leaves neither the change nor a receipt.
func TestAnAttemptKeepsThePermissionCheckInsideItsSave(t *testing.T) {
	db := normalStartDB(t)
	normalStartLineTables(t, db)
	exec := func(statement string) { t.Helper(); detailGuardExec(t, db, statement) }
	asked := 0
	var confirm error
	var inSave func(*sql.Tx) error
	_, post := startAttemptHost(t, db, normalStartWorkspace(t), normalStartOperationID, "development/sales/sales_core.order_line",
		func(tx *sql.Tx) error {
			asked++
			if inSave != nil {
				return inSave(tx)
			}
			return confirm
		})
	attempt := ""
	send := func(path, price, expected, version string) shelfAnswer {
		return post(attempt, path, map[string]any{
			"order_line_id": "3", "unit_price": price, "expected": map[string]string{"unit_price": expected},
			"expectedVersion": version,
		})
	}
	receipts := func() (n int) {
		t.Helper()
		if err := db.QueryRow(`select count(*) from public.tei_update_receipts`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	before := normalStartSnapshot(t, db)
	unchanged := func(label string, want []string, n int) {
		t.Helper()
		if got := normalStartSnapshot(t, db); !reflect.DeepEqual(got, want) || receipts() != n {
			t.Fatalf("%s: rows=%v receipts=%d, want %v and %d", label, got, receipts(), want, n)
		}
	}
	attempt = strings.Repeat("a1", 16)
	confirm = errHostEffectDenied
	attemptAnswered(t, "revoked", send("", "25", "0", "1"), http.StatusForbidden, "COMMAND_UNAUTHORIZED")
	confirm = errors.New("driver text")
	attemptAnswered(t, "unreadable permission", send("", "25", "0", "1"), http.StatusServiceUnavailable, "TARGET_PERMISSION_UNAVAILABLE")
	unchanged("refused permission", before, 0)
	if asked != 2 {
		t.Fatalf("the save asked for the permission %d times, want 2", asked)
	}
	confirm = nil
	attemptAnswered(t, "lookup of a refused attempt", send("/result", "25", "0", "1"), http.StatusConflict, "LOOKUP_NOT_RECORDED")

	// The permission row is held to the end of the same transaction as the receipt.
	exec(`drop table if exists public.attempt_grants`)
	exec(`create table public.attempt_grants (subject text primary key)`)
	t.Cleanup(func() { _, _ = db.Exec(`drop table if exists public.attempt_grants`) })
	exec(`insert into public.attempt_grants values ('s')`)
	var saveTx string
	inSave = func(tx *sql.Tx) error {
		var s string
		if err := tx.QueryRow(`select subject from public.attempt_grants for update`).Scan(&s); err != nil {
			return err
		}
		return tx.QueryRow(`select pg_current_xact_id()::text`).Scan(&saveTx)
	}
	attemptAnswered(t, "allowed", send("", "25", "0", "1"), http.StatusOK, "")
	var receiptTx, lineTx string
	if err := db.QueryRow(`select r.xmin::text, l.xmin::text from public.tei_update_receipts r, public.order_lines l where l.order_line_id=3`).Scan(&receiptTx, &lineTx); err != nil {
		t.Fatal(err)
	}
	if saveTx == "" || receiptTx != saveTx || lineTx != saveTx {
		t.Fatalf("permission, line and receipt transactions: %s %s %s, want one", saveTx, lineTx, receiptTx)
	}
	inSave = nil
	saved := normalStartSnapshot(t, db)
	attemptAnswered(t, "lookup", send("/result", "25", "0", "1"), http.StatusOK, "LOOKUP_CONFIRMED")

	// A used attempt identity cannot carry another change.
	if got := send("", "35", "25", "2"); got.status == http.StatusOK || got.answer.Status == "applied" {
		t.Fatalf("a reused attempt was applied: %s", got.raw)
	}
	unchanged("reused attempt", saved, 1)

	// The lookup judges the permission before it reads the receipt, in its own
	// statements; confirmEffect is asked only by a save.
	asked, confirm = 0, errHostEffectDenied
	attemptAnswered(t, "lookup asks hostEffect only", send("/result", "25", "0", "1"), http.StatusOK, "LOOKUP_CONFIRMED")
	if asked != 0 {
		t.Fatalf("the lookup asked confirmEffect %d times", asked)
	}

	confirm = nil
	attempt = strings.Repeat("b2", 16)
	exec(attemptReceiptDrop)
	got := send("", "35", "25", "2")
	if rows := normalStartSnapshot(t, db); got.status == http.StatusOK || !reflect.DeepEqual(rows, saved) {
		t.Fatalf("a save without a receipt was kept: %s %v", got.raw, rows)
	}
}

// A lookup confirms only the request that was saved: the detail digest the
// caller was shown is part of it, although it is not one of the inputs.
func TestAnAttemptIsConfirmedOnlyWithItsOwnDetailDigest(t *testing.T) {
	db := normalStartDB(t)
	normalStartLineTables(t, db)
	root := normalStartWorkspace(t)
	for path, content := range map[string]string{
		"semantic/sales/order-status-actions.tei": `namespace sales

capability update_order_status {
    input order_id sales.order_id
    input status sales.order_status
    output sales.order
    effect update sales.order
    detailGuard digest
}
`,
		"applications/order-entry/patterns/order-status.tei": `pattern order_entry.order_status record {
    data sales.order
    interaction {
        item sales.order.order_id
        item sales.order.status
        command sales.update_order_status {
            input order_id sales.order.order_id
            input status sales.order.status
        }
    }
}
`,
		"applications/order-entry/patterns/order-status-http.tei": `pattern order_entry.order_status_http command {
    capability sales.update_order_status
    interaction {
        command sales.update_order_status {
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
		"applications/order-entry/realizations/update-order-status.tei": "realize sales.update_order_status with custom go\n",
	} {
		if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(path)), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	level := ""
	loaded, post := startAttemptHost(t, db, root, "order_entry.update.sales.order", "development/sales/sales_core.order",
		func(tx *sql.Tx) error { return tx.QueryRow(`show transaction_isolation`).Scan(&level) })
	mappings, err := command.PostgresMappingsFromWorld(loaded.World)
	if err != nil {
		t.Fatal(err)
	}
	store, err := saveunit.NewPostgresStore(db, command.WorldSemantics{World: loaded.World}, mappings)
	if err != nil {
		t.Fatal(err)
	}
	key, err := command.PostgresEffectKey(loaded.World, command.Request{
		Application: "order_entry", Pattern: "order_entry.order_status_http", Capability: "sales.update_order_status", Inputs: map[string]string{"order_id": "1001"},
	}, &semantic.DataEffect{Data: "sales.order"})
	if err != nil {
		t.Fatal(err)
	}
	digest, err := store.ReadDetailDigest(context.Background(), saveunit.DetailSetRef{
		Relation: "sales.order.lines", Target: "sales.order_line", Parent: "sales.order", ParentKey: key,
	})
	if err != nil {
		t.Fatal(err)
	}
	attempt, other := strings.Repeat("c3", 16), "sha256:"+strings.Repeat("0", 64)
	body := func(digest string) map[string]any {
		out := map[string]any{"order_id": "1001", "status": "approved", "expected": map[string]string{"status": "draft"}, "expectedVersion": "1"}
		if digest != "" {
			out["detail_digest"] = digest
		}
		return out
	}
	rows := func() (out string) {
		t.Helper()
		if err := db.QueryRow(`select o.status||'|'||o.row_version||'|'||(select count(*) from public.tei_update_receipts) from public.orders o where o.order_id=1001`).Scan(&out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	attemptAnswered(t, "changed detail set", post(attempt, "", body(other)), http.StatusConflict, "SAVE_DETAIL_DIGEST_CONFLICT")
	if got := rows(); got != "draft|1|0" {
		t.Fatalf("a refused save left %s", got)
	}
	attemptAnswered(t, "save", post(attempt, "", body(digest)), http.StatusOK, "")
	if got := rows(); got != "approved|2|1" || level != "read committed" {
		t.Fatalf("saved %s at %q", got, level)
	}
	attemptAnswered(t, "lookup with another digest", post(attempt, "/result", body(other)), http.StatusConflict, "LOOKUP_NOT_RECORDED")
	attemptAnswered(t, "lookup without a digest", post(attempt, "/result", body("")), http.StatusUnprocessableEntity, "PRECONDITION_REQUIRED")
	attemptAnswered(t, "lookup of the saved request", post(attempt, "/result", body(digest)), http.StatusOK, "LOOKUP_CONFIRMED")
	if got := rows(); got != "approved|2|1" {
		t.Fatalf("a lookup changed %s", got)
	}
}
