package decidedbinding_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"tei/internal/security/decidedbinding"
)

type provisionStoreFunc func(context.Context, decidedbinding.Link, string, string) (bool, error)

func (f provisionStoreFunc) AppendLink(ctx context.Context, link decidedbinding.Link, actor, basis string) (bool, error) {
	return f(ctx, link, actor, basis)
}

type revokeStoreFunc func(context.Context, decidedbinding.ExternalIdentity, string, string, string) (bool, error)

func (f revokeStoreFunc) RevokeLink(ctx context.Context, external decidedbinding.ExternalIdentity, principalID, actor, basis string) (bool, error) {
	return f(ctx, external, principalID, actor, basis)
}

// The happy paths: a B2B link carries a business subject, a B2C link carries
// only a principal, and both record who decided and why.
func TestProvisionRecordsWhoDecidedAndWhy(t *testing.T) {
	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)

	cases := []struct {
		name    string
		request decidedbinding.LinkProvisionRequest
		want    decidedbinding.Link
	}{
		{
			name: "B2Bの従業員",
			request: decidedbinding.LinkProvisionRequest{
				External:    presented,
				PrincipalID: "principal-employee-7",
				Scope:       decidedbinding.ScopeBusinessSubject,
				SubjectID:   "subject-employee-7",
				Actor:       "hr-sync-job",
				Basis:       "personnel-transfer-2026-12-001",
			},
			want: decidedbinding.Link{
				ExternalIdentity: presented,
				PrincipalID:      "principal-employee-7",
				Scope:            decidedbinding.ScopeBusinessSubject,
				SubjectID:        "subject-employee-7",
			},
		},
		{
			name: "B2Cの消費者はsubjectを持たない",
			request: decidedbinding.LinkProvisionRequest{
				External:    presented,
				PrincipalID: "principal-consumer-3",
				Scope:       decidedbinding.ScopePrincipalOnly,
				Actor:       "consumer-signup",
				Basis:       "self-service-registration-2026-12-002",
			},
			want: decidedbinding.Link{
				ExternalIdentity: presented,
				PrincipalID:      "principal-consumer-3",
				Scope:            decidedbinding.ScopePrincipalOnly,
			},
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			var gotActor, gotBasis string
			var gotLink decidedbinding.Link
			store := provisionStoreFunc(func(_ context.Context, link decidedbinding.Link, actor, basis string) (bool, error) {
				gotLink, gotActor, gotBasis = link, actor, basis
				return false, nil
			})

			result, err := decidedbinding.ProvisionLink(context.Background(), store, tt.request, fixedClock(now))
			if err != nil {
				t.Fatalf("a provable link must be recorded: %v", err)
			}
			if result.Outcome != decidedbinding.ProvisionCreated {
				t.Fatalf("outcome=%q want=%q", result.Outcome, decidedbinding.ProvisionCreated)
			}
			if gotLink != tt.want {
				t.Fatalf("stored link=%+v want=%+v", gotLink, tt.want)
			}
			if gotActor != tt.request.Actor || gotBasis != tt.request.Basis {
				t.Fatalf("actor=%q basis=%q want actor=%q basis=%q", gotActor, gotBasis, tt.request.Actor, tt.request.Basis)
			}
		})
	}
}

// A duplicate current link is refused as a business outcome, not an error, and
// the store is asked to make the uniqueness decision inside the append.
func TestProvisionRefusesADuplicateWithoutAnError(t *testing.T) {
	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	store := provisionStoreFunc(func(context.Context, decidedbinding.Link, string, string) (bool, error) {
		return true, nil
	})
	result, err := decidedbinding.ProvisionLink(context.Background(), store, decidedbinding.LinkProvisionRequest{
		External:    presented,
		PrincipalID: "principal-employee-7",
		Scope:       decidedbinding.ScopeBusinessSubject,
		SubjectID:   "subject-employee-7",
		Actor:       "hr-sync-job",
		Basis:       "personnel-transfer-2026-12-001",
	}, fixedClock(now))
	if err != nil {
		t.Fatalf("a duplicate must be a refusal, not an execution error: %v", err)
	}
	if result.Outcome != decidedbinding.ProvisionRefused {
		t.Fatalf("outcome=%q want=%q", result.Outcome, decidedbinding.ProvisionRefused)
	}
	if result.Reason != decidedbinding.RefusalReasonDuplicate {
		t.Fatalf("reason=%q want=%q", result.Reason, decidedbinding.RefusalReasonDuplicate)
	}
	if result.Link != (decidedbinding.Link{}) {
		t.Fatalf("a refused provision must not report a link: %+v", result.Link)
	}
}

