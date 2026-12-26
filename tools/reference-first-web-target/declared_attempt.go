//go:build !tei_order_only && !tei_repair_only

package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"

	"tei/internal/command"
	"tei/internal/core"
	"tei/internal/operations"
	"tei/internal/saveunit"
	"tei/internal/semantic"
	webcomposition "tei/reference/web-composition/go-host"
)

const declaredReceipts saveunit.ReceiptTable = "public.tei_update_receipts"

// bindDeclaredAttempt runs behind the same Host session, CSRF and action as
// the write. The lookup path never returns a runnable command. In particular,
// the current price and version are neither evidence nor inputs to a lookup.
func bindDeclaredAttempt(w http.ResponseWriter, r *http.Request, lookup bool, config declaredUpdateStartupConfig, update operations.DeclaredUpdate, revision, subjectID string, call command.Invoker, kept *declaredKept) (command.Invoker, bool) {
	w.Header().Set("Cache-Control", "no-store")
	var stop command.Invoker
	id, ok := declaredAttemptID(r.Header)
	if !ok {
		refuseDeclaredUpdate(w, http.StatusBadRequest, "INVALID_ATTEMPT", "a single operation identity is required")
		return stop, false
	}
	request := command.Request{
		Application: core.CanonicalID(update.Application), Pattern: core.CanonicalID(update.Pattern),
		Capability: core.CanonicalID(update.Capability),
	}
	if kept != nil {
		// A resume knows the key only, which is all a lookup reads.
		request.Inputs = kept.Key
	} else {
		raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<16+1))
		var body map[string]json.RawMessage
		if err != nil || len(raw) > 1<<16 || json.Unmarshal(raw, &body) != nil {
			refuseDeclaredUpdate(w, http.StatusBadRequest, "INVALID_REQUEST", "the original request is required")
			return stop, false
		}
		r.Body = io.NopCloser(bytes.NewReader(raw))
		input, status, invalid := webcomposition.ValidateDeclaredUpdateRequest(update, revision, body)
		if invalid != nil {
			refuseDeclaredUpdate(w, status, invalid.Code, invalid.Message)
			return stop, false
		}
		request.Inputs, request.DetailDigest = input.Inputs, input.DetailDigest
		kept = keepDeclaredAttempt(id, update, request)
	}
	principal, ok := webcomposition.PrincipalFromContext(r.Context())
	var denied error
	if ok && subjectID != "" && lookup {
		denied = call.Authorizer.Authorize(r.Context(), request)
	}
	if errors.Is(denied, webcomposition.ErrTargetPermissionUnavailable) {
		refuseDeclaredUpdate(w, http.StatusServiceUnavailable, "TARGET_PERMISSION_UNAVAILABLE", "the target permission could not be determined")
		return stop, false
	}
	if !ok || subjectID == "" || denied != nil {
		refuseDeclaredUpdate(w, http.StatusForbidden, "TARGET_PERMISSION_DENIED", "the result cannot be disclosed")
		return stop, false
	}
	// The owner is an opaque binding for this attempt, not a bearer credential.
	// Include the complete source revision and the independently verified writer
	// identity so moving an intact receipt to another database cannot confirm it.
	owner := declaredReceiptOwner(config, principal, subjectID, id, revision, request, *kept)
	// Bind the Executor the call already carries: it asks for the permission
	// again inside the save. Another copy would drop that check.
	executor, ok := call.Executor.(command.PostgresDataExecutor)
	if !ok || executor.Store == nil {
		refuseDeclaredUpdate(w, http.StatusServiceUnavailable, "RECEIPT_UNAVAILABLE", "no receipt journal")
		return stop, false
	}
	journal, err := executor.Store.WithReceipts(declaredReceipts)
	if err != nil {
		refuseDeclaredUpdate(w, http.StatusServiceUnavailable, "RECEIPT_UNAVAILABLE", "no receipt journal")
		return stop, false
	}
	if !lookup {
		if r.Header.Get("X-Tei-Resume-Required") == "1" {
			// The receipt already names the row, so this adds no business value.
			material, _ := json.Marshal(kept)
			executor.Store, err = journal.ForResumableAttempt(r.Context(), id, owner, 1, material)
			if err != nil {
				refuseDeclaredUpdate(w, http.StatusServiceUnavailable, "RECEIPT_UNAVAILABLE", "this journal does not support resumption")
				return stop, false
			}
		} else {
			executor.Store, err = journal.ForAttempt(id, owner, 1)
		}
		if err != nil {
			refuseDeclaredUpdate(w, http.StatusBadRequest, "INVALID_ATTEMPT", "cannot bind attempt")
			return stop, false
		}
		call.Executor = executor
		return call, true
	}
	w.Header().Set("Content-Type", "application/json")
	receipt, found, err := journal.LookupReceipt(r.Context(), id)
	if err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(webcomposition.DeclaredUpdateAnswer{Status: "unknown", Code: "LOOKUP_UNAVAILABLE"})
		return stop, false
	}
	if !found || receipt.Owner != owner || receipt.Generation != 1 || receipt.Application != request.Application || receipt.Pattern != request.Pattern || !confirmedDeclaredChange(call, request, receipt.Applied) {
		w.WriteHeader(http.StatusConflict)
		_ = json.NewEncoder(w).Encode(webcomposition.DeclaredUpdateAnswer{Status: "unknown", Code: "LOOKUP_NOT_RECORDED"})
		return stop, false
	}
	w.Header().Set("X-Tei-Attempt", id)
	_ = json.NewEncoder(w).Encode(webcomposition.DeclaredUpdateAnswer{Status: "applied", Code: "LOOKUP_CONFIRMED"})
	return stop, false
}

