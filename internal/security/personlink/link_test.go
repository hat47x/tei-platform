package personlink_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"tei/internal/security/identitylink"
	"tei/internal/security/personlink"
)

type storeFunc func(context.Context, personlink.Subject) ([]personlink.PersonLink, error)

func (f storeFunc) FindBySubject(ctx context.Context, subject personlink.Subject) ([]personlink.PersonLink, error) {
	return f(ctx, subject)
}

type provisionStoreFunc func(context.Context, personlink.PersonLink, string, string) (bool, error)

func (f provisionStoreFunc) AppendPersonLink(ctx context.Context, link personlink.PersonLink, actor, basis string) (bool, error) {
	return f(ctx, link, actor, basis)
}

type revokeStoreFunc func(context.Context, personlink.Subject, string, string, string) (bool, error)

func (f revokeStoreFunc) RevokePersonLink(ctx context.Context, subject personlink.Subject, personID, actor, basis string) (bool, error) {
	return f(ctx, subject, personID, actor, basis)
}

func clock(at time.Time) func() time.Time { return func() time.Time { return at } }

// The authorization subject is the key. It is not the external IdP subject, and
// this package never treats the two as interchangeable.
var subject = personlink.Subject{
	Kind: personlink.SubjectAuthorization,
	ID:   "subject-order-editor",
}

var now = time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)

// A stored link resolves to exactly one organization person, and nothing else.
// Membership, position and permission are deliberately absent.
func TestResolveReturnsTheOrganizationPersonOnly(t *testing.T) {
	link := personlink.PersonLink{Subject: subject, PersonID: "person-0042"}
	store := storeFunc(func(_ context.Context, got personlink.Subject) ([]personlink.PersonLink, error) {
		if got != subject {
			t.Fatalf("store searched for %#v", got)
		}
		return []personlink.PersonLink{link}, nil
	})

	resolution, err := personlink.Resolve(context.Background(), store, subject, clock(now))
	if err != nil {
		t.Fatalf("a stored link must resolve: %v", err)
	}
	if !resolution.Linked() || resolution.Outcome != personlink.OutcomeLinked {
		t.Fatalf("resolution=%#v", resolution)
	}
	if resolution.Link.PersonID != "person-0042" {
		t.Fatalf("person=%q", resolution.Link.PersonID)
	}
	// The result carries no membership, role or permission field to misread.
	if resolution.Link.Subject != subject {
		t.Fatalf("subject=%#v", resolution.Link.Subject)
	}
}

// Absent, revoked and expired links are one indistinguishable denial. Turning
// any of them into an error, or into a distinguishable reason, would let a
// caller probe whether a subject exists in the organization.
func TestResolveReportsAbsentRevokedAndExpiredAsOneDenial(t *testing.T) {
	valid := personlink.PersonLink{Subject: subject, PersonID: "person-0042"}
	cases := []struct {
		name  string
		links []personlink.PersonLink
	}{
		{name: "結び付きが無い", links: nil},
		{name: "失効している", links: []personlink.PersonLink{rebase(valid, func(l *personlink.PersonLink) { l.Revoked = true })}},
		{name: "期限ちょうど", links: []personlink.PersonLink{rebase(valid, func(l *personlink.PersonLink) { l.NotAfter = now })}},
		{name: "期限を過ぎている", links: []personlink.PersonLink{rebase(valid, func(l *personlink.PersonLink) { l.NotAfter = now.Add(-time.Minute) })}},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			store := storeFunc(func(context.Context, personlink.Subject) ([]personlink.PersonLink, error) {
				return tt.links, nil
			})
			resolution, err := personlink.Resolve(context.Background(), store, subject, clock(now))
			if err != nil {
				t.Fatalf("a denial must not be an execution error: %v", err)
			}
			if resolution.Outcome != personlink.OutcomeDenied || resolution.Reason != personlink.ReasonUnknownSubject {
				t.Fatalf("resolution=%#v", resolution)
			}
			if resolution.Link != (personlink.PersonLink{}) {
				t.Fatalf("a denied resolution leaked a link: %#v", resolution.Link)
			}
		})
	}
}

