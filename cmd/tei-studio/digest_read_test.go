//go:build !studio_generated

package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/studiohost"
)

// These tests state the digest READ half as an independent expectation, from
// the rule the compositor documents: the digest is answerable only for a
// capability that declares `detailGuard digest`, and the Host without a write
// service answers DIGEST_UNSERVICEABLE rather than pretending to compute one.
//
// The reference fixture guards its save_collections with receipt too, whose
// record storage is undecided, so the READ half is measured against the
// capability the collection adapter serves: school.enrollment.save_all_direct,
// which the fixture's roster realizes with `realize ... with custom go` and
// declares with `detailGuard digest` and no receipt. The expectation is that a
// guarded capability is attempted and a non-empty digest comes back, which is
// what makes a save statable.

func digestTestService(t *testing.T) (studiohost.ExecutionService, func()) {
	t.Helper()
	dsn := os.Getenv("TEI_DIGEST_READ_PG_DSN")
	if dsn == "" {
		t.Skip("digest read evidence unavailable: TEI_DIGEST_READ_PG_DSN unset")
	}
	// The digest is a property of the model-driven-pattern fixture's
	// save_collection: that workspace declares school.enrollment.save_all
	// with `detailGuard digest`, while the standard-crud workspace carries
	// two mappings for sales.order and so derives no contract at all.
	service, closer, err := composeWriteService(context.Background(), dsn, "", []string{modelDrivenWorkspace(t)})
	if err != nil {
		t.Fatalf("compose: %v", err)
	}
	if service == nil {
		t.Fatal("a DSN was given, so a service must be composed")
	}
	return service, func() {
		if closer != nil {
			_ = closer()
		}
	}
}

// modelDrivenWorkspace locates the fixture whose save_collection is bound and
// digest-guarded.
func modelDrivenWorkspace(t *testing.T) string {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", "..", "reference", "model-driven-pattern", "workspace"))
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// TestTheDigestReadAnswersForAGuardedCapability fixes that a guarded
// capability is answerable and a non-empty digest comes back, which is what
// makes a save statable.
func TestTheDigestReadAnswersForAGuardedCapability(t *testing.T) {
	service, done := digestTestService(t)
	defer done()
	type digestReader interface {
		StoredDigest(ctx context.Context, capabilityID core.CanonicalID, parentKey string) (string, error)
	}
	reader, ok := service.(digestReader)
	if !ok {
		t.Fatal("a composed write service must answer the digest READ half")
	}
	digest, err := reader.StoredDigest(context.Background(), "school.enrollment.save_all", "1")
	if err != nil {
		t.Fatalf("the guarded capability must be answerable: %v", err)
	}
	if digest == "" {
		t.Fatal("an empty digest cannot state a guard")
	}
}

// TestTheDigestReadRefusesAnUnguardedCapability fixes the other direction:
// school.enrollment.save declares no detailGuard (the update half is
// single-row), so a digest is not a property it can answer.
func TestTheDigestReadRefusesAnUnguardedCapability(t *testing.T) {
	service, done := digestTestService(t)
	defer done()
	type digestReader interface {
		StoredDigest(ctx context.Context, capabilityID core.CanonicalID, parentKey string) (string, error)
	}
	reader, ok := service.(digestReader)
	if !ok {
		t.Fatal("a composed write service must answer the digest READ half")
	}
	_, err := reader.StoredDigest(context.Background(), "school.enrollment.save", "1")
	if err == nil {
		t.Fatal("an unguarded capability must not be answerable with a digest")
	}
	if !strings.Contains(err.Error(), "declares no digest guard") {
		t.Fatalf("the refusal must name the missing guard: %v", err)
	}
}

// The studiohost entrance keeps the allowlist boundary: a workspace the host
// never accepted is refused as such, before any digest rule runs.
func TestTheDigestEntranceKeepsTheAllowlist(t *testing.T) {
	host, err := studiohost.NewReadOnly([]string{referenceWorkspace(t)})
	if err != nil {
		t.Fatal(err)
	}
	r := host.StoredDerivedDigest("workspace-2", "ledger", "ledger.update.sales.order", "1")
	if r.OK || r.Failure == nil || r.Failure.Code != "WORKSPACE_NOT_ALLOWED" {
		t.Fatalf("an unallowlisted workspace was answered: %+v", r)
	}
}

// A host that composes no write service answers DIGEST_UNSERVICEABLE: there is
// no detail set whose digest could be computed, and pretending one exists would
// make a save appear guarded when it is not.
func TestTheDigestEntranceAnswersUnserviceableWithoutAWriteService(t *testing.T) {
	host, err := studiohost.NewReadOnly([]string{referenceWorkspace(t)})
	if err != nil {
		t.Fatal(err)
	}
	r := host.StoredDerivedDigest("workspace-1", "ledger", "ledger.update.sales.order", "1")
	if r.OK || r.Failure == nil {
		t.Fatalf("a host without a write service answered a digest read: %+v", r)
	}
	if r.Failure.Code != "DIGEST_UNSERVICEABLE" {
		t.Fatalf("code=%s (%s)", r.Failure.Code, r.Failure.Message)
	}
}
