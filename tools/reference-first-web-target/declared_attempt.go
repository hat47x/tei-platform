//go:build !tei_order_only && !tei_repair_only

package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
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
func bindDeclaredAttempt(w http.ResponseWriter, r *http.Request, lookup, acknowledge bool, config declaredUpdateStartupConfig, update operations.DeclaredUpdate, revision, subjectID string, call command.Invoker, executor command.PostgresDataExecutor) (command.Invoker, bool) {
	w.Header().Set("Cache-Control", "no-store")
	var stop command.Invoker
	id, ok := declaredAttemptID(r.Header)
	if !ok {
		refuseDeclaredUpdate(w, http.StatusBadRequest, "INVALID_ATTEMPT", "a single operation identity is required")
		return stop, false
	}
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
	request := command.Request{
		Application: core.CanonicalID(update.Application), Pattern: core.CanonicalID(update.Pattern),
		Capability: core.CanonicalID(update.Capability), Inputs: input.Inputs,
	}
	principal, ok := webcomposition.PrincipalFromContext(r.Context())
	if !ok || subjectID == "" || (lookup && call.Authorizer.Authorize(r.Context(), request) != nil) {
		refuseDeclaredUpdate(w, http.StatusForbidden, "TARGET_PERMISSION_DENIED", "the result cannot be disclosed")
		return stop, false
	}
	// The owner is an opaque binding for this attempt, not a bearer credential.
	// Include the complete source revision and the independently verified writer
	// identity so moving an intact receipt to another database cannot confirm it.
	owner := declaredReceiptOwner(config, principal, subjectID, id, revision, request)
	journal, err := executor.Store.WithReceipts(declaredReceipts)
	if err != nil {
		refuseDeclaredUpdate(w, http.StatusServiceUnavailable, "RECEIPT_UNAVAILABLE", "no receipt journal")
		return stop, false
	}
	if !lookup {
		if mode := r.Header.Get("X-Tei-Resume-Required"); mode != "" {
			// Keep only the validated business document. Never retain transport
			// credentials, session headers or browser state.
			material, encodeErr := json.Marshal(body)
			if encodeErr != nil || len(material) > 1<<16 {
				refuseDeclaredUpdate(w, http.StatusBadRequest, "INVALID_REQUEST", "the original request cannot be retained")
				return stop, false
			}
			if mode == "2" {
				pending := declaredPendingOwner(config, principal, subjectID, revision, update)
				executor.Store, err = journal.ForPendingAttempt(r.Context(), id, owner, 1, material, pending)
			} else {
				executor.Store, err = journal.ForResumableAttempt(r.Context(), id, owner, 1, material)
			}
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
	if acknowledge {
		pending := declaredPendingOwner(config, principal, subjectID, revision, update)
		ok, err := journal.AcknowledgeReceipt(r.Context(), receipt, raw, pending)
		if err != nil || !ok {
			lookupUnavailable(w)
			return stop, false
		}
		w.Header().Set("X-Tei-Attempt", id)
		_ = json.NewEncoder(w).Encode(webcomposition.DeclaredUpdateAnswer{Status: "acknowledged"})
		return stop, false
	}
	w.Header().Set("X-Tei-Attempt", id)
	_ = json.NewEncoder(w).Encode(webcomposition.DeclaredUpdateAnswer{Status: "applied", Code: "LOOKUP_CONFIRMED"})
	return stop, false
}

func declaredReceiptOwner(config declaredUpdateStartupConfig, principal webcomposition.Principal, subjectID, id, revision string, request command.Request) string {
	// All fields are strings or maps of strings, with deterministic JSON key order.
	binding, _ := json.Marshal([]any{
		"declared-update/v1", id, principal, subjectID, config.Session.ClientID, config.ActionID, config.ScopeOrderID,
		config.Writer, config.WriterSystemID, config.WriterDatabase,
		revision, config.OperationID, request.Application, request.Pattern, request.Capability, request.Inputs,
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
	return !lookup && writer != "" && len(values) == 1 && (values[0] == "1" || values[0] == "2") && valid
}

// A resume envelope never supplies a business key. Reconstruct the original
// request privately and check its binding before any target-specific read.
// Normal scope, live permissions and receipt verification still run afterward.
func restoreDeclaredAttempt(w http.ResponseWriter, r *http.Request, config declaredUpdateStartupConfig, update operations.DeclaredUpdate, revision, subjectID string, store *saveunit.PostgresStore) (acknowledge, ok bool) {
	w.Header().Set("Cache-Control", "no-store")
	raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<16+1))
	var body map[string]json.RawMessage
	if err != nil || len(raw) > 1<<16 || json.Unmarshal(raw, &body) != nil {
		refuseDeclaredUpdate(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid lookup")
		return false, false
	}
	acknowledge = string(body["acknowledge"]) == "true"
	if !acknowledge && string(body["resume"]) != "true" {
		r.Body = io.NopCloser(bytes.NewReader(raw))
		return false, true
	}
	id, valid := declaredAttemptID(r.Header)
	principal, ok := webcomposition.PrincipalFromContext(r.Context())
	var generation string
	if !valid || !ok || subjectID == "" || config.Writer == "" || len(body) != 2 ||
		json.Unmarshal(body[operations.DeclaredUpdateWorkspaceRevisionField], &generation) != nil || generation == "" || generation != revision {
		refuseDeclaredUpdate(w, http.StatusBadRequest, "INVALID_ATTEMPT", "invalid resume request")
		return false, false
	}
	journal, err := store.WithReceipts(declaredReceipts)
	if err != nil {
		refuseDeclaredUpdate(w, http.StatusServiceUnavailable, "LOOKUP_UNAVAILABLE", "no receipt journal")
		return false, false
	}
	owner, material, err := journal.ResumeRequest(r.Context(), id, 1<<16)
	w.Header().Set("Content-Type", "application/json")
	if err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(webcomposition.DeclaredUpdateAnswer{Status: "unknown", Code: "LOOKUP_UNAVAILABLE"})
		return false, false
	}
	if !matchesDeclaredMaterial(material, owner, config, principal, subjectID, id, revision, update) {
		w.WriteHeader(http.StatusConflict)
		_ = json.NewEncoder(w).Encode(webcomposition.DeclaredUpdateAnswer{Status: "unknown", Code: "LOOKUP_NOT_RECORDED"})
		return false, false
	}
	r.Body = io.NopCloser(bytes.NewReader(material))
	return acknowledge, true
}

func matchesDeclaredMaterial(material []byte, owner string, config declaredUpdateStartupConfig, principal webcomposition.Principal, subjectID, id, revision string, update operations.DeclaredUpdate) bool {
	var body map[string]json.RawMessage
	if json.Unmarshal(material, &body) != nil {
		return false
	}
	input, _, invalid := webcomposition.ValidateDeclaredUpdateRequest(update, revision, body)
	if invalid != nil {
		return false
	}
	request := command.Request{
		Application: core.CanonicalID(update.Application), Pattern: core.CanonicalID(update.Pattern),
		Capability: core.CanonicalID(update.Capability), Inputs: input.Inputs,
	}
	return declaredReceiptOwner(config, principal, subjectID, id, revision, request) == owner
}
