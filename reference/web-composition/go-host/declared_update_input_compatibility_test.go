//go:build !tei_order_only && !tei_repair_only

package webcomposition

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"tei/internal/application"
	"tei/internal/operations"
)

// These checks pin the response codes of the input validation that
// ValidateDeclaredUpdateRequest now shares with the guarded path. They cover
// the guardless and unversioned cases as well as the missing, empty and NULL
// spellings the handler already refused. The positive rows call the shared
// validation itself because a zero Invoker cannot execute a command.
func TestTheDeclaredUpdateInputValidationKeepsTheExistingResponseCodes(t *testing.T) {
	unversioned := operations.DeclaredUpdate{
		Application: "order_entry", Pattern: "order_entry.order_record",
		Capability: "sales.order.update", Operation: "order_entry.update.sales.order",
		Key:     []string{"order_id"},
		Mutable: map[string]string{"note": "sales.order.note"},
	}
	versioned := unversioned
	versioned.Versioned = true
	validUnversioned := `{"order_id":"1001","note":"changed","expected":{"note":"old"},"workspaceRevision":"rev"}`
	validVersioned := `{"order_id":"1001","note":"changed","expected":{"note":"old"},"expectedVersion":"01","workspaceRevision":"rev"}`

	accept := func(name string, update operations.DeclaredUpdate, body, wantVersion, wantNote string) {
		t.Helper()
		var decoded map[string]json.RawMessage
		if err := json.Unmarshal([]byte(body), &decoded); err != nil {
			t.Fatalf("%s: decode the fixture: %v", name, err)
		}
		input, status, refusal := ValidateDeclaredUpdateRequest(update, "rev", decoded)
		if refusal != nil {
			t.Fatalf("%s: status=%d refusal=%+v, want accepted", name, status, refusal)
		}
		if input.Inputs["note"] != wantNote || input.ExpectedVersion != wantVersion {
			t.Fatalf("%s: inputs=%v version=%q, want note=%q version=%q", name, input.Inputs, input.ExpectedVersion, wantNote, wantVersion)
		}
	}
	accept("guardless unversioned update", unversioned, validUnversioned, "", "changed")
	accept("empty string is a value", unversioned,
		`{"order_id":"1001","note":"","expected":{"note":""},"workspaceRevision":"rev"}`, "", "")
	accept("guardless versioned update", versioned, validVersioned, "01", "changed")
	accept("leading plus version", versioned,
		`{"order_id":"1001","note":"changed","expected":{"note":"old"},"expectedVersion":"+1","workspaceRevision":"rev"}`, "+1", "changed")

	reject := func(name string, update operations.DeclaredUpdate, body string, wantStatus int, wantCode, wantConflict string) {
		t.Helper()
		var decoded map[string]json.RawMessage
		if err := json.Unmarshal([]byte(body), &decoded); err != nil {
			t.Fatalf("%s: decode the fixture: %v", name, err)
		}
		// The Handler answers with the same status and answer the shared
		// validation returns; the zero Invoker is never reached on these rows.
		handler := DeclaredUpdateHandler{Update: update, Revision: "rev"}
		request := httptest.NewRequest(http.MethodPost, "/update", bytes.NewBufferString(body))
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		var answer DeclaredUpdateAnswer
		_ = json.Unmarshal(response.Body.Bytes(), &answer)
		if response.Code != wantStatus || answer.Code != wantCode || answer.Conflict != wantConflict {
			t.Fatalf("%s: status=%d body=%s, want %d code=%q conflict=%q",
				name, response.Code, response.Body.String(), wantStatus, wantCode, wantConflict)
		}
		_, status, refusal := ValidateDeclaredUpdateRequest(update, "rev", decoded)
		if refusal == nil || status != wantStatus || refusal.Code != wantCode || refusal.Conflict != wantConflict {
			t.Fatalf("%s: shared validation status=%d refusal=%+v, want %d %q %q", name, status, refusal, wantStatus, wantCode, wantConflict)
		}
	}

	reject("unknown field", unversioned,
		`{"order_id":"1001","note":"changed","expected":{"note":"old"},"workspaceRevision":"rev","bogus":"x"}`,
		http.StatusBadRequest, "INVALID_REQUEST", "")
	reject("missing key", unversioned,
		`{"note":"changed","expected":{"note":"old"},"workspaceRevision":"rev"}`,
		http.StatusUnprocessableEntity, "KEY_INCOMPLETE", "")
	reject("empty key", unversioned,
		`{"order_id":"","note":"changed","expected":{"note":"old"},"workspaceRevision":"rev"}`,
		http.StatusUnprocessableEntity, "KEY_INCOMPLETE", "")
	reject("NULL key", unversioned,
		`{"order_id":null,"note":"changed","expected":{"note":"old"},"workspaceRevision":"rev"}`,
		http.StatusUnprocessableEntity, "KEY_INCOMPLETE", "")
	reject("missing changed input", unversioned,
		`{"order_id":"1001","expected":{"note":"old"},"workspaceRevision":"rev"}`,
		http.StatusUnprocessableEntity, "PRECONDITION_REQUIRED", "")
	reject("NULL changed input", unversioned,
		`{"order_id":"1001","note":null,"expected":{"note":"old"},"workspaceRevision":"rev"}`,
		http.StatusUnprocessableEntity, "INVALID_REQUEST", "")
	reject("missing expected map", unversioned,
		`{"order_id":"1001","note":"changed","workspaceRevision":"rev"}`,
		http.StatusUnprocessableEntity, "PRECONDITION_REQUIRED", "")
	reject("NULL expected map", unversioned,
		`{"order_id":"1001","note":"changed","expected":null,"workspaceRevision":"rev"}`,
		http.StatusUnprocessableEntity, "PRECONDITION_REQUIRED", "")
	reject("NULL expected value", unversioned,
		`{"order_id":"1001","note":"changed","expected":{"note":null},"workspaceRevision":"rev"}`,
		http.StatusUnprocessableEntity, "PRECONDITION_REQUIRED", "")
	reject("expected value for an input that is not changed", unversioned,
		`{"order_id":"1001","note":"changed","expected":{"note":"old","other":"x"},"workspaceRevision":"rev"}`,
		http.StatusUnprocessableEntity, "PRECONDITION_REQUIRED", "")
	reject("no changed input and no expected map", unversioned,
		`{"order_id":"1001","workspaceRevision":"rev"}`,
		http.StatusUnprocessableEntity, "PRECONDITION_REQUIRED", "")
	// A transition needs no expected map, so only the NULL check refuses this.
	transition := unversioned
	transition.Mutable = nil
	transition.FixedInputs = []operations.FixedInput{{Name: "status", Attribute: "sales.order.status", Value: "T"}}
	transition.Transition = &application.Transition{Attribute: "sales.order.status", From: "F", To: "T"}
	reject("NULL expected map on a transition", transition,
		`{"order_id":"1001","expected":null,"workspaceRevision":"rev"}`,
		http.StatusUnprocessableEntity, "PRECONDITION_REQUIRED", "")
	reject("missing workspace revision", unversioned,
		`{"order_id":"1001","note":"changed","expected":{"note":"old"}}`,
		http.StatusUnprocessableEntity, "WORKSPACE_REVISION_REQUIRED", "")
	reject("empty workspace revision", unversioned,
		`{"order_id":"1001","note":"changed","expected":{"note":"old"},"workspaceRevision":""}`,
		http.StatusUnprocessableEntity, "WORKSPACE_REVISION_REQUIRED", "")
	reject("NULL workspace revision", unversioned,
		`{"order_id":"1001","note":"changed","expected":{"note":"old"},"workspaceRevision":null}`,
		http.StatusUnprocessableEntity, "WORKSPACE_REVISION_REQUIRED", "")
	reject("stale workspace revision", unversioned,
		`{"order_id":"1001","note":"changed","expected":{"note":"old"},"workspaceRevision":"other"}`,
		http.StatusConflict, "STALE_WORKSPACE_REVISION", ConflictWorkspaceRevision)
	reject("expected version on an unversioned update", unversioned,
		`{"order_id":"1001","note":"changed","expected":{"note":"old"},"expectedVersion":"1","workspaceRevision":"rev"}`,
		http.StatusBadRequest, "INVALID_REQUEST", "")
	reject("missing version", versioned,
		`{"order_id":"1001","note":"changed","expected":{"note":"old"},"workspaceRevision":"rev"}`,
		http.StatusUnprocessableEntity, "PRECONDITION_REQUIRED", "")
	reject("empty version", versioned,
		`{"order_id":"1001","note":"changed","expected":{"note":"old"},"expectedVersion":"","workspaceRevision":"rev"}`,
		http.StatusUnprocessableEntity, "PRECONDITION_REQUIRED", "")
	reject("NULL version", versioned,
		`{"order_id":"1001","note":"changed","expected":{"note":"old"},"expectedVersion":null,"workspaceRevision":"rev"}`,
		http.StatusUnprocessableEntity, "PRECONDITION_REQUIRED", "")
	reject("unreadable version", versioned,
		`{"order_id":"1001","note":"changed","expected":{"note":"old"},"expectedVersion":"abc","workspaceRevision":"rev"}`,
		http.StatusBadRequest, "INVALID_COMMAND_INPUT", "")
	unreadable := map[string]json.RawMessage{"order_id": []byte(`"1001"`), "note": []byte(`"changed"`), "expected": []byte(`{"note":"old"}`), "expectedVersion": []byte(`"abc"`), "workspaceRevision": []byte(`"rev"`)}
	if _, _, refusal := ValidateDeclaredUpdateRequest(versioned, "rev", unreadable); refusal == nil || !strings.Contains(refusal.Message, "business version") || strings.Contains(refusal.Message, "abc") {
		t.Fatalf("unreadable version: %+v, want the reason without the value", refusal)
	}
	reject("overflowing version", versioned,
		`{"order_id":"1001","note":"changed","expected":{"note":"old"},"expectedVersion":"9223372036854775808","workspaceRevision":"rev"}`,
		http.StatusBadRequest, "INVALID_COMMAND_INPUT", "")
}

