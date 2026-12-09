package migration_test

import (
	"testing"

	"tei/internal/database/migration"
	"tei/internal/database/realization"
	"tei/internal/database/schemadiff"
	"tei/internal/environment"
)

// The correspondence table (`internal/typemapping`) names a physical type for
// every provider it discusses, and the evidence record
// (plan/evidence/STORAGE_TYPE_IS_NOT_A_PROVIDER_GUARANTEE_2026-12-07 §10)
// states a precise scope:
//
//	provider    DDL SQL   schema snapshot   row read        row write
//	postgres    yes       yes               production      production
//	sqlite      yes       yes               tests only      tests only
//	oracle      REFUSED   yes               reference tool  tests only
//	mysql       REFUSED   REFUSED           none            none
//
// Two of those cells are checkable here and are the ones a reader is most
// likely to assume work: Oracle and MySQL cannot render DDL. The expectation is
// written from the measured product behaviour (`tei desired-schema -provider
// oracle -format sql` prints "migration SQL rendering is not implemented for
// provider \"oracle\""), not from reading the switch.
func TestOnlyPostgresAndSQLiteRenderMigrationSQL(t *testing.T) {
	// An empty diff is enough: the provider switch is consulted before any
	// statement form matters, so this asks "does this provider have a renderer"
	// rather than "can it render a particular change".
	empty := schemadiff.Diff{}

	for _, provider := range []environment.DatabaseProvider{
		environment.ProviderPostgres,
		environment.ProviderSQLite,
	} {
		if _, err := migration.Render(provider, empty); err != nil {
			t.Errorf("%s has a renderer in the measured scope but refused: %v", provider, err)
		}
	}

	for _, provider := range []environment.DatabaseProvider{
		environment.ProviderOracle,
		environment.ProviderMySQL,
	} {
		_, err := migration.Render(provider, empty)
		if err == nil {
			t.Fatalf("%s rendered migration SQL; the measured scope says only postgres and sqlite do", provider)
		}
		if want := "migration SQL rendering is not implemented for provider"; !contains(err.Error(), want) {
			t.Errorf("%s was refused for a different reason than having no renderer: %v", provider, err)
		}
	}
}

// TestOracleHasARealizationPolicyButNoRenderer pins the asymmetry that makes the
// correspondence table's Oracle column reachable without being executable: the
// policy resolves physical types (so `desired-schema -provider oracle -format
// json` answers), but no SQL renderer turns those into statements.
func TestOracleHasARealizationPolicyButNoRenderer(t *testing.T) {
	if _, err := realization.PolicyFor(environment.ProviderOracle); err != nil {
		t.Fatalf("Oracle has no realization policy, so its physical types are not resolvable at all: %v", err)
	}
	if _, err := migration.Render(environment.ProviderOracle, schemadiff.Diff{}); err == nil {
		t.Fatal("Oracle now renders migration SQL; the evidence record says it cannot")
	}
}

// TestMySQLHasNoRealizationPolicy pins that MySQL has a SQL dialect but not a
// physical realization: `internal/database/sqlgen/mysql` exists, and
// `realization.PolicyFor` refuses it.
func TestMySQLHasNoRealizationPolicy(t *testing.T) {
	if _, err := realization.PolicyFor(environment.ProviderMySQL); err == nil {
		t.Fatal("MySQL now has a realization policy; the evidence record says it has none")
	}
}

func contains(haystack, needle string) bool {
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			return true
		}
	}
	return false
}
