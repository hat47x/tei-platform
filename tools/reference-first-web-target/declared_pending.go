//go:build !tei_order_only && !tei_repair_only

package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"

	"tei/internal/operations"
	"tei/internal/saveunit"
	webcomposition "tei/reference/web-composition/go-host"
)

// This index groups attempts for discovery. It is never sufficient to establish
// the owner of an individual result, which also binds the original inputs.
func declaredPendingOwner(config declaredUpdateStartupConfig, principal webcomposition.Principal, subject, revision string, update operations.DeclaredUpdate) string {
	binding, _ := json.Marshal([]any{
		"declared-update/pending/v1", principal, subject, config.Session.ClientID, config.ActionID, config.ScopeOrderID,
		config.Writer, config.WriterSystemID, config.WriterDatabase,
		revision, config.OperationID, update.Application, update.Pattern, update.Capability,
	})
	return fmt.Sprintf("%x", sha256.Sum256(binding))
}

func lookupUnavailable(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusServiceUnavailable)
	_ = json.NewEncoder(w).Encode(webcomposition.DeclaredUpdateAnswer{Status: "unknown", Code: "LOOKUP_UNAVAILABLE"})
}

func listDeclaredPending(w http.ResponseWriter, r *http.Request, config declaredUpdateStartupConfig, update operations.DeclaredUpdate, revision, subject string, store *saveunit.PostgresStore, protectedLookup http.Handler) {
	w.Header().Set("Cache-Control", "no-store")
	principal, ok := webcomposition.PrincipalFromContext(r.Context())
	raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<16+1))
	var body map[string]json.RawMessage
	var generation string
	if !ok || subject == "" || config.Writer == "" || err != nil || len(raw) > 1<<16 || json.Unmarshal(raw, &body) != nil ||
		len(body) != 2 || string(body["pending"]) != "true" || json.Unmarshal(body[operations.DeclaredUpdateWorkspaceRevisionField], &generation) != nil || generation == "" || generation != revision {
		refuseDeclaredUpdate(w, http.StatusBadRequest, "INVALID_ATTEMPT", "invalid pending request")
		return
	}
	journal, err := store.WithReceipts(declaredReceipts)
	if err != nil {
		lookupUnavailable(w)
		return
	}
	owner := declaredPendingOwner(config, principal, subject, revision, update)
	ids, err := journal.PendingAttempts(r.Context(), owner, func(id string) (bool, error) {
		return verifyPendingAttempt(r, protectedLookup, revision, id)
	})
	if err != nil {
		log.Printf("declared update could not list its pending receipts: %q", webcomposition.LogReason(err))
		lookupUnavailable(w)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(struct {
		Status   string   `json:"status"`
		Attempts []string `json:"attempts"`
	}{"pending", ids})
}

// Reenter the protected result handler with the same credentials and a
// single resume envelope. The validated attempt header rules out another
// listing. Neither the saved business values nor the refusal body leave here.
func verifyPendingAttempt(r *http.Request, protectedLookup http.Handler, revision, id string) (bool, error) {
	candidate := r.Clone(r.Context())
	candidate.Header.Set("X-Tei-Attempt", id)
	if _, valid := declaredAttemptID(candidate.Header); !valid {
		return false, nil
	}
	raw, _ := json.Marshal(map[string]any{"resume": true, operations.DeclaredUpdateWorkspaceRevisionField: revision})
	candidate.Body = io.NopCloser(bytes.NewReader(raw))
	candidate.ContentLength = int64(len(raw))
	candidate.GetBody = nil
	reply := &pendingVerification{headers: make(http.Header)}
	protectedLookup.ServeHTTP(reply, candidate)
	if reply.status >= 500 || reply.status == http.StatusUnauthorized {
		return false, errors.New("cannot verify pending receipt")
	}
	var answer webcomposition.DeclaredUpdateAnswer
	return reply.status == http.StatusOK && reply.headers.Get("X-Tei-Attempt") == id &&
		json.Unmarshal(reply.body.Bytes(), &answer) == nil && answer.Status == "applied" && answer.Code == "LOOKUP_CONFIRMED", nil
}

type pendingVerification struct {
	body    bytes.Buffer
	headers http.Header
	status  int
}

func (v *pendingVerification) Header() http.Header { return v.headers }
func (v *pendingVerification) WriteHeader(status int) {
	if v.status == 0 {
		v.status = status
	}
}

func (v *pendingVerification) Write(data []byte) (int, error) {
	if v.status == 0 {
		v.WriteHeader(http.StatusOK)
	}
	return v.body.Write(data)
}
