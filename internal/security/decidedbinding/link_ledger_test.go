package decidedbinding_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"tei/internal/security/decidedbinding"
)

func newLedger(t *testing.T, at time.Time) *decidedbinding.LinkLedger {
	t.Helper()
	ledger, err := decidedbinding.NewLinkLedger(func() time.Time { return at })
	if err != nil {
		t.Fatalf("ledger: %v", err)
	}
	return ledger
}

// The ledger is the storage that makes the provisioning guarantee real: the
// duplicate check and the append happen in one exclusive section, and a
// revoked link disappears from the next resolution only.
func TestLedgerRejectsASecondCurrentLinkAndRevocationTakesEffect(t *testing.T) {
	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	ledger := newLedger(t, now)
	ctx := context.Background()
	first := decidedbinding.Link{
		ExternalIdentity: presented,
		PrincipalID:      "principal-employee-7",
		Scope:            decidedbinding.ScopeBusinessSubject,
		SubjectID:        "subject-employee-7",
	}

	result, err := decidedbinding.ProvisionLink(ctx, ledger, decidedbinding.LinkProvisionRequest{
		External:    presented,
		PrincipalID: "principal-employee-7",
		Scope:       decidedbinding.ScopeBusinessSubject,
		SubjectID:   "subject-employee-7",
		Actor:       "hr-sync-job",
		Basis:       "transfer-001",
	}, func() time.Time { return now })
	if err != nil || result.Outcome != decidedbinding.ProvisionCreated {
		t.Fatalf("first link: %#v err=%v", result, err)
	}
	if result.Link != first {
		t.Fatalf("stored link=%+v want=%+v", result.Link, first)
	}

	// A second current link for the same external identity, even an identical
	// one, must not be appended.
	result, err = decidedbinding.ProvisionLink(ctx, ledger, decidedbinding.LinkProvisionRequest{
		External:    presented,
		PrincipalID: "principal-employee-7",
		Scope:       decidedbinding.ScopeBusinessSubject,
		SubjectID:   "subject-employee-7",
		Actor:       "hr-sync-job",
		Basis:       "transfer-001",
	}, func() time.Time { return now })
	if err != nil {
		t.Fatalf("an identical re-send must be a refusal, not an error: %v", err)
	}
	if result.Outcome != decidedbinding.ProvisionRefused || result.Reason != decidedbinding.RefusalReasonDuplicate {
		t.Fatalf("identical re-send: %#v", result)
	}

	result, err = decidedbinding.ProvisionLink(ctx, ledger, decidedbinding.LinkProvisionRequest{
		External:    presented,
		PrincipalID: "principal-impostor",
		Scope:       decidedbinding.ScopePrincipalOnly,
		Actor:       "hr-sync-job",
		Basis:       "transfer-002",
	}, func() time.Time { return now })
	if err != nil || result.Outcome != decidedbinding.ProvisionRefused {
		t.Fatalf("a second principal must be refused: %#v err=%v", result, err)
	}

	resolution, err := decidedbinding.ResolveLink(ctx, ledger, presented, func() time.Time { return now })
	if err != nil || !resolution.Linked() {
		t.Fatalf("the first link must resolve: %#v err=%v", resolution, err)
	}
	if resolution.Link.PrincipalID != "principal-employee-7" {
		t.Fatalf("a rejected duplicate changed the current link: %q", resolution.Link.PrincipalID)
	}

	outcome, err := decidedbinding.RevokeLink(ctx, ledger, decidedbinding.LinkRevokeRequest{
		External:    presented,
		PrincipalID: "principal-employee-7",
		Actor:       "hr-sync-job",
		Basis:       "leaver-001",
	})
	if err != nil || outcome != decidedbinding.RevokeRevoked {
		t.Fatalf("revocation: outcome=%q err=%v", outcome, err)
	}

	resolution, err = decidedbinding.ResolveLink(ctx, ledger, presented, func() time.Time { return now })
	if err != nil {
		t.Fatalf("a revocation must be a denial, not an execution error: %v", err)
	}
	if resolution.Outcome != decidedbinding.OutcomeDenied || resolution.Reason != decidedbinding.ReasonUnknownIdentity {
		t.Fatalf("after revocation: %#v", resolution)
	}

	// Once revoked, the identity may be linked again. The ledger keeps both.
	result, err = decidedbinding.ProvisionLink(ctx, ledger, decidedbinding.LinkProvisionRequest{
		External:    presented,
		PrincipalID: "principal-impostor",
		Scope:       decidedbinding.ScopePrincipalOnly,
		Actor:       "hr-sync-job",
		Basis:       "rehire-001",
	}, func() time.Time { return now })
	if err != nil || result.Outcome != decidedbinding.ProvisionCreated {
		t.Fatalf("relink after revocation: %#v err=%v", result, err)
	}

	history := ledger.History(presented)
	if len(history) != 2 {
		t.Fatalf("history length=%d want=2: %#v", len(history), history)
	}
	if !history[0].Revoked || history[0].RevokedBy != "hr-sync-job" || history[0].RevokedBasis != "leaver-001" {
		t.Fatalf("the revoked record lost its revocation: %#v", history[0])
	}
	if history[1].Revoked || history[1].Link.PrincipalID != "principal-impostor" {
		t.Fatalf("the new record is wrong: %#v", history[1])
	}
	if history[0].Basis != "transfer-001" || history[1].Basis != "rehire-001" {
		t.Fatalf("bases were not kept: %q %q", history[0].Basis, history[1].Basis)
	}
	if history[0].Actor != "hr-sync-job" || history[1].Actor != "hr-sync-job" {
		t.Fatalf("actors were not kept: %q %q", history[0].Actor, history[1].Actor)
	}
}