// declaredKept is what a later lookup needs of a save: the row it named, which
// decides scope and permission, and a digest that ties it to every submitted
// value and precondition without holding them. The digest is a check, not a
// secret: whoever can read the table can test a guess against it.
type declaredKept struct {
	Key    map[string]string `json:"key"`
	Inputs string            `json:"inputs"`
}

func keepDeclaredAttempt(id string, update operations.DeclaredUpdate, request command.Request) *declaredKept {
	kept := &declaredKept{Key: map[string]string{}}
	for _, name := range update.Key {
		kept.Key[name] = request.Inputs[name]
	}
	submitted, _ := json.Marshal([]any{id, request.Inputs, request.DetailDigest})
	kept.Inputs = fmt.Sprintf("%x", sha256.Sum256(submitted))
	return kept
}

func declaredReceiptOwner(config declaredUpdateStartupConfig, principal webcomposition.Principal, subjectID, id, revision string, request command.Request, kept declaredKept) string {
	// All fields are strings or maps of strings, with deterministic JSON key order.
	binding, _ := json.Marshal([]any{
		"declared-update/v2", id, principal, subjectID, config.Session.ClientID, config.ActionID, config.ScopeOrderID,
		config.Writer, config.WriterSystemID, config.WriterDatabase,
		revision, config.OperationID, request.Application, request.Pattern, request.Capability, kept.Key, kept.Inputs,
	})
	return fmt.Sprintf("%x", sha256.Sum256(binding))
}

func confirmedDeclaredChange(call command.Invoker, request command.Request, applied []saveunit.AppliedChange) bool {
	if len(applied) != 1 || applied[0].Kind != saveunit.ChangeKindUpdate {
		return false
	}
	data, err := capabilityEffectData(call.World, request.Capability)
	if err != nil || data != applied[0].Data {
		return false
	}
	key, err := command.PostgresEffectKey(call.World, request, &semantic.DataEffect{Data: data})
	return err == nil && key == applied[0].Key
}

// The route protects an old Host from executing a lookup as a save. The
// independent marker also protects against a proxy dropping the path suffix.
func declaredAttemptMode(r *http.Request, route string) (lookup, valid bool) {
	markers := r.Header.Values("X-Tei-Lookup")
	switch r.URL.EscapedPath() {
	case route:
		return false, len(markers) == 0
	case route + "/result":
		return true, len(markers) == 1 && markers[0] == "1"
	default:
		return false, false
	}
}

