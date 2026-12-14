package database_test

import (
	"testing"

	"tei/internal/environment"
	"tei/internal/plugin/database"
)

// The evidence record about SQLite
// (plan/evidence/STORAGE_TYPE_IS_NOT_A_PROVIDER_GUARANTEE_2026-12-07) states a
// scope it would be easy to forget: SQLite's DDL generation IS composed in
// production, but reading and writing ROWS on SQLite is not. The measured
// moment-spelling behaviour (a bound time.Time landing as Go's String() form)
// therefore describes the provider, not a live product path.
//
// This test pins the half of that statement that is checkable here: SQLite has
// a registered dialect, so `tei desired-schema -provider sqlite` can build DDL.
// The other half (no composed row read/write) is established by finding no
// non-test composition, which is recorded in the evidence document with the
// search that established it rather than asserted here.
//
// The registry's contents are measured, not assumed: it holds exactly
// PostgreSQL and SQLite. Oracle has a realization policy but no dialect in this
// registry, so `desired-schema -provider oracle` is answered by a different
// path. The expected list below is the measured one.
func TestSQLiteHasARegisteredDialect(t *testing.T) {
	registry := database.NewDialectRegistry()
	if _, err := registry.Get(environment.ProviderSQLite); err != nil {
		t.Fatalf("SQLite has no registered dialect, so desired-schema cannot build its DDL: %v", err)
	}
	if _, err := registry.Get(environment.ProviderPostgres); err != nil {
		t.Fatalf("PostgreSQL has no registered dialect: %v", err)
	}

	providers := registry.Providers()
	if len(providers) != 2 {
		t.Fatalf("the dialect registry lists %d providers (%v); the measured shape is 2", len(providers), providers)
	}
	seen := map[environment.DatabaseProvider]bool{}
	for _, provider := range providers {
		seen[provider] = true
	}
	for _, want := range []environment.DatabaseProvider{
		environment.ProviderSQLite,
		environment.ProviderPostgres,
	} {
		if !seen[want] {
			t.Errorf("the dialect registry does not list %s", want)
		}
	}
	// Oracle is deliberately absent from this registry. If it is added, the
	// evidence record's statement about which providers have a composed DDL
	// path has to be revisited.
	if seen[environment.ProviderOracle] {
		t.Logf("Oracle is now in the dialect registry; the provider-guarantee evidence record says it is not")
	}
}