// A revocation that names only the external identity must not revoke a link
// that belongs to a different application principal. Answering "not found"
// would let a caller probe which principal the identity belongs to.
func TestLedgerRevocationRequiresTheMatchingPrincipal(t *testing.T) {
	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	ledger := newLedger(t, now)
	ctx := context.Background()
	if _, err := decidedbinding.ProvisionLink(ctx, ledger, decidedbinding.LinkProvisionRequest{
		External:    presented,
		PrincipalID: "principal-employee-7",
		Scope:       decidedbinding.ScopePrincipalOnly,
		Actor:       "hr-sync-job",
		Basis:       "transfer-001",
	}, func() time.Time { return now }); err != nil {
		t.Fatal(err)
	}

	if _, err := decidedbinding.RevokeLink(ctx, ledger, decidedbinding.LinkRevokeRequest{
		External:    presented,
		PrincipalID: "principal-someone-else",
		Actor:       "hr-sync-job",
		Basis:       "leaver-001",
	}); err == nil {
		t.Fatal("a mismatched principal was accepted")
	}

	// The real link is untouched.
	resolution, err := decidedbinding.ResolveLink(ctx, ledger, presented, func() time.Time { return now })
	if err != nil || !resolution.Linked() {
		t.Fatalf("a rejected revocation changed the current link: %#v err=%v", resolution, err)
	}
}

// Concurrent provisioning must not create two current links. The count of
// successful appends is the independent expectation: exactly one.
func TestLedgerSerialisesConcurrentProvisioning(t *testing.T) {
	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	ledger := newLedger(t, now)
	ctx := context.Background()

	const writers = 32
	var (
		wg        sync.WaitGroup
		created   int
		duplicate int
		mu        sync.Mutex
	)
	wg.Add(writers)
	for i := 0; i < writers; i++ {
		go func(index int) {
			defer wg.Done()
			result, err := decidedbinding.ProvisionLink(ctx, ledger, decidedbinding.LinkProvisionRequest{
				External:    presented,
				PrincipalID: "principal-" + string(rune('A'+index%26)),
				Scope:       decidedbinding.ScopePrincipalOnly,
				Actor:       "hr-sync-job",
				Basis:       "transfer-001",
			}, func() time.Time { return now })
			if err != nil {
				t.Errorf("writer %d: %v", index, err)
				return
			}
			mu.Lock()
			defer mu.Unlock()
			switch result.Outcome {
			case decidedbinding.ProvisionCreated:
				created++
			case decidedbinding.ProvisionRefused:
				duplicate++
			}
		}(i)
	}
	wg.Wait()

	if created != 1 {
		t.Fatalf("created=%d want exactly 1 (duplicates=%d)", created, duplicate)
	}
	if duplicate != writers-1 {
		t.Fatalf("duplicates=%d want=%d", duplicate, writers-1)
	}
	if history := ledger.History(presented); len(history) != 1 {
		t.Fatalf("history length=%d want=1", len(history))
	}
}

