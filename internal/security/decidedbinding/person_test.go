package decidedbinding_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"tei/internal/security/decidedbinding"
)

type personStoreFunc func(context.Context, decidedbinding.Subject) ([]decidedbinding.PersonLink, error)

func (f personStoreFunc) FindBySubject(ctx context.Context, subject decidedbinding.Subject) ([]decidedbinding.PersonLink, error) {
	return f(ctx, subject)
}

type personProvisionStoreFunc func(context.Context, decidedbinding.PersonLink, string, string) (bool, error)

func (f personProvisionStoreFunc) AppendPersonLink(ctx context.Context, link decidedbinding.PersonLink, actor, basis string) (bool, error) {
	return f(ctx, link, actor, basis)
}

type personRevokeStoreFunc func(context.Context, decidedbinding.Subject, string, string, string) (bool, error)

func (f personRevokeStoreFunc) RevokePersonLink(ctx context.Context, subject decidedbinding.Subject, personID, actor, basis string) (bool, error) {
	return f(ctx, subject, personID, actor, basis)
}

func clock(at time.Time) func() time.Time { return func() time.Time { return at } }

// The authorization subject is the key. It is not the external IdP subject, and
// this package never treats the two as interchangeable.
var subject = decidedbinding.Subject{
	Kind: decidedbinding.SubjectAuthorization,
	ID:   "subject-order-editor",
}

var now = time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)

// A stored link resolves to exactly one organization person, and nothing else.
// Membership, position and permission are deliberately absent.
func TestPersonResolveReturnsTheOrganizationPersonOnly(t *testing.T) {
	link := decidedbinding.PersonLink{Subject: subject, PersonID: "person-0042"}
	store := personStoreFunc(func(_ context.Context, got decidedbinding.Subject) ([]decidedbinding.PersonLink, error) {
		if got != subject {
			t.Fatalf("store searched for %#v", got)
		}
		return []decidedbinding.PersonLink{link}, nil
	})

	resolution, err := decidedbinding.ResolvePerson(context.Background(), store, subject, clock(now))
	if err != nil {
		t.Fatalf("a stored link must resolve: %v", err)
	}
	if !resolution.Linked() || resolution.Outcome != decidedbinding.OutcomeLinked {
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
func TestPersonResolveReportsAbsentRevokedAndExpiredAsOneDenial(t *testing.T) {
	valid := decidedbinding.PersonLink{Subject: subject, PersonID: "person-0042"}
	cases := []struct {
		name  string
		links []decidedbinding.PersonLink
	}{
		{name: "結び付きが無い", links: nil},
		{name: "失効している", links: []decidedbinding.PersonLink{rebasePerson(valid, func(l *decidedbinding.PersonLink) { l.Revoked = true })}},
		{name: "期限ちょうど", links: []decidedbinding.PersonLink{rebasePerson(valid, func(l *decidedbinding.PersonLink) { l.NotAfter = now })}},
		{name: "期限を過ぎている", links: []decidedbinding.PersonLink{rebasePerson(valid, func(l *decidedbinding.PersonLink) { l.NotAfter = now.Add(-time.Minute) })}},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			store := personStoreFunc(func(context.Context, decidedbinding.Subject) ([]decidedbinding.PersonLink, error) {
				return tt.links, nil
			})
			resolution, err := decidedbinding.ResolvePerson(context.Background(), store, subject, clock(now))
			if err != nil {
				t.Fatalf("a denial must not be an execution error: %v", err)
			}
			if resolution.Outcome != decidedbinding.OutcomeDenied || resolution.Reason != decidedbinding.ReasonUnknownSubject {
				t.Fatalf("resolution=%#v", resolution)
			}
			if resolution.Link != (decidedbinding.PersonLink{}) {
				t.Fatalf("a denied resolution leaked a link: %#v", resolution.Link)
			}
		})
	}
}

// Two current links for one subject is a store defect. Choosing either would
// silently merge two people's organizational identities.
func TestPersonResolveRefusesTwoCurrentPersons(t *testing.T) {
	first := decidedbinding.PersonLink{Subject: subject, PersonID: "person-0042"}
	second := decidedbinding.PersonLink{Subject: subject, PersonID: "person-9999"}
	store := personStoreFunc(func(context.Context, decidedbinding.Subject) ([]decidedbinding.PersonLink, error) {
		return []decidedbinding.PersonLink{first, second}, nil
	})
	_, err := decidedbinding.ResolvePerson(context.Background(), store, subject, clock(now))
	if !errors.Is(err, decidedbinding.ErrAmbiguousPerson) {
		t.Fatalf("err=%v want ErrAmbiguousPerson", err)
	}

	// One of them revoked makes the answer unique again.
	store = personStoreFunc(func(context.Context, decidedbinding.Subject) ([]decidedbinding.PersonLink, error) {
		return []decidedbinding.PersonLink{first, rebasePerson(second, func(l *decidedbinding.PersonLink) { l.Revoked = true })}, nil
	})
	resolution, err := decidedbinding.ResolvePerson(context.Background(), store, subject, clock(now))
	if err != nil || !resolution.Linked() {
		t.Fatalf("resolution=%#v err=%v", resolution, err)
	}
	if resolution.Link.PersonID != "person-0042" {
		t.Fatalf("person=%q", resolution.Link.PersonID)
	}
}