// Two current links for one subject is a store defect. Choosing either would
// silently merge two people's organizational identities.
func TestResolveRefusesTwoCurrentPersons(t *testing.T) {
	first := personlink.PersonLink{Subject: subject, PersonID: "person-0042"}
	second := personlink.PersonLink{Subject: subject, PersonID: "person-9999"}
	store := storeFunc(func(context.Context, personlink.Subject) ([]personlink.PersonLink, error) {
		return []personlink.PersonLink{first, second}, nil
	})
	_, err := personlink.Resolve(context.Background(), store, subject, clock(now))
	if !errors.Is(err, personlink.ErrAmbiguousPerson) {
		t.Fatalf("err=%v want ErrAmbiguousPerson", err)
	}

	// One of them revoked makes the answer unique again.
	store = storeFunc(func(context.Context, personlink.Subject) ([]personlink.PersonLink, error) {
		return []personlink.PersonLink{first, rebase(second, func(l *personlink.PersonLink) { l.Revoked = true })}, nil
	})
	resolution, err := personlink.Resolve(context.Background(), store, subject, clock(now))
	if err != nil || !resolution.Linked() {
		t.Fatalf("resolution=%#v err=%v", resolution, err)
	}
	if resolution.Link.PersonID != "person-0042" {
		t.Fatalf("person=%q", resolution.Link.PersonID)
	}
}

// The store is a boundary, not an oracle: it must not redirect the resolution
// to a different subject.
func TestResolveRejectsAStoreThatReturnsAnotherSubject(t *testing.T) {
	other := personlink.Subject{Kind: personlink.SubjectAuthorization, ID: "subject-other"}
	store := storeFunc(func(context.Context, personlink.Subject) ([]personlink.PersonLink, error) {
		return []personlink.PersonLink{{Subject: other, PersonID: "person-0042"}}, nil
	})
	if _, err := personlink.Resolve(context.Background(), store, subject, clock(now)); err == nil {
		t.Fatal("a link for another subject must not resolve")
	}
}

// Incomplete inputs fail closed. There is no default person and no default kind.
func TestResolveFailsClosed(t *testing.T) {
	store := storeFunc(func(context.Context, personlink.Subject) ([]personlink.PersonLink, error) {
		t.Fatal("the store must not be read for an incomplete request")
		return nil, nil
	})
	cases := []struct {
		name    string
		store   personlink.Store
		subject personlink.Subject
		clock   func() time.Time
	}{
		{name: "IDが空", store: store, subject: personlink.Subject{Kind: personlink.SubjectAuthorization}, clock: clock(now)},
		{name: "IDが空白だけ", store: store, subject: personlink.Subject{Kind: personlink.SubjectAuthorization, ID: "  "}, clock: clock(now)},
		{name: "IDに改行", store: store, subject: personlink.Subject{Kind: personlink.SubjectAuthorization, ID: "a\r\nb"}, clock: clock(now)},
		{name: "kindが空", store: store, subject: personlink.Subject{ID: "subject-order-editor"}, clock: clock(now)},
		{name: "kindが未知", store: store, subject: personlink.Subject{Kind: "person", ID: "subject-order-editor"}, clock: clock(now)},
		{name: "storeが無い", store: nil, subject: subject, clock: clock(now)},
		{name: "clockが無い", store: store, subject: subject, clock: nil},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := personlink.Resolve(context.Background(), tt.store, tt.subject, tt.clock); err == nil {
				t.Fatal("an incomplete request must be refused")
			}
		})
	}
	if _, err := personlink.Resolve(nil, store, subject, clock(now)); err == nil {
		t.Fatal("a missing context must be refused")
	}
}

// A store failure is an execution error, never "this person is not in the
// organization".
func TestResolveKeepsStoreFailuresAsExecutionErrors(t *testing.T) {
	store := storeFunc(func(context.Context, personlink.Subject) ([]personlink.PersonLink, error) {
		return nil, errors.New("organization directory unavailable")
	})
	resolution, err := personlink.Resolve(context.Background(), store, subject, clock(now))
	if err == nil {
		t.Fatalf("a store failure must be an execution error, got %#v", resolution)
	}
	if resolution.Outcome == personlink.OutcomeDenied {
		t.Fatal("a store failure must not be reported as a denial")
	}
}

// Provisioning requires a decision: who decided and on what basis. A subject
// cannot provision its own person link.
func TestProvisionRecordsADecision(t *testing.T) {
	var gotActor, gotBasis string
	store := provisionStoreFunc(func(_ context.Context, link personlink.PersonLink, actor, basis string) (bool, error) {
		if link.PersonID != "person-0042" {
			t.Fatalf("person=%q", link.PersonID)
		}
		gotActor, gotBasis = actor, basis
		return false, nil
	})
	result, err := personlink.Provision(context.Background(), store, personlink.ProvisionRequest{
		Subject:  subject,
		PersonID: "person-0042",
		Actor:    "hr-sync-job",
		Basis:    "personnel-record-2026-12-0042",
	}, clock(now))
	if err != nil {
		t.Fatalf("a provable link must be recorded: %v", err)
	}
	if result.Outcome != personlink.ProvisionCreated {
		t.Fatalf("outcome=%q", result.Outcome)
	}
	if gotActor != "hr-sync-job" || gotBasis != "personnel-record-2026-12-0042" {
		t.Fatalf("actor=%q basis=%q", gotActor, gotBasis)
	}
}

