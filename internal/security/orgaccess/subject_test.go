package orgaccess

import (
	"context"
	"errors"
	"testing"
	"time"

	"tei/internal/security/decidedbinding"
)

type identityStoreFunc func(context.Context, decidedbinding.ExternalIdentity) ([]decidedbinding.Link, error)

func (f identityStoreFunc) FindByExternalIdentity(ctx context.Context, identity decidedbinding.ExternalIdentity) ([]decidedbinding.Link, error) {
	return f(ctx, identity)
}

type personStoreFunc func(context.Context, decidedbinding.Subject) ([]decidedbinding.PersonLink, error)

func (f personStoreFunc) FindBySubject(ctx context.Context, subject decidedbinding.Subject) ([]decidedbinding.PersonLink, error) {
	return f(ctx, subject)
}

type directoryFunc func(context.Context) (map[string]bool, error)

func (f directoryFunc) PersonIDs(ctx context.Context) (map[string]bool, error) { return f(ctx) }

func identityForTest() decidedbinding.ExternalIdentity {
	return decidedbinding.ExternalIdentity{
		ProviderID: "corporate-oidc",
		Issuer:     "https://idp.example.test",
		Subject:    "sub-01",
	}
}

func businessLink() decidedbinding.Link {
	return decidedbinding.Link{
		ExternalIdentity: identityForTest(),
		PrincipalID:      "principal-01",
		Scope:            decidedbinding.ScopeBusinessSubject,
		SubjectID:        "subject-01",
	}
}

func personLinkForTest(person string) decidedbinding.PersonLink {
	return decidedbinding.PersonLink{
		Subject:  decidedbinding.Subject{Kind: decidedbinding.SubjectAuthorization, ID: "subject-01"},
		PersonID: person,
	}
}

func fixedNow() time.Time { return testTime }

func TestResolvePersonResolved(t *testing.T) {
	// SB-01: verified external identity -> business subject -> Person -> org.
	resolution, err := ResolvePerson(
		context.Background(),
		identityStoreFunc(func(context.Context, decidedbinding.ExternalIdentity) ([]decidedbinding.Link, error) {
			return []decidedbinding.Link{businessLink()}, nil
		}),
		personStoreFunc(func(context.Context, decidedbinding.Subject) ([]decidedbinding.PersonLink, error) {
			return []decidedbinding.PersonLink{personLinkForTest("p1")}, nil
		}),
		directoryFunc(func(context.Context) (map[string]bool, error) {
			return map[string]bool{"p1": true}, nil
		}),
		identityForTest(),
		fixedNow,
	)
	if err != nil {
		t.Fatalf("SB-01: %v", err)
	}
	if resolution.Outcome != PersonResolved || resolution.PersonID != "p1" ||
		resolution.PrincipalID != "principal-01" || resolution.SubjectID != "subject-01" {
		t.Fatalf("SB-01: got %+v", resolution)
	}
}

func TestResolvePersonDenials(t *testing.T) {
	okIdentity := identityStoreFunc(func(context.Context, decidedbinding.ExternalIdentity) ([]decidedbinding.Link, error) {
		return []decidedbinding.Link{businessLink()}, nil
	})
	okPerson := personStoreFunc(func(context.Context, decidedbinding.Subject) ([]decidedbinding.PersonLink, error) {
		return []decidedbinding.PersonLink{personLinkForTest("p1")}, nil
	})
	okDirectory := directoryFunc(func(context.Context) (map[string]bool, error) {
		return map[string]bool{"p1": true}, nil
	})

	// SB-02: principal-only link cannot reach a business subject.
	principalOnly := businessLink()
	principalOnly.Scope = decidedbinding.ScopePrincipalOnly
	principalOnly.SubjectID = ""
	resolution, err := ResolvePerson(
		context.Background(),
		identityStoreFunc(func(context.Context, decidedbinding.ExternalIdentity) ([]decidedbinding.Link, error) {
			return []decidedbinding.Link{principalOnly}, nil
		}),
		okPerson, okDirectory, identityForTest(), fixedNow)
	if err != nil {
		t.Fatalf("SB-02: %v", err)
	}
	if resolution.Outcome != PersonDenied || resolution.Reason != ReasonNoBusinessSubject {
		t.Fatalf("SB-02: got %+v", resolution)
	}

	// SB-03: no current link -> one indistinguishable denial.
	resolution, err = ResolvePerson(context.Background(),
		identityStoreFunc(func(context.Context, decidedbinding.ExternalIdentity) ([]decidedbinding.Link, error) {
			return nil, nil
		}), okPerson, okDirectory, identityForTest(), fixedNow)
	if err != nil {
		t.Fatalf("SB-03: %v", err)
	}
	if resolution.Outcome != PersonDenied || resolution.Reason != decidedbinding.ReasonUnknownIdentity {
		t.Fatalf("SB-03: got %+v", resolution)
	}

	// SB-04: link exists but no person link.
	resolution, err = ResolvePerson(context.Background(), okIdentity,
		personStoreFunc(func(context.Context, decidedbinding.Subject) ([]decidedbinding.PersonLink, error) {
			return nil, nil
		}), okDirectory, identityForTest(), fixedNow)
	if err != nil {
		t.Fatalf("SB-04: %v", err)
	}
	if resolution.Outcome != PersonDenied || resolution.Reason != decidedbinding.ReasonUnknownSubject {
		t.Fatalf("SB-04: got %+v", resolution)
	}

	// SB-05: person link resolves but the Person is not in the organization.
	resolution, err = ResolvePerson(context.Background(), okIdentity, okPerson,
		directoryFunc(func(context.Context) (map[string]bool, error) {
			return map[string]bool{"p-other": true}, nil
		}), identityForTest(), fixedNow)
	if err != nil {
		t.Fatalf("SB-05: %v", err)
	}
	if resolution.Outcome != PersonDenied || resolution.Reason != "person_not_in_organization" {
		t.Fatalf("SB-05: got %+v", resolution)
	}

	// SB-06: link NotAfter exactly at the decision time is expired (half-open).
	expired := businessLink()
	expired.NotAfter = testTime
	resolution, err = ResolvePerson(context.Background(),
		identityStoreFunc(func(context.Context, decidedbinding.ExternalIdentity) ([]decidedbinding.Link, error) {
			return []decidedbinding.Link{expired}, nil
		}), okPerson, okDirectory, identityForTest(), fixedNow)
	if err != nil {
		t.Fatalf("SB-06: %v", err)
	}
	if resolution.Outcome != PersonDenied || resolution.Reason != decidedbinding.ReasonUnknownIdentity {
		t.Fatalf("SB-06: got %+v", resolution)
	}
}