// A decision with no actor, no basis, or one that links a subject to itself is
// not a decision that may be recorded.
func TestProvisionRefusesUndecidableRequests(t *testing.T) {
	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	store := provisionStoreFunc(func(context.Context, decidedbinding.Link, string, string) (bool, error) {
		t.Fatal("the store must not be written for an incomplete decision")
		return false, nil
	})

	valid := decidedbinding.LinkProvisionRequest{
		External:    presented,
		PrincipalID: "principal-employee-7",
		Scope:       decidedbinding.ScopeBusinessSubject,
		SubjectID:   "subject-employee-7",
		Actor:       "hr-sync-job",
		Basis:       "personnel-transfer-2026-12-001",
	}

	cases := []struct {
		name   string
		mutate func(*decidedbinding.LinkProvisionRequest)
	}{
		{name: "actorが空", mutate: func(r *decidedbinding.LinkProvisionRequest) { r.Actor = "" }},
		{name: "actorが空白だけ", mutate: func(r *decidedbinding.LinkProvisionRequest) { r.Actor = "  " }},
		{name: "actorに改行", mutate: func(r *decidedbinding.LinkProvisionRequest) { r.Actor = "hr\r\n" }},
		{name: "basisが空", mutate: func(r *decidedbinding.LinkProvisionRequest) { r.Basis = "" }},
		{name: "本人が自分の結び付けを作る", mutate: func(r *decidedbinding.LinkProvisionRequest) { r.Actor = r.PrincipalID }},
		{name: "外部識別子が不完全", mutate: func(r *decidedbinding.LinkProvisionRequest) { r.External.Subject = "" }},
		{name: "principal-onlyなのにsubjectを持つ", mutate: func(r *decidedbinding.LinkProvisionRequest) { r.Scope = decidedbinding.ScopePrincipalOnly }},
		{name: "business-subjectなのにsubjectが空", mutate: func(r *decidedbinding.LinkProvisionRequest) { r.SubjectID = "" }},
		{name: "scopeが無い", mutate: func(r *decidedbinding.LinkProvisionRequest) { r.Scope = "" }},
		{name: "principalが空", mutate: func(r *decidedbinding.LinkProvisionRequest) { r.PrincipalID = "" }},
		{name: "期限が既に過ぎている", mutate: func(r *decidedbinding.LinkProvisionRequest) { r.NotAfter = now.Add(-time.Second) }},
		{name: "期限がちょうど現在", mutate: func(r *decidedbinding.LinkProvisionRequest) { r.NotAfter = now }},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			request := valid
			tt.mutate(&request)
			if _, err := decidedbinding.ProvisionLink(context.Background(), store, request, fixedClock(now)); err == nil {
				t.Fatal("an undecidable provisioning request must be refused")
			}
		})
	}

	if _, err := decidedbinding.ProvisionLink(nil, store, valid, fixedClock(now)); err == nil {
		t.Fatal("a missing context must be refused")
	}
	if _, err := decidedbinding.ProvisionLink(context.Background(), nil, valid, fixedClock(now)); err == nil {
		t.Fatal("a missing store must be refused")
	}
	if _, err := decidedbinding.ProvisionLink(context.Background(), store, valid, nil); err == nil {
		t.Fatal("a missing clock must be refused")
	}
}

// A link that expires exactly now is still accepted at provisioning, because
// the request carries a future NotAfter; the boundary is that an already
// expired link is not recorded. This pins the half-open interval with the same
// rule ResolveLink uses.
func TestProvisionAcceptsALinkThatExpiresInTheFuture(t *testing.T) {
	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	store := provisionStoreFunc(func(context.Context, decidedbinding.Link, string, string) (bool, error) {
		return false, nil
	})
	result, err := decidedbinding.ProvisionLink(context.Background(), store, decidedbinding.LinkProvisionRequest{
		External:    presented,
		PrincipalID: "principal-employee-7",
		Scope:       decidedbinding.ScopeBusinessSubject,
		SubjectID:   "subject-employee-7",
		NotAfter:    now.Add(time.Nanosecond),
		Actor:       "hr-sync-job",
		Basis:       "personnel-transfer-2026-12-001",
	}, fixedClock(now))
	if err != nil || result.Outcome != decidedbinding.ProvisionCreated {
		t.Fatalf("result=%#v err=%v", result, err)
	}
}

func TestProvisionKeepsStoreFailuresAsExecutionErrors(t *testing.T) {
	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	store := provisionStoreFunc(func(context.Context, decidedbinding.Link, string, string) (bool, error) {
		return false, errors.New("identity directory unavailable")
	})
	result, err := decidedbinding.ProvisionLink(context.Background(), store, decidedbinding.LinkProvisionRequest{
		External:    presented,
		PrincipalID: "principal-employee-7",
		Scope:       decidedbinding.ScopeBusinessSubject,
		SubjectID:   "subject-employee-7",
		Actor:       "hr-sync-job",
		Basis:       "personnel-transfer-2026-12-001",
	}, fixedClock(now))
	if err == nil {
		t.Fatalf("a store failure must be an execution error, got %#v", result)
	}
	if result.Outcome == decidedbinding.ProvisionRefused {
		t.Fatal("a store failure must not be reported as a refusal")
	}
}

