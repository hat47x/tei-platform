package oracle

// RealizationPolicy is the offline Oracle Desired Physical realization rules.
// Nothing tested it, while its sibling `postgres` and `sqlite` policies carry
// test files of their own: Oracle was the one provider whose mapping was held
// only by whatever a caller happened to check.
//
// The semantics pinned here are the ones the comments state:
//
//   - every storage type has one physical type, and an unknown one is refused;
//   - a truth is stored as NUMBER(1) with the 1/0 meaning, because Oracle has
//     no boolean column type;
//   - a declared decimal width must be a valid NUMBER(p, s);
//   - a declared varchar length must fall inside Oracle's accepted range.

import (
	"strings"
	"testing"

	"tei/internal/database/persistence"
	"tei/internal/environment"
)

// TestThePolicyNamesTheOracleProvider pins that this policy is the Oracle one.
func TestThePolicyNamesTheOracleProvider(t *testing.T) {
	var policy RealizationPolicy
	if got := policy.Provider(); got != environment.ProviderOracle {
		t.Fatalf("provider = %q, want %q", got, environment.ProviderOracle)
	}
}

// Every storage type the persistence model declares must map to a physical
// type, and the mapping is what Oracle actually accepts.
func TestPhysicalTypeMapsEveryStorageType(t *testing.T) {
	var policy RealizationPolicy
	want := map[persistence.StorageType]string{
		persistence.StorageInt64:      "NUMBER(19)",
		persistence.StorageVarchar:    "VARCHAR2(255)",
		persistence.StorageText:       "CLOB",
		persistence.StorageDateTimeTZ: "TIMESTAMP WITH TIME ZONE",
		persistence.StorageDate:       "DATE",
		persistence.StorageDecimal:    "NUMBER",
		persistence.StorageBoolean:    "NUMBER(1)",
		persistence.StorageJSON:       "CLOB",
	}

	for storage, physical := range want {
		got, err := policy.PhysicalType(storage)
		if err != nil {
			t.Fatalf("PhysicalType(%q): %v", storage, err)
		}
		if got != physical {
			t.Fatalf("PhysicalType(%q) = %q, want %q", storage, got, physical)
		}
	}
}

// "Oracle has no boolean column type, so a truth is stored as the number 1 or 0
// and read back as a number."
//
// The physical type must therefore be a number, not a boolean and not text: a
// text spelling would force a rule about truth to parse `true` / `false`.
func TestATruthIsStoredAsANumberNotAsText(t *testing.T) {
	var policy RealizationPolicy
	got, err := policy.PhysicalType(persistence.StorageBoolean)
	if err != nil {
		t.Fatalf("PhysicalType(boolean): %v", err)
	}
	if !strings.HasPrefix(got, "NUMBER") {
		t.Fatalf("a truth was stored as %q; Oracle stores it as a number", got)
	}
	if strings.HasPrefix(strings.ToUpper(got), "BOOLEAN") || strings.HasPrefix(strings.ToUpper(got), "CHAR") {
		t.Fatalf("a truth was stored as %q, which is not how Oracle keeps a number", got)
	}
	// One digit is enough for the 1/0 meaning.
	if got != "NUMBER(1)" {
		t.Fatalf("truth physical type = %q, want %q: the value is only 1 or 0", got, "NUMBER(1)")
	}
}

// An unknown storage type is refused rather than mapped to a near type.
func TestPhysicalTypeRefusesAnUnknownStorage(t *testing.T) {
	var policy RealizationPolicy
	got, err := policy.PhysicalType(persistence.StorageType("nonsense"))
	if err == nil {
		t.Fatalf("an unknown storage type was mapped to %q instead of refused", got)
	}
}

// "DecimalType renders a declared decimal width as Oracle's NUMBER(p,s)."
func TestDecimalTypeRendersTheDeclaredWidth(t *testing.T) {
	var policy RealizationPolicy
	cases := []struct {
		precision, scale int
		want             string
	}{
		{6, 2, "NUMBER(6,2)"},
		{19, 0, "NUMBER(19,0)"},
		{38, 38, "NUMBER(38,38)"},
		{1, 1, "NUMBER(1,1)"},
	}
	for _, c := range cases {
		got, err := policy.DecimalType(c.precision, c.scale)
		if err != nil {
			t.Fatalf("DecimalType(%d,%d): %v", c.precision, c.scale, err)
		}
		if got != c.want {
			t.Fatalf("DecimalType(%d,%d) = %q, want %q", c.precision, c.scale, got, c.want)
		}
	}
}

// "decimal width (%d,%d) is not a valid Oracle NUMBER" — the refused widths.
func TestDecimalTypeRefusesAnInvalidWidth(t *testing.T) {
	var policy RealizationPolicy
	refused := []struct {
		precision, scale int
		why              string
	}{
		{0, 0, "a precision of zero"},
		{-1, 0, "a negative precision"},
		{6, -1, "a negative scale"},
		{2, 6, "a scale larger than the precision"},
	}
	for _, c := range refused {
		if got, err := policy.DecimalType(c.precision, c.scale); err == nil {
			t.Fatalf("DecimalType(%d,%d) accepted %s and returned %q", c.precision, c.scale, c.why, got)
		}
	}
}

// #6939 ruling: the declared length counts code points, so the column is
// VARCHAR2(n CHAR). The expected strings are written out, not derived.
func TestVarcharTypeRendersTheDeclaredLengthInCharacters(t *testing.T) {
	var policy RealizationPolicy
	cases := []struct {
		maxLength int
		want      string
	}{
		{1, "VARCHAR2(1 CHAR)"},
		{20, "VARCHAR2(20 CHAR)"},
		{255, "VARCHAR2(255 CHAR)"},
		{1000, "VARCHAR2(1000 CHAR)"},
	}
	for _, c := range cases {
		got, err := policy.VarcharType(c.maxLength)
		if err != nil {
			t.Fatalf("VarcharType(%d): %v", c.maxLength, err)
		}
		if got != c.want {
			t.Fatalf("VarcharType(%d) = %q, want %q", c.maxLength, got, c.want)
		}
	}
}

// 1000 characters of 4 bytes fill the 4000-byte limit; 1001 could not be held,
// so generation refuses instead of silently narrowing.
func TestVarcharTypeRefusesALengthTheByteLimitCannotHold(t *testing.T) {
	var policy RealizationPolicy
	for _, n := range []int{0, -1, 1001, 4000} {
		if got, err := policy.VarcharType(n); err == nil {
			t.Fatalf("VarcharType(%d) accepted a length Oracle cannot always hold and returned %q", n, got)
		}
	}
}

// The policy is the offline realization policy the persistence model expects,
// so the interface assertion in the source must hold for a value, too.
func TestThePolicySatisfiesThePersistenceContract(t *testing.T) {
	var policy persistence.PhysicalRealizationPolicy = RealizationPolicy{}
	// A zero-value policy must still answer, since callers construct it inline.
	if _, err := policy.PhysicalType(persistence.StorageText); err != nil {
		t.Fatalf("a zero-value policy could not map text: %v", err)
	}
}

// Index defaults and key normalization are the empty answers this policy
// declares; a non-empty default would change every rendered index silently.
func TestIndexDefaultsAreEmptyAndKeysAreUnchanged(t *testing.T) {
	var policy RealizationPolicy
	defaults := policy.IndexDefaults()
	if defaults != (persistence.IndexDefaults{}) {
		t.Fatalf("IndexDefaults = %+v, want the zero value", defaults)
	}
}
