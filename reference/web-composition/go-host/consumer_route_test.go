package webcomposition

import (
	"context"
	"errors"
	"testing"
	"time"

	"tei/internal/security/decidedbinding"
)

var consumerExternal = ExternalSubject{
	ProviderID: "consumer-idp",
	Issuer:     "https://login.example.test/consumers",
	Subject:    "oidc-consumer-3",
}

func consumerExternalIdentity() decidedbinding.ExternalIdentity {
	return decidedbinding.ExternalIdentity{
		ProviderID: consumerExternal.ProviderID,
		Issuer:     consumerExternal.Issuer,
		Subject:    consumerExternal.Subject,
	}
}

// The B2C path runs for a principal-only consumer and hands the Owner a
// principal with no business subject.
func TestConsumerRouteReadsAPrincipalOnlyConsumer(t *testing.T) {
	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	store := identityLinkStoreFunc(func(context.Context, decidedbinding.ExternalIdentity) ([]decidedbinding.Link, error) {
		return []decidedbinding.Link{{
			ExternalIdentity: consumerExternalIdentity(),
			PrincipalID:      "principal-consumer-3",
			Scope:            decidedbinding.ScopePrincipalOnly,
		}}, nil
	})
	route := ConsumerRoute{Store: store, Now: func() time.Time { return now }}

	var got ConsumerPrincipal
	result, err := route.Read(context.Background(), ConsumerReadRequest{
		External:            consumerExternal,
		VerifiedPrincipalID: "principal-consumer-3",
		OwnerScope: func(_ context.Context, principal ConsumerPrincipal) (ConsumerScope, error) {
			got = principal
			return ConsumerScope{Rows: "own-orders", Columns: "public-only"}, nil
		},
	})
	if err != nil {
		t.Fatalf("a linked consumer must read: %v", err)
	}
	if !result.Linked {
		t.Fatal("a current principal-only link must be linked")
	}
	if got.PrincipalID != "principal-consumer-3" || got.Issuer != consumerExternal.Issuer || got.Subject != consumerExternal.Subject {
		t.Fatalf("owner received %+v", got)
	}
	if result.Scope.Rows != "own-orders" || result.Scope.Columns != "public-only" {
		t.Fatalf("the owner's scope was changed: %+v", result.Scope)
	}
}

// A business-subject link on a consumer route is refused. This is the whole
// point of separating the two paths: a consumer must not receive business
// authority, and the boundary must not silently drop it either.
func TestConsumerRouteRefusesABusinessSubjectLink(t *testing.T) {
	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	store := identityLinkStoreFunc(func(context.Context, decidedbinding.ExternalIdentity) ([]decidedbinding.Link, error) {
		return []decidedbinding.Link{{
			ExternalIdentity: consumerExternalIdentity(),
			PrincipalID:      "principal-employee-7",
			Scope:            decidedbinding.ScopeBusinessSubject,
			SubjectID:        "subject-employee-7",
		}}, nil
	})
	route := ConsumerRoute{Store: store, Now: func() time.Time { return now }}

	ownerCalls := 0
	_, err := route.Read(context.Background(), ConsumerReadRequest{
		External:            consumerExternal,
		VerifiedPrincipalID: "principal-employee-7",
		OwnerScope: func(context.Context, ConsumerPrincipal) (ConsumerScope, error) {
			ownerCalls++
			return ConsumerScope{}, nil
		},
	})
	if err == nil {
		t.Fatal("a business-subject link must not be served by the consumer route")
	}
	if ownerCalls != 0 {
		t.Fatalf("the owner scope was consulted for a refused link: %d", ownerCalls)
	}
}

// The consumer reads their own data. A link that names another principal is a
// defect, not a denial the caller may retry against another identity.
func TestConsumerRouteRefusesAnotherPrincipal(t *testing.T) {
	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	store := identityLinkStoreFunc(func(context.Context, decidedbinding.ExternalIdentity) ([]decidedbinding.Link, error) {
		return []decidedbinding.Link{{
			ExternalIdentity: consumerExternalIdentity(),
			PrincipalID:      "principal-consumer-4",
			Scope:            decidedbinding.ScopePrincipalOnly,
		}}, nil
	})
	route := ConsumerRoute{Store: store, Now: func() time.Time { return now }}

	_, err := route.Read(context.Background(), ConsumerReadRequest{
		External:            consumerExternal,
		VerifiedPrincipalID: "principal-consumer-3",
		OwnerScope: func(context.Context, ConsumerPrincipal) (ConsumerScope, error) {
			t.Fatal("the owner scope must not be consulted for a mismatched principal")
			return ConsumerScope{}, nil
		},
	})
	if err == nil {
		t.Fatal("a link for another principal must not be served")
	}
}

