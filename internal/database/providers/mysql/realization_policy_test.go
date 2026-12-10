package mysql

import (
	"testing"

	"tei/internal/database/persistence"
	"tei/internal/database/physical"
	"tei/internal/environment"
)

// The expectations in these tests are measurements, not guesses: each one was
// run against the fixture MySQL 8.4.11 (STRICT_TRANS_TABLES included) before
// it was written here, with the probe's output recorded in the comments.

func TestPhysicalTypeMapsTheEightStorageTypes(t *testing.T) {
	policy := RealizationPolicy{}
	cases := []struct {
		storage persistence.StorageType
		want    string
	}{
		// information_schema.COLUMNS reports bigint for a BIGINT column.
		{persistence.StorageInt64, "BIGINT"},
		// A bare varchar cannot keep a length MySQL would enforce: VARCHAR
		// requires one, so the bare case is TEXT (64 KiB), and a declared
		// length goes through VarcharType.
		{persistence.StorageVarchar, "TEXT"},
		{persistence.StorageText, "TEXT"},
		{persistence.StorageDate, "DATE"},
		// MySQL has no timezone-aware datetime: measured on 8.4.11, the string
		// 2026-03-31T12:34:56.789+09:00 stored in a DATETIME(6) column reads
		// back 2026-03-31 03:34:56.789000 — the instant is converted through
		// the session time zone and the offset is gone.
		{persistence.StorageDateTimeTZ, "DATETIME(6)"},
		// A bare DECIMAL in MySQL is DECIMAL(10,0): it keeps no fractional
		// digits, so 1.5 would not survive. DECIMAL(65,30) is the widest form
		// and the honest shape for a decimal with no declared width.
		{persistence.StorageDecimal, "DECIMAL(65,30)"},
		// TINYINT(1) stores 2 as 2 under the strict default: the type says what
		// is stored, not what a truth reader accepts.
		{persistence.StorageBoolean, "TINYINT(1)"},
		{persistence.StorageJSON, "JSON"},
	}
	for _, tc := range cases {
		got, err := policy.PhysicalType(tc.storage)
		if err != nil {
			t.Fatalf("%s: unexpected error: %v", tc.storage, err)
		}
		if got != tc.want {
			t.Fatalf("%s maps to %q, want %q", tc.storage, got, tc.want)
		}
	}
}

func TestVarcharTypeCarriesTheDeclaredLength(t *testing.T) {
	policy := RealizationPolicy{}
	got, err := policy.VarcharType(5)
	if err != nil {
		t.Fatal(err)
	}
	if got != "VARCHAR(5)" {
		t.Fatalf("varchar(5) maps to %q, want VARCHAR(5)", got)
	}
	// Measured on 8.4.11 under STRICT_TRANS_TABLES: a 10-character value in a
	// VARCHAR(5) column fails with error 1406 and the row is not stored. The
	// bound the declaration states is the bound the database applies — which is
	// why the policy carries the length instead of dropping it the way the
	// SQLite policy must.
	if got, err := policy.VarcharType(0); err == nil {
		t.Fatalf("varchar(0) was accepted: %q", got)
	}
}

func TestDecimalTypeCarriesTheDeclaredWidth(t *testing.T) {
	policy := RealizationPolicy{}
	got, err := policy.DecimalType(6, 2)
	if err != nil {
		t.Fatal(err)
	}
	if got != "DECIMAL(6,2)" {
		t.Fatalf("decimal(6,2) maps to %q, want DECIMAL(6,2)", got)
	}
	// Measured on 8.4.11: information_schema.COLUMNS reports decimal(6,2) for a
	// DECIMAL(6,2) column. The strict default does not protect the fractional
	// digits from rounding — 1.234 inserted into DECIMAL(6,2) stores 1.23 —
	// which is the declared-convention behaviour the type-mapping ledger
	// records; the declared width itself is carried.
	if got, err := policy.DecimalType(66, 0); err == nil {
		t.Fatalf("decimal(66,0) was accepted: %q", got)
	}
	if got, err := policy.DecimalType(6, 7); err == nil {
		t.Fatalf("decimal(6,7) was accepted: %q", got)
	}
}

func TestIndexDefaultsMatchWhatTheCatalogReports(t *testing.T) {
	policy := RealizationPolicy{}
	defaults := policy.IndexDefaults()
	// Measured on 8.4.11: SHOW INDEX reports Index_type = BTREE for an
	// ordinary secondary index.
	if defaults.Method != "BTREE" {
		t.Fatalf("index method %q, want BTREE", defaults.Method)
	}
}

func TestNormalizeIndexKeyFoldsMySQLDefaultNullPositions(t *testing.T) {
	policy := RealizationPolicy{}
	asc := policy.NormalizeIndexKey(newKey("x", "asc", "first"), "BTREE")
	if asc.Order != physical.IndexOrderDefault {
		t.Fatalf("ASC key order = %q", asc.Order)
	}
	desc := policy.NormalizeIndexKey(newKey("x", "desc", "last"), "BTREE")
	if desc.NullsOrder != physical.IndexNullsOrderDefault {
		t.Fatalf("DESC key nulls order = %q, want the default", desc.NullsOrder)
	}
	// MySQL cannot express a NULL position: ASC NULLS LAST stays as written so
	// the renderer can refuse it.
	unexpressible := policy.NormalizeIndexKey(newKey("x", "asc", "last"), "BTREE")
	if unexpressible.NullsOrder == physical.IndexNullsOrderDefault {
		t.Fatalf("ASC NULLS LAST was folded away; MySQL cannot express it and the renderer must refuse it")
	}
}

func TestProviderName(t *testing.T) {
	policy := RealizationPolicy{}
	if policy.Provider() != environment.ProviderMySQL {
		t.Fatalf("provider %q, want mysql", policy.Provider())
	}
}

func newKey(column, order, nulls string) (key physical.IndexKey) {
	key.Column = column
	key.Order = physical.IndexOrder(order)
	key.NullsOrder = physical.IndexNullsOrder(nulls)
	return key
}