func TestResolvePersonExecutionErrors(t *testing.T) {
	okIdentity := identityStoreFunc(func(context.Context, decidedbinding.ExternalIdentity) ([]decidedbinding.Link, error) {
		return []decidedbinding.Link{businessLink()}, nil
	})
	okPerson := personStoreFunc(func(context.Context, decidedbinding.Subject) ([]decidedbinding.PersonLink, error) {
		return []decidedbinding.PersonLink{personLinkForTest("p1")}, nil
	})
	okDirectory := directoryFunc(func(context.Context) (map[string]bool, error) {
		return map[string]bool{"p1": true}, nil
	})

	// SB-07: identity store failure.
	if _, err := ResolvePerson(context.Background(),
		identityStoreFunc(func(context.Context, decidedbinding.ExternalIdentity) ([]decidedbinding.Link, error) {
			return nil, errors.New("store down")
		}), okPerson, okDirectory, identityForTest(), fixedNow); err == nil {
		t.Fatal("SB-07: expected a store error")
	}

	// SB-08: person store failure.
	if _, err := ResolvePerson(context.Background(), okIdentity,
		personStoreFunc(func(context.Context, decidedbinding.Subject) ([]decidedbinding.PersonLink, error) {
			return nil, errors.New("person store down")
		}), okDirectory, identityForTest(), fixedNow); err == nil {
		t.Fatal("SB-08: expected a person store error")
	}

	// SB-09: directory failure.
	if _, err := ResolvePerson(context.Background(), okIdentity, okPerson,
		directoryFunc(func(context.Context) (map[string]bool, error) {
			return nil, errors.New("directory down")
		}), identityForTest(), fixedNow); err == nil {
		t.Fatal("SB-09: expected a directory error")
	}

	// SB-10: ambiguous current identity links are an execution error.
	if _, err := ResolvePerson(context.Background(),
		identityStoreFunc(func(context.Context, decidedbinding.ExternalIdentity) ([]decidedbinding.Link, error) {
			second := businessLink()
			second.PrincipalID = "principal-02"
			return []decidedbinding.Link{businessLink(), second}, nil
		}), okPerson, okDirectory, identityForTest(), fixedNow); !errors.Is(err, decidedbinding.ErrAmbiguousLink) {
		t.Fatalf("SB-10: got %v", err)
	}

	// SB-11: ambiguous person links are an execution error.
	if _, err := ResolvePerson(context.Background(), okIdentity,
		personStoreFunc(func(context.Context, decidedbinding.Subject) ([]decidedbinding.PersonLink, error) {
			return []decidedbinding.PersonLink{personLinkForTest("p1"), personLinkForTest("p2")}, nil
		}), okDirectory, identityForTest(), fixedNow); !errors.Is(err, decidedbinding.ErrAmbiguousPerson) {
		t.Fatalf("SB-11: got %v", err)
	}

	// SB-12: missing configuration is refused before any store is read.
	if _, err := ResolvePerson(context.Background(), nil, okPerson, okDirectory, identityForTest(), fixedNow); err == nil {
		t.Fatal("SB-12: expected a configuration error for a nil identity store")
	}
	if _, err := ResolvePerson(context.Background(), okIdentity, okPerson, okDirectory, identityForTest(), nil); err == nil {
		t.Fatal("SB-12: expected a configuration error for a nil clock")
	}
	if _, err := ResolvePerson(context.Background(), okIdentity, okPerson, okDirectory, decidedbinding.ExternalIdentity{}, fixedNow); err == nil {
		t.Fatal("SB-12: expected a configuration error for an empty identity")
	}

	// SB-13: business-subject link without a subject is a broken record.
	broken := businessLink()
	broken.SubjectID = ""
	if _, err := ResolvePerson(context.Background(),
		identityStoreFunc(func(context.Context, decidedbinding.ExternalIdentity) ([]decidedbinding.Link, error) {
			return []decidedbinding.Link{broken}, nil
		}), okPerson, okDirectory, identityForTest(), fixedNow); err == nil {
		t.Fatal("SB-13: expected an error for a business-subject link with no subject")
	}
}
