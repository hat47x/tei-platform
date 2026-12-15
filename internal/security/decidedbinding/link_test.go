package decidedbinding_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"tei/internal/security/decidedbinding"
)

type storeFunc func(context.Context, decidedbinding.ExternalIdentity) ([]decidedbinding.Link, error)

func (f storeFunc) FindByExternalIdentity(ctx context.Context, identity decidedbinding.ExternalIdentity) ([]decidedbinding.Link, error) {
	return f(ctx, identity)
}

func fixedClock(at time.Time) func() time.Time {
	return func() time.Time { return at }
}

// The presented identity is deliberately not used as a key for the expected
// values below. Each expectation is written out from the fixture by hand.
var presented = decidedbinding.ExternalIdentity{
	ProviderID: "corp-idp",
	Issuer:     "https://idp.example.test/tenant-a",
	Subject:    "01H8-EXTERNAL-SUBJECT",
}

func TestResolveSeparatesBusinessSubjectLinksFromPrincipalOnlyLinks(t *testing.T) {
	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)

	cases := []struct {
		name       string
		links      []decidedbinding.Link
		wantLinked bool
		wantScope  decidedbinding.Scope
		wantPrinc  string
		wantSubj   string
	}{
		{
			name: "B2Bの従業員は業務subjectへ届く",
			links: []decidedbinding.Link{{
				ExternalIdentity: presented,
				PrincipalID:      "principal-employee-7",
				Scope:            decidedbinding.ScopeBusinessSubject,
				SubjectID:        "subject-employee-7",
			}},
			wantLinked: true,
			wantScope:  decidedbinding.ScopeBusinessSubject,
			wantPrinc:  "principal-employee-7",
			wantSubj:   "subject-employee-7",
		},
		{
			name: "B2Cの消費者はprincipalだけで閉じる",
			links: []decidedbinding.Link{{
				ExternalIdentity: presented,
				PrincipalID:      "principal-consumer-3",
				Scope:            decidedbinding.ScopePrincipalOnly,
			}},
			wantLinked: true,
			wantScope:  decidedbinding.ScopePrincipalOnly,
			wantPrinc:  "principal-consumer-3",
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			store := storeFunc(func(_ context.Context, got decidedbinding.ExternalIdentity) ([]decidedbinding.Link, error) {
				if got != presented {
					t.Fatalf("store searched for %#v", got)
				}
				return tt.links, nil
			})

			resolution, err := decidedbinding.ResolveLink(context.Background(), store, presented, fixedClock(now))
			if err != nil {
				t.Fatalf("a stored link must resolve without an execution error: %v", err)
			}
			if resolution.Linked() != tt.wantLinked || resolution.Outcome != decidedbinding.OutcomeLinked {
				t.Fatalf("resolution=%#v want linked=%v", resolution, tt.wantLinked)
			}
			if resolution.Link.Scope != tt.wantScope {
				t.Fatalf("scope=%q want=%q", resolution.Link.Scope, tt.wantScope)
			}
			if resolution.Link.PrincipalID != tt.wantPrinc {
				t.Fatalf("principal=%q want=%q", resolution.Link.PrincipalID, tt.wantPrinc)
			}
			if resolution.Link.SubjectID != tt.wantSubj {
				t.Fatalf("subject=%q want=%q", resolution.Link.SubjectID, tt.wantSubj)
			}
		})
	}
}

// Absence, revocation and expiry are one indistinguishable business denial.
// Turning any of them into an execution error, or into a distinguishable
// reason, leaks whether an account exists to an unauthenticated caller.
func TestResolveReportsAbsentRevokedAndExpiredLinksAsTheSameDenial(t *testing.T) {
	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	valid := decidedbinding.Link{
		ExternalIdentity: presented,
		PrincipalID:      "principal-employee-7",
		Scope:            decidedbinding.ScopeBusinessSubject,
		SubjectID:        "subject-employee-7",
	}

	cases := []struct {
		name  string
		links []decidedbinding.Link
	}{
		{name: "結び付きが無い", links: nil},
		{name: "失効している", links: []decidedbinding.Link{rebase(valid, func(l *decidedbinding.Link) { l.Revoked = true })}},
		{name: "期限と同時刻", links: []decidedbinding.Link{rebase(valid, func(l *decidedbinding.Link) { l.NotAfter = now })}},
		{name: "期限を過ぎている", links: []decidedbinding.Link{rebase(valid, func(l *decidedbinding.Link) { l.NotAfter = now.Add(-time.Minute) })}},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			store := storeFunc(func(context.Context, decidedbinding.ExternalIdentity) ([]decidedbinding.Link, error) {
				return tt.links, nil
			})
			resolution, err := decidedbinding.ResolveLink(context.Background(), store, presented, fixedClock(now))
			if err != nil {
				t.Fatalf("a business denial must not become an execution error: %v", err)
			}
			if resolution.Outcome != decidedbinding.OutcomeDenied {
				t.Fatalf("outcome=%q want=%q", resolution.Outcome, decidedbinding.OutcomeDenied)
			}
			if resolution.Reason != decidedbinding.ReasonUnknownIdentity {
				t.Fatalf("reason=%q want=%q", resolution.Reason, decidedbinding.ReasonUnknownIdentity)
			}
			if resolution.Link != (decidedbinding.Link{}) {
				t.Fatalf("a denied resolution must not carry a link: %#v", resolution.Link)
			}
		})
	}
}

