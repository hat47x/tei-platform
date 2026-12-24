//go:build !tei_order_only && !tei_repair_only

package webcomposition

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"tei/internal/application"
	"tei/internal/command"
	"tei/internal/core"
	"tei/internal/ir"
	"tei/internal/operations"
	"tei/internal/semantic"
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
	reject("overflowing version", versioned,
		`{"order_id":"1001","note":"changed","expected":{"note":"old"},"expectedVersion":"9223372036854775808","workspaceRevision":"rev"}`,
		http.StatusBadRequest, "INVALID_COMMAND_INPUT", "")
}

type answerWith struct{ execute, authorize error }

func (a answerWith) Execute(context.Context, command.Request) (command.Result, error) {
	return command.Result{}, a.execute
}
func (a answerWith) Authorize(context.Context, command.Request) error { return a.authorize }

// "The permission could not be determined" also says nothing was written. An
// Executor that passes that error on may have written first, so only the
// authorization before the save is believed here; the check inside the save's
// transaction runs against PostgreSQL.
func TestTheUnavailablePermissionAnswerNeedsProofThatNothingWasWritten(t *testing.T) {
	world := ir.World{
		Semantics: []semantic.Namespace{{
			ID: "sales",
			Data: []semantic.Data{{ID: "sales.order", Attributes: []semantic.Attribute{
				{ID: "sales.order.order_id", TypeRef: "std.identifier"}, {ID: "sales.order.note", TypeRef: "std.text"},
			}}},
			Capabilities: []semantic.Capability{{
				ID: "sales.order.update", Symbol: "update",
				Inputs: []semantic.Parameter{{Name: "order_id", Type: "std.identifier"}, {Name: "note", Type: "std.text"}},
				Effect: &semantic.DataEffect{Kind: semantic.DataEffectUpdate, Data: "sales.order"},
			}},
		}},
		Applications: []application.Application{{
			ID: "order_entry", SemanticUses: []core.CanonicalID{"sales"},
			Patterns: []application.Pattern{{
				ID: "order_entry.order_record", Kind: application.PatternRecord, Data: "sales.order",
				Interaction: &application.Interaction{
					Items: []application.InteractionItem{{Attribute: "sales.order.order_id"}, {Attribute: "sales.order.note"}},
					Commands: []application.InteractionCommand{{Capability: "sales.order.update", Inputs: []application.CommandInputBinding{
						{Name: "order_id", Attribute: "sales.order.order_id"}, {Name: "note", Attribute: "sales.order.note"},
					}}},
				},
			}},
		}},
	}
	unavailable := fmt.Errorf("the grants: %w", ErrTargetPermissionUnavailable)
	for _, c := range []struct {
		name   string
		answer answerWith
		status int
		code   string
	}{
		{"before the save", answerWith{authorize: unavailable}, http.StatusServiceUnavailable, "TARGET_PERMISSION_UNAVAILABLE"},
		{"from an executor that may have written", answerWith{execute: unavailable}, http.StatusBadRequest, "COMMAND_EXECUTION_FAILED"},
	} {
		handler := DeclaredUpdateHandler{Revision: "rev",
			Update: operations.DeclaredUpdate{
				Application: "order_entry", Pattern: "order_entry.order_record", Capability: "sales.order.update",
				Operation: "order_entry.update.sales.order", Key: []string{"order_id"}, Mutable: map[string]string{"note": "sales.order.note"},
			},
			Invoker: command.Invoker{World: world, Executor: c.answer, Authorizer: c.answer},
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/update", bytes.NewBufferString(
			`{"order_id":"1001","note":"changed","expected":{"note":"old"},"workspaceRevision":"rev"}`)))
		var answer DeclaredUpdateAnswer
		_ = json.Unmarshal(response.Body.Bytes(), &answer)
		if response.Code != c.status || answer.Code != c.code {
			t.Errorf("%s: status=%d body=%s, want %d %s", c.name, response.Code, response.Body.String(), c.status, c.code)
		}
	}
}
