//go:build !tei_order_only && !tei_repair_only

package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/operations"
	"tei/internal/sourceindex"
	"tei/internal/workspace"
	webcomposition "tei/reference/web-composition/go-host"
)

const (
	normalStartTransitionAction    = "order_entry.approve_order_reference"
	normalStartTransitionOperation = "order_entry.approve_order_reference"
)

// normalStartTransitionWorkspace adds one explicit state-transition command to
// the public reference Workspace. The state attribute is the already declared
// sales.order.status; the fixed target is "approved" and the stored source is
// "draft". It is a public synthetic example, not a product fixture.
func normalStartTransitionWorkspace(t *testing.T) string {
	t.Helper()
	root := normalStartWorkspace(t)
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
	write("semantic/sales/order-approval-actions.tei", `namespace sales

capability sales.order.approve_reference {
    input order_id sales.order_id
    input status sales.order_status
    outcome approved sales.order
    effect update sales.order
}
`)
	write("applications/order-entry/patterns/order-transition-record.tei", `pattern order_entry.order_transition_record record {
    data sales.order
    interaction {
        item sales.order.order_id
        command sales.order.approve_reference {
            input order_id sales.order.order_id
            input status sales.order.status
        }
    }
}
`)
	write("applications/order-entry/patterns/approve-order-reference.tei", `pattern order_entry.approve_order_reference command {
    capability sales.order.approve_reference
    transition sales.order.status from draft -> approved
    interaction {
        command sales.order.approve_reference {
            input order_id sales.order.order_id
            input status sales.order.status
            bind http-api {
                route "/orders/approve-reference"
                method post
                body json
            }
        }
    }
}
`)
	write("applications/order-entry/realizations/approve-order-reference.tei", "realize sales.order.approve_reference with custom go\n")
	return root
}

