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
	"log"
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
func bindDeclaredAttempt(w http.ResponseWriter, r *http.Request, lookup bool, config declaredUpdateStartupConfig, update operations.DeclaredUpdate, revision, subjectID string, call command.Invoker) (command.Invoker, bool) {
	w.Header().Set("Cache-Control", "no-store")
	var stop command.Invoker
	values := r.Header.Values("X-Tei-Attempt")
	id := r.Header.Get("X-Tei-Attempt")
	decoded, err := hex.DecodeString(id)
	if len(values) != 1 || err != nil || len(decoded) != 16 || hex.EncodeToString(decoded) != id {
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
		Capability: core.CanonicalID(update.Capability), Inputs: input.Inputs, DetailDigest: input.DetailDigest,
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
	owner := declaredReceiptOwner(config, principal, subjectID, id, revision, request)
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
		executor.Store, err = journal.ForAttempt(id, owner, 1)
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
		log.Printf("declared update lookup could not read its receipt: %q", webcomposition.LogReason(err))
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

func declaredReceiptOwner(config declaredUpdateStartupConfig, principal webcomposition.Principal, subjectID, id, revision string, request command.Request) string {
	// All fields are strings or maps of strings, with deterministic JSON key order.
	binding, _ := json.Marshal([]any{
		"declared-update/v1", id, principal, subjectID, config.Session.ClientID, config.ActionID, config.ScopeOrderID,
		config.Writer, config.WriterSystemID, config.WriterDatabase,
		revision, config.OperationID, request.Application, request.Pattern, request.Capability, request.Inputs, request.DetailDigest,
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