func TestProvisionRefusesUndecidableRequests(t *testing.T) {
	store := provisionStoreFunc(func(context.Context, personlink.PersonLink, string, string) (bool, error) {
		t.Fatal("the store must not be written for an incomplete decision")
		return false, nil
	})
	valid := personlink.ProvisionRequest{
		Subject:  subject,
		PersonID: "person-0042",
		Actor:    "hr-sync-job",
		Basis:    "personnel-record-2026-12-0042",
	}
	cases := []struct {
		name   string
		mutate func(*personlink.ProvisionRequest)
	}{
		{name: "actorが空", mutate: func(r *personlink.ProvisionRequest) { r.Actor = "" }},
		{name: "actorが空白だけ", mutate: func(r *personlink.ProvisionRequest) { r.Actor = "  " }},
		{name: "basisが空", mutate: func(r *personlink.ProvisionRequest) { r.Basis = "" }},
		{name: "本人が自分の結び付けを作る", mutate: func(r *personlink.ProvisionRequest) { r.Actor = r.Subject.ID }},
		{name: "personが空", mutate: func(r *personlink.ProvisionRequest) { r.PersonID = "" }},
		{name: "personに改行", mutate: func(r *personlink.ProvisionRequest) { r.PersonID = "person\r\n" }},
		{name: "subjectのkindが未知", mutate: func(r *personlink.ProvisionRequest) { r.Subject.Kind = "person" }},
		{name: "期限が既に過ぎている", mutate: func(r *personlink.ProvisionRequest) { r.NotAfter = now.Add(-time.Second) }},
		{name: "期限がちょうど現在", mutate: func(r *personlink.ProvisionRequest) { r.NotAfter = now }},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			request := valid
			tt.mutate(&request)
			if _, err := personlink.Provision(context.Background(), store, request, clock(now)); err == nil {
				t.Fatal("an undecidable provisioning request must be refused")
			}
		})
	}
	if _, err := personlink.Provision(nil, store, valid, clock(now)); err == nil {
		t.Fatal("a missing context must be refused")
	}
	if _, err := personlink.Provision(context.Background(), nil, valid, clock(now)); err == nil {
		t.Fatal("a missing store must be refused")
	}
	if _, err := personlink.Provision(context.Background(), store, valid, nil); err == nil {
		t.Fatal("a missing clock must be refused")
	}
}

// A duplicate is a refusal, not an error, and the store makes the uniqueness
// decision inside its append.
func TestProvisionRefusesADuplicate(t *testing.T) {
	store := provisionStoreFunc(func(context.Context, personlink.PersonLink, string, string) (bool, error) {
		return true, nil
	})
	result, err := personlink.Provision(context.Background(), store, personlink.ProvisionRequest{
		Subject:  subject,
		PersonID: "person-0042",
		Actor:    "hr-sync-job",
		Basis:    "personnel-record-2026-12-0042",
	}, clock(now))
	if err != nil {
		t.Fatalf("a duplicate must be a refusal: %v", err)
	}
	if result.Outcome != personlink.ProvisionRefused || result.Reason != personlink.RefusalReasonDuplicate {
		t.Fatalf("result=%#v", result)
	}
}

// Revocation is a decision too, is idempotent, and needs the person identity so
// a subject alone cannot revoke someone else's link.
func TestRevokeRecordsADecisionAndIsIdempotent(t *testing.T) {
	var gotPerson, gotActor, gotBasis string
	store := revokeStoreFunc(func(_ context.Context, got personlink.Subject, personID, actor, basis string) (bool, error) {
		if got != subject {
			t.Fatalf("subject=%#v", got)
		}
		gotPerson, gotActor, gotBasis = personID, actor, basis
		return true, nil
	})
	outcome, err := personlink.Revoke(context.Background(), store, subject, "person-0042", "hr-sync-job", "leaver-2026-12-0042")
	if err != nil || outcome != personlink.RevokeRevoked {
		t.Fatalf("outcome=%q err=%v", outcome, err)
	}
	if gotPerson != "person-0042" || gotActor != "hr-sync-job" || gotBasis != "leaver-2026-12-0042" {
		t.Fatalf("person=%q actor=%q basis=%q", gotPerson, gotActor, gotBasis)
	}

	absent := revokeStoreFunc(func(context.Context, personlink.Subject, string, string, string) (bool, error) {
		return false, nil
	})
	outcome, err = personlink.Revoke(context.Background(), absent, subject, "person-0042", "hr-sync-job", "leaver-2026-12-0042")
	if err != nil || outcome != personlink.RevokeNotFound {
		t.Fatalf("outcome=%q err=%v", outcome, err)
	}
}

