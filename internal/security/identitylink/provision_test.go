package identitylink_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"tei/internal/security/identitylink"
)

type provisionStoreFunc func(context.Context, identitylink.Link, string, string) (bool, error)

func (f provisionStoreFunc) AppendLink(ctx context.Context, link identitylink.Link, actor, basis string) (bool, error) {
	return f(ctx, link, actor, basis)
}

type revokeStoreFunc func(context.Context, identitylink.ExternalIdentity, string, string, string) (bool, error)

func (f revokeStoreFunc) RevokeLink(ctx context.Context, external identitylink.ExternalIdentity, principalID, actor, basis string) (bool, error) {
	return f(ctx, external, principalID, actor, basis)
}

// The happy paths: a B2B link carries a business subject, a B2C link carries
// only a principal, and both record who decided and why.
func TestProvisionRecordsWhoDecidedAndWhy(t *testing.T) {
	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)

	cases := []struct {
		name    string
		request identitylink.ProvisionRequest
		want    identitylink.Link
	}{
		{
			name: "B2Bの従業員",
			request: identitylink.ProvisionRequest{
				External:    presented,
				PrincipalID: "principal-employee-7",
				Scope:       identitylink.ScopeBusinessSubject,
				SubjectID:   "subject-employee-7",
				Actor:       "hr-sync-job",
				Basis:       "personnel-transfer-2026-12-001",
			},
			want: identitylink.Link{
				ExternalIdentity: presented,
				PrincipalID:      "principal-employee-7",
				Scope:            identitylink.ScopeBusinessSubject,
				SubjectID:        "subject-employee-7",
			},
		},
		{
			name: "B2Cの消費者はsubjectを持たない",
			request: identitylink.ProvisionRequest{
				External:    presented,
				PrincipalID: "principal-consumer-3",
				Scope:       identitylink.ScopePrincipalOnly,
				Actor:       "consumer-signup",
				Basis:       "self-service-registration-2026-12-002",
			},
			want: identitylink.Link{
				ExternalIdentity: presented,
				PrincipalID:      "principal-consumer-3",
				Scope:            identitylink.ScopePrincipalOnly,
			},
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			var gotActor, gotBasis string
			var gotLink identitylink.Link
			store := provisionStoreFunc(func(_ context.Context, link identitylink.Link, actor, basis string) (bool, error) {
				gotLink, gotActor, gotBasis = link, actor, basis
				return false, nil
			})

			result, err := identitylink.Provision(context.Background(), store, tt.request, fixedClock(now))
			if err != nil {
				t.Fatalf("a provable link must be recorded: %v", err)
			}
			if result.Outcome != identitylink.ProvisionCreated {
				t.Fatalf("outcome=%q want=%q", result.Outcome, identitylink.ProvisionCreated)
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
	store := provisionStoreFunc(func(context.Context, identitylink.Link, string, string) (bool, error) {
		return true, nil
	})
	result, err := identitylink.Provision(context.Background(), store, identitylink.ProvisionRequest{
		External:    presented,
		PrincipalID: "principal-employee-7",
		Scope:       identitylink.ScopeBusinessSubject,
		SubjectID:   "subject-employee-7",
		Actor:       "hr-sync-job",
		Basis:       "personnel-transfer-2026-12-001",
	}, fixedClock(now))
	if err != nil {
		t.Fatalf("a duplicate must be a refusal, not an execution error: %v", err)
	}
	if result.Outcome != identitylink.ProvisionRefused {
		t.Fatalf("outcome=%q want=%q", result.Outcome, identitylink.ProvisionRefused)
	}
	if result.Reason != identitylink.RefusalReasonDuplicate {
		t.Fatalf("reason=%q want=%q", result.Reason, identitylink.RefusalReasonDuplicate)
	}
	if result.Link != (identitylink.Link{}) {
		t.Fatalf("a refused provision must not report a link: %+v", result.Link)
	}
}

// A decision with no actor, no basis, or one that links a subject to itself is
// not a decision that may be recorded.
func TestProvisionRefusesUndecidableRequests(t *testing.T) {
	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	store := provisionStoreFunc(func(context.Context, identitylink.Link, string, string) (bool, error) {
		t.Fatal("the store must not be written for an incomplete decision")
		return false, nil
	})

	valid := identitylink.ProvisionRequest{
		External:    presented,
		PrincipalID: "principal-employee-7",
		Scope:       identitylink.ScopeBusinessSubject,
		SubjectID:   "subject-employee-7",
		Actor:       "hr-sync-job",
		Basis:       "personnel-transfer-2026-12-001",
	}

	cases := []struct {
		name   string
		mutate func(*identitylink.ProvisionRequest)
	}{
		{name: "actorが空", mutate: func(r *identitylink.ProvisionRequest) { r.Actor = "" }},
		{name: "actorが空白だけ", mutate: func(r *identitylink.ProvisionRequest) { r.Actor = "  " }},
		{name: "actorに改行", mutate: func(r *identitylink.ProvisionRequest) { r.Actor = "hr\r\n" }},
		{name: "basisが空", mutate: func(r *identitylink.ProvisionRequest) { r.Basis = "" }},
		{name: "本人が自分の結び付けを作る", mutate: func(r *identitylink.ProvisionRequest) { r.Actor = r.PrincipalID }},
		{name: "外部識別子が不完全", mutate: func(r *identitylink.ProvisionRequest) { r.External.Subject = "" }},
		{name: "principal-onlyなのにsubjectを持つ", mutate: func(r *identitylink.ProvisionRequest) { r.Scope = identitylink.ScopePrincipalOnly }},
		{name: "business-subjectなのにsubjectが空", mutate: func(r *identitylink.ProvisionRequest) { r.SubjectID = "" }},
		{name: "scopeが無い", mutate: func(r *identitylink.ProvisionRequest) { r.Scope = "" }},
		{name: "principalが空", mutate: func(r *identitylink.ProvisionRequest) { r.PrincipalID = "" }},
		{name: "期限が既に過ぎている", mutate: func(r *identitylink.ProvisionRequest) { r.NotAfter = now.Add(-time.Second) }},
		{name: "期限がちょうど現在", mutate: func(r *identitylink.ProvisionRequest) { r.NotAfter = now }},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			request := valid
			tt.mutate(&request)
			if _, err := identitylink.Provision(context.Background(), store, request, fixedClock(now)); err == nil {
				t.Fatal("an undecidable provisioning request must be refused")
			}
		})
	}

	if _, err := identitylink.Provision(nil, store, valid, fixedClock(now)); err == nil {
		t.Fatal("a missing context must be refused")
	}
	if _, err := identitylink.Provision(context.Background(), nil, valid, fixedClock(now)); err == nil {
		t.Fatal("a missing store must be refused")
	}
	if _, err := identitylink.Provision(context.Background(), store, valid, nil); err == nil {
		t.Fatal("a missing clock must be refused")
	}
}