// The store is a boundary, not an oracle: it must not redirect the resolution
// to a different subject.
func TestPersonResolveRejectsAStoreThatReturnsAnotherSubject(t *testing.T) {
	other := decidedbinding.Subject{Kind: decidedbinding.SubjectAuthorization, ID: "subject-other"}
	store := personStoreFunc(func(context.Context, decidedbinding.Subject) ([]decidedbinding.PersonLink, error) {
		return []decidedbinding.PersonLink{{Subject: other, PersonID: "person-0042"}}, nil
	})
	if _, err := decidedbinding.ResolvePerson(context.Background(), store, subject, clock(now)); err == nil {
		t.Fatal("a link for another subject must not resolve")
	}
}

// Incomplete inputs fail closed. There is no default person and no default kind.
func TestPersonResolveFailsClosed(t *testing.T) {
	store := personStoreFunc(func(context.Context, decidedbinding.Subject) ([]decidedbinding.PersonLink, error) {
		t.Fatal("the store must not be read for an incomplete request")
		return nil, nil
	})
	cases := []struct {
		name    string
		store   decidedbinding.PersonStore
		subject decidedbinding.Subject
		clock   func() time.Time
	}{
		{name: "IDが空", store: store, subject: decidedbinding.Subject{Kind: decidedbinding.SubjectAuthorization}, clock: clock(now)},
		{name: "IDが空白だけ", store: store, subject: decidedbinding.Subject{Kind: decidedbinding.SubjectAuthorization, ID: "  "}, clock: clock(now)},
		{name: "IDに改行", store: store, subject: decidedbinding.Subject{Kind: decidedbinding.SubjectAuthorization, ID: "a\r\nb"}, clock: clock(now)},
		{name: "kindが空", store: store, subject: decidedbinding.Subject{ID: "subject-order-editor"}, clock: clock(now)},
		{name: "kindが未知", store: store, subject: decidedbinding.Subject{Kind: "person", ID: "subject-order-editor"}, clock: clock(now)},
		{name: "storeが無い", store: nil, subject: subject, clock: clock(now)},
		{name: "clockが無い", store: store, subject: subject, clock: nil},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := decidedbinding.ResolvePerson(context.Background(), tt.store, tt.subject, tt.clock); err == nil {
				t.Fatal("an incomplete request must be refused")
			}
		})
	}
	if _, err := decidedbinding.ResolvePerson(nil, store, subject, clock(now)); err == nil {
		t.Fatal("a missing context must be refused")
	}
}

// A store failure is an execution error, never "this person is not in the
// organization".
func TestPersonResolveKeepsStoreFailuresAsExecutionErrors(t *testing.T) {
	store := personStoreFunc(func(context.Context, decidedbinding.Subject) ([]decidedbinding.PersonLink, error) {
		return nil, errors.New("organization directory unavailable")
	})
	resolution, err := decidedbinding.ResolvePerson(context.Background(), store, subject, clock(now))
	if err == nil {
		t.Fatalf("a store failure must be an execution error, got %#v", resolution)
	}
	if resolution.Outcome == decidedbinding.OutcomeDenied {
		t.Fatal("a store failure must not be reported as a denial")
	}
}

// Provisioning requires a decision: who decided and on what basis. A subject
// cannot provision its own person link.
func TestPersonProvisionRecordsADecision(t *testing.T) {
	var gotActor, gotBasis string
	store := personProvisionStoreFunc(func(_ context.Context, link decidedbinding.PersonLink, actor, basis string) (bool, error) {
		if link.PersonID != "person-0042" {
			t.Fatalf("person=%q", link.PersonID)
		}
		gotActor, gotBasis = actor, basis
		return false, nil
	})
	result, err := decidedbinding.ProvisionPerson(context.Background(), store, decidedbinding.PersonProvisionRequest{
		Subject:  subject,
		PersonID: "person-0042",
		Actor:    "hr-sync-job",
		Basis:    "personnel-record-2026-12-0042",
	}, clock(now))
	if err != nil {
		t.Fatalf("a provable link must be recorded: %v", err)
	}
	if result.Outcome != decidedbinding.ProvisionCreated {
		t.Fatalf("outcome=%q", result.Outcome)
	}
	if gotActor != "hr-sync-job" || gotBasis != "personnel-record-2026-12-0042" {
		t.Fatalf("actor=%q basis=%q", gotActor, gotBasis)
	}
}