// Absent, revoked and expired links are one indistinguishable denial, and the
// Owner is not consulted. A consumer with no link is not an error.
func TestConsumerRouteTreatsAbsentRevokedAndExpiredAsOneDenial(t *testing.T) {
	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	valid := decidedbinding.Link{
		ExternalIdentity: consumerExternalIdentity(),
		PrincipalID:      "principal-consumer-3",
		Scope:            decidedbinding.ScopePrincipalOnly,
	}

	cases := []struct {
		name  string
		links []decidedbinding.Link
	}{
		{name: "結び付きが無い", links: nil},
		{name: "失効している", links: []decidedbinding.Link{rebaseConsumer(valid, func(l *decidedbinding.Link) { l.Revoked = true })}},
		{name: "期限ちょうど", links: []decidedbinding.Link{rebaseConsumer(valid, func(l *decidedbinding.Link) { l.NotAfter = now })}},
		{name: "期限を過ぎている", links: []decidedbinding.Link{rebaseConsumer(valid, func(l *decidedbinding.Link) { l.NotAfter = now.Add(-time.Minute) })}},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			store := identityLinkStoreFunc(func(context.Context, decidedbinding.ExternalIdentity) ([]decidedbinding.Link, error) {
				return tt.links, nil
			})
			route := ConsumerRoute{Store: store, Now: func() time.Time { return now }}
			result, err := route.Read(context.Background(), ConsumerReadRequest{
				External:            consumerExternal,
				VerifiedPrincipalID: "principal-consumer-3",
				OwnerScope: func(context.Context, ConsumerPrincipal) (ConsumerScope, error) {
					t.Fatal("the owner scope must not be consulted for a denial")
					return ConsumerScope{}, nil
				},
			})
			if err != nil {
				t.Fatalf("a denial must not be an execution error: %v", err)
			}
			if result.Linked {
				t.Fatalf("a denied consumer read reported linked: %+v", result)
			}
			if result.Principal != (ConsumerPrincipal{}) || result.Scope != (ConsumerScope{}) {
				t.Fatalf("a denial leaked a principal or scope: %+v", result)
			}
		})
	}
}

// Store and Owner failures are execution errors. A directory outage must not
// read as "this consumer has no account".
func TestConsumerRouteKeepsFailuresAsExecutionErrors(t *testing.T) {
	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)

	storeFailure := ConsumerRoute{
		Store: identityLinkStoreFunc(func(context.Context, decidedbinding.ExternalIdentity) ([]decidedbinding.Link, error) {
			return nil, errors.New("identity directory unavailable")
		}),
		Now: func() time.Time { return now },
	}
	if _, err := storeFailure.Read(context.Background(), ConsumerReadRequest{
		External:            consumerExternal,
		VerifiedPrincipalID: "principal-consumer-3",
		OwnerScope:          func(context.Context, ConsumerPrincipal) (ConsumerScope, error) { return ConsumerScope{}, nil },
	}); err == nil {
		t.Fatal("a store failure must be an execution error")
	}

	ownerFailure := ConsumerRoute{
		Store: identityLinkStoreFunc(func(context.Context, decidedbinding.ExternalIdentity) ([]decidedbinding.Link, error) {
			return []decidedbinding.Link{{
				ExternalIdentity: consumerExternalIdentity(),
				PrincipalID:      "principal-consumer-3",
				Scope:            decidedbinding.ScopePrincipalOnly,
			}}, nil
		}),
		Now: func() time.Time { return now },
	}
	if _, err := ownerFailure.Read(context.Background(), ConsumerReadRequest{
		External:            consumerExternal,
		VerifiedPrincipalID: "principal-consumer-3",
		OwnerScope: func(context.Context, ConsumerPrincipal) (ConsumerScope, error) {
			return ConsumerScope{}, errors.New("owner scope store unavailable")
		},
	}); err == nil {
		t.Fatal("an owner scope failure must be an execution error")
	}
}