// A link that expires exactly now is still accepted at provisioning, because
// the request carries a future NotAfter; the boundary is that an already
// expired link is not recorded. This pins the half-open interval with the same
// rule Resolve uses.
func TestProvisionAcceptsALinkThatExpiresInTheFuture(t *testing.T) {
	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	store := provisionStoreFunc(func(context.Context, identitylink.Link, string, string) (bool, error) {
		return false, nil
	})
	result, err := identitylink.Provision(context.Background(), store, identitylink.ProvisionRequest{
		External:    presented,
		PrincipalID: "principal-employee-7",
		Scope:       identitylink.ScopeBusinessSubject,
		SubjectID:   "subject-employee-7",
		NotAfter:    now.Add(time.Nanosecond),
		Actor:       "hr-sync-job",
		Basis:       "personnel-transfer-2026-12-001",
	}, fixedClock(now))
	if err != nil || result.Outcome != identitylink.ProvisionCreated {
		t.Fatalf("result=%#v err=%v", result, err)
	}
}

func TestProvisionKeepsStoreFailuresAsExecutionErrors(t *testing.T) {
	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	store := provisionStoreFunc(func(context.Context, identitylink.Link, string, string) (bool, error) {
		return false, errors.New("identity directory unavailable")
	})
	result, err := identitylink.Provision(context.Background(), store, identitylink.ProvisionRequest{
		External:    presented,
		PrincipalID: "principal-employee-7",
		Scope:       identitylink.ScopeBusinessSubject,
		SubjectID:   "subject-employee-7",
		Actor:       "hr-sync-job",
		Basis:       "personnel-transfer-2026-12-001",
	}, fixedClock(now))
	if err == nil {
		t.Fatalf("a store failure must be an execution error, got %#v", result)
	}
	if result.Outcome == identitylink.ProvisionRefused {
		t.Fatal("a store failure must not be reported as a refusal")
	}
}

