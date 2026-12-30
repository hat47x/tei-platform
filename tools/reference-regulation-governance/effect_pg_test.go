package reggov

import (
	"context"
	"path/filepath"
	"testing"

	"tei/internal/ir"
	"tei/internal/security/effectcommit"
	"tei/internal/workspace"
)

// governanceWorld loads the example's own declarations. The command boundary
// resolves the capability, the pattern and the input from these declarations;
// this test does not restate them.
func governanceWorld(t *testing.T) ir.World {
	t.Helper()
	loaded, err := workspace.Load(filepath.Join("..", "..", "examples", "regulation-governance"))
	if err != nil {
		t.Fatalf("cannot load the regulation governance workspace: %v", err)
	}
	return loaded.World
}

// prepared builds one operation's request. build is grantRequest or
// revokeRequest; both need the record and the resource version the caller read.
func prepared(t *testing.T, build func(exceptionRecord, uint64) (effectRequest, error), record exceptionRecord, version uint64) effectRequest {
	t.Helper()
	request, err := build(record, version)
	if err != nil {
		t.Fatalf("cannot build the effect request: %v", err)
	}
	return request
}

// TestRegulationGovernanceEffectAgainstRealPostgres runs the example's grant and
// revoke capabilities through the product's command boundary and its
// effect-commit boundary against a real, disposable PostgreSQL.
//
// The expected answers are written from the example's declarations (the
// exception rules a grant or a revocation is checked against, and the two
// effect rules) and from the fixture's owner
// contract, not from the implementation's reports alone. A missing DSN skips
// this test; the workflow that runs it rejects a skip that names the DSN.
func TestRegulationGovernanceEffectAgainstRealPostgres(t *testing.T) {
	world := governanceWorld(t)
	ctx := context.Background()

	t.Run("grant writes the exception and its approval", func(t *testing.T) {
		f := openEffectFixture(t)
		record := validRecord()
		if got := runExecute(ctx, world, f.provider, prepared(t, grantRequest, record, 0), true); got != decisionCommitted {
			t.Fatalf("grant decision = %q, want %q", got, decisionCommitted)
		}
		if n := f.count(t, "governance_exceptions"); n != 1 {
			t.Fatalf("exceptions = %d, want 1", n)
		}
		if n := f.count(t, "governance_approvals"); n != 1 {
			t.Fatalf("approvals = %d, want 1", n)
		}
		// effect-rule governance.exception.requires_approval: the approval names
		// the same scope and a stated approver.
		approver := f.text(t, "SELECT approver FROM "+f.schema+".governance_approvals WHERE approval_id='APR-"+record.ExceptionID+"'")
		if approver == nil || *approver != record.ApprovedBy {
			t.Fatalf("approver = %v, want %q", approver, record.ApprovedBy)
		}
		revoked := f.text(t, "SELECT revoked_on::text FROM "+f.schema+".governance_exceptions WHERE exception_id='"+record.ExceptionID+"'")
		if revoked != nil {
			t.Fatalf("a granted exception is already revoked: %q", *revoked)
		}
		if v := f.version(t); v != 1 {
			t.Fatalf("resource version = %d, want 1", v)
		}
	})

	t.Run("authorization denial stops before the effect", func(t *testing.T) {
		f := openEffectFixture(t)
		if got := runExecute(ctx, world, f.provider, prepared(t, grantRequest, validRecord(), 0), false); got != decisionUnauthorized {
			t.Fatalf("denied grant decision = %q, want %q", got, decisionUnauthorized)
		}
		if n := f.count(t, "governance_exceptions"); n != 0 {
			t.Fatalf("exceptions = %d, want 0", n)
		}
		if n := f.count(t, "governance_approvals"); n != 0 {
			t.Fatalf("approvals = %d, want 0", n)
		}
		if v := f.version(t); v != 0 {
			t.Fatalf("resource version = %d, want 0", v)
		}
	})

	t.Run("period out of order is a business refusal", func(t *testing.T) {
		f := openEffectFixture(t)
		record := validRecord()
		record.ValidTo = "2026-03-31"
		if got := runExecute(ctx, world, f.provider, prepared(t, grantRequest, record, 0), true); got != decisionBusinessRefused {
			t.Fatalf("grant decision = %q, want %q", got, decisionBusinessRefused)
		}
		if n := f.count(t, "governance_exceptions"); n != 0 {
			t.Fatalf("exceptions = %d, want 0", n)
		}
	})

	t.Run("same requester and approver is a business refusal", func(t *testing.T) {
		f := openEffectFixture(t)
		record := validRecord()
		record.ApprovedBy = record.RequestedBy
		if got := runExecute(ctx, world, f.provider, prepared(t, grantRequest, record, 0), true); got != decisionBusinessRefused {
			t.Fatalf("grant decision = %q, want %q", got, decisionBusinessRefused)
		}
		if n := f.count(t, "governance_exceptions"); n != 0 {
			t.Fatalf("exceptions = %d, want 0", n)
		}
	})

	t.Run("scope outside the period is a business refusal", func(t *testing.T) {
		f := openEffectFixture(t)
		record := validRecord()
		record.ValidTo = "2027-01-31" // the scope ends 2026-12-31
		if got := runExecute(ctx, world, f.provider, prepared(t, grantRequest, record, 0), true); got != decisionBusinessRefused {
			t.Fatalf("grant decision = %q, want %q", got, decisionBusinessRefused)
		}
		if n := f.count(t, "governance_exceptions"); n != 0 {
			t.Fatalf("exceptions = %d, want 0", n)
		}
	})

	t.Run("a re-sent grant is one receipt and one row", func(t *testing.T) {
		f := openEffectFixture(t)
		request := prepared(t, grantRequest, validRecord(), 0)
		if got := runExecute(ctx, world, f.provider, request, true); got != decisionCommitted {
			t.Fatalf("first grant = %q", got)
		}
		// The command adapter reports a replay as a successful command: the
		// receipt boundary's own answer is visible through Lookup.
		if got := runExecute(ctx, world, f.provider, request, true); got != decisionCommitted {
			t.Fatalf("second grant = %q", got)
		}
		lookedUp, err := effectcommit.Runner{Provider: f.provider}.Lookup(ctx, request.Request, request.Grant)
		if err != nil || lookedUp.Status != effectcommit.StatusReplayed || lookedUp.Receipt.ResourceVersion != 1 {
			t.Fatalf("lookup = %+v err=%v", lookedUp, err)
		}
		if n := f.count(t, "governance_exceptions"); n != 1 {
			t.Fatalf("exceptions = %d, want 1", n)
		}
		if n := f.count(t, "governance_approvals"); n != 1 {
			t.Fatalf("approvals = %d, want 1", n)
		}
		if v := f.version(t); v != 1 {
			t.Fatalf("resource version = %d, want 1", v)
		}
	})

	t.Run("revocation withdraws the approval in the same transaction", func(t *testing.T) {
		f := openEffectFixture(t)
		if got := runExecute(ctx, world, f.provider, prepared(t, grantRequest, validRecord(), 0), true); got != decisionCommitted {
			t.Fatalf("grant = %q", got)
		}
		if got := runExecute(ctx, world, f.provider, prepared(t, revokeRequest, revokedRecord("2026-05-01"), 1), true); got != decisionCommitted {
			t.Fatalf("revoke = %q", got)
		}
		revoked := f.text(t, "SELECT revoked_on::text FROM "+f.schema+".governance_exceptions WHERE exception_id='EX-SALES-01'")
		if revoked == nil || *revoked != "2026-05-01" {
			t.Fatalf("exception revoked_on = %v, want 2026-05-01", revoked)
		}
		approvalRevoked := f.text(t, "SELECT revoked_on::text FROM "+f.schema+".governance_approvals WHERE approval_id='APR-EX-SALES-01'")
		if approvalRevoked == nil || *approvalRevoked != "2026-05-01" {
			t.Fatalf("approval revoked_on = %v, want 2026-05-01", approvalRevoked)
		}
		if v := f.version(t); v != 2 {
			t.Fatalf("resource version = %d, want 2", v)
		}
	})

	t.Run("a second revocation is a business refusal", func(t *testing.T) {
		f := openEffectFixture(t)
		if got := runExecute(ctx, world, f.provider, prepared(t, grantRequest, validRecord(), 0), true); got != decisionCommitted {
			t.Fatalf("grant = %q", got)
		}
		if got := runExecute(ctx, world, f.provider, prepared(t, revokeRequest, revokedRecord("2026-05-01"), 1), true); got != decisionCommitted {
			t.Fatalf("first revoke = %q", got)
		}
		// A different revocation moment is a different operation id, so this is
		// a second attempt at the same business fact, not a replay.
		if got := runExecute(ctx, world, f.provider, prepared(t, revokeRequest, revokedRecord("2026-05-02"), 2), true); got != decisionBusinessRefused {
			t.Fatalf("second revoke = %q, want %q", got, decisionBusinessRefused)
		}
		revoked := f.text(t, "SELECT revoked_on::text FROM "+f.schema+".governance_exceptions WHERE exception_id='EX-SALES-01'")
		if revoked == nil || *revoked != "2026-05-01" {
			t.Fatalf("a refused revocation changed the row: %v", revoked)
		}
		if v := f.version(t); v != 2 {
			t.Fatalf("resource version = %d, want 2", v)
		}
	})

	t.Run("regranting a revoked exception adds no second identity", func(t *testing.T) {
		f := openEffectFixture(t)
		if got := runExecute(ctx, world, f.provider, prepared(t, grantRequest, validRecord(), 0), true); got != decisionCommitted {
			t.Fatalf("grant = %q", got)
		}
		if got := runExecute(ctx, world, f.provider, prepared(t, revokeRequest, revokedRecord("2026-05-01"), 1), true); got != decisionCommitted {
			t.Fatalf("revoke = %q", got)
		}
		// A fresh operation id for the same exception identity reaches the owner
		// routine instead of replaying the first receipt.
		regrant, err := buildEffectRequest(validRecord(), grantCapability, grantAction, "governance-exception/EX-SALES-01/grant-2", 2)
		if err != nil {
			t.Fatal(err)
		}
		if got := runExecute(ctx, world, f.provider, regrant, true); got != decisionBusinessRefused {
			t.Fatalf("regrant = %q, want %q", got, decisionBusinessRefused)
		}
		if n := f.count(t, "governance_exceptions"); n != 1 {
			t.Fatalf("exceptions = %d, want 1", n)
		}
		if n := f.count(t, "governance_approvals"); n != 1 {
			t.Fatalf("approvals = %d, want 1", n)
		}
		if v := f.version(t); v != 2 {
			t.Fatalf("resource version = %d, want 2", v)
		}
	})
}
