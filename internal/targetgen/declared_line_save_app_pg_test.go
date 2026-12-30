package targetgen_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
)

func TestTheGeneratedAppSavesTheDeclaredLineThroughTheHostSession(t *testing.T) {
	db := realReaderDatabase(t)
	verify := openIndependentConnection(t)
	for _, order := range []string{"line_number, order_line_id", "line_number, unit_price, order_line_id"} {
		t.Run("ORDER BY "+order, func(t *testing.T) {
			versionedLineTables(t, db)
			root := declaredLineSaveWorkspace(t, "ORDER BY "+order)
			host := startDeclaredHost(t, db, root)
			app := startDeclaredApp(t, root, host.URL)
			editor := hostCall{Subject: "editor"}

			price, version, keys := readLineFromApp(t, app, "3")
			want := []string{"1", "2", "3"}
			if strings.Contains(order, "unit_price") {
				want = []string{"1", "3", "2"}
			}
			if !reflect.DeepEqual(keys, want) {
				t.Fatalf("displayed key order=%v, want %v", keys, want)
			}
			if price != "0" || version != "1" {
				t.Fatalf("generated read of key 3: unit_price=%q version=%q, want 0 and 1", price, version)
			}
			// Hand-written from seed.sql with row_version 1 everywhere.
			base := []string{
				"1|1001|1|A-100|2.00|100.00||v1", "2|1001|2|B-200|0.00|250.00||v1", "3|1001|2|C-300|5.00|0.00||v1",
				"4|1002|1|A-100|3.00|100.00||v1", "5|1002|2|B-200|12.00|250.00||v1",
				"order|1001|draft|12500.00", "order|1002|draft|8300.00", "order|1003|draft|6200.00",
			}
			assertSnapshot := func(want []string) {
				t.Helper()
				if got := snapshotLines(t, verify); !reflect.DeepEqual(got, want) {
					t.Fatalf("independent snapshot\n got %v\nwant %v", got, want)
				}
			}
			assertSnapshot(base)

			// The request states the key, the new value and what was read: the
			// key, price and row version come from the generated read above.
			body := func(mutate func(map[string]any)) string {
				m := map[string]any{
					"order_line_id": "3", "unit_price": "25",
					"expected":        map[string]string{"unit_price": price},
					"expectedVersion": version,
				}
				if mutate != nil {
					mutate(m)
				}
				raw, _ := json.Marshal(m)
				return string(raw)
			}
			refusals := []struct {
				name     string
				call     hostCall
				body     string
				status   int
				code     string
				conflict string
				reached  bool
			}{
				{"no identity token", hostCall{NoToken: true, Subject: "editor"}, body(nil), 401, "HOST_REFUSED", "", false},
				{"token signed by another key", hostCall{Subject: "editor", ForgeToken: true}, body(nil), 401, "HOST_REFUSED", "", false},
				{"missing CSRF", hostCall{Subject: "editor", NoCSRF: true}, body(nil), 403, "HOST_REFUSED", "", false},
				{"viewer is not granted", hostCall{Subject: "viewer"}, body(nil), 403, "HOST_REFUSED", "", false},
				{"old row version", editor, body(func(m map[string]any) { m["expectedVersion"] = "0" }), 409, "SAVE_EXPECTED_STATE_CONFLICT", "row-version", true},
				{"old price", editor, body(func(m map[string]any) { m["expected"] = map[string]string{"unit_price": "250"} }), 409, "SAVE_EXPECTED_STATE_CONFLICT", "expected-state", true},
				// Refused by the generated route itself, before the Host is called.
				{"field outside the declaration", editor, body(func(m map[string]any) { m["quantity"] = "6" }), 400, "INVALID_REQUEST", "", false},
				{"caller names the Workspace revision", editor, body(func(m map[string]any) { m["workspaceRevision"] = host.Revision }), 400, "INVALID_REQUEST", "", false},
				{"displayed line number as key", editor, body(func(m map[string]any) { delete(m, "order_line_id"); m["line_number"] = "2" }), 400, "INVALID_REQUEST", "", false},
				{"no precondition", editor, body(func(m map[string]any) { delete(m, "expectedVersion") }), 422, "PRECONDITION_REQUIRED", "", false},
				{"nothing to change", editor, body(func(m map[string]any) { delete(m, "unit_price") }), 422, "NOTHING_TO_SET", "", false},
			}
			for _, refusal := range refusals {
				before := host.Reached.Load()
				status, answer := host.save(t, app, refusal.call, refusal.body)
				if status != refusal.status || answer.Status != "rejected" {
					t.Fatalf("%s: status=%d answer=%+v, want a %d rejection", refusal.name, status, answer, refusal.status)
				}
				if answer.Code != refusal.code || answer.Conflict != refusal.conflict {
					t.Fatalf("%s: code=%q conflict=%q, want %q %q", refusal.name, answer.Code, answer.Conflict, refusal.code, refusal.conflict)
				}
				if reached := host.Reached.Load() != before; reached != refusal.reached {
					t.Fatalf("%s: reached the Action=%v, want %v", refusal.name, reached, refusal.reached)
				}
				t.Logf("refused %-36s HTTP %d code=%s conflict=%s", refusal.name, status, answer.Code, answer.Conflict)
				assertSnapshot(base)
			}

			// A revoked link is current authorization changing between requests.
			host.RevokeEditorLink.Store(true)
			if status, answer := host.save(t, app, editor, body(nil)); status != 403 || answer.Status != "rejected" {
				t.Fatalf("revoked link: status=%d answer=%+v, want a 403 rejection", status, answer)
			}
			host.RevokeEditorLink.Store(false)
			assertSnapshot(base)

			// Unknown outcome: the commit lands, the acknowledgement is lost. The
			// answer must not say "not applied", and nothing resends.
			host.LoseAcknowledgement.Store(true)
			status, answer := host.save(t, app, editor, body(nil))
			host.LoseAcknowledgement.Store(false)
			if status != 502 || answer.Status != "unknown" {
				t.Fatalf("lost acknowledgement: status=%d answer=%+v, want 502 unknown", status, answer)
			}
			applied := append([]string(nil), base...)
			applied[2] = "3|1001|2|C-300|5.00|25.00||v2"
			assertSnapshot(applied) // the row did change although the answer was "unknown"

			// Back to the seed for the success case.
			versionedLineTables(t, db)
			assertSnapshot(base)
			status, answer = host.save(t, app, editor, body(nil))
			if status != 200 || answer.Status != "applied" {
				t.Fatalf("save: status=%d answer=%+v, want applied", status, answer)
			}
			assertSnapshot(applied)

			// The same request again carries version 1 and is refused.
			status, answer = host.save(t, app, editor, body(nil))
			if status != 409 || answer.Conflict != "row-version" {
				t.Fatalf("replay: status=%d answer=%+v, want a 409 row-version conflict", status, answer)
			}
			assertSnapshot(applied)
		})
	}
}

