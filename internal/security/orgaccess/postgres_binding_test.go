package orgaccess_test

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"tei/internal/security/identitylink"
	identitypostgres "tei/internal/security/identitylink/postgres"
	"tei/internal/security/orgaccess"
	orgpostgres "tei/internal/security/orgperson/postgres"
	"tei/internal/security/personlink"
	personpostgres "tei/internal/security/personlink/postgres"
)

// TestResolvePersonAgainstRealPostgres binds the three real providers to the
// orgaccess resolution boundary. It runs only when TEI_ORGACCESS_PG_DSN names
// an isolated disposable database. SKIP is not a pass; the local run that
// produced the design-document evidence set the DSN explicitly.
func TestResolvePersonAgainstRealPostgres(t *testing.T) {
	dsn := os.Getenv("TEI_ORGACCESS_PG_DSN")
	if dsn == "" {
		t.Skip("TEI_ORGACCESS_PG_DSN is not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer pool.Close()

	schema := fmt.Sprintf("orgaccess_it_%d", time.Now().UnixNano())
	if _, err := pool.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatalf("create schema: %v", err)
	}
	defer func() {
		_, _ = pool.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
	}()

	if _, err := pool.Exec(ctx, "CREATE TABLE "+schema+".person (person_id text PRIMARY KEY)"); err != nil {
		t.Fatalf("create person table: %v", err)
	}
	if _, err := pool.Exec(ctx, "INSERT INTO "+schema+".person (person_id) VALUES ('person-01')"); err != nil {
		t.Fatalf("insert person: %v", err)
	}

	identityProvider, err := identitypostgres.New(pool, schema)
	if err != nil {
		t.Fatalf("identity provider: %v", err)
	}
	for _, statement := range identityProvider.SchemaSQL() {
		if _, err := pool.Exec(ctx, statement); err != nil {
			t.Fatalf("identity schema: %v", err)
		}
	}
	personProvider, err := personpostgres.New(pool, schema)
	if err != nil {
		t.Fatalf("person provider: %v", err)
	}
	for _, statement := range personProvider.SchemaSQL() {
		if _, err := pool.Exec(ctx, statement); err != nil {
			t.Fatalf("person schema: %v", err)
		}
	}
	directory, err := orgpostgres.New(pool, schema, "person", "person_id")
	if err != nil {
		t.Fatalf("directory: %v", err)
	}

	external := identitylink.ExternalIdentity{
		ProviderID: "corporate-oidc",
		Issuer:     "https://idp.example.test",
		Subject:    "subject-01",
	}
	asOf := time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC)
	link := identitylink.Link{
		ExternalIdentity: external,
		PrincipalID:      "principal-01",
		Scope:            identitylink.ScopeBusinessSubject,
		SubjectID:        "subject-01",
	}
	if duplicated, err := identityProvider.AppendLink(ctx, link, "admin-01", "it-provision"); err != nil || duplicated {
		t.Fatalf("append identity link: duplicated=%v err=%v", duplicated, err)
	}
	person := personlink.PersonLink{
		Subject:  personlink.Subject{Kind: personlink.SubjectAuthorization, ID: "subject-01"},
		PersonID: "person-01",
	}
	if duplicated, err := personProvider.AppendPersonLink(ctx, person, "admin-01", "it-provision"); err != nil || duplicated {
		t.Fatalf("append person link: duplicated=%v err=%v", duplicated, err)
	}

	resolution, err := orgaccess.ResolvePerson(ctx, identityProvider, personProvider, directory, external,
		func() time.Time { return asOf })
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if resolution.Outcome != orgaccess.PersonResolved || resolution.PersonID != "person-01" {
		t.Fatalf("resolved: %+v", resolution)
	}

	// A revoked identity link is one indistinguishable denial.
	if _, err := identityProvider.RevokeLink(ctx, external, "principal-01", "admin-01", "it-revoke"); err != nil {
		t.Fatalf("revoke identity link: %v", err)
	}
	resolution, err = orgaccess.ResolvePerson(ctx, identityProvider, personProvider, directory, external,
		func() time.Time { return asOf })
	if err != nil {
		t.Fatalf("resolve after identity revocation: %v", err)
	}
	if resolution.Outcome != orgaccess.PersonDenied || resolution.Reason != identitylink.ReasonUnknownIdentity {
		t.Fatalf("identity revocation: %+v", resolution)
	}

	// Re-provision with an exact-boundary NotAfter: still denied.
	expiring := link
	expiring.NotAfter = asOf
	if duplicated, err := identityProvider.AppendLink(ctx, expiring, "admin-01", "it-provision-2"); err != nil || duplicated {
		t.Fatalf("append expiring link: duplicated=%v err=%v", duplicated, err)
	}
	resolution, err = orgaccess.ResolvePerson(ctx, identityProvider, personProvider, directory, external,
		func() time.Time { return asOf })
	if err != nil {
		t.Fatalf("resolve expiring: %v", err)
	}
	if resolution.Outcome != orgaccess.PersonDenied {
		t.Fatalf("expiring link: %+v", resolution)
	}

	// A person link that points to a Person not in the organization is denied.
	missingExternal := identitylink.ExternalIdentity{
		ProviderID: "corporate-oidc",
		Issuer:     "https://idp.example.test",
		Subject:    "subject-02",
	}
	if duplicated, err := identityProvider.AppendLink(ctx, identitylink.Link{
		ExternalIdentity: missingExternal,
		PrincipalID:      "principal-02",
		Scope:            identitylink.ScopeBusinessSubject,
		SubjectID:        "subject-02",
	}, "admin-01", "it-provision-3"); err != nil || duplicated {
		t.Fatalf("append second identity link: duplicated=%v err=%v", duplicated, err)
	}
	if duplicated, err := personProvider.AppendPersonLink(ctx, personlink.PersonLink{
		Subject:  personlink.Subject{Kind: personlink.SubjectAuthorization, ID: "subject-02"},
		PersonID: "person-absent",
	}, "admin-01", "it-provision-3"); err != nil || duplicated {
		t.Fatalf("append second person link: duplicated=%v err=%v", duplicated, err)
	}
	resolution, err = orgaccess.ResolvePerson(ctx, identityProvider, personProvider, directory, missingExternal,
		func() time.Time { return asOf })
	if err != nil {
		t.Fatalf("resolve absent person: %v", err)
	}
	if resolution.Outcome != orgaccess.PersonDenied || resolution.Reason != "person_not_in_organization" {
		t.Fatalf("absent person: %+v", resolution)
	}
}
