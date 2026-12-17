package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"tei/internal/security/decidedbinding"
)

var subject = decidedbinding.Subject{
	Kind: decidedbinding.SubjectAuthorization,
	ID:   "subject-order-editor",
}

var now = time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)

func clock(at time.Time) func() time.Time { return func() time.Time { return at } }

// The database is the part of the guarantee that survives a restart: a second
// current person link is refused, and the refusal is a business outcome that
// Resolve agrees with.
func TestPersonProviderRefusesASecondCurrentPersonLink(t *testing.T) {
	provider := openProvider(t)
	ctx := context.Background()

	first := decidedbinding.PersonProvisionRequest{
		Subject:  subject,
		PersonID: "person-0042",
		Actor:    "hr-sync-job",
		Basis:    "personnel-record-2026-12-0042",
	}
	result, err := decidedbinding.ProvisionPerson(ctx, provider, first, clock(now))
	if err != nil || result.Outcome != decidedbinding.ProvisionCreated {
		t.Fatalf("first link: %#v err=%v", result, err)
	}

	// An identical re-send is refused, not an error.
	result, err = decidedbinding.ProvisionPerson(ctx, provider, first, clock(now))
	if err != nil {
		t.Fatalf("an identical re-send must be a refusal: %v", err)
	}
	if result.Outcome != decidedbinding.ProvisionRefused || result.Reason != decidedbinding.RefusalReasonDuplicate {
		t.Fatalf("identical re-send: %#v", result)
	}

	// A different person is refused too.
	second := first
	second.PersonID = "person-9999"
	second.Basis = "personnel-record-other"
	result, err = decidedbinding.ProvisionPerson(ctx, provider, second, clock(now))
	if err != nil || result.Outcome != decidedbinding.ProvisionRefused {
		t.Fatalf("a second person must be refused: %#v err=%v", result, err)
	}

	resolution, err := decidedbinding.ResolvePerson(ctx, provider, subject, clock(now))
	if err != nil || !resolution.Linked() {
		t.Fatalf("the stored link must resolve: %#v err=%v", resolution, err)
	}
	if resolution.Link.PersonID != "person-0042" {
		t.Fatalf("person=%q", resolution.Link.PersonID)
	}
}

// The partial unique index is what makes the guarantee hold under concurrent
// writers, not the Go-side check. 16 concurrent provisions must yield one row.
func TestPersonProviderSerialisesConcurrentProvisioning(t *testing.T) {
	provider := openProvider(t)
	ctx := context.Background()

	const writers = 16
	type outcome struct {
		created bool
		err     error
	}
	results := make(chan outcome, writers)
	for i := 0; i < writers; i++ {
		go func(index int) {
			result, err := decidedbinding.ProvisionPerson(ctx, provider, decidedbinding.PersonProvisionRequest{
				Subject:  subject,
				PersonID: "person-" + string(rune('A'+index)),
				Actor:    "hr-sync-job",
				Basis:    "personnel-record-2026-12",
			}, clock(now))
			results <- outcome{created: result.Outcome == decidedbinding.ProvisionCreated, err: err}
		}(i)
	}

	created := 0
	for i := 0; i < writers; i++ {
		result := <-results
		if result.err != nil {
			t.Fatalf("writer: %v", result.err)
		}
		if result.created {
			created++
		}
	}
	if created != 1 {
		t.Fatalf("created=%d want exactly 1", created)
	}

	var rows int
	if err := provider.Pool.QueryRow(ctx, "SELECT count(*) FROM "+provider.PersonTableName()).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != 1 {
		t.Fatalf("rows=%d want=1", rows)
	}
}