// Revocation mirrors provisioning: it is a decision, it needs an actor and a
// basis, it is idempotent, and an absent target is not an error.
func TestRevokeRequiresADecisionAndIsIdempotent(t *testing.T) {
	var gotExternal decidedbinding.ExternalIdentity
	var gotPrincipal, gotActor, gotBasis string
	store := revokeStoreFunc(func(_ context.Context, external decidedbinding.ExternalIdentity, principalID, actor, basis string) (bool, error) {
		gotExternal, gotPrincipal, gotActor, gotBasis = external, principalID, actor, basis
		return true, nil
	})

	outcome, err := decidedbinding.RevokeLink(context.Background(), store, decidedbinding.LinkRevokeRequest{
		External:    presented,
		PrincipalID: "principal-employee-7",
		Actor:       "hr-sync-job",
		Basis:       "personnel-transfer-2026-12-003",
	})
	if err != nil {
		t.Fatalf("a revocable link must be revoked: %v", err)
	}
	if outcome != decidedbinding.RevokeRevoked {
		t.Fatalf("outcome=%q want=%q", outcome, decidedbinding.RevokeRevoked)
	}
	if gotExternal != presented || gotPrincipal != "principal-employee-7" || gotActor != "hr-sync-job" || gotBasis != "personnel-transfer-2026-12-003" {
		t.Fatalf("store received external=%+v principal=%q actor=%q basis=%q", gotExternal, gotPrincipal, gotActor, gotBasis)
	}

	absent := revokeStoreFunc(func(context.Context, decidedbinding.ExternalIdentity, string, string, string) (bool, error) {
		return false, nil
	})
	outcome, err = decidedbinding.RevokeLink(context.Background(), absent, decidedbinding.LinkRevokeRequest{
		External:    presented,
		PrincipalID: "principal-employee-7",
		Actor:       "hr-sync-job",
		Basis:       "personnel-transfer-2026-12-004",
	})
	if err != nil {
		t.Fatalf("an absent target must not be an execution error: %v", err)
	}
	if outcome != decidedbinding.RevokeNotFound {
		t.Fatalf("outcome=%q want=%q", outcome, decidedbinding.RevokeNotFound)
	}
}

func TestRevokeRefusesUndecidableRequests(t *testing.T) {
	store := revokeStoreFunc(func(context.Context, decidedbinding.ExternalIdentity, string, string, string) (bool, error) {
		t.Fatal("the store must not be written for an incomplete decision")
		return false, nil
	})
	valid := decidedbinding.LinkRevokeRequest{
		External:    presented,
		PrincipalID: "principal-employee-7",
		Actor:       "hr-sync-job",
		Basis:       "personnel-transfer-2026-12-003",
	}

	cases := []struct {
		name   string
		mutate func(*decidedbinding.LinkRevokeRequest)
	}{
		{name: "actorが空", mutate: func(r *decidedbinding.LinkRevokeRequest) { r.Actor = "" }},
		{name: "basisが空", mutate: func(r *decidedbinding.LinkRevokeRequest) { r.Basis = "" }},
		{name: "principalが空", mutate: func(r *decidedbinding.LinkRevokeRequest) { r.PrincipalID = "" }},
		{name: "principalに改行", mutate: func(r *decidedbinding.LinkRevokeRequest) { r.PrincipalID = "principal\r\n" }},
		{name: "本人が自分の結び付けを取り消す", mutate: func(r *decidedbinding.LinkRevokeRequest) { r.Actor = r.PrincipalID }},
		{name: "外部識別子が不完全", mutate: func(r *decidedbinding.LinkRevokeRequest) { r.External.Issuer = "" }},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			request := valid
			tt.mutate(&request)
			if _, err := decidedbinding.RevokeLink(context.Background(), store, request); err == nil {
				t.Fatal("an undecidable revocation must be refused")
			}
		})
	}

	if _, err := decidedbinding.RevokeLink(nil, store, valid); err == nil {
		t.Fatal("a missing context must be refused")
	}
	if _, err := decidedbinding.RevokeLink(context.Background(), nil, valid); err == nil {
		t.Fatal("a missing store must be refused")
	}
}

func TestRevokeKeepsStoreFailuresAsExecutionErrors(t *testing.T) {
	store := revokeStoreFunc(func(context.Context, decidedbinding.ExternalIdentity, string, string, string) (bool, error) {
		return false, errors.New("identity directory unavailable")
	})
	outcome, err := decidedbinding.RevokeLink(context.Background(), store, decidedbinding.LinkRevokeRequest{
		External:    presented,
		PrincipalID: "principal-employee-7",
		Actor:       "hr-sync-job",
		Basis:       "personnel-transfer-2026-12-003",
	})
	if err == nil {
		t.Fatalf("a store failure must be an execution error, got outcome=%q", outcome)
	}
	if outcome == decidedbinding.RevokeNotFound {
		t.Fatal("a store failure must not be reported as an absent target")
	}
}
