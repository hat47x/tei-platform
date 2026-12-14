package validation

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// requiredNullabilityWorld builds the smallest world that reaches the check: one
// attribute whose Required flag is under test, and a mapping column whose
// nullability is under test.
func requiredNullabilityWorld(required bool, nullability persistence.Nullability) ir.World {
	attributeID := core.CanonicalID("sales.order.memo")
	return ir.World{
		Semantics: []semantic.Namespace{{
			Data: []semantic.Data{{
				ID: core.CanonicalID("sales.order"),
				Attributes: []semantic.Attribute{{
					ID:       attributeID,
					Symbol:   "memo",
					Required: required,
				}},
			}},
		}},
		Persistence: []persistence.Mapping{{
			ID:           core.CanonicalID("sales_core.order"),
			SemanticData: core.CanonicalID("sales.order"),
			Table:        "public.rg_order",
			Columns: []persistence.ColumnMapping{{
				Attribute:   attributeID,
				Column:      "memo",
				Storage:     persistence.StorageVarchar,
				Nullability: nullability,
			}},
		}},
	}
}

// A required attribute on a column that allows NULL is reported: the meaning
// requires a value the database does not require.
func TestRequiredIsReportedWhenTheColumnAllowsNull(t *testing.T) {
	w := requiredNullabilityWorld(true, persistence.Optional)
	out := ValidateRequiredNullabilityCorrespondence(w)
	if len(out) != 1 {
		t.Fatalf("diagnostics=%d, want one", len(out))
	}
	if out[0].Code != "REQUIRED_NOT_CARRIED_BY_STORAGE" {
		t.Fatalf("code=%q", out[0].Code)
	}
	if out[0].Severity != Warning {
		t.Fatalf("severity=%v, want a warning: the mapping is the database-owned decision", out[0].Severity)
	}
	if !strings.Contains(out[0].Message, "memo") {
		t.Fatalf("message=%q, want the attribute named", out[0].Message)
	}
}

// A required attribute on a required column agrees with itself, so nothing is
// reported.
func TestRequiredIsNotReportedWhenTheColumnCarriesIt(t *testing.T) {
	w := requiredNullabilityWorld(true, persistence.Required)
	if out := ValidateRequiredNullabilityCorrespondence(w); len(out) != 0 {
		t.Fatalf("diagnostics=%v, want none when the column carries the requirement", out)
	}
}

// An attribute that states nothing, on a column that requires a value, is not
// reported. A column may be stricter than the meaning on purpose, and the
// meaning states no requirement the column would fail to carry. This is the
// shape the reference workspace has: no semantic `required`, every key column
// physically `required`.
func TestRequiredIsNotReportedWhenTheAttributeStatesNothing(t *testing.T) {
	w := requiredNullabilityWorld(false, persistence.Required)
	if out := ValidateRequiredNullabilityCorrespondence(w); len(out) != 0 {
		t.Fatalf("diagnostics=%v, want none: the meaning states no requirement", out)
	}
}

// A column with no attribute behind it is not this check's business.
func TestRequiredIsNotReportedWithoutAnAttribute(t *testing.T) {
	w := requiredNullabilityWorld(true, persistence.Optional)
	w.Persistence[0].Columns[0].Attribute = core.CanonicalID("sales.order.notDeclared")
	if out := ValidateRequiredNullabilityCorrespondence(w); len(out) != 0 {
		t.Fatalf("diagnostics=%v, want none for a column no attribute declares", out)
	}
}