func TestPersonProvisionRefusesUndecidableRequests(t *testing.T) {
	store := personProvisionStoreFunc(func(context.Context, decidedbinding.PersonLink, string, string) (bool, error) {
		t.Fatal("the store must not be written for an incomplete decision")
		return false, nil
	})
	valid := decidedbinding.PersonProvisionRequest{
		Subject:  subject,
		PersonID: "person-0042",
		Actor:    "hr-sync-job",
		Basis:    "personnel-record-2026-12-0042",
	}
	cases := []struct {
		name   string
		mutate func(*decidedbinding.PersonProvisionRequest)
	}{
		{name: "actorが空", mutate: func(r *decidedbinding.PersonProvisionRequest) { r.Actor = "" }},
		{name: "actorが空白だけ", mutate: func(r *decidedbinding.PersonProvisionRequest) { r.Actor = "  " }},
		{name: "basisが空", mutate: func(r *decidedbinding.PersonProvisionRequest) { r.Basis = "" }},
		{name: "本人が自分の結び付けを作る", mutate: func(r *decidedbinding.PersonProvisionRequest) { r.Actor = r.Subject.ID }},
		{name: "personが空", mutate: func(r *decidedbinding.PersonProvisionRequest) { r.PersonID = "" }},
		{name: "personに改行", mutate: func(r *decidedbinding.PersonProvisionRequest) { r.PersonID = "person\r\n" }},
		{name: "subjectのkindが未知", mutate: func(r *decidedbinding.PersonProvisionRequest) { r.Subject.Kind = "person" }},
		{name: "期限が既に過ぎている", mutate: func(r *decidedbinding.PersonProvisionRequest) { r.NotAfter = now.Add(-time.Second) }},
		{name: "期限がちょうど現在", mutate: func(r *decidedbinding.PersonProvisionRequest) { r.NotAfter = now }},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			request := valid
			tt.mutate(&request)
			if _, err := decidedbinding.ProvisionPerson(context.Background(), store, request, clock(now)); err == nil {
				t.Fatal("an undecidable provisioning request must be refused")
			}
		})
	}
	if _, err := decidedbinding.ProvisionPerson(nil, store, valid, clock(now)); err == nil {
		t.Fatal("a missing context must be refused")
	}
	if _, err := decidedbinding.ProvisionPerson(context.Background(), nil, valid, clock(now)); err == nil {
		t.Fatal("a missing store must be refused")
	}
	if _, err := decidedbinding.ProvisionPerson(context.Background(), store, valid, nil); err == nil {
		t.Fatal("a missing clock must be refused")
	}
}

// A duplicate is a refusal, not an error, and the store makes the uniqueness
// decision inside its append.
func TestPersonProvisionRefusesADuplicate(t *testing.T) {
	store := personProvisionStoreFunc(func(context.Context, decidedbinding.PersonLink, string, string) (bool, error) {
		return true, nil
	})
	result, err := decidedbinding.ProvisionPerson(context.Background(), store, decidedbinding.PersonProvisionRequest{
		Subject:  subject,
		PersonID: "person-0042",
		Actor:    "hr-sync-job",
		Basis:    "personnel-record-2026-12-0042",
	}, clock(now))
	if err != nil {
		t.Fatalf("a duplicate must be a refusal: %v", err)
	}
	if result.Outcome != decidedbinding.ProvisionRefused || result.Reason != decidedbinding.RefusalReasonDuplicate {
		t.Fatalf("result=%#v", result)
	}
}

// Revocation is a decision too, is idempotent, and needs the person identity so
// a subject alone cannot revoke someone else's link.
func TestPersonRevokeRecordsADecisionAndIsIdempotent(t *testing.T) {
	var gotPerson, gotActor, gotBasis string
	store := personRevokeStoreFunc(func(_ context.Context, got decidedbinding.Subject, personID, actor, basis string) (bool, error) {
		if got != subject {
			t.Fatalf("subject=%#v", got)
		}
		gotPerson, gotActor, gotBasis = personID, actor, basis
		return true, nil
	})
	outcome, err := decidedbinding.RevokePerson(context.Background(), store, subject, "person-0042", "hr-sync-job", "leaver-2026-12-0042")
	if err != nil || outcome != decidedbinding.RevokeRevoked {
		t.Fatalf("outcome=%q err=%v", outcome, err)
	}
	if gotPerson != "person-0042" || gotActor != "hr-sync-job" || gotBasis != "leaver-2026-12-0042" {
		t.Fatalf("person=%q actor=%q basis=%q", gotPerson, gotActor, gotBasis)
	}

	absent := personRevokeStoreFunc(func(context.Context, decidedbinding.Subject, string, string, string) (bool, error) {
		return false, nil
	})
	outcome, err = decidedbinding.RevokePerson(context.Background(), absent, subject, "person-0042", "hr-sync-job", "leaver-2026-12-0042")
	if err != nil || outcome != decidedbinding.RevokeNotFound {
		t.Fatalf("outcome=%q err=%v", outcome, err)
	}
}