// Revocation mirrors provisioning: it is a decision, it needs an actor and a
// basis, it is idempotent, and an absent target is not an error.
func TestRevokeRequiresADecisionAndIsIdempotent(t *testing.T) {
	var gotExternal identitylink.ExternalIdentity
	var gotPrincipal, gotActor, gotBasis string
	store := revokeStoreFunc(func(_ context.Context, external identitylink.ExternalIdentity, principalID, actor, basis string) (bool, error) {
		gotExternal, gotPrincipal, gotActor, gotBasis = external, principalID, actor, basis
		return true, nil
	})

	outcome, err := identitylink.Revoke(context.Background(), store, identitylink.RevokeRequest{
		External:    presented,
		PrincipalID: "principal-employee-7",
		Actor:       "hr-sync-job",
		Basis:       "personnel-transfer-2026-12-003",
	})
	if err != nil {
		t.Fatalf("a revocable link must be revoked: %v", err)
	}
	if outcome != identitylink.RevokeRevoked {
		t.Fatalf("outcome=%q want=%q", outcome, identitylink.RevokeRevoked)
	}
	if gotExternal != presented || gotPrincipal != "principal-employee-7" || gotActor != "hr-sync-job" || gotBasis != "personnel-transfer-2026-12-003" {
		t.Fatalf("store received external=%+v principal=%q actor=%q basis=%q", gotExternal, gotPrincipal, gotActor, gotBasis)
	}

	absent := revokeStoreFunc(func(context.Context, identitylink.ExternalIdentity, string, string, string) (bool, error) {
		return false, nil
	})
	outcome, err = identitylink.Revoke(context.Background(), absent, identitylink.RevokeRequest{
		External:    presented,
		PrincipalID: "principal-employee-7",
		Actor:       "hr-sync-job",
		Basis:       "personnel-transfer-2026-12-004",
	})
	if err != nil {
		t.Fatalf("an absent target must not be an execution error: %v", err)
	}
	if outcome != identitylink.RevokeNotFound {
		t.Fatalf("outcome=%q want=%q", outcome, identitylink.RevokeNotFound)
	}
}

func TestRevokeRefusesUndecidableRequests(t *testing.T) {
	store := revokeStoreFunc(func(context.Context, identitylink.ExternalIdentity, string, string, string) (bool, error) {
		t.Fatal("the store must not be written for an incomplete decision")
		return false, nil
	})
	valid := identitylink.RevokeRequest{
		External:    presented,
		PrincipalID: "principal-employee-7",
		Actor:       "hr-sync-job",
		Basis:       "personnel-transfer-2026-12-003",
	}

	cases := []struct {
		name   string
		mutate func(*identitylink.RevokeRequest)
	}{
		{name: "actorが空", mutate: func(r *identitylink.RevokeRequest) { r.Actor = "" }},
		{name: "basisが空", mutate: func(r *identitylink.RevokeRequest) { r.Basis = "" }},
		{name: "principalが空", mutate: func(r *identitylink.RevokeRequest) { r.PrincipalID = "" }},
		{name: "principalに改行", mutate: func(r *identitylink.RevokeRequest) { r.PrincipalID = "principal\r\n" }},
		{name: "本人が自分の結び付けを取り消す", mutate: func(r *identitylink.RevokeRequest) { r.Actor = r.PrincipalID }},
		{name: "外部識別子が不完全", mutate: func(r *identitylink.RevokeRequest) { r.External.Issuer = "" }},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			request := valid
			tt.mutate(&request)
			if _, err := identitylink.Revoke(context.Background(), store, request); err == nil {
				t.Fatal("an undecidable revocation must be refused")
			}
		})
	}

	if _, err := identitylink.Revoke(nil, store, valid); err == nil {
		t.Fatal("a missing context must be refused")
	}
	if _, err := identitylink.Revoke(context.Background(), nil, valid); err == nil {
		t.Fatal("a missing store must be refused")
	}
}

func TestRevokeKeepsStoreFailuresAsExecutionErrors(t *testing.T) {
	store := revokeStoreFunc(func(context.Context, identitylink.ExternalIdentity, string, string, string) (bool, error) {
		return false, errors.New("identity directory unavailable")
	})
	outcome, err := identitylink.Revoke(context.Background(), store, identitylink.RevokeRequest{
		External:    presented,
		PrincipalID: "principal-employee-7",
		Actor:       "hr-sync-job",
		Basis:       "personnel-transfer-2026-12-003",
	})
	if err == nil {
		t.Fatalf("a store failure must be an execution error, got outcome=%q", outcome)
	}
	if outcome == identitylink.RevokeNotFound {
		t.Fatal("a store failure must not be reported as an absent target")
	}
}
