package database

import (
	"strings"
	"testing"

	"tei/internal/environment"
)

// docs/plugins.md said `DialectRegistry` hands back `postgres` / `sqlite` /
// `mysql`. Measured, it does not: `NewDialectRegistry` registers PostgreSQL and
// SQLite, and MySQL is reachable only by a caller who registers an adapter
// itself (`SampleMySQLPlugin.Register` shows that pattern).
//
// The document is the place a reader learns what the registry gives them, so the
// sentence has to match the default registry. This test asks the registry the
// product builds for each provider the document names, and states which ones a
// caller gets without registering anything.
//
// The expectation is written from the default registry's construction, not from
// the document: `NewDialectRegistry` names PostgreSQL and SQLite in its body, and
// nothing in the package registers MySQL on a caller's behalf.
func TestTheDefaultRegistryRegistersExactlyPostgresAndSQLite(t *testing.T) {
	registry := NewDialectRegistry()

	// The two providers a caller gets without doing anything.
	for _, provider := range []environment.DatabaseProvider{
		environment.ProviderPostgres,
		environment.ProviderSQLite,
	} {
		if _, err := registry.Get(provider); err != nil {
			t.Errorf("the default registry does not hand back %s, so the plugin docs would be wrong the other way: %v", provider, err)
		}
	}

	// MySQL is the provider the document used to claim. It has an adapter in
	// `internal/database/sqlgen/mysql`, but the default registry does not select
	// it; a caller that wants it registers it, as `SampleMySQLPlugin` does. If
	// this starts succeeding, the document may name it again.
	if _, err := registry.Get(environment.ProviderMySQL); err == nil {
		t.Errorf("the default registry now hands back mysql; update docs/plugins.md and this expectation together")
	} else if !strings.Contains(err.Error(), "no dialect adapter registered") {
		t.Errorf("the refusal for mysql does not say no adapter is registered: %v", err)
	}
}