func declaredAttemptID(h http.Header) (string, bool) {
	id := h.Get("X-Tei-Attempt")
	if len(h.Values("X-Tei-Attempt")) != 1 || len(id) != 32 {
		return "", false
	}
	decoded, err := hex.DecodeString(id)
	return id, err == nil && hex.EncodeToString(decoded) == id
}

func validResumeMode(h http.Header, lookup bool, writer string) bool {
	values := h.Values("X-Tei-Resume-Required")
	if len(values) == 0 {
		return true
	}
	_, valid := declaredAttemptID(h)
	return !lookup && writer != "" && len(values) == 1 && values[0] == "1" && valid
}

// A resume envelope never supplies a business key. Take the key from the
// receipt and check its binding before any target-specific read.
// Normal scope, live permissions and receipt verification still run afterward.
func restoreDeclaredAttempt(w http.ResponseWriter, r *http.Request, config declaredUpdateStartupConfig, update operations.DeclaredUpdate, revision, subjectID string, store *saveunit.PostgresStore) (*declaredKept, bool) {
	w.Header().Set("Cache-Control", "no-store")
	raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<16+1))
	var body map[string]json.RawMessage
	if err != nil || len(raw) > 1<<16 || json.Unmarshal(raw, &body) != nil {
		refuseDeclaredUpdate(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid lookup")
		return nil, false
	}
	if string(body["resume"]) != "true" {
		r.Body = io.NopCloser(bytes.NewReader(raw))
		return nil, true
	}
	id, valid := declaredAttemptID(r.Header)
	principal, ok := webcomposition.PrincipalFromContext(r.Context())
	var generation string
	if !valid || !ok || subjectID == "" || config.Writer == "" || len(body) != 2 ||
		json.Unmarshal(body[operations.DeclaredUpdateWorkspaceRevisionField], &generation) != nil || generation == "" || generation != revision {
		refuseDeclaredUpdate(w, http.StatusBadRequest, "INVALID_ATTEMPT", "invalid resume request")
		return nil, false
	}
	journal, err := store.WithReceipts(declaredReceipts)
	if err != nil {
		refuseDeclaredUpdate(w, http.StatusServiceUnavailable, "LOOKUP_UNAVAILABLE", "no receipt journal")
		return nil, false
	}
	owner, material, err := journal.ResumeRequest(r.Context(), id, 1<<16)
	w.Header().Set("Content-Type", "application/json")
	if err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(webcomposition.DeclaredUpdateAnswer{Status: "unknown", Code: "LOOKUP_UNAVAILABLE"})
		return nil, false
	}
	kept, matches := matchesDeclaredMaterial(material, owner, config, principal, subjectID, id, revision, update)
	if !matches {
		w.WriteHeader(http.StatusConflict)
		_ = json.NewEncoder(w).Encode(webcomposition.DeclaredUpdateAnswer{Status: "unknown", Code: "LOOKUP_NOT_RECORDED"})
		return nil, false
	}
	// The scope check reads the key from the body, as it does for a save.
	key, _ := json.Marshal(kept.Key)
	r.Body = io.NopCloser(bytes.NewReader(key))
	return &kept, true
}

func matchesDeclaredMaterial(material []byte, owner string, config declaredUpdateStartupConfig, principal webcomposition.Principal, subjectID, id, revision string, update operations.DeclaredUpdate) (declaredKept, bool) {
	var kept declaredKept
	if json.Unmarshal(material, &kept) != nil || len(kept.Key) != len(update.Key) {
		return kept, false
	}
	for _, name := range update.Key {
		if kept.Key[name] == "" {
			return kept, false
		}
	}
	request := command.Request{
		Application: core.CanonicalID(update.Application), Pattern: core.CanonicalID(update.Pattern),
		Capability: core.CanonicalID(update.Capability),
	}
	return kept, declaredReceiptOwner(config, principal, subjectID, id, revision, request, kept) == owner
}