func TestRevokeRefusesUndecidableRequests(t *testing.T) {
	store := revokeStoreFunc(func(context.Context, personlink.Subject, string, string, string) (bool, error) {
		t.Fatal("the store must not be written for an incomplete decision")
		return false, nil
	})
	cases := []struct {
		name     string
		client   personlink.Subject
		personID string
		actor    string
		basis    string
	}{
		{name: "personが空", client: subject, actor: "hr", basis: "b"},
		{name: "actorが空", client: subject, personID: "person-0042", basis: "b"},
		{name: "basisが空", client: subject, personID: "person-0042", actor: "hr"},
		{name: "本人が自分の結び付けを取り消す", client: subject, personID: "person-0042", actor: subject.ID, basis: "b"},
		{name: "subjectのkindが未知", client: personlink.Subject{Kind: "person", ID: "x"}, personID: "person-0042", actor: "hr", basis: "b"},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := personlink.Revoke(context.Background(), store, tt.client, tt.personID, tt.actor, tt.basis); err == nil {
				t.Fatal("an undecidable revocation must be refused")
			}
		})
	}
}

// The bridge from an Identity Link is a copy, not an identification. A
// principal-only link has no authorization subject to copy.
func TestSubjectFromIdentityLinkOnlyCopiesABusinessSubject(t *testing.T) {
	business := identitylink.Link{
		ExternalIdentity: identitylink.ExternalIdentity{ProviderID: "corp", Issuer: "iss", Subject: "sub"},
		PrincipalID:      "principal-employee-7",
		Scope:            identitylink.ScopeBusinessSubject,
		SubjectID:        "subject-order-editor",
	}
	got, err := personlink.SubjectFromIdentityLink(business)
	if err != nil {
		t.Fatalf("a business-subject link must yield a subject: %v", err)
	}
	if got.Kind != personlink.SubjectAuthorization || got.ID != "subject-order-editor" {
		t.Fatalf("subject=%#v", got)
	}

	// A consumer link carries no business subject. Inventing one would grant
	// organizational identity nobody decided.
	consumer := identitylink.Link{
		ExternalIdentity: identitylink.ExternalIdentity{ProviderID: "consumer", Issuer: "iss", Subject: "sub"},
		PrincipalID:      "principal-consumer-3",
		Scope:            identitylink.ScopePrincipalOnly,
	}
	if _, err := personlink.SubjectFromIdentityLink(consumer); err == nil {
		t.Fatal("a principal-only link must not yield an authorization subject")
	}
}

// The person link and the identity link are separate decisions. Linking an
// external identity to a principal does not, by itself, name a person.
func TestIdentityLinkAloneDoesNotResolveAPerson(t *testing.T) {
	// A business-subject identity link exists, but no person link does.
	business := identitylink.Link{
		ExternalIdentity: identitylink.ExternalIdentity{ProviderID: "corp", Issuer: "iss", Subject: "sub"},
		PrincipalID:      "principal-employee-7",
		Scope:            identitylink.ScopeBusinessSubject,
		SubjectID:        "subject-order-editor",
	}
	copied, err := personlink.SubjectFromIdentityLink(business)
	if err != nil {
		t.Fatal(err)
	}

	store := storeFunc(func(context.Context, personlink.Subject) ([]personlink.PersonLink, error) {
		return nil, nil
	})
	resolution, err := personlink.Resolve(context.Background(), store, copied, clock(now))
	if err != nil {
		t.Fatalf("the absence of a person link is a denial, not an error: %v", err)
	}
	if resolution.Linked() {
		t.Fatal("an identity link alone must not name an organization person")
	}
}

func rebase(link personlink.PersonLink, mutate func(*personlink.PersonLink)) personlink.PersonLink {
	out := link
	mutate(&out)
	return out
}
