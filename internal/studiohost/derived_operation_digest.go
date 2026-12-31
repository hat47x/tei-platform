package studiohost

import (
	"context"
	"strings"

	"tei/internal/core"
	"tei/internal/operations"
	"tei/internal/workspace"
)

// This file is the READ half of the detailGuard digest: the digest a caller
// must state when it saves a collection.
//
// The WRITE half (ExecuteDerivedOperation through a collection adapter) refuses
// to apply a save whose stated digest no longer matches the stored detail set.
// A caller cannot state a digest it has no way to compute, so the guard needs
// this read entrance to be usable at all: the screen asks this entrance for the
// digest of the set as it is stored now, and states that same digest back when
// it saves. The rows are not returned with it, so a change made between the read
// of the rows and this read is not detected (internal/saveunit/README.md).
//
// Like every Studio entrance here, it answers what the implementation measured;
// it does not grant authority and it does not claim Meaning acceptance.

// DigestReader is the optional READ half a Host composes alongside its
// ExecutionService when the write service can honour a detailGuard digest.
// It is optional for the same reason ExecutionService is: a Host that composes
// no write service has nothing whose digest could be read, and the entrance
// answers DIGEST_UNSERVICEABLE rather than pretending to compute one.
type DigestReader interface {
	// StoredDigest computes the digest of the detail set the named operation's
	// parent row currently stores. It is the READ half of the guard: the
	// caller states this digest back when it saves, and the save applies only
	// while it still matches.
	StoredDigest(ctx context.Context, applicationID, capabilityID core.CanonicalID, parentKey string) (string, error)
}

// DigestResolver is what an adapter resolver implements when the adapters it
// chooses can answer the digest READ half. The digest is a property of the
// adapter that would apply the save, so the read goes through the same
// resolver the write goes through rather than through a second composition.
type DigestResolver interface {
	StoredDigest(ctx context.Context, capability core.CanonicalID, parentKey string) (string, error)
}

// DigestResponse is the answer to one digest read.
//
// OK carries the digest the caller states back when it saves. A Failure means
// the Host cannot compute one (no write service composed, operation not
// derived, or the service cannot read the detail set); the operation did not
// run and nothing was changed, so the failure is a business rejection rather
// than an unknown effect.
type DigestResponse struct {
	OK      bool         `json:"ok"`
	Value   *DigestValue `json:"value,omitempty"`
	Failure *Failure     `json:"failure,omitempty"`
}

// DigestValue is what a completed digest read answered.
type DigestValue struct {
	Operation string `json:"operation"`
	Binding   string `json:"binding"`
	Digest    string `json:"digest"`
}

// StoredDerivedDigest answers with the digest of the detail set one derived
// save_collection's parent row currently stores.
//
// The check order mirrors ExecuteDerivedOperation: allowlist first (the same
// boundary every entrance respects), then the write service (the digest is a
// property of the composed writer's detail set; no writer, no digest), then the
// derivation (a caller cannot reach an operation the screen never showed).
func (h *ReadOnly) StoredDerivedDigest(workspaceID, applicationID, operationID, parentKey string) DigestResponse {
	root, denied := h.workspace(workspaceID)
	if denied != nil {
		return DigestResponse{Failure: denied}
	}
	service, failure := h.executionFor(root)
	if failure != nil {
		// The write service is what owns the detail set; without one there is
		// nothing whose digest could be read. The failure's own code is the
		// answer a save would have shown, but this entrance reads rather than
		// saves, so the code is restated for what this entrance does.
		if failure.Code == "EXECUTION_UNSERVICEABLE" {
			return DigestResponse{Failure: businessRejection(
				"DIGEST_UNSERVICEABLE",
				"this host composes no write execution service; a detail-set digest cannot be computed here",
			)}
		}
		return DigestResponse{Failure: failure}
	}
	// The digest is a property of the composed adapters: the resolver that
	// chooses the collection adapter for a guarded binding is also what can
	// read its detail set. An optional interface keeps the read half out of
	// services that have no digest to read.
	resolver, ok := service.(DigestResolver)
	if !ok {
		return DigestResponse{Failure: businessRejection(
			"DIGEST_UNSERVICEABLE",
			"this host's write service cannot compute a detail-set digest; the guard's read half is not composed",
		)}
	}
	trimmedApplication := strings.TrimSpace(applicationID)
	trimmedOperation := strings.TrimSpace(operationID)
	// Reject a blank key, but do not normalize a nonblank identifier before
	// the adapter can apply its declared storage type.
	if trimmedApplication == "" || trimmedOperation == "" || strings.TrimSpace(parentKey) == "" {
		return DigestResponse{Failure: businessRejection(
			"INVALID_ARGUMENT",
			"reading a detail-set digest requires the application ID, the operation ID, and the parent key value",
		)}
	}
	loaded, err := workspace.Load(root)
	if err != nil {
		return DigestResponse{Failure: operationFailure(err)}
	}
	// A digest read from a newer model must not be adopted by the old screen
	// (#8364, 12/12 addendum): the same World-identity refusal as the run
	// entrance, answered before the resolver is asked.
	if failure := executionWorldMismatch(loaded, service); failure != nil {
		return DigestResponse{Failure: failure}
	}
	surface := operations.DeriveOperationSurface(loaded.World, trimmedApplication)
	var named *operations.Operation
	for i := range surface.Operations {
		if surface.Operations[i].ID == trimmedOperation {
			named = &surface.Operations[i]
			break
		}
	}
	if named == nil {
		return DigestResponse{Failure: businessRejection(
			"OPERATION_NOT_DERIVED",
			"the requested operation is not derived for this application",
		)}
	}
	if named.Binding == "" {
		return DigestResponse{Failure: businessRejection(
			"OPERATION_UNBOUND",
			"the derived operation declares no execution binding; no capability is wired to it",
		)}
	}
	digest, err := resolver.StoredDigest(context.Background(), core.CanonicalID(named.Binding), parentKey)
	if err != nil {
		return DigestResponse{Failure: businessRejection(
			"DIGEST_UNREADABLE",
			"the detail set the parent row stores could not be read as a digest: "+err.Error(),
		)}
	}
	return DigestResponse{OK: true, Value: &DigestValue{
		Operation: named.ID,
		Binding:   named.Binding,
		Digest:    digest,
	}}
}
