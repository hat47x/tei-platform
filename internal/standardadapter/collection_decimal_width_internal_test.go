package standardadapter

import (
	"errors"
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
)

// Expectations come from the declaration (#8363: owner decision 2026-12-12 and
// the 2026-12-15 re-acceptance), not from the code: a decimal(12,2) attribute
// accepts text whose VALUE fits 10 integer digits and 2 places. 2.500 is the
// value 2.5 and fits; 2.505 would be rounded by the database and is refused; a
// text without a digit is no number. validateDetailRows is pure and runs before
// the DELETE, so a refusal here writes nothing. (The SQLite World cannot read a
// decimal detail set back, so this is tested at the validator, not via Invoke.)
func decimalDetail(precision, scale *int) persistence.Mapping {
	return persistence.Mapping{
		ID: "m.detail", SemanticData: "d.detail",
		PrimaryKey: []core.CanonicalID{"d.detail.id"},
		Columns: []persistence.ColumnMapping{
			{Attribute: "d.detail.id", Storage: persistence.StorageInt64, Nullability: persistence.Required},
			{Attribute: "d.detail.parent", Storage: persistence.StorageInt64, Nullability: persistence.Required},
			{Attribute: "d.detail.amount", Storage: persistence.StorageDecimal, Nullability: persistence.Optional, Precision: precision, Scale: scale},
		},
	}
}

func validateAmount(detail persistence.Mapping, amount string) error {
	return validateDetailRows(detail, "d.detail.parent", int64(1), []any{
		map[string]any{"d.detail.id": int64(1), "d.detail.amount": amount},
	})
}

func TestADecimalThatDoesNotFitTheDeclaredWidthIsRefused(t *testing.T) {
	p, s := 12, 2
	for _, amount := range []string{"2.505", "10000000000.00", "-10000000000", ".", "+.", "-.", ""} {
		err := validateAmount(decimalDetail(&p, &s), amount)
		var refusal *CollectionInputError
		if !errors.As(err, &refusal) || refusal.Code != "COLLECTION_INPUT_VALUE_TYPE" {
			t.Errorf("%q: err=%v, want COLLECTION_INPUT_VALUE_TYPE", amount, err)
		}
	}
}

func TestADecimalThatFitsTheDeclaredWidthIsAccepted(t *testing.T) {
	p, s := 12, 2
	for _, amount := range []string{"2.500", "7.00", "9999999999.99", "-0.00", "007.1", "5"} {
		if err := validateAmount(decimalDetail(&p, &s), amount); err != nil {
			t.Errorf("%q fits decimal(12,2) but was refused: %v", amount, err)
		}
	}
	// A bare decimal declares no width: only the digit rule applies.
	if err := validateAmount(decimalDetail(nil, nil), "2.505"); err != nil {
		t.Errorf("a bare decimal has no width to violate: %v", err)
	}
	if err := validateAmount(decimalDetail(nil, nil), "."); err == nil {
		t.Errorf("a text without a digit must be refused even for a bare decimal")
	}
}