// Revocation is effective on the next resolution, keeps the row, and cannot be
// aimed at a different person by someone who knows only the subject.
func TestPersonProviderRevocationTakesEffectAndRequiresTheMatchingPerson(t *testing.T) {
	provider := openProvider(t)
	ctx := context.Background()

	request := decidedbinding.PersonProvisionRequest{
		Subject:  subject,
		PersonID: "person-0042",
		Actor:    "hr-sync-job",
		Basis:    "personnel-record-2026-12-0042",
	}
	if _, err := decidedbinding.ProvisionPerson(ctx, provider, request, clock(now)); err != nil {
		t.Fatal(err)
	}

	// A mismatched person is an execution error and changes nothing.
	if _, err := decidedbinding.RevokePerson(ctx, provider, subject, "person-9999", "hr-sync-job", "leaver-1"); err == nil {
		t.Fatal("a mismatched person was accepted")
	}
	resolution, err := decidedbinding.ResolvePerson(ctx, provider, subject, clock(now))
	if err != nil || !resolution.Linked() {
		t.Fatalf("a rejected revocation changed the current link: %#v err=%v", resolution, err)
	}

	outcome, err := decidedbinding.RevokePerson(ctx, provider, subject, "person-0042", "hr-sync-job", "leaver-1")
	if err != nil || outcome != decidedbinding.RevokeRevoked {
		t.Fatalf("revocation: outcome=%q err=%v", outcome, err)
	}

	resolution, err = decidedbinding.ResolvePerson(ctx, provider, subject, clock(now))
	if err != nil {
		t.Fatalf("a revocation must be a denial, not an error: %v", err)
	}
	if resolution.Outcome != decidedbinding.OutcomeDenied || resolution.Reason != decidedbinding.ReasonUnknownSubject {
		t.Fatalf("after revocation: %#v", resolution)
	}

	// Re-sending the revocation is idempotent.
	outcome, err = decidedbinding.RevokePerson(ctx, provider, subject, "person-0042", "hr-sync-job", "leaver-1")
	if err != nil || outcome != decidedbinding.RevokeNotFound {
		t.Fatalf("re-sent revocation: outcome=%q err=%v", outcome, err)
	}

	// The history survives: the row is still there, marked revoked.
	var rows, revoked int
	if err := provider.Pool.QueryRow(ctx,
		"SELECT count(*), count(*) FILTER (WHERE revoked) FROM "+provider.PersonTableName()).Scan(&rows, &revoked); err != nil {
		t.Fatal(err)
	}
	if rows != 1 || revoked != 1 {
		t.Fatalf("rows=%d revoked=%d want 1/1: the revoked row must be kept", rows, revoked)
	}

	// A new link may be created after the revocation.
	result, err := decidedbinding.ProvisionPerson(ctx, provider, decidedbinding.PersonProvisionRequest{
		Subject:  subject,
		PersonID: "person-0043",
		Actor:    "hr-sync-job",
		Basis:    "rehire-2026-12",
	}, clock(now))
	if err != nil || result.Outcome != decidedbinding.ProvisionCreated {
		t.Fatalf("relink after revocation: %#v err=%v", result, err)
	}
}

// The table refuses a row whose subject kind is not the authorization subject,
// and a record that does not name who decided. This is a schema constraint, not
// only a Go check, so a direct writer cannot bypass it.
func TestPersonProviderSchemaRejectsInconsistentRows(t *testing.T) {
	provider := openProvider(t)
	ctx := context.Background()
	table := provider.PersonTableName()

	cases := []struct {
		name        string
		subjectKind string
		subjectID   string
		personID    string
		recordedBy  string
		basis       string
	}{
		{name: "kindが未知", subjectKind: "person", subjectID: "s1", personID: "p1", recordedBy: "hr", basis: "b"},
		{name: "kindが空", subjectKind: "", subjectID: "s1", personID: "p1", recordedBy: "hr", basis: "b"},
		{name: "subjectが空", subjectKind: "authorization-subject", subjectID: "", personID: "p1", recordedBy: "hr", basis: "b"},
		{name: "personが空", subjectKind: "authorization-subject", subjectID: "s1", personID: "", recordedBy: "hr", basis: "b"},
		{name: "決定者が空", subjectKind: "authorization-subject", subjectID: "s1", personID: "p1", recordedBy: "", basis: "b"},
		{name: "根拠が空", subjectKind: "authorization-subject", subjectID: "s1", personID: "p1", recordedBy: "hr", basis: ""},
		{name: "本人が自分を記録する", subjectKind: "authorization-subject", subjectID: "s1", personID: "p1", recordedBy: "s1", basis: "b"},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			_, err := provider.Pool.Exec(ctx, `
				INSERT INTO `+table+` (
					subject_kind, subject_id, person_id, recorded_by, recorded_basis, recorded_at
				) VALUES ($1,$2,$3,$4,$5,now())`,
				tt.subjectKind, tt.subjectID, tt.personID, tt.recordedBy, tt.basis)
			if err == nil {
				t.Fatal("an inconsistent row was accepted by the schema")
			}
		})
	}
}