// TestADerivedScopeDoesNotAcceptAnUnrequestedWriteScopeAttribute: a derived
// update whose write scope was narrowed to status keeps memo in the Database
// Contract but not in its request. The shared declared-update request check
// refuses an explicit memo field before invoking the Command, instead of
// silently dropping it.
func TestADerivedScopeDoesNotAcceptAnUnrequestedWriteScopeAttribute(t *testing.T) {
	update := operations.DeclaredUpdate{
		Application: "order_entry", Pattern: "order_entry.order_actions",
		Capability: "sales.order.approve", Operation: "order_entry.update.sales.order",
		Key:     []string{"order_id"},
		Mutable: map[string]string{"status": "sales.order.status"},
	}
	var body map[string]json.RawMessage
	if err := json.Unmarshal([]byte(`{"order_id":"1001","status":"T","expected":{"status":"F"},"workspaceRevision":"rev","memo":"x"}`), &body); err != nil {
		t.Fatal(err)
	}
	_, status, answer := ValidateDeclaredUpdateRequest(update, "rev", body)
	if status != http.StatusBadRequest || answer == nil || answer.Code != "INVALID_REQUEST" ||
		!strings.Contains(answer.Message, "field memo is not part of this operation") {
		t.Fatalf("explicit unrequested memo field: status=%d answer=%+v, want 400 INVALID_REQUEST naming memo", status, answer)
	}
	delete(body, "memo")
	if _, status, answer := ValidateDeclaredUpdateRequest(update, "rev", body); status != 0 || answer != nil {
		t.Fatalf("the request without memo: status=%d answer=%+v, want accepted", status, answer)
	}
}
