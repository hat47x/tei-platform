package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"tei/internal/security/personlink"
)

// openProvider creates a disposable schema and applies the SQL this package
// asks a deployment to embed. Nothing here applies production migrations.
func openProvider(t *testing.T) Provider {
	t.Helper()
	dsn := os.Getenv("TEI_PERSONLINK_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("実PostgreSQLの検証は TEI_PERSONLINK_POSTGRES_DSN がある場合のみ実行")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := pool.Ping(ctx); err != nil {
		t.Fatalf("PostgreSQL に接続できません: %v", err)
	}
	hash := sha256.Sum256([]byte(t.Name()))
	schema := "tei_plink_" + hex.EncodeToString(hash[:9])
	if _, err := pool.Exec(ctx, "DROP SCHEMA IF EXISTS "+schema+" CASCADE"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := pool.Exec(context.Background(), "DROP SCHEMA IF EXISTS "+schema+" CASCADE"); err != nil {
			t.Errorf("試験スキーマの削除に失敗: %v", err)
		}
	})
	if _, err := pool.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	provider, err := New(pool, schema)
	if err != nil {
		t.Fatal(err)
	}
	for _, statement := range provider.SchemaSQL() {
		if _, err := pool.Exec(ctx, statement); err != nil {
			t.Fatalf("schema statement failed: %v", err)
		}
	}
	// Re-applying the same SQL must be harmless; a deployment may run it twice.
	for _, statement := range provider.SchemaSQL() {
		if _, err := pool.Exec(ctx, statement); err != nil {
			t.Fatalf("idempotent schema statement failed: %v", err)
		}
	}
	return provider
}

var subject = personlink.Subject{
	Kind: personlink.SubjectAuthorization,
	ID:   "subject-order-editor",
}

var now = time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)

func clock(at time.Time) func() time.Time { return func() time.Time { return at } }

// The database is the part of the guarantee that survives a restart: a second
// current person link is refused, and the refusal is a business outcome that
// Resolve agrees with.
func TestProviderRefusesASecondCurrentPersonLink(t *testing.T) {
	provider := openProvider(t)
	ctx := context.Background()

	first := personlink.ProvisionRequest{
		Subject:  subject,
		PersonID: "person-0042",
		Actor:    "hr-sync-job",
		Basis:    "personnel-record-2026-12-0042",
	}
	result, err := personlink.Provision(ctx, provider, first, clock(now))
	if err != nil || result.Outcome != personlink.ProvisionCreated {
		t.Fatalf("first link: %#v err=%v", result, err)
	}

	// An identical re-send is refused, not an error.
	result, err = personlink.Provision(ctx, provider, first, clock(now))
	if err != nil {
		t.Fatalf("an identical re-send must be a refusal: %v", err)
	}
	if result.Outcome != personlink.ProvisionRefused || result.Reason != personlink.RefusalReasonDuplicate {
		t.Fatalf("identical re-send: %#v", result)
	}

	// A different person is refused too.
	second := first
	second.PersonID = "person-9999"
	second.Basis = "personnel-record-other"
	result, err = personlink.Provision(ctx, provider, second, clock(now))
	if err != nil || result.Outcome != personlink.ProvisionRefused {
		t.Fatalf("a second person must be refused: %#v err=%v", result, err)
	}

	resolution, err := personlink.Resolve(ctx, provider, subject, clock(now))
	if err != nil || !resolution.Linked() {
		t.Fatalf("the stored link must resolve: %#v err=%v", resolution, err)
	}
	if resolution.Link.PersonID != "person-0042" {
		t.Fatalf("person=%q", resolution.Link.PersonID)
	}
}

// The partial unique index is what makes the guarantee hold under concurrent
// writers, not the Go-side check. 16 concurrent provisions must yield one row.
func TestProviderSerialisesConcurrentProvisioning(t *testing.T) {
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
			result, err := personlink.Provision(ctx, provider, personlink.ProvisionRequest{
				Subject:  subject,
				PersonID: "person-" + string(rune('A'+index)),
				Actor:    "hr-sync-job",
				Basis:    "personnel-record-2026-12",
			}, clock(now))
			results <- outcome{created: result.Outcome == personlink.ProvisionCreated, err: err}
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
	if err := provider.Pool.QueryRow(ctx, "SELECT count(*) FROM "+provider.TableName()).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != 1 {
		t.Fatalf("rows=%d want=1", rows)
	}
}

