package webcomposition

import (
	"context"
	"errors"
	"testing"
	"time"

	"tei/internal/security/decidedbinding"
	"tei/internal/security/legacyauth"
)

type identityLinkStoreFunc func(context.Context, decidedbinding.ExternalIdentity) ([]decidedbinding.Link, error)

func (f identityLinkStoreFunc) FindByExternalIdentity(ctx context.Context, identity decidedbinding.ExternalIdentity) ([]decidedbinding.Link, error) {
	return f(ctx, identity)
}

type legacyAccountFunc func(context.Context, string) (legacyauth.User, bool, error)

func (f legacyAccountFunc) FindBySubject(ctx context.Context, subject string) (legacyauth.User, bool, error) {
	return f(ctx, subject)
}

var corporation = ExternalSubject{
	ProviderID: "corporate-idp",
	Issuer:     "https://idp.example.invalid/tenant-a",
	Subject:    "oidc-employee-7",
}

// The B2B path reaches the existing business subject, and the B2C path reaches
// only the application principal. The same external identity and the same
// adapter decide differently because the stored link's scope differs.
func TestResolvedSubjectLinksSeparateB2BBusinessSubjectsFromB2CPrincipals(t *testing.T) {
	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	external := decidedbinding.ExternalIdentity{
		ProviderID: corporation.ProviderID,
		Issuer:     corporation.Issuer,
		Subject:    corporation.Subject,
	}

	cases := []struct {
		name      string
		links     []decidedbinding.Link
		wantFound bool
		wantLink  SubjectLink
	}{
		{
			name: "B2Bの従業員",
			links: []decidedbinding.Link{{
				ExternalIdentity: external,
				PrincipalID:      "principal-employee-7",
				Scope:            decidedbinding.ScopeBusinessSubject,
				SubjectID:        "subject-order-editor",
			}},
			wantFound: true,
			wantLink:  SubjectLink{PrincipalID: "principal-employee-7", SubjectID: "subject-order-editor"},
		},
		{
			name: "B2Cの消費者は業務subjectを得ない",
			links: []decidedbinding.Link{{
				ExternalIdentity: external,
				PrincipalID:      "principal-consumer-3",
				Scope:            decidedbinding.ScopePrincipalOnly,
			}},
			wantFound: false,
		},
		{
			name:      "結び付きが無い",
			links:     nil,
			wantFound: false,
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			store := identityLinkStoreFunc(func(_ context.Context, got decidedbinding.ExternalIdentity) ([]decidedbinding.Link, error) {
				if got != external {
					t.Fatalf("store searched for %#v", got)
				}
				return tt.links, nil
			})
			lookup, err := NewResolvedSubjectLinks(store, func() time.Time { return now })
			if err != nil {
				t.Fatal(err)
			}

			link, found, err := lookup(context.Background(), corporation)
			if err != nil {
				t.Fatalf("a decision must not surface as an execution error: %v", err)
			}
			if found != tt.wantFound {
				t.Fatalf("found=%v want=%v", found, tt.wantFound)
			}
			if tt.wantFound && link != tt.wantLink {
				t.Fatalf("link=%+v want=%+v", link, tt.wantLink)
			}
			if !tt.wantFound && link != (SubjectLink{}) {
				t.Fatalf("a rejected identity must not leak a link: %+v", link)
			}
		})
	}
}

// B2B composition: a linked subject whose legacy account has since been
// disabled, expired or locked resolves to nothing, so authorization never runs.
// The link row itself is unchanged, which is what distinguishes a lifecycle
// denial from an unlinked identity.
func TestComposeBusinessSubjectLinksRequiresACurrentAccount(t *testing.T) {
	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	external := decidedbinding.ExternalIdentity{
		ProviderID: corporation.ProviderID,
		Issuer:     corporation.Issuer,
		Subject:    corporation.Subject,
	}
	link := decidedbinding.Link{
		ExternalIdentity: external,
		PrincipalID:      "principal-employee-7",
		Scope:            decidedbinding.ScopeBusinessSubject,
		SubjectID:        "subject-order-editor",
	}
	base := legacyauth.User{
		SubjectID:  "subject-order-editor",
		ValidFrom:  now.Add(-time.Hour),
		ValidUntil: now.Add(time.Hour),
	}

	cases := []struct {
		name      string
		user      legacyauth.User
		found     bool
		storeErr  error
		wantFound bool
	}{
		{name: "有効な勘定", user: base, found: true, wantFound: true},
		{name: "無効化されている", user: mutateUser(base, func(u *legacyauth.User) { u.Disabled = true }), found: true},
		{name: "期限前", user: mutateUser(base, func(u *legacyauth.User) { u.ValidFrom = now.Add(time.Minute) }), found: true},
		{name: "期限ちょうど", user: mutateUser(base, func(u *legacyauth.User) { u.ValidUntil = now }), found: true},
		{name: "ロック中", user: mutateUser(base, func(u *legacyauth.User) { u.LockedUntil = now.Add(time.Minute) }), found: true},
		{name: "勘定が見つからない", found: false},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			lookup, err := ComposeBusinessSubjectLinks(
				identityLinkStoreFunc(func(context.Context, decidedbinding.ExternalIdentity) ([]decidedbinding.Link, error) {
					return []decidedbinding.Link{link}, nil
				}),
				legacyAccountFunc(func(_ context.Context, subject string) (legacyauth.User, bool, error) {
					if subject != "subject-order-editor" {
						t.Fatalf("account lookup key=%q", subject)
					}
					return tt.user, tt.found, tt.storeErr
				}),
				func() time.Time { return now },
			)
			if err != nil {
				t.Fatal(err)
			}
			got, found, err := lookup(context.Background(), corporation)
			if err != nil {
				t.Fatalf("a lifecycle denial must not surface as an execution error: %v", err)
			}
			if found != tt.wantFound {
				t.Fatalf("found=%v want=%v", found, tt.wantFound)
			}
			if tt.wantFound && got.SubjectID != "subject-order-editor" {
				t.Fatalf("subject=%q", got.SubjectID)
			}
		})
	}
}

