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
	"reflect"
	"strings"
	"testing"

	"tei/internal/command"
	"tei/internal/saveunit"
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

// The attempt's receipt and the permission confirmed inside the save belong to
// one transaction: a refused permission leaves neither the change nor a receipt.
func TestAnAttemptKeepsThePermissionCheckInsideItsSave(t *testing.T) {
	db := normalStartDB(t)
	normalStartLineTables(t, db)
	ddl, err := saveunit.ReceiptTableDDL(declaredReceipts)
	if err != nil {
		t.Fatal(err)
	}
	exec := func(statement string) {
		t.Helper()
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	const drop = `drop table if exists public.tei_update_receipts`
	t.Cleanup(func() { _, _ = db.Exec(drop) })

	const writer = "development/sales/sales_core.order_line"
	root := normalStartWorkspace(t)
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
	config["writer"], config["writerDatabase"], config["writerSystemId"] = writer, database, system
	raw, _ = json.Marshal(config)
	if err := os.WriteFile(configPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(readDSNEnv, os.Getenv("TEI_TEST_POSTGRES_DSN"))

	asked := 0
	var confirm error
	var inSave func(*sql.Tx) error
	wiring, err := buildDeclaredUpdateWiring(configPath, "order_entry", loaded, root,
		legacyFixturePath(t, "users.json"), authzPath, db,
		func(context.Context, string, string) error { return nil }, nil,
		func(_ context.Context, tx *sql.Tx, _, _ string) error {
			asked++
			if inSave != nil {
				return inSave(tx)
			}
			return confirm
		})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(wiring.closeWriter)
	attempt := ""
	// shelfPost sends no extra headers; the generated application adds these.
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Set("X-Tei-Writer", writer)
		r.Header.Set("X-Tei-Attempt", attempt)
		if r.URL.Path == wiring.Route {
			wiring.Handler.ServeHTTP(w, r)
			return
		}
		r.Header.Set("X-Tei-Lookup", "1")
		wiring.resultHandler.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)
	send := func(path, price, expected, version string) shelfAnswer {
		return shelfPost(t, server.URL+wiring.Route+path, sessionKey, csrfIssuer, "editor", map[string]any{
			"order_line_id": "3", "unit_price": price, "expected": map[string]string{"unit_price": expected},
			"expectedVersion": version, "workspaceRevision": sourceindex.ModelRevision(index),
		})
	}
	receipts := func() (n int) {
		t.Helper()
		if err := db.QueryRow(`select count(*) from public.tei_update_receipts`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	exec(drop)
	exec(ddl)
	before := normalStartSnapshot(t, db)
	unchanged := func(label string, want []string, n int) {
		t.Helper()
		if got := normalStartSnapshot(t, db); !reflect.DeepEqual(got, want) || receipts() != n {
			t.Fatalf("%s: rows=%v receipts=%d, want %v and %d", label, got, receipts(), want, n)
		}
	}
	answers := func(label string, got shelfAnswer, status int, code string) {
		t.Helper()
		if got.status != status || got.answer.Code != code {
			t.Fatalf("%s: status=%d body=%s, want %d %s", label, got.status, got.raw, status, code)
		}
	}

	attempt = strings.Repeat("a1", 16)
	confirm = errHostEffectDenied
	answers("revoked", send("", "25", "0", "1"), http.StatusForbidden, "COMMAND_UNAUTHORIZED")
	confirm = errors.New("driver text")
	answers("unreadable permission", send("", "25", "0", "1"), http.StatusServiceUnavailable, "TARGET_PERMISSION_UNAVAILABLE")
	unchanged("refused permission", before, 0)
	if asked != 2 {
		t.Fatalf("the save asked for the permission %d times, want 2", asked)
	}
	confirm = nil
	answers("lookup of a refused attempt", send("/result", "25", "0", "1"), http.StatusConflict, "LOOKUP_NOT_RECORDED")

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
	answers("allowed", send("", "25", "0", "1"), http.StatusOK, "")
	var receiptTx, lineTx string
	if err := db.QueryRow(`select r.xmin::text, l.xmin::text from public.tei_update_receipts r, public.order_lines l where l.order_line_id=3`).Scan(&receiptTx, &lineTx); err != nil {
		t.Fatal(err)
	}
	if saveTx == "" || receiptTx != saveTx || lineTx != saveTx {
		t.Fatalf("permission, line and receipt transactions: %s %s %s, want one", saveTx, lineTx, receiptTx)
	}
	inSave = nil
	saved := normalStartSnapshot(t, db)
	answers("lookup", send("/result", "25", "0", "1"), http.StatusOK, "LOOKUP_CONFIRMED")

	// A used attempt identity cannot carry another change.
	if got := send("", "35", "25", "2"); got.status == http.StatusOK || got.answer.Status == "applied" {
		t.Fatalf("a reused attempt was applied: %s", got.raw)
	}
	unchanged("reused attempt", saved, 1)

	// The lookup judges the permission before it reads the receipt, in its own
	// statements; confirmEffect is asked only by a save.
	asked, confirm = 0, errHostEffectDenied
	answers("lookup asks hostEffect only", send("/result", "25", "0", "1"), http.StatusOK, "LOOKUP_CONFIRMED")
	if asked != 0 {
		t.Fatalf("the lookup asked confirmEffect %d times", asked)
	}

	confirm = nil
	attempt = strings.Repeat("b2", 16)
	exec(drop)
	got := send("", "35", "25", "2")
	if rows := normalStartSnapshot(t, db); got.status == http.StatusOK || !reflect.DeepEqual(rows, saved) {
		t.Fatalf("a save without a receipt was kept: %s %v", got.raw, rows)
	}
}