// Revocation is effective on the next resolution, keeps the row, and cannot be
// aimed at a different person by someone who knows only the subject.
func TestProviderRevocationTakesEffectAndRequiresTheMatchingPerson(t *testing.T) {
	provider := openProvider(t)
	ctx := context.Background()

	request := personlink.ProvisionRequest{
		Subject:  subject,
		PersonID: "person-0042",
		Actor:    "hr-sync-job",
		Basis:    "personnel-record-2026-12-0042",
	}
	if _, err := personlink.Provision(ctx, provider, request, clock(now)); err != nil {
		t.Fatal(err)
	}

	// A mismatched person is an execution error and changes nothing.
	if _, err := personlink.Revoke(ctx, provider, subject, "person-9999", "hr-sync-job", "leaver-1"); err == nil {
		t.Fatal("a mismatched person was accepted")
	}
	resolution, err := personlink.Resolve(ctx, provider, subject, clock(now))
	if err != nil || !resolution.Linked() {
		t.Fatalf("a rejected revocation changed the current link: %#v err=%v", resolution, err)
	}

	outcome, err := personlink.Revoke(ctx, provider, subject, "person-0042", "hr-sync-job", "leaver-1")
	if err != nil || outcome != personlink.RevokeRevoked {
		t.Fatalf("revocation: outcome=%q err=%v", outcome, err)
	}

	resolution, err = personlink.Resolve(ctx, provider, subject, clock(now))
	if err != nil {
		t.Fatalf("a revocation must be a denial, not an error: %v", err)
	}
	if resolution.Outcome != personlink.OutcomeDenied || resolution.Reason != personlink.ReasonUnknownSubject {
		t.Fatalf("after revocation: %#v", resolution)
	}

	// Re-sending the revocation is idempotent.
	outcome, err = personlink.Revoke(ctx, provider, subject, "person-0042", "hr-sync-job", "leaver-1")
	if err != nil || outcome != personlink.RevokeNotFound {
		t.Fatalf("re-sent revocation: outcome=%q err=%v", outcome, err)
	}

	// The history survives: the row is still there, marked revoked.
	var rows, revoked int
	if err := provider.Pool.QueryRow(ctx,
		"SELECT count(*), count(*) FILTER (WHERE revoked) FROM "+provider.TableName()).Scan(&rows, &revoked); err != nil {
		t.Fatal(err)
	}
	if rows != 1 || revoked != 1 {
		t.Fatalf("rows=%d revoked=%d want 1/1: the revoked row must be kept", rows, revoked)
	}

	// A new link may be created after the revocation.
	result, err := personlink.Provision(ctx, provider, personlink.ProvisionRequest{
		Subject:  subject,
		PersonID: "person-0043",
		Actor:    "hr-sync-job",
		Basis:    "rehire-2026-12",
	}, clock(now))
	if err != nil || result.Outcome != personlink.ProvisionCreated {
		t.Fatalf("relink after revocation: %#v err=%v", result, err)
	}
}

// The table refuses a row whose subject kind is not the authorization subject,
// and a record that does not name who decided. This is a schema constraint, not
// only a Go check, so a direct writer cannot bypass it.
func TestProviderSchemaRejectsInconsistentRows(t *testing.T) {
	provider := openProvider(t)
	ctx := context.Background()
	table := provider.TableName()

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
func TestProviderExpiredLinksOccupyTheSlotUntilRevoked(t *testing.T) {
	provider := openProvider(t)
	ctx := context.Background()

	if _, err := personlink.Provision(ctx, provider, personlink.ProvisionRequest{
		Subject:  subject,
		PersonID: "person-0042",
		NotAfter: now.Add(time.Minute),
		Actor:    "hr-sync-job",
		Basis:    "personnel-record-2026-12-0042",
	}, clock(now)); err != nil {
		t.Fatal(err)
	}

	before, err := personlink.Resolve(ctx, provider, subject, clock(now))
	if err != nil || !before.Linked() {
		t.Fatalf("before expiry: %#v err=%v", before, err)
	}

	atExpiry := now.Add(time.Minute)
	after, err := personlink.Resolve(ctx, provider, subject, clock(atExpiry))
	if err != nil {
		t.Fatalf("at expiry the denial must not be an error: %v", err)
	}
	if after.Outcome != personlink.OutcomeDenied || after.Reason != personlink.ReasonUnknownSubject {
		t.Fatalf("at expiry: %#v", after)
	}

	// The expired row still occupies the slot: the partial unique index cannot
	// evaluate the caller's clock. An explicit revocation is required.
	result, err := personlink.Provision(ctx, provider, personlink.ProvisionRequest{
		Subject:  subject,
		PersonID: "person-0043",
		Actor:    "hr-sync-job",
		Basis:    "personnel-record-2026-12-0043",
	}, clock(atExpiry))
	if err != nil {
		t.Fatal(err)
	}
	if result.Outcome != personlink.ProvisionRefused {
		t.Fatalf("an expired but unrevoked row blocks a new link at this layer: %#v", result)
	}
}

// The provider does not interpret the organization model: a person_id that does
// not exist anywhere is stored and resolved as an opaque string. Whether it
// exists is the organization owner's check, not this layer's.
func TestProviderDoesNotInterpretTheOrganizationModel(t *testing.T) {
	provider := openProvider(t)
	ctx := context.Background()

	const neverExisting = "person-that-does-not-exist-in-any-org-table"
	result, err := personlink.Provision(ctx, provider, personlink.ProvisionRequest{
		Subject:  subject,
		PersonID: neverExisting,
		Actor:    "hr-sync-job",
		Basis:    "personnel-record-2026-12-9999",
	}, clock(now))
	if err != nil || result.Outcome != personlink.ProvisionCreated {
		t.Fatalf("this layer stores an opaque person identity: %#v err=%v", result, err)
	}
	resolution, err := personlink.Resolve(ctx, provider, subject, clock(now))
	if err != nil || !resolution.Linked() {
		t.Fatalf("resolution=%#v err=%v", resolution, err)
	}
	if resolution.Link.PersonID != neverExisting {
		t.Fatalf("person=%q", resolution.Link.PersonID)
	}
}

// A provider that is not configured fails closed instead of silently writing
// somewhere else.
func TestProviderFailsClosedWhenNotConfigured(t *testing.T) {
	var provider Provider
	if _, err := provider.AppendPersonLink(context.Background(), personlink.PersonLink{}, "hr", "b"); err == nil {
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
func TestProviderKeepsStoreFailuresAsExecutionErrors(t *testing.T) {
	var provider Provider
	resolution, err := personlink.Resolve(context.Background(), provider, subject, clock(now))
	if err == nil {
		t.Fatal("an unconfigured provider must surface as an execution error")
	}
	if resolution.Outcome == personlink.OutcomeDenied {
		t.Fatal("a store failure must not be reported as a denial")
	}
}

var _ personlink.Store = Provider{}
var _ personlink.ProvisionStore = Provider{}
var _ personlink.RevokeStore = Provider{}
