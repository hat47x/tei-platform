package validation

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// constraintNameLengthWorld builds a mapping carrying the given unique-constraint
// and foreign-key names.
func constraintNameLengthWorld(uniqueName, foreignKeyName string) ir.World {
	return ir.World{
		Semantics: []semantic.Namespace{{
			Data: []semantic.Data{{ID: core.CanonicalID("sales.order")}},
		}},
		Persistence: []persistence.Mapping{{
			ID:           core.CanonicalID("sales_core.order"),
			SemanticData: core.CanonicalID("sales.order"),
			Table:        "public.long_order",
			UniqueConstraints: []persistence.UniqueConstraintMapping{{
				Name:       uniqueName,
				Attributes: []core.CanonicalID{core.CanonicalID("sales.order.code")},
			}},
			ForeignKeys: []persistence.ForeignKeyMapping{{
				Name:              foreignKeyName,
				Attributes:        []core.CanonicalID{core.CanonicalID("sales.order.code")},
				ReferencedMapping: core.CanonicalID("sales_core.other"),
			}},
		}},
	}
}

// A declared unique-constraint name longer than PostgreSQL accepts is reported.
// PostgreSQL refuses to build the table, so an author who runs only
// `tei validate` ships a workspace one provider rejects.
func TestConstraintNameTooLongIsReportedForAUniqueConstraint(t *testing.T) {
	long := "u_" + strings.Repeat("x", 70)
	out := ValidateDeclaredConstraintNameLength(constraintNameLengthWorld(long, ""))
	if len(out) != 1 {
		t.Fatalf("diagnostics=%d, want one", len(out))
	}
	if out[0].Code != "PERSISTENCE_CONSTRAINT_NAME_TOO_LONG" {
		t.Fatalf("code=%q", out[0].Code)
	}
	if out[0].Severity != Warning {
		t.Fatalf("severity=%v, want a warning: the limit is PostgreSQL's, not the meaning's", out[0].Severity)
	}
	if !strings.Contains(out[0].Message, "unique constraint") {
		t.Fatalf("message=%q, want the declaration kind named", out[0].Message)
	}
}

// A declared foreign-key name longer than PostgreSQL accepts is reported too:
// the provider refuses both kinds.
func TestConstraintNameTooLongIsReportedForAForeignKey(t *testing.T) {
	long := "fk_" + strings.Repeat("x", 70)
	out := ValidateDeclaredConstraintNameLength(constraintNameLengthWorld("", long))
	if len(out) != 1 {
		t.Fatalf("diagnostics=%d, want one", len(out))
	}
	if !strings.Contains(out[0].Message, "foreign key") {
		t.Fatalf("message=%q, want the declaration kind named", out[0].Message)
	}
}

// A name at the limit is accepted: PostgreSQL's limit is inclusive of 63 bytes.
func TestConstraintNameAtTheLimitIsNotReported(t *testing.T) {
	atLimit := strings.Repeat("x", 63)
	if out := ValidateDeclaredConstraintNameLength(constraintNameLengthWorld(atLimit, "")); len(out) != 0 {
		t.Fatalf("diagnostics=%v, want none for a name of exactly 63 bytes", out)
	}
}

// An undeclared name is left to the provider's naming policy, which generates one
// within the limit, so nothing is reported.
func TestConstraintNameTooLongIsNotReportedWithoutADeclaredName(t *testing.T) {
	if out := ValidateDeclaredConstraintNameLength(constraintNameLengthWorld("", "")); len(out) != 0 {
		t.Fatalf("diagnostics=%v, want none when no name is declared", out)
	}
}