// A store failure is an execution error at every layer. It must never read as
// "this person has no account", because that would let an identity backend
// outage silently deny named employees while looking like a business decision.
func TestResolvedSubjectLinksKeepStoreFailuresAsExecutionErrors(t *testing.T) {
	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)

	linkLookup, err := NewResolvedSubjectLinks(
		identityLinkStoreFunc(func(context.Context, decidedbinding.ExternalIdentity) ([]decidedbinding.Link, error) {
			return nil, errors.New("identity directory unavailable")
		}),
		func() time.Time { return now },
	)
	if err != nil {
		t.Fatal(err)
	}
	if _, found, err := linkLookup(context.Background(), corporation); err == nil {
		t.Fatalf("link store failure reported as found=%v without an error", found)
	}

	composed, err := ComposeBusinessSubjectLinks(
		identityLinkStoreFunc(func(context.Context, decidedbinding.ExternalIdentity) ([]decidedbinding.Link, error) {
			return nil, errors.New("identity directory unavailable")
		}),
		legacyAccountFunc(func(context.Context, string) (legacyauth.User, bool, error) {
			t.Fatal("the account store must not be read when the link store failed")
			return legacyauth.User{}, false, nil
		}),
		func() time.Time { return now },
	)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := composed(context.Background(), corporation); err == nil {
		t.Fatal("a store failure must remain an execution error through composition")
	}

	accountLookup, err := ComposeBusinessSubjectLinks(
		identityLinkStoreFunc(func(context.Context, decidedbinding.ExternalIdentity) ([]decidedbinding.Link, error) {
			return []decidedbinding.Link{{
				ExternalIdentity: decidedbinding.ExternalIdentity{
					ProviderID: corporation.ProviderID,
					Issuer:     corporation.Issuer,
					Subject:    corporation.Subject,
				},
				PrincipalID: "principal-employee-7",
				Scope:       decidedbinding.ScopeBusinessSubject,
				SubjectID:   "subject-order-editor",
			}}, nil
		}),
		legacyAccountFunc(func(context.Context, string) (legacyauth.User, bool, error) {
			return legacyauth.User{}, false, errors.New("account store unavailable")
		}),
		func() time.Time { return now },
	)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := accountLookup(context.Background(), corporation); err == nil {
		t.Fatal("an account store failure must remain an execution error")
	}
}

// The adapter is a boundary, not a policy engine: it passes the stored
// principal through unchanged so the existing authorizer can reject a link that
// names a different application principal.
func TestResolvedSubjectLinksKeepTheStoredPrincipalForTheExistingBound(t *testing.T) {
	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	store := identityLinkStoreFunc(func(context.Context, decidedbinding.ExternalIdentity) ([]decidedbinding.Link, error) {
		return []decidedbinding.Link{{
			ExternalIdentity: decidedbinding.ExternalIdentity{
				ProviderID: corporation.ProviderID,
				Issuer:     corporation.Issuer,
				Subject:    corporation.Subject,
			},
			PrincipalID: "principal-employee-7",
			Scope:       decidedbinding.ScopeBusinessSubject,
			SubjectID:   "subject-order-editor",
		}}, nil
	})
	lookup, err := NewResolvedSubjectLinks(store, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	link, found, err := lookup(context.Background(), corporation)
	if err != nil || !found {
		t.Fatalf("found=%v err=%v", found, err)
	}
	if link.PrincipalID != "principal-employee-7" {
		t.Fatalf("principal=%q: the adapter must not rewrite it", link.PrincipalID)
	}
}

// Missing dependencies fail at composition time, not on the first request.
func TestResolvedSubjectLinksRequireTrustedDependencies(t *testing.T) {
	store := identityLinkStoreFunc(func(context.Context, decidedbinding.ExternalIdentity) ([]decidedbinding.Link, error) {
		return nil, nil
	})
	clock := func() time.Time { return time.Now() }
	accounts := legacyAccountFunc(func(context.Context, string) (legacyauth.User, bool, error) {
		return legacyauth.User{}, false, nil
	})

	if _, err := NewResolvedSubjectLinks(nil, clock); err == nil {
		t.Fatal("a missing link store was accepted")
	}
	if _, err := NewResolvedSubjectLinks(store, nil); err == nil {
		t.Fatal("a missing clock was accepted")
	}
	if _, err := ComposeBusinessSubjectLinks(nil, accounts, clock); err == nil {
		t.Fatal("a missing link store was accepted by the B2B composition")
	}
	if _, err := ComposeBusinessSubjectLinks(store, nil, clock); err == nil {
		t.Fatal("a missing account store was accepted by the B2B composition")
	}
	if _, err := ComposeBusinessSubjectLinks(store, accounts, nil); err == nil {
		t.Fatal("a missing clock was accepted by the B2B composition")
	}
}

func mutateUser(user legacyauth.User, mutate func(*legacyauth.User)) legacyauth.User {
	out := user
	mutate(&out)
	return out
}