// The clock is not a formality: the same stored link resolves before its
// NotAfter and denies at and after it.
func TestResolveUsesTheSuppliedClockForTheLinkExpiry(t *testing.T) {
	notAfter := time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC)
	link := decidedbinding.Link{
		ExternalIdentity: presented,
		PrincipalID:      "principal-employee-7",
		Scope:            decidedbinding.ScopeBusinessSubject,
		SubjectID:        "subject-employee-7",
		NotAfter:         notAfter,
	}
	store := storeFunc(func(context.Context, decidedbinding.ExternalIdentity) ([]decidedbinding.Link, error) {
		return []decidedbinding.Link{link}, nil
	})

	before, err := decidedbinding.ResolveLink(context.Background(), store, presented, fixedClock(notAfter.Add(-time.Nanosecond)))
	if err != nil || !before.Linked() {
		t.Fatalf("before expiry: resolution=%#v err=%v", before, err)
	}

	at, err := decidedbinding.ResolveLink(context.Background(), store, presented, fixedClock(notAfter))
	if err != nil {
		t.Fatalf("at expiry the denial must be a business outcome, not an error: %v", err)
	}
	if at.Outcome != decidedbinding.OutcomeDenied {
		t.Fatalf("at expiry outcome=%q want=%q", at.Outcome, decidedbinding.OutcomeDenied)
	}
}

// A second current link for the same external identity is a store defect that
// must be fixed, not a case where either principal may be chosen.
func TestResolveRefusesToChooseBetweenTwoCurrentLinks(t *testing.T) {
	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	first := decidedbinding.Link{
		ExternalIdentity: presented,
		PrincipalID:      "principal-a",
		Scope:            decidedbinding.ScopePrincipalOnly,
	}
	second := decidedbinding.Link{
		ExternalIdentity: presented,
		PrincipalID:      "principal-b",
		Scope:            decidedbinding.ScopePrincipalOnly,
	}

	cases := []struct {
		name  string
		links []decidedbinding.Link
		// wantErr is true when the store defect must surface as an execution error.
		wantErr bool
	}{
		{name: "有効な結び付きが二つ", links: []decidedbinding.Link{first, second}, wantErr: true},
		{
			name:    "一つが失効していれば一意に決まる",
			links:   []decidedbinding.Link{first, rebase(second, func(l *decidedbinding.Link) { l.Revoked = true })},
			wantErr: false,
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			store := storeFunc(func(context.Context, decidedbinding.ExternalIdentity) ([]decidedbinding.Link, error) {
				return tt.links, nil
			})
			_, err := decidedbinding.ResolveLink(context.Background(), store, presented, fixedClock(now))
			if tt.wantErr {
				if !errors.Is(err, decidedbinding.ErrAmbiguousLink) {
					t.Fatalf("err=%v want ErrAmbiguousLink", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("one current link must resolve: %v", err)
			}
		})
	}
}

// The store is a boundary, not a trusted oracle. It must not be able to
// redirect the resolution to a different issuer or subject.
func TestResolveRejectsAStoreThatReturnsAnotherExternalIdentity(t *testing.T) {
	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	other := presented
	other.Issuer = "https://idp.example.test/tenant-b"

	store := storeFunc(func(context.Context, decidedbinding.ExternalIdentity) ([]decidedbinding.Link, error) {
		return []decidedbinding.Link{{
			ExternalIdentity: other,
			PrincipalID:      "principal-b",
			Scope:            decidedbinding.ScopePrincipalOnly,
		}}, nil
	})

	if _, err := decidedbinding.ResolveLink(context.Background(), store, presented, fixedClock(now)); err == nil {
		t.Fatal("a link for another issuer must not resolve the presented identity")
	}
}

// A link whose declared scope and contents disagree is a defect. In particular
// a principal-only link must not smuggle a business subject to the authorizer.
func TestResolveRejectsLinksWhoseScopeDoesNotMatchTheirContents(t *testing.T) {
	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)

	cases := []struct {
		name string
		link decidedbinding.Link
	}{
		{
			name: "principalのみなのにsubjectを持つ",
			link: decidedbinding.Link{
				ExternalIdentity: presented,
				PrincipalID:      "principal-consumer-3",
				Scope:            decidedbinding.ScopePrincipalOnly,
				SubjectID:        "subject-employee-7",
			},
		},
		{
			name: "業務subjectが空",
			link: decidedbinding.Link{
				ExternalIdentity: presented,
				PrincipalID:      "principal-employee-7",
				Scope:            decidedbinding.ScopeBusinessSubject,
			},
		},
		{
			name: "scopeが無い",
			link: decidedbinding.Link{
				ExternalIdentity: presented,
				PrincipalID:      "principal-employee-7",
			},
		},
		{
			name: "principalが無い",
			link: decidedbinding.Link{
				ExternalIdentity: presented,
				Scope:            decidedbinding.ScopePrincipalOnly,
			},
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			store := storeFunc(func(context.Context, decidedbinding.ExternalIdentity) ([]decidedbinding.Link, error) {
				return []decidedbinding.Link{tt.link}, nil
			})
			if _, err := decidedbinding.ResolveLink(context.Background(), store, presented, fixedClock(now)); err == nil {
				t.Fatal("an inconsistent link must not resolve")
			}
		})
	}
}