// The ledger refuses records that are not decisions. A link without an actor or
// basis is not history.
func TestLedgerRefusesRecordsWithoutADecision(t *testing.T) {
	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	ledger := newLedger(t, now)
	ctx := context.Background()
	valid := decidedbinding.Link{
		ExternalIdentity: presented,
		PrincipalID:      "principal-employee-7",
		Scope:            decidedbinding.ScopePrincipalOnly,
	}

	if _, err := ledger.AppendLink(ctx, valid, "", "transfer-001"); err == nil {
		t.Fatal("a record with no actor was accepted")
	}
	if _, err := ledger.AppendLink(ctx, valid, "hr-sync-job", ""); err == nil {
		t.Fatal("a record with no basis was accepted")
	}
	inconsistent := valid
	inconsistent.Scope = decidedbinding.ScopeBusinessSubject
	if _, err := ledger.AppendLink(ctx, inconsistent, "hr-sync-job", "transfer-001"); err == nil {
		t.Fatal("a business-subject link with no subject was accepted")
	}
	if _, err := ledger.AppendLink(ctx, decidedbinding.Link{Scope: decidedbinding.ScopePrincipalOnly}, "hr-sync-job", "transfer-001"); err == nil {
		t.Fatal("a link with no external identity was accepted")
	}
	if len(ledger.History(presented)) != 0 {
		t.Fatal("a refused record was stored")
	}
}

// FindByExternalIdentity implements LinkStore, so the same ledger that records
// decisions is also what ResolveLink reads. An expired link is still returned; the
// resolver, not the store, decides that it is not current.
func TestLedgerServesExpiredLinksToTheResolver(t *testing.T) {
	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	// One clock for the ledger and one for the callers that read it, so the
	// test can move time forward without rebuilding either.
	var current = now
	clock := func() time.Time { return current }
	ledger, err := decidedbinding.NewLinkLedger(clock)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()

	if _, err := decidedbinding.ProvisionLink(ctx, ledger, decidedbinding.LinkProvisionRequest{
		External:    presented,
		PrincipalID: "principal-employee-7",
		Scope:       decidedbinding.ScopePrincipalOnly,
		NotAfter:    now.Add(time.Minute),
		Actor:       "hr-sync-job",
		Basis:       "transfer-001",
	}, clock); err != nil {
		t.Fatal(err)
	}

	before, err := decidedbinding.ResolveLink(ctx, ledger, presented, clock)
	if err != nil || !before.Linked() {
		t.Fatalf("before expiry: %#v err=%v", before, err)
	}

	current = now.Add(time.Minute)
	after, err := decidedbinding.ResolveLink(ctx, ledger, presented, clock)
	if err != nil {
		t.Fatalf("after expiry the denial must not be an error: %v", err)
	}
	if after.Outcome != decidedbinding.OutcomeDenied {
		t.Fatalf("after expiry: %#v", after)
	}

	// An expired link still occupies the slot until it is explicitly revoked.
	// The uniqueness rule must not depend on which clock the caller passes, or
	// the in-memory and PostgreSQL stores would disagree.
	result, err := decidedbinding.ProvisionLink(ctx, ledger, decidedbinding.LinkProvisionRequest{
		External:    presented,
		PrincipalID: "principal-employee-8",
		Scope:       decidedbinding.ScopePrincipalOnly,
		Actor:       "hr-sync-job",
		Basis:       "transfer-002",
	}, clock)
	if err != nil {
		t.Fatal(err)
	}
	if result.Outcome != decidedbinding.ProvisionRefused {
		t.Fatalf("an expired but unrevoked link blocks a new one: %#v", result)
	}

	// Revoking it frees the slot.
	if _, err := decidedbinding.RevokeLink(ctx, ledger, decidedbinding.LinkRevokeRequest{
		External:    presented,
		PrincipalID: "principal-employee-7",
		Actor:       "hr-sync-job",
		Basis:       "leaver-001",
	}); err != nil {
		t.Fatal(err)
	}
	result, err = decidedbinding.ProvisionLink(ctx, ledger, decidedbinding.LinkProvisionRequest{
		External:    presented,
		PrincipalID: "principal-employee-8",
		Scope:       decidedbinding.ScopePrincipalOnly,
		Actor:       "hr-sync-job",
		Basis:       "transfer-002",
	}, clock)
	if err != nil || result.Outcome != decidedbinding.ProvisionCreated {
		t.Fatalf("a revoked link must free the slot: %#v err=%v", result, err)
	}

	// A link with no expiry blocks a new one until revoked.
	result, err = decidedbinding.ProvisionLink(ctx, ledger, decidedbinding.LinkProvisionRequest{
		External:    presented,
		PrincipalID: "principal-employee-10",
		Scope:       decidedbinding.ScopePrincipalOnly,
		Actor:       "hr-sync-job",
		Basis:       "transfer-004",
	}, clock)
	if err != nil || result.Outcome != decidedbinding.ProvisionRefused {
		t.Fatalf("a current link must block a new one: %#v err=%v", result, err)
	}
}