// Expired rows do not block a new link, and the resolver treats them as the
// same indistinguishable denial. The uniqueness rule does not consult the clock,
// so an expired but unrevoked row still occupies the slot.
func TestPersonProviderExpiredLinksOccupyTheSlotUntilRevoked(t *testing.T) {
	provider := openProvider(t)
	ctx := context.Background()

	if _, err := decidedbinding.ProvisionPerson(ctx, provider, decidedbinding.PersonProvisionRequest{
		Subject:  subject,
		PersonID: "person-0042",
		NotAfter: now.Add(time.Minute),
		Actor:    "hr-sync-job",
		Basis:    "personnel-record-2026-12-0042",
	}, clock(now)); err != nil {
		t.Fatal(err)
	}

	before, err := decidedbinding.ResolvePerson(ctx, provider, subject, clock(now))
	if err != nil || !before.Linked() {
		t.Fatalf("before expiry: %#v err=%v", before, err)
	}

	atExpiry := now.Add(time.Minute)
	after, err := decidedbinding.ResolvePerson(ctx, provider, subject, clock(atExpiry))
	if err != nil {
		t.Fatalf("at expiry the denial must not be an error: %v", err)
	}
	if after.Outcome != decidedbinding.OutcomeDenied || after.Reason != decidedbinding.ReasonUnknownSubject {
		t.Fatalf("at expiry: %#v", after)
	}

	// The expired row still occupies the slot: the partial unique index cannot
	// evaluate the caller's clock. An explicit revocation is required.
	result, err := decidedbinding.ProvisionPerson(ctx, provider, decidedbinding.PersonProvisionRequest{
		Subject:  subject,
		PersonID: "person-0043",
		Actor:    "hr-sync-job",
		Basis:    "personnel-record-2026-12-0043",
	}, clock(atExpiry))
	if err != nil {
		t.Fatal(err)
	}
	if result.Outcome != decidedbinding.ProvisionRefused {
		t.Fatalf("an expired but unrevoked row blocks a new link at this layer: %#v", result)
	}
}

// The provider does not interpret the organization model: a person_id that does
// not exist anywhere is stored and resolved as an opaque string. Whether it
// exists is the organization owner's check, not this layer's.
func TestPersonProviderDoesNotInterpretTheOrganizationModel(t *testing.T) {
	provider := openProvider(t)
	ctx := context.Background()

	const neverExisting = "person-that-does-not-exist-in-any-org-table"
	result, err := decidedbinding.ProvisionPerson(ctx, provider, decidedbinding.PersonProvisionRequest{
		Subject:  subject,
		PersonID: neverExisting,
		Actor:    "hr-sync-job",
		Basis:    "personnel-record-2026-12-9999",
	}, clock(now))
	if err != nil || result.Outcome != decidedbinding.ProvisionCreated {
		t.Fatalf("this layer stores an opaque person identity: %#v err=%v", result, err)
	}
	resolution, err := decidedbinding.ResolvePerson(ctx, provider, subject, clock(now))
	if err != nil || !resolution.Linked() {
		t.Fatalf("resolution=%#v err=%v", resolution, err)
	}
	if resolution.Link.PersonID != neverExisting {
		t.Fatalf("person=%q", resolution.Link.PersonID)
	}
}

// A provider that is not configured fails closed instead of silently writing
// somewhere else.
func TestPersonProviderFailsClosedWhenNotConfigured(t *testing.T) {
	var provider Provider
	if _, err := provider.AppendPersonLink(context.Background(), decidedbinding.PersonLink{}, "hr", "b"); err == nil {
		t.Fatal("an unconfigured provider accepted an append")
	}
	if _, err := provider.FindBySubject(context.Background(), subject); err == nil {
		t.Fatal("an unconfigured provider served a read")
	}
	if _, err := provider.RevokePersonLink(context.Background(), subject, "p1", "hr", "b"); err == nil {
		t.Fatal("an unconfigured provider accepted a revocation")
	}
	if _, err := New(nil, "tei"); err == nil {
		t.Fatal("a nil pool was accepted")
	}
	if _, err := New(&pgxpool.Pool{}, "Bad-Schema"); err == nil {
		t.Fatal("an invalid schema name was accepted")
	}
}

// A store failure is an execution error, never "this subject is unknown".
func TestPersonProviderKeepsStoreFailuresAsExecutionErrors(t *testing.T) {
	var provider Provider
	resolution, err := decidedbinding.ResolvePerson(context.Background(), provider, subject, clock(now))
	if err == nil {
		t.Fatal("an unconfigured provider must surface as an execution error")
	}
	if resolution.Outcome == decidedbinding.OutcomeDenied {
		t.Fatal("a store failure must not be reported as a denial")
	}
}

var _ decidedbinding.PersonStore = Provider{}
var _ decidedbinding.PersonProvisionStore = Provider{}
var _ decidedbinding.PersonRevokeStore = Provider{}
