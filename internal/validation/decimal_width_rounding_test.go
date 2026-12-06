package validation

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/database"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// A decimal column that declares precision and scale gets a rounding rule the
// semantic declaration never states. Measured on PostgreSQL 17.12:
//
//	numeric(6,2)  stores 1.2345 as 1.23    (silent rounding, no error)
//	numeric(12,3) stores 1.2345 as 1.235   (silent rounding)
//	numeric       stores 1.2345 as 1.2345  (no width, no rounding)
//	numeric(6,2)  refuses 10000.00         (numeric field overflow)
//
// The cases below are written from the rule: a column that declares a width
// rounds, a bare decimal does not, and a non-decimal column has no width at all.
const decimalWidthRoundsValues = "DECIMAL_WIDTH_ROUNDS_VALUES"

func decimalWorld(storage persistence.StorageType, precision, scale *int) ir.World {
	columns := []persistence.ColumnMapping{{
		Attribute:   "probe.record.amount",
		Column:      "amount",
		Storage:     storage,
		Nullability: persistence.Optional,
		Precision:   precision,
		Scale:       scale,
	}}
	return ir.World{
		Semantics: []semantic.Namespace{{
			ID: "std",
			Types: []semantic.Type{
				{ID: "std.decimal", Symbol: "Decimal", Kind: semantic.TypePrimitive},
				{ID: "std.text", Symbol: "Text", Kind: semantic.TypePrimitive},
			},
		}, {
			ID: "probe",
			Data: []semantic.Data{{
				ID: "probe.record",
				Attributes: []semantic.Attribute{{
					ID: "probe.record.amount", Symbol: "amount", TypeRef: "std.decimal",
				}},
			}},
		}},
		Databases: []database.Database{{
			ID: "probe_store", Kind: "relational", Ownership: database.OwnershipManagedHere,
			SemanticUses: []core.CanonicalID{"probe"},
		}},
		Persistence: []persistence.Mapping{{
			ID: "probe_store.record", Database: "probe_store",
			SemanticData: "probe.record", Table: "public.record",
			Columns:    columns,
			PrimaryKey: []core.CanonicalID{"probe.record.amount"},
		}},
	}
}

func intPtr(v int) *int { return &v }

func TestADecimalColumnWithADeclaredWidthRounds(t *testing.T) {
	cases := []struct {
		name      string
		storage   persistence.StorageType
		precision *int
		scale     *int
		warned    bool
	}{
		{"decimal(6,2) has a rounding rule", persistence.StorageDecimal, intPtr(6), intPtr(2), true},
		{"decimal(12,3) has a rounding rule", persistence.StorageDecimal, intPtr(12), intPtr(3), true},
		{"a bare decimal has no width, so it rounds nothing", persistence.StorageDecimal, nil, nil, false},
		{"varchar holds no decimal width", persistence.StorageVarchar, nil, nil, false},
		{"text holds no decimal width", persistence.StorageText, nil, nil, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			count := 0
			for _, diagnostic := range Validate(decimalWorld(c.storage, c.precision, c.scale)) {
				if diagnostic.Code != decimalWidthRoundsValues {
					continue
				}
				count++
				if diagnostic.Severity != Warning {
					t.Fatalf("a declared width is refused as %v; it is a legitimate choice and must be a warning", diagnostic.Severity)
				}
				if !strings.Contains(diagnostic.Message, "amount") {
					t.Fatalf("the warning does not name the column: %s", diagnostic.Message)
				}
				if c.precision != nil && !strings.Contains(diagnostic.Message, "rounds values beyond that width") {
					t.Fatalf("the warning does not say the column rounds: %s", diagnostic.Message)
				}
			}
			want := 0
			if c.warned {
				want = 1
			}
			if count != want {
				t.Fatalf("reported %d times, want %d", count, want)
			}
		})
	}
}

// TestADeclaredDecimalWidthIsAcceptedWithoutAnError pins that the check does not
// turn a legitimate fixed width into a failure. A legacy column or a provider
// limit may state a width on purpose, and the mapping wins for the DDL.
func TestADeclaredDecimalWidthIsAcceptedWithoutAnError(t *testing.T) {
	for _, diagnostic := range Validate(decimalWorld(persistence.StorageDecimal, intPtr(6), intPtr(2))) {
		if diagnostic.Severity == Error {
			t.Fatalf("a declared decimal width is an error: %s: %s", diagnostic.Code, diagnostic.Message)
		}
	}
}

// TestTheDecimalWidthCheckIsSilentForAWorkspaceWithoutWidths keeps the normal
// case quiet: a workspace that declares no decimal width must validate without
// this warning.
func TestTheDecimalWidthCheckIsSilentForAWorkspaceWithoutWidths(t *testing.T) {
	for _, diagnostic := range Validate(decimalWorld(persistence.StorageDecimal, nil, nil)) {
		if diagnostic.Code == decimalWidthRoundsValues {
			t.Fatalf("a bare decimal was reported: %s", diagnostic.Message)
		}
	}
}
