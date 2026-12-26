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
// resumed is what the journal kept for a lookup that sent no request of its own.
func bindDeclaredAttempt(w http.ResponseWriter, r *http.Request, lookup, acknowledge bool, config declaredUpdateStartupConfig, update operations.DeclaredUpdate, revision, subjectID string, resumed *declaredResumeMaterial, call command.Invoker) (command.Invoker, bool) {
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
	var material declaredResumeMaterial
	if lookup && resumed != nil {
		// The live checks below read the operation and the key, nothing else.
		material = *resumed
		request.Inputs = material.Key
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
		material = declaredMaterialOf(update, id, request)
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
	owner := declaredReceiptOwner(config, principal, subjectID, id, revision, update, material)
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
		if mode := r.Header.Get("X-Tei-Resume-Required"); mode != "" {
			// Keep the key and a digest of the validated request. The values
			// written, the values read, the version, transport credentials and
			// browser state are never retained.
			kept, encodeErr := json.Marshal(material)
			if encodeErr != nil || len(kept) > 1<<16 {
				refuseDeclaredUpdate(w, http.StatusBadRequest, "INVALID_REQUEST", "the original request cannot be retained")
				return stop, false
			}
			if mode == "2" {
				pending := declaredPendingOwner(config, principal, subjectID, revision, update)
				executor.Store, err = journal.ForPendingAttempt(r.Context(), id, owner, 1, kept, pending)
			} else {
				executor.Store, err = journal.ForResumableAttempt(r.Context(), id, owner, 1, kept)
			}
			if err != nil {
				log.Printf("declared update could not keep its request for resumption: %q", webcomposition.LogReason(err))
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
	if acknowledge {
		// An acknowledgement comes with a restored material, so its encoding is
		// what the save kept. A changed column is not acknowledged.
		kept, _ := json.Marshal(material)
		pending := declaredPendingOwner(config, principal, subjectID, revision, update)
		if ok, err := journal.AcknowledgeReceipt(r.Context(), receipt, kept, pending); err != nil || !ok {
			reason := "the receipt changed after it was read"
			if err != nil {
				reason = webcomposition.LogReason(err)
			}
			log.Printf("declared update lookup could not acknowledge its receipt: %q", reason)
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

// declaredResumeMaterial is all a receipt keeps for a lookup from another tab:
// the key the permission checks and the recorded change name, and a digest in
// place of the values. The receipt already names the key in its applied change.
// The digest hides nothing from a reader who can guess the values; it is no
// credential and it never decides an outcome.
type declaredResumeMaterial struct {
	Key           map[string]string `json:"key"`
	RequestDigest string            `json:"requestDigest"`
}

// declaredMaterialOf covers every validated input, the expected values and
// version among them, so another value is another request.
func declaredMaterialOf(update operations.DeclaredUpdate, id string, request command.Request) declaredResumeMaterial {
	// Strings and maps of strings have a deterministic JSON key order.
	stated, _ := json.Marshal([]any{"declared-request/v1", id, request.Application, request.Pattern, request.Capability, request.Inputs, request.DetailDigest})
	material := declaredResumeMaterial{Key: map[string]string{}, RequestDigest: fmt.Sprintf("%x", sha256.Sum256(stated))}
	for _, name := range update.Key {
		material.Key[name] = request.Inputs[name]
	}
	return material
}

func declaredReceiptOwner(config declaredUpdateStartupConfig, principal webcomposition.Principal, subjectID, id, revision string, update operations.DeclaredUpdate, material declaredResumeMaterial) string {
	// All fields are strings or maps of strings, with deterministic JSON key order.
	binding, _ := json.Marshal([]any{
		"declared-update/v2", id, principal, subjectID, config.Session.ClientID, config.ActionID, config.ScopeOrderID,
		config.Writer, config.WriterSystemID, config.WriterDatabase,
		revision, config.OperationID, update.Application, update.Pattern, update.Capability, material.Key, material.RequestDigest,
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

// A resume envelope never supplies a business key. Read the kept key privately
// and check its binding before any target-specific read. Normal scope, live
// permissions and receipt verification still run afterward; the body becomes the
// key alone, because that is all the scope check reads.
func restoreDeclaredAttempt(w http.ResponseWriter, r *http.Request, config declaredUpdateStartupConfig, update operations.DeclaredUpdate, revision, subjectID string, store *saveunit.PostgresStore) (resumed *declaredResumeMaterial, acknowledge, ok bool) {
	w.Header().Set("Cache-Control", "no-store")
	raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<16+1))
	var body map[string]json.RawMessage
	if err != nil || len(raw) > 1<<16 || json.Unmarshal(raw, &body) != nil {
		refuseDeclaredUpdate(w, http.StatusBadRequest, "INVALID_REQUEST", "invalid lookup")
		return nil, false, false
	}
	acknowledge = string(body["acknowledge"]) == "true"
	if !acknowledge && string(body["resume"]) != "true" {
		r.Body = io.NopCloser(bytes.NewReader(raw))
		return nil, false, true
	}
	id, valid := declaredAttemptID(r.Header)
	principal, ok := webcomposition.PrincipalFromContext(r.Context())
	var generation string
	if !valid || !ok || subjectID == "" || config.Writer == "" || len(body) != 2 ||
		json.Unmarshal(body[operations.DeclaredUpdateWorkspaceRevisionField], &generation) != nil || generation == "" || generation != revision {
		refuseDeclaredUpdate(w, http.StatusBadRequest, "INVALID_ATTEMPT", "invalid resume request")
		return nil, false, false
	}
	journal, err := store.WithReceipts(declaredReceipts)
	if err != nil {
		refuseDeclaredUpdate(w, http.StatusServiceUnavailable, "LOOKUP_UNAVAILABLE", "no receipt journal")
		return nil, false, false
	}
	owner, kept, err := journal.ResumeRequest(r.Context(), id, 1<<16)
	w.Header().Set("Content-Type", "application/json")
	if err != nil {
		log.Printf("declared update lookup could not read its request: %q", webcomposition.LogReason(err))
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(webcomposition.DeclaredUpdateAnswer{Status: "unknown", Code: "LOOKUP_UNAVAILABLE"})
		return nil, false, false
	}
	material, matched := matchesDeclaredMaterial(kept, owner, config, principal, subjectID, id, revision, update)
	if !matched {
		w.WriteHeader(http.StatusConflict)
		_ = json.NewEncoder(w).Encode(webcomposition.DeclaredUpdateAnswer{Status: "unknown", Code: "LOOKUP_NOT_RECORDED"})
		return nil, false, false
	}
	key, _ := json.Marshal(material.Key)
	r.Body = io.NopCloser(bytes.NewReader(key))
	return &material, acknowledge, true
}

// matchesDeclaredMaterial accepts only the exact kept form, with the complete
// key, whose owner is this attempt of this principal on this Writer.
func matchesDeclaredMaterial(kept []byte, owner string, config declaredUpdateStartupConfig, principal webcomposition.Principal, subjectID, id, revision string, update operations.DeclaredUpdate) (declaredResumeMaterial, bool) {
	var material declaredResumeMaterial
	decoder := json.NewDecoder(bytes.NewReader(kept))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&material) != nil || len(material.Key) != len(update.Key) || material.RequestDigest == "" {
		return declaredResumeMaterial{}, false
	}
	for _, name := range update.Key {
		if material.Key[name] == "" {
			return declaredResumeMaterial{}, false
		}
	}
	return material, declaredReceiptOwner(config, principal, subjectID, id, revision, update, material) == owner
}
