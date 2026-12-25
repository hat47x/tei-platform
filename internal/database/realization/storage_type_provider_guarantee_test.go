package realization_test

import (
	"testing"

	"tei/internal/database/persistence"
	"tei/internal/database/realization"
	"tei/internal/environment"
)

// The correspondence table (`internal/typemapping`) speaks about TEI's storage
// types: `int64`, `varchar`, `text`, `datetime-tz`, `date`, `decimal`, `json`,
// `boolean`. Those are TEI's vocabulary, not a promise about what a provider
// creates. Measured by reading each provider's realization policy:
//
//	postgres: int8 | varchar | text | timestamptz | date | numeric | jsonb | bool
//	oracle:   NUMBER(19) | VARCHAR2(255) | CLOB | TIMESTAMP WITH TIME ZONE |
//	          DATE | NUMBER | CLOB | NUMBER(1)
//	sqlite:   INTEGER | TEXT | TEXT | TEXT | TEXT | TEXT | TEXT | INTEGER
//
// So SQLite puts six of the eight storage types in the same `TEXT` column type,
// and Oracle puts `json` in a CLOB and `boolean` in a number. The table's
// `exact` / `declared-convention` labels describe what happens when a column OF
// THE NAMED TYPE exists; they say nothing about a provider whose realized type
// is something else. This test pins that difference so the table is not read as
// a provider guarantee.
//
// The consequence of a SQLite decimal living in a TEXT column is measured
// separately (`plan/evidence/STORAGE_TYPE_IS_NOT_A_PROVIDER_GUARANTEE_2026-12-07`):
// `'10' < '9'` is true there and `ORDER BY` puts `10` before `9`.
func TestStorageTypeIsNotAProviderGuarantee(t *testing.T) {
	cases := []struct {
		provider environment.DatabaseProvider
		storage  persistence.StorageType
		want     string
	}{
		{environment.ProviderPostgres, persistence.StorageDecimal, "pg_catalog.numeric"},
		{environment.ProviderOracle, persistence.StorageDecimal, "NUMBER"},
		// The one that matters most: a SQLite decimal is a TEXT column, so the
		// numeric comparison a rule expects is a string comparison.
		{environment.ProviderSQLite, persistence.StorageDecimal, "TEXT"},
		{environment.ProviderOracle, persistence.StorageBoolean, "NUMBER(1)"},
		{environment.ProviderSQLite, persistence.StorageBoolean, "INTEGER"},
		// Oracle has no JSON type, so a JSON column is a CLOB.
		{environment.ProviderOracle, persistence.StorageJSON, "CLOB"},
	}
	for _, c := range cases {
		policy, err := realization.PolicyFor(c.provider)
		if err != nil {
			t.Fatalf("%s has no policy: %v", c.provider, err)
		}
		got, err := policy.PhysicalType(c.storage)
		if err != nil {
			t.Fatalf("%s %s: %v", c.provider, c.storage, err)
		}
		if got != c.want {
			t.Errorf("%s %s = %q, want %q", c.provider, c.storage, got, c.want)
		}
	}
}

// TestOnlyPostgresGivesEveryStorageTypeItsOwnPhysicalType states the measured
// shape rather than leaving it implied: PostgreSQL maps all eight storage types
// to distinct physical types, the other providers do not.
func TestOnlyPostgresGivesEveryStorageTypeItsOwnPhysicalType(t *testing.T) {
	all := []persistence.StorageType{
		persistence.StorageInt64, persistence.StorageVarchar, persistence.StorageText,
		persistence.StorageDateTimeTZ, persistence.StorageDate, persistence.StorageDecimal,
		persistence.StorageJSON, persistence.StorageBoolean,
	}
	for _, provider := range []environment.DatabaseProvider{
		environment.ProviderPostgres, environment.ProviderOracle, environment.ProviderSQLite,
	} {
		policy, err := realization.PolicyFor(provider)
		if err != nil {
			t.Fatalf("%s has no policy: %v", provider, err)
		}
		seen := map[string][]persistence.StorageType{}
		refused := map[persistence.StorageType]bool{}
		for _, storage := range all {
			physical, err := policy.PhysicalType(storage)
			if err != nil {
				// A provider may decline a storage it cannot realize honestly. That
				// is a refusal, not a collapse: it takes the storage out of the
				// comparison instead of mapping it onto someone else's type.
				refused[storage] = true
				continue
			}
			seen[physical] = append(seen[physical], storage)
		}
		if len(refused) > 0 {
			t.Logf("%s refuses %v", provider, refused)
		}
		collapsed := 0
		for physical, kinds := range seen {
			if len(kinds) > 1 {
				collapsed++
				t.Logf("%s collapses %v into %q", provider, kinds, physical)
			}
		}
		if provider == environment.ProviderPostgres {
			if len(refused) != 0 {
				t.Errorf("PostgreSQL refuses %v; it realizes every storage type", refused)
			}
			if collapsed != 0 {
				t.Errorf("PostgreSQL collapsed %d storage types onto a shared physical type; "+
					"the measured shape is that it gives each one its own", collapsed)
			}
		}
		if provider != environment.ProviderPostgres && collapsed == 0 {
			t.Errorf("%s no longer collapses any storage type; "+
				"the measured shape and the evidence record say it does", provider)
		}
	}
}
