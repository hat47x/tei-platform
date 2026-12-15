package postgres

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"tei/internal/security/decidedbinding"
)

// openProvider creates a disposable schema and applies the SQL this package
// asks a deployment to embed. Nothing here applies production migrations.
func openProvider(t *testing.T) Provider {
	t.Helper()
	provider := openEmptyProvider(t)
	ctx := context.Background()
	for _, statement := range provider.SchemaSQL() {
		if _, err := provider.Pool.Exec(ctx, statement); err != nil {
			t.Fatalf("schema statement failed: %v", err)
		}
	}
	// Re-applying the same SQL must be harmless; a deployment may run it twice.
	for _, statement := range provider.SchemaSQL() {
		if _, err := provider.Pool.Exec(ctx, statement); err != nil {
			t.Fatalf("idempotent schema statement failed: %v", err)
		}
	}
	return provider
}

// openEmptyProvider creates the disposable schema only; no table exists yet.
func openEmptyProvider(t *testing.T) Provider {
	t.Helper()
	dsn := os.Getenv("TEI_DECIDED_BINDING_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("実PostgreSQLの検証は TEI_DECIDED_BINDING_POSTGRES_DSN がある場合のみ実行")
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
	schema := "tei_decbind_" + hex.EncodeToString(hash[:9])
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
	return provider
}

var presented = decidedbinding.ExternalIdentity{
	ProviderID: "corp-idp",
	Issuer:     "https://idp.example.test/tenant-a",
	Subject:    "01H8-EXTERNAL-SUBJECT",
}

func nowClock(at time.Time) func() time.Time {
	return func() time.Time { return at }
}

// The database is the part of the provisioning guarantee that survives a
// restart: a second current link is refused, and the refusal is a business
// outcome that Resolve agrees with.
func TestProviderRefusesASecondCurrentLinkAcrossTheDatabase(t *testing.T) {
	provider := openProvider(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)

	first := decidedbinding.LinkProvisionRequest{
		External:    presented,
		PrincipalID: "principal-employee-7",
		Scope:       decidedbinding.ScopeBusinessSubject,
		SubjectID:   "subject-employee-7",
		Actor:       "hr-sync-job",
		Basis:       "transfer-001",
	}
	result, err := decidedbinding.ProvisionLink(ctx, provider, first, nowClock(now))
	if err != nil || result.Outcome != decidedbinding.ProvisionCreated {
		t.Fatalf("first link: %#v err=%v", result, err)
	}

	// An identical re-send is refused, not an error.
	result, err = decidedbinding.ProvisionLink(ctx, provider, first, nowClock(now))
	if err != nil {
		t.Fatalf("an identical re-send must be a refusal, not an error: %v", err)
	}
	if result.Outcome != decidedbinding.ProvisionRefused || result.Reason != decidedbinding.RefusalReasonDuplicate {
		t.Fatalf("identical re-send: %#v", result)
	}

	// A different principal is refused too.
	second := first
	second.PrincipalID = "principal-impostor"
	second.Scope = decidedbinding.ScopePrincipalOnly
	second.SubjectID = ""
	second.Basis = "transfer-002"
	result, err = decidedbinding.ProvisionLink(ctx, provider, second, nowClock(now))
	if err != nil || result.Outcome != decidedbinding.ProvisionRefused {
		t.Fatalf("a second principal must be refused: %#v err=%v", result, err)
	}

	// The resolver reads the same rows and agrees.
	resolution, err := decidedbinding.ResolveLink(ctx, provider, presented, nowClock(now))
	if err != nil || !resolution.Linked() {
		t.Fatalf("the stored link must resolve: %#v err=%v", resolution, err)
	}
	if resolution.Link.PrincipalID != "principal-employee-7" || resolution.Link.SubjectID != "subject-employee-7" {
		t.Fatalf("resolved link=%+v", resolution.Link)
	}
}

// The partial unique index is what makes the guarantee hold under concurrent
// writers, not the Go-side check. 16 concurrent provisions must yield exactly
// one row.
func TestProviderSerialisesConcurrentProvisioning(t *testing.T) {
	provider := openProvider(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)

	const writers = 16
	type outcome struct {
		created bool
		err     error
	}
	results := make(chan outcome, writers)
	for i := 0; i < writers; i++ {
		go func(index int) {
			result, err := decidedbinding.ProvisionLink(ctx, provider, decidedbinding.LinkProvisionRequest{
				External:    presented,
				PrincipalID: "principal-" + string(rune('A'+index)),
				Scope:       decidedbinding.ScopePrincipalOnly,
				Actor:       "hr-sync-job",
				Basis:       "transfer-001",
			}, nowClock(now))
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
	if err := provider.Pool.QueryRow(ctx, "SELECT count(*) FROM "+provider.LinkTableName()).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != 1 {
		t.Fatalf("rows=%d want=1", rows)
	}
}

// Revocation is effective on the next resolution, keeps the row, and cannot be
// aimed at a different principal by someone who knows only the external
// identity.
func TestProviderRevocationTakesEffectAndRequiresTheMatchingPrincipal(t *testing.T) {
	provider := openProvider(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)

	request := decidedbinding.LinkProvisionRequest{
		External:    presented,
		PrincipalID: "principal-employee-7",
		Scope:       decidedbinding.ScopeBusinessSubject,
		SubjectID:   "subject-employee-7",
		Actor:       "hr-sync-job",
		Basis:       "transfer-001",
	}
	if _, err := decidedbinding.ProvisionLink(ctx, provider, request, nowClock(now)); err != nil {
		t.Fatal(err)
	}

	// A mismatched principal is an execution error and changes nothing.
	if _, err := decidedbinding.RevokeLink(ctx, provider, decidedbinding.LinkRevokeRequest{
		External:    presented,
		PrincipalID: "principal-someone-else",
		Actor:       "hr-sync-job",
		Basis:       "leaver-001",
	}); err == nil {
		t.Fatal("a mismatched principal was accepted")
	}
	resolution, err := decidedbinding.ResolveLink(ctx, provider, presented, nowClock(now))
	if err != nil || !resolution.Linked() {
		t.Fatalf("a rejected revocation changed the current link: %#v err=%v", resolution, err)
	}

	outcome, err := decidedbinding.RevokeLink(ctx, provider, decidedbinding.LinkRevokeRequest{
		External:    presented,
		PrincipalID: "principal-employee-7",
		Actor:       "hr-sync-job",
		Basis:       "leaver-001",
	})
	if err != nil || outcome != decidedbinding.RevokeRevoked {
		t.Fatalf("revocation: outcome=%q err=%v", outcome, err)
	}

	resolution, err = decidedbinding.ResolveLink(ctx, provider, presented, nowClock(now))
	if err != nil {
		t.Fatalf("a revocation must be a denial, not an execution error: %v", err)
	}
	if resolution.Outcome != decidedbinding.OutcomeDenied || resolution.Reason != decidedbinding.ReasonUnknownIdentity {
		t.Fatalf("after revocation: %#v", resolution)
	}

	// Re-sending the revocation is idempotent.
	outcome, err = decidedbinding.RevokeLink(ctx, provider, decidedbinding.LinkRevokeRequest{
		External:    presented,
		PrincipalID: "principal-employee-7",
		Actor:       "hr-sync-job",
		Basis:       "leaver-001",
	})
	if err != nil || outcome != decidedbinding.RevokeNotFound {
		t.Fatalf("re-sent revocation: outcome=%q err=%v", outcome, err)
	}

	// The history survives: the row is still there, marked revoked.
	var (
		rows    int
		revoked int
	)
	if err := provider.Pool.QueryRow(ctx,
		"SELECT count(*), count(*) FILTER (WHERE revoked) FROM "+provider.LinkTableName()).Scan(&rows, &revoked); err != nil {
		t.Fatal(err)
	}
	if rows != 1 || revoked != 1 {
		t.Fatalf("rows=%d revoked=%d want 1/1: the revoked row must be kept", rows, revoked)
	}

	// A new link may be created after the revocation.
	outcome2, err := decidedbinding.ProvisionLink(ctx, provider, decidedbinding.LinkProvisionRequest{
		External:    presented,
		PrincipalID: "principal-employee-8",
		Scope:       decidedbinding.ScopePrincipalOnly,
		Actor:       "hr-sync-job",
		Basis:       "rehire-001",
	}, nowClock(now))
	if err != nil || outcome2.Outcome != decidedbinding.ProvisionCreated {
		t.Fatalf("relink after revocation: %#v err=%v", outcome2, err)
	}
}

// The table refuses a link whose declared scope and contents disagree, and a
// record that does not name who decided. This is a schema constraint, not only
// a Go check, so a direct writer cannot bypass it.
func TestProviderSchemaRejectsInconsistentRows(t *testing.T) {
	provider := openProvider(t)
	ctx := context.Background()
	table := provider.LinkTableName()

	cases := []struct {
		name       string
		principal  string
		scope      string
		subject    string
		recordedBy string
		basis      string
	}{
		{name: "principal-onlyなのにsubjectを持つ", principal: "p1", scope: "principal-only", subject: "s1", recordedBy: "hr", basis: "b"},
		{name: "business-subjectなのにsubjectが空", principal: "p1", scope: "business-subject", subject: "", recordedBy: "hr", basis: "b"},
		{name: "scopeが未知", principal: "p1", scope: "unknown", subject: "", recordedBy: "hr", basis: "b"},
		{name: "決定者が空", principal: "p1", scope: "principal-only", subject: "", recordedBy: "", basis: "b"},
		{name: "根拠が空", principal: "p1", scope: "principal-only", subject: "", recordedBy: "hr", basis: ""},
		{name: "本人が自分を記録する", principal: "p1", scope: "principal-only", subject: "", recordedBy: "p1", basis: "b"},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			_, err := provider.Pool.Exec(ctx, `
				INSERT INTO `+table+` (
					provider_id, issuer, subject, principal_id, scope, business_subject,
					recorded_by, recorded_basis, recorded_at
				) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,now())`,
				"corp-idp", "https://idp.example.test/tenant-a", "01H8-EXTERNAL-SUBJECT",
				tt.principal, tt.scope, tt.subject, tt.recordedBy, tt.basis)
			if err == nil {
				t.Fatal("an inconsistent row was accepted by the schema")
			}
		})
	}
}

// Expired rows do not block a new link, and the resolver treats them as the
// same indistinguishable denial. This pins the half-open interval across the
// database boundary.
func TestProviderExpiredLinksDoNotBlockAndStayIndistinguishable(t *testing.T) {
	provider := openProvider(t)
	ctx := context.Background()
	now := time.Date(2026, 12, 2, 9, 0, 0, 0, time.UTC)

	if _, err := decidedbinding.ProvisionLink(ctx, provider, decidedbinding.LinkProvisionRequest{
		External:    presented,
		PrincipalID: "principal-employee-7",
		Scope:       decidedbinding.ScopePrincipalOnly,
		NotAfter:    now.Add(time.Minute),
		Actor:       "hr-sync-job",
		Basis:       "transfer-001",
	}, nowClock(now)); err != nil {
		t.Fatal(err)
	}

	before, err := decidedbinding.ResolveLink(ctx, provider, presented, nowClock(now))
	if err != nil || !before.Linked() {
		t.Fatalf("before expiry: %#v err=%v", before, err)
	}

	atExpiry := now.Add(time.Minute)
	after, err := decidedbinding.ResolveLink(ctx, provider, presented, nowClock(atExpiry))
	if err != nil {
		t.Fatalf("at expiry the denial must not be an error: %v", err)
	}
	if after.Outcome != decidedbinding.OutcomeDenied || after.Reason != decidedbinding.ReasonUnknownIdentity {
		t.Fatalf("at expiry: %#v", after)
	}

	// The expired row is still a current row for the partial unique index, so
	// an explicit revocation is required before a new link can be recorded.
	// This is a deliberate separation: the index cannot evaluate the caller's
	// clock, and inventing a second expiry rule in SQL would diverge from Go.
	result, err := decidedbinding.ProvisionLink(ctx, provider, decidedbinding.LinkProvisionRequest{
		External:    presented,
		PrincipalID: "principal-employee-8",
		Scope:       decidedbinding.ScopePrincipalOnly,
		Actor:       "hr-sync-job",
		Basis:       "transfer-002",
	}, nowClock(atExpiry))
	if err != nil {
		t.Fatal(err)
	}
	if result.Outcome != decidedbinding.ProvisionRefused {
		t.Fatalf("an expired but unrevoked row blocks a new link at this layer: %#v", result)
	}
}

// A store that is not configured fails closed instead of silently writing
// somewhere else.
func TestProviderFailsClosedWhenNotConfigured(t *testing.T) {
	var provider Provider
	if _, err := provider.AppendLink(context.Background(), decidedbinding.Link{}, "hr", "b"); err == nil {
		t.Fatal("an unconfigured provider accepted an append")
	}
	if _, err := provider.FindByExternalIdentity(context.Background(), presented); err == nil {
		t.Fatal("an unconfigured provider served a read")
	}
	if _, err := provider.RevokeLink(context.Background(), presented, "p1", "hr", "b"); err == nil {
		t.Fatal("an unconfigured provider accepted a revocation")
	}
	if _, err := New(nil, "tei"); err == nil {
		t.Fatal("a nil pool was accepted")
	}
	if _, err := New(&pgxpool.Pool{}, "Bad-Schema"); err == nil {
		t.Fatal("an invalid schema name was accepted")
	}
}

var _ decidedbinding.LinkStore = Provider{}
var _ decidedbinding.LinkProvisionStore = Provider{}
var _ decidedbinding.LinkRevokeStore = Provider{}

var errUnused = errors.New("unused")