// A program generated from an older Workspace is refused by a Host that runs a
// newer one, and the refusal is told apart from a stale row version.
func TestTheGeneratedAppFromAnOlderWorkspaceIsRefusedByTheHost(t *testing.T) {
	db := realReaderDatabase(t)
	verify := openIndependentConnection(t)
	versionedLineTables(t, db)
	older := declaredLineSaveWorkspace(t, "ORDER BY line_number, order_line_id")
	newer := declaredLineSaveWorkspace(t, "ORDER BY line_number, order_line_id")
	// A later edit of the Workspace: one more blank line in a declaration file.
	edited := filepath.Join(newer, "semantic", "sales", "line-actions.tei")
	text, err := os.ReadFile(edited)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(edited, append(text, '\n', '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	host := startDeclaredHost(t, db, newer)
	app := startDeclaredApp(t, older, host.URL)
	before := snapshotLines(t, verify)
	status, answer := host.save(t, app, hostCall{Subject: "editor"},
		`{"order_line_id":"3","unit_price":"25","expected":{"unit_price":"0"},"expectedVersion":"1"}`)
	if status != 409 || answer.Code != "STALE_WORKSPACE_REVISION" || answer.Conflict != "workspace-revision" {
		t.Fatalf("status=%d answer=%+v, want a 409 STALE_WORKSPACE_REVISION", status, answer)
	}
	if after := snapshotLines(t, verify); !reflect.DeepEqual(before, after) {
		t.Fatalf("the refused request changed rows:\n%v\n%v", before, after)
	}
}

// Without a Host nothing authenticates or authorizes the change, so no write
// starts; a Host that drops the connection leaves the outcome unknown and is
// asked once.
func TestTheGeneratedSaveRouteNeedsAHostAndNeverResends(t *testing.T) {
	db := realReaderDatabase(t)
	verify := openIndependentConnection(t)
	versionedLineTables(t, db)
	root := declaredLineSaveWorkspace(t, "ORDER BY line_number, order_line_id")
	before := snapshotLines(t, verify)
	request := `{"order_line_id":"3","unit_price":"25","expected":{"unit_price":"0"},"expectedVersion":"1"}`

	bare := startDeclaredApp(t, root, "")
	host := hostWorld{Route: "/order-lines/unit-price"}
	if status, answer := host.save(t, bare, hostCall{NoToken: true, NoCSRF: true}, request); status != 503 || answer.Code != "HOST_NOT_CONFIGURED" {
		t.Fatalf("status=%d answer=%+v, want 503 HOST_NOT_CONFIGURED", status, answer)
	}

	var attempts atomic.Int64
	silent := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		connection, _, _ := w.(http.Hijacker).Hijack()
		_ = connection.Close() // the connection drops after the request was read
	}))
	defer silent.Close()
	dropped := startDeclaredApp(t, root, silent.URL)
	if status, answer := host.save(t, dropped, hostCall{NoToken: true, NoCSRF: true}, request); status != 502 || answer.Status != "unknown" {
		t.Fatalf("status=%d answer=%+v, want 502 unknown", status, answer)
	}
	if attempts.Load() != 1 {
		t.Fatalf("Host attempts=%d, want exactly one", attempts.Load())
	}
	if after := snapshotLines(t, verify); !reflect.DeepEqual(before, after) {
		t.Fatalf("rows changed without a Host: %v", after)
	}
}