// Missing inputs fail closed. No default issuer, subject, principal or clock is
// substituted for an omitted one.
func TestResolveFailsClosedOnMissingInputs(t *testing.T) {
	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	store := storeFunc(func(context.Context, decidedbinding.ExternalIdentity) ([]decidedbinding.Link, error) {
		t.Fatal("the store must not be read when the request is incomplete")
		return nil, nil
	})

	incomplete := []struct {
		name     string
		present  decidedbinding.ExternalIdentity
		store    decidedbinding.LinkStore
		clock    func() time.Time
		wantRead bool
	}{
		{name: "providerが空", present: decidedbinding.ExternalIdentity{Issuer: presented.Issuer, Subject: presented.Subject}, store: store, clock: fixedClock(now)},
		{name: "issuerが空", present: decidedbinding.ExternalIdentity{ProviderID: presented.ProviderID, Subject: presented.Subject}, store: store, clock: fixedClock(now)},
		{name: "subjectが空", present: decidedbinding.ExternalIdentity{ProviderID: presented.ProviderID, Issuer: presented.Issuer}, store: store, clock: fixedClock(now)},
		{name: "subjectが空白だけ", present: decidedbinding.ExternalIdentity{ProviderID: presented.ProviderID, Issuer: presented.Issuer, Subject: "  "}, store: store, clock: fixedClock(now)},
		{name: "issuerに改行", present: decidedbinding.ExternalIdentity{ProviderID: presented.ProviderID, Issuer: "https://idp.example.test/\r\n", Subject: presented.Subject}, store: store, clock: fixedClock(now)},
		{name: "storeが無い", present: presented, store: nil, clock: fixedClock(now)},
		{name: "clockが無い", present: presented, store: store, clock: nil},
	}

	for _, tt := range incomplete {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := decidedbinding.ResolveLink(context.Background(), tt.store, tt.present, tt.clock); err == nil {
				t.Fatal("an incomplete resolution request must be refused")
			}
		})
	}

	// A nil context must be refused before the store is used.
	if _, err := decidedbinding.ResolveLink(nil, store, presented, fixedClock(now)); err == nil {
		t.Fatal("a missing context must be refused")
	}
}

// LinkStore failures are execution errors, never business denials. A database
// outage must not read as "this person has no account".
func TestResolveKeepsStoreFailuresAsExecutionErrors(t *testing.T) {
	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	store := storeFunc(func(context.Context, decidedbinding.ExternalIdentity) ([]decidedbinding.Link, error) {
		return nil, errors.New("identity link database unavailable")
	})
	resolution, err := decidedbinding.ResolveLink(context.Background(), store, presented, fixedClock(now))
	if err == nil {
		t.Fatalf("a store failure must be an execution error, got %#v", resolution)
	}
	if resolution.Outcome == decidedbinding.OutcomeDenied {
		t.Fatal("a store failure must not be reported as a business denial")
	}
}

// The issuer string is compared as an opaque, exactly verified value. Normalising
// trailing slashes or case would merge identities from different issuers.
func TestResolveDoesNotNormaliseTheIssuerOrSubject(t *testing.T) {
	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	variants := []decidedbinding.ExternalIdentity{
		{ProviderID: presented.ProviderID, Issuer: presented.Issuer + "/", Subject: presented.Subject},
		{ProviderID: presented.ProviderID, Issuer: presented.Issuer, Subject: "01h8-external-subject"},
		{ProviderID: presented.ProviderID, Issuer: "HTTPS://IDP.EXAMPLE.TEST/TENANT-A", Subject: presented.Subject},
	}

	for _, variant := range variants {
		store := storeFunc(func(_ context.Context, got decidedbinding.ExternalIdentity) ([]decidedbinding.Link, error) {
			if got != variant {
				t.Fatalf("store searched for %#v want %#v", got, variant)
			}
			// The stored link belongs to the original spelling only.
			return []decidedbinding.Link{{
				ExternalIdentity: presented,
				PrincipalID:      "principal-employee-7",
				Scope:            decidedbinding.ScopePrincipalOnly,
			}}, nil
		})
		if _, err := decidedbinding.ResolveLink(context.Background(), store, variant, fixedClock(now)); err == nil {
			t.Fatalf("variant %#v must not resolve the original identity", variant)
		}
	}
}

func rebase(link decidedbinding.Link, mutate func(*decidedbinding.Link)) decidedbinding.Link {
	out := link
	mutate(&out)
	return out
}