func TestPersonRevokeRefusesUndecidableRequests(t *testing.T) {
	store := personRevokeStoreFunc(func(context.Context, decidedbinding.Subject, string, string, string) (bool, error) {
		t.Fatal("the store must not be written for an incomplete decision")
		return false, nil
	})
	cases := []struct {
		name     string
		client   decidedbinding.Subject
		personID string
		actor    string
		basis    string
	}{
		{name: "personが空", client: subject, actor: "hr", basis: "b"},
		{name: "actorが空", client: subject, personID: "person-0042", basis: "b"},
		{name: "basisが空", client: subject, personID: "person-0042", actor: "hr"},
		{name: "本人が自分の結び付けを取り消す", client: subject, personID: "person-0042", actor: subject.ID, basis: "b"},
		{name: "subjectのkindが未知", client: decidedbinding.Subject{Kind: "person", ID: "x"}, personID: "person-0042", actor: "hr", basis: "b"},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := decidedbinding.RevokePerson(context.Background(), store, tt.client, tt.personID, tt.actor, tt.basis); err == nil {
				t.Fatal("an undecidable revocation must be refused")
			}
		})
	}
}

// The bridge from an Identity Link is a copy, not an identification. A
// principal-only link has no authorization subject to copy.
func TestPersonSubjectFromIdentityLinkOnlyCopiesABusinessSubject(t *testing.T) {
	business := decidedbinding.Link{
		ExternalIdentity: decidedbinding.ExternalIdentity{ProviderID: "corp", Issuer: "iss", Subject: "sub"},
		PrincipalID:      "principal-employee-7",
		Scope:            decidedbinding.ScopeBusinessSubject,
		SubjectID:        "subject-order-editor",
	}
	got, err := decidedbinding.SubjectFromIdentityLink(business)
	if err != nil {
		t.Fatalf("a business-subject link must yield a subject: %v", err)
	}
	if got.Kind != decidedbinding.SubjectAuthorization || got.ID != "subject-order-editor" {
		t.Fatalf("subject=%#v", got)
	}

	// A consumer link carries no business subject. Inventing one would grant
	// organizational identity nobody decided.
	consumer := decidedbinding.Link{
		ExternalIdentity: decidedbinding.ExternalIdentity{ProviderID: "consumer", Issuer: "iss", Subject: "sub"},
		PrincipalID:      "principal-consumer-3",
		Scope:            decidedbinding.ScopePrincipalOnly,
	}
	if _, err := decidedbinding.SubjectFromIdentityLink(consumer); err == nil {
		t.Fatal("a principal-only link must not yield an authorization subject")
	}
}

// The person link and the identity link are separate decisions. Linking an
// external identity to a principal does not, by itself, name a person.
func TestPersonIdentityLinkAloneDoesNotResolveAPerson(t *testing.T) {
	// A business-subject identity link exists, but no person link does.
	business := decidedbinding.Link{
		ExternalIdentity: decidedbinding.ExternalIdentity{ProviderID: "corp", Issuer: "iss", Subject: "sub"},
		PrincipalID:      "principal-employee-7",
		Scope:            decidedbinding.ScopeBusinessSubject,
		SubjectID:        "subject-order-editor",
	}
	copied, err := decidedbinding.SubjectFromIdentityLink(business)
	if err != nil {
		t.Fatal(err)
	}

	store := personStoreFunc(func(context.Context, decidedbinding.Subject) ([]decidedbinding.PersonLink, error) {
		return nil, nil
	})
	resolution, err := decidedbinding.ResolvePerson(context.Background(), store, copied, clock(now))
	if err != nil {
		t.Fatalf("the absence of a person link is a denial, not an error: %v", err)
	}
	if resolution.Linked() {
		t.Fatal("an identity link alone must not name an organization person")
	}
}

func rebasePerson(link decidedbinding.PersonLink, mutate func(*decidedbinding.PersonLink)) decidedbinding.PersonLink {
	out := link
	mutate(&out)
	return out
}