// Missing dependencies and missing inputs fail closed. No default scope, clock
// or principal is substituted.
func TestConsumerRouteFailsClosed(t *testing.T) {
	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	store := identityLinkStoreFunc(func(context.Context, decidedbinding.ExternalIdentity) ([]decidedbinding.Link, error) {
		t.Fatal("the store must not be read when the request is incomplete")
		return nil, nil
	})
	scope := func(context.Context, ConsumerPrincipal) (ConsumerScope, error) { return ConsumerScope{}, nil }
	valid := ConsumerReadRequest{
		External:            consumerExternal,
		VerifiedPrincipalID: "principal-consumer-3",
		OwnerScope:          scope,
	}

	if _, err := (ConsumerRoute{Store: store, Now: func() time.Time { return now }}).Read(nil, valid); err == nil {
		t.Fatal("a missing context was accepted")
	}
	if _, err := (ConsumerRoute{Now: func() time.Time { return now }}).Read(context.Background(), valid); err == nil {
		t.Fatal("a missing store was accepted")
	}
	if _, err := (ConsumerRoute{Store: store}).Read(context.Background(), valid); err == nil {
		t.Fatal("a missing clock was accepted")
	}

	noScope := valid
	noScope.OwnerScope = nil
	if _, err := (ConsumerRoute{Store: store, Now: func() time.Time { return now }}).Read(context.Background(), noScope); err == nil {
		t.Fatal("a missing owner scope was accepted")
	}
	noPrincipal := valid
	noPrincipal.VerifiedPrincipalID = ""
	if _, err := (ConsumerRoute{Store: store, Now: func() time.Time { return now }}).Read(context.Background(), noPrincipal); err == nil {
		t.Fatal("a missing verified principal was accepted")
	}
}

// The B2B and B2C paths read the same stored link and reach opposite, correct
// conclusions: the employee gets a business subject, the consumer gets none.
func TestConsumerRouteAndBusinessPathSeparateTheSameStoredIdentity(t *testing.T) {
	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)
	employeeIdentity := decidedbinding.ExternalIdentity{
		ProviderID: "corporate-idp",
		Issuer:     "https://idp.example.test/tenant-a",
		Subject:    "01H8-EXTERNAL-SUBJECT",
	}
	employee := ExternalSubject{
		ProviderID: employeeIdentity.ProviderID,
		Issuer:     employeeIdentity.Issuer,
		Subject:    employeeIdentity.Subject,
	}
	// A real store searches by the presented identity. Returning every link
	// regardless of the query is a store defect that Resolve rejects, so this
	// fixture filters to keep the test about the two paths.
	stored := []decidedbinding.Link{
		{
			ExternalIdentity: consumerExternalIdentity(),
			PrincipalID:      "principal-consumer-3",
			Scope:            decidedbinding.ScopePrincipalOnly,
		},
		{
			ExternalIdentity: employeeIdentity,
			PrincipalID:      "principal-employee-7",
			Scope:            decidedbinding.ScopeBusinessSubject,
			SubjectID:        "subject-employee-7",
		},
	}
	store := identityLinkStoreFunc(func(_ context.Context, queried decidedbinding.ExternalIdentity) ([]decidedbinding.Link, error) {
		var out []decidedbinding.Link
		for _, link := range stored {
			if link.ExternalIdentity == queried {
				out = append(out, link)
			}
		}
		return out, nil
	})
	clock := func() time.Time { return now }

	// B2B: the business lookup resolves the employee to a business subject.
	business, err := NewResolvedSubjectLinks(store, clock)
	if err != nil {
		t.Fatal(err)
	}
	employeeLink, found, err := business(context.Background(), employee)
	if err != nil || !found {
		t.Fatalf("employee: found=%v err=%v", found, err)
	}
	if employeeLink.SubjectID != "subject-employee-7" {
		t.Fatalf("employee subject=%q", employeeLink.SubjectID)
	}

	// The same lookup returns nothing for the consumer: no business subject.
	if _, found, err := business(context.Background(), consumerExternal); err != nil || found {
		t.Fatalf("consumer must not get a business subject: found=%v err=%v", found, err)
	}

	// B2C: the consumer route serves the consumer, and refuses the employee.
	route := ConsumerRoute{Store: store, Now: clock}
	consumerResult, err := route.Read(context.Background(), ConsumerReadRequest{
		External:            consumerExternal,
		VerifiedPrincipalID: "principal-consumer-3",
		OwnerScope: func(context.Context, ConsumerPrincipal) (ConsumerScope, error) {
			return ConsumerScope{Rows: "own"}, nil
		},
	})
	if err != nil || !consumerResult.Linked {
		t.Fatalf("consumer: %+v err=%v", consumerResult, err)
	}
	if _, err := route.Read(context.Background(), ConsumerReadRequest{
		External:            employee,
		VerifiedPrincipalID: "principal-employee-7",
		OwnerScope:          func(context.Context, ConsumerPrincipal) (ConsumerScope, error) { return ConsumerScope{}, nil },
	}); err == nil {
		t.Fatal("the employee must not be served by the consumer route")
	}
}

func rebaseConsumer(link decidedbinding.Link, mutate func(*decidedbinding.Link)) decidedbinding.Link {
	out := link
	mutate(&out)
	return out
}
