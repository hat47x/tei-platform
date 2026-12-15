package realization

import (
	"strings"
	"testing"

	"tei/internal/database/persistence"
	"tei/internal/database/providers/oracle"
	"tei/internal/database/providers/postgres"
)

// Both providers render a declared length, and a length that cannot be carried
// is an error rather than a silently dropped constraint. Expected strings are
// each provider's documented varchar type: PostgreSQL varchar(n), Oracle
// VARCHAR2(n CHAR), which counts characters like the declaration does.
func TestProviderVarcharTypeFollowsTheDeclaredLength(t *testing.T) {
	pg, err := (postgres.RealizationPolicy{}).VarcharType(20)
	if err != nil {
		t.Fatalf("postgres VarcharType(20): %v", err)
	}
	if pg != "pg_catalog.varchar(20)" {
		t.Fatalf("postgres=%q, want pg_catalog.varchar(20)", pg)
	}
	ora, err := (oracle.RealizationPolicy{}).VarcharType(20)
	if err != nil {
		t.Fatalf("oracle VarcharType(20): %v", err)
	}
	if ora != "VARCHAR2(20 CHAR)" {
		t.Fatalf("oracle=%q, want VARCHAR2(20 CHAR)", ora)
	}
}

// A bare varchar keeps the type both providers already had. Adding the width
// path must not change what an undeclared column becomes.
//
// The two providers differ here and the difference is pinned, not smoothed over:
// PostgreSQL's bare varchar carries no length, while Oracle's existing choice is
// VARCHAR2(255). A bare column is not a column with no constraint on Oracle, and
// writing the test to expect one would hide that.
func TestBareVarcharIsUnchangedByTheWidthPath(t *testing.T) {
	got, err := (postgres.RealizationPolicy{}).PhysicalType(persistence.StorageVarchar)
	if err != nil || got != "pg_catalog.varchar" {
		t.Fatalf("postgres bare varchar=%q err=%v", got, err)
	}
	got, err = (oracle.RealizationPolicy{}).PhysicalType(persistence.StorageVarchar)
	if err != nil || got != "VARCHAR2(255)" {
		t.Fatalf("oracle bare varchar=%q err=%v, want the existing VARCHAR2(255)", got, err)
	}
}

// A length outside the provider's accepted range is refused. Dropping it would
// let a Source declare a constraint the database never enforces, which is the
// exact failure the declaration is meant to prevent.
func TestProviderVarcharTypeRefusesALengthItCannotCarry(t *testing.T) {
	for _, tc := range []struct {
		name    string
		length  int
		policy  persistence.PhysicalRealizationPolicy
		wantErr string
	}{
		{"postgres zero", 0, postgres.RealizationPolicy{}, "outside 1..10485760"},
		{"postgres past the limit", 10485761, postgres.RealizationPolicy{}, "outside 1..10485760"},
		{"oracle zero", 0, oracle.RealizationPolicy{}, "outside 1..1000"},
		{"oracle past the limit", 1001, oracle.RealizationPolicy{}, "outside 1..1000"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := tc.policy.VarcharType(tc.length)
			if err == nil {
				t.Fatalf("%d was accepted as %q", tc.length, got)
			}
			if got != "" {
				t.Fatalf("a refused length still produced %q", got)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("error=%v, want it to mention %q", err, tc.wantErr)
			}
		})
	}
}

// The boundaries themselves are accepted: PostgreSQL's documented maximum and
// Oracle's documented maximum both render.
func TestProviderVarcharTypeAcceptsItsMaximum(t *testing.T) {
	if got, err := (postgres.RealizationPolicy{}).VarcharType(10485760); err != nil || got != "pg_catalog.varchar(10485760)" {
		t.Fatalf("postgres at its maximum=%q err=%v", got, err)
	}
	if got, err := (oracle.RealizationPolicy{}).VarcharType(1000); err != nil || got != "VARCHAR2(1000 CHAR)" {
		t.Fatalf("oracle at its maximum=%q err=%v", got, err)
	}
}