func TestTheDeclaredTransitionUsesTheDeclaredSourceAndFixedTargetAgainstRealPG(t *testing.T) {
	db := normalStartDB(t)
	normalStartLineTables(t, db)
	before := normalStartSnapshot(t, db)
	root := normalStartTransitionWorkspace(t)
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	update, err := operations.DeriveDeclaredUpdate(loaded.World, "order_entry", normalStartTransitionOperation)
	if err != nil {
		t.Fatal(err)
	}
	if update.Transition == nil || update.Transition.Attribute != "sales.order.status" ||
		update.Transition.From != "draft" || update.Transition.To != "approved" {
		t.Fatalf("derived transition = %+v", update.Transition)
	}
	if len(update.Key) != 1 || update.Key[0] != "order_id" {
		t.Fatalf("derived transition key = %v, want order_id", update.Key)
	}
	if len(update.Mutable) != 0 {
		t.Fatalf("derived transition client-mutable inputs = %v, want none", update.Mutable)
	}
	if len(update.FixedInputs) != 1 || string(update.FixedInputs[0].Name) != "status" ||
		string(update.FixedInputs[0].Attribute) != "sales.order.status" || update.FixedInputs[0].Value != "approved" {
		t.Fatalf("derived transition fixed inputs = %+v", update.FixedInputs)
	}
	if !update.Versioned {
		t.Fatal("the order fixture declares a row version, so the transition must be versioned")
	}
	// A different ordinary update operation in the same Workspace keeps its
	// client-mutable field and has no server-fixed transition input.
	ordinary, err := operations.DeriveDeclaredUpdate(loaded.World, "order_entry", "order_entry.update.sales.order_line")
	if err != nil {
		t.Fatalf("derive the ordinary update beside the transition: %v", err)
	}
	if len(ordinary.FixedInputs) != 0 || ordinary.Mutable["unit_price"] != "sales.order_line.unit_price" ||
		ordinary.Route == update.Route {
		t.Fatalf("ordinary update was changed by the transition contract: %+v", ordinary)
	}
	index, err := workspace.BuildSourceIndex(root, loaded)
	if err != nil {
		t.Fatal(err)
	}
	revision := sourceindex.ModelRevision(index)
	configPath, authzPath, sessionKey, csrfIssuer := normalStartCommandConfig(t, root)
	rewriteDeclaredOperation(t, configPath, normalStartTransitionOperation, normalStartTransitionAction)
	appendAuthorizationRule(t, authzPath, normalStartTransitionAction)

	wiring, err := buildDeclaredUpdateWiring(
		configPath, "order_entry", loaded, root,
		legacyFixturePath(t, "users.json"), authzPath, db, nil, nil, nil,
	)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(wiring.Handler)
	t.Cleanup(server.Close)

	send := func(body map[string]any) (int, webcomposition.DeclaredUpdateAnswer) {
		t.Helper()
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		request, err := http.NewRequest(http.MethodPost, server.URL+update.Route, bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set(normalStartHostHeader, normalStartToken(t, sessionKey, "editor"))
		issued, err := csrfIssuer.Issue(webcomposition.Principal{
			ProviderID: normalStartHostProvider, Issuer: normalStartHostIssuer,
			Subject: "editor", PrincipalID: "principal-editor",
		})
		if err != nil {
			t.Fatal(err)
		}
		request.AddCookie(issued.Cookie)
		request.Header.Set("X-CSRF-Token", issued.Token)
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		rawResponse, _ := io.ReadAll(response.Body)
		var answer webcomposition.DeclaredUpdateAnswer
		_ = json.Unmarshal(rawResponse, &answer)
		return response.StatusCode, answer
	}
	body := func(version string) map[string]any {
		return map[string]any{
			"order_id":          "1001",
			"expectedVersion":   version,
			"workspaceRevision": revision,
		}
	}

	outOfScope := map[string]any{
		"order_id": "1002", "expectedVersion": "1", "workspaceRevision": revision,
	}
	code, answer := send(outOfScope)
	if code != http.StatusForbidden || answer.Code != "TARGET_OUT_OF_SCOPE" {
		t.Fatalf("out-of-scope order: status=%d answer=%+v, want 403 TARGET_OUT_OF_SCOPE", code, answer)
	}
	if got := normalStartSnapshot(t, db); strings.Join(got, "\n") != strings.Join(before, "\n") {
		t.Fatalf("out-of-scope transition changed the database: %v", got)
	}

	// A caller-chosen value other than the fixed target is refused before the
	// Command runs.
	freeTarget := body("1")
	freeTarget["status"] = "cancelled"
	code, answer = send(freeTarget)
	if code != http.StatusUnprocessableEntity || answer.Code != "TRANSITION_TARGET_FIXED" {
		t.Fatalf("free target: status=%d answer=%+v, want 422 TRANSITION_TARGET_FIXED", code, answer)
	}
	if got := normalStartSnapshot(t, db); strings.Join(got, "\n") != strings.Join(before, "\n") {
		t.Fatalf("free target changed the database: %v", got)
	}

	// A present but ill-typed transition field is a malformed target, not an
	// absent field that may be replaced by the fixed target.
	invalidType := body("1")
	invalidType["status"] = true
	code, answer = send(invalidType)
	if code != http.StatusUnprocessableEntity || answer.Code != "TRANSITION_TARGET_FIXED" {
		t.Fatalf("ill-typed transition target: status=%d answer=%+v, want 422 TRANSITION_TARGET_FIXED", code, answer)
	}
	if got := normalStartSnapshot(t, db); strings.Join(got, "\n") != strings.Join(before, "\n") {
		t.Fatalf("ill-typed transition target changed the database: %v", got)
	}

	// The caller's claim about the source is not the transition declaration:
	// a client expected value for the server-fixed state is not accepted.
	callerSourceClaim := body("1")
	callerSourceClaim["expected"] = map[string]string{"status": "approved"}
	code, answer = send(callerSourceClaim)
	if code != http.StatusUnprocessableEntity || answer.Code != "TRANSITION_SOURCE_MISMATCH" {
		t.Fatalf("caller source claim: status=%d answer=%+v, want 422 TRANSITION_SOURCE_MISMATCH", code, answer)
	}
	if got := normalStartSnapshot(t, db); strings.Join(got, "\n") != strings.Join(before, "\n") {
		t.Fatalf("caller source claim changed the database: %v", got)
	}

	// A stale row version is refused by the same atomic Store precondition as
	// a normal update, before the state transition is accepted.
	code, answer = send(body("0"))
	if code != http.StatusConflict || answer.Conflict != webcomposition.ConflictRowVersion {
		t.Fatalf("stale version: status=%d answer=%+v, want 409 row-version", code, answer)
	}
	if got := normalStartSnapshot(t, db); strings.Join(got, "\n") != strings.Join(before, "\n") {
		t.Fatalf("stale version changed the database: %v", got)
	}

	code, answer = send(body("1"))
	if code != http.StatusOK || answer.Status != "applied" {
		t.Fatalf("declared transition: status=%d answer=%+v", code, answer)
	}
	after := normalStartSnapshot(t, db)
	want := append([]string(nil), before...)
	changed := 0
	for i, row := range want {
		if strings.HasPrefix(row, "order|1001|draft|") {
			updated := strings.Replace(row, "order|1001|draft|", "order|1001|approved|", 1)
			want[i] = strings.TrimSuffix(updated, "|v1") + "|v2"
			changed++
		}
	}
	if changed != 1 {
		t.Fatalf("seed snapshot has %d draft orders for 1001, want 1: %v", changed, before)
	}
	if strings.Join(after, "\n") != strings.Join(want, "\n") {
		t.Fatalf("declared transition changed the wrong rows:\n got %v\nwant %v", after, want)
	}

	// With the current version but the old declared source, the Store refuses
	// on the state precondition (not on the version).
	code, answer = send(body("2"))
	if code != http.StatusConflict || answer.Conflict != webcomposition.ConflictExpectedState {
		t.Fatalf("old source at current version: status=%d answer=%+v, want 409 expected-state", code, answer)
	}
	if got := normalStartSnapshot(t, db); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("old source at current version changed the database: %v", got)
	}

	// Replaying the first request's old version and source cannot write again.
	code, answer = send(body("1"))
	if code != http.StatusConflict || answer.Conflict != webcomposition.ConflictRowVersion {
		t.Fatalf("replayed transition: status=%d answer=%+v, want 409 row-version", code, answer)
	}
	if got := normalStartSnapshot(t, db); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("replayed transition changed the database: %v", got)
	}
}

func rewriteDeclaredOperation(t *testing.T, configPath, operationID, actionID string) {
	t.Helper()
	raw, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	var config map[string]any
	if err := json.Unmarshal(raw, &config); err != nil {
		t.Fatal(err)
	}
	config["operationId"] = operationID
	config["actionId"] = actionID
	raw, err = json.Marshal(config)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(configPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}
}

func appendAuthorizationRule(t *testing.T, authzPath, actionID string) {
	t.Helper()
	raw, err := os.ReadFile(authzPath)
	if err != nil {
		t.Fatal(err)
	}
	var document map[string]any
	if err := json.Unmarshal(raw, &document); err != nil {
		t.Fatal(err)
	}
	document["rules"] = append(document["rules"].([]any), map[string]any{
		"organization_code": "SALES", "role_code": "ORDER_EDITOR", "action": "execute", "resource": actionID, "effect": "allow",
	})
	raw, err = json.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(authzPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}
}
