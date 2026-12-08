package validation

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// primaryKeyNullabilityWorld builds a mapping whose primary key column has the
// given nullability.
func primaryKeyNullabilityWorld(nullability persistence.Nullability) ir.World {
	id := core.CanonicalID("sales.order.id")
	return ir.World{
		Semantics: []semantic.Namespace{{
			Data: []semantic.Data{{
				ID:         core.CanonicalID("sales.order"),
				Attributes: []semantic.Attribute{{ID: id, Symbol: "id"}},
			}},
		}},
		Persistence: []persistence.Mapping{{
			ID:           core.CanonicalID("sales_core.order"),
			SemanticData: core.CanonicalID("sales.order"),
			Table:        "public.pk_order",
			Columns: []persistence.ColumnMapping{{
				Attribute:   id,
				Column:      "id",
				Storage:     persistence.StorageInt64,
				Nullability: nullability,
			}},
			PrimaryKey: []core.CanonicalID{id},
		}},
	}
}

// A primary key column the mapping declares optional is reported. PostgreSQL
// refuses to build such a table, so an author who runs only `tei validate` ships
// a workspace one provider rejects.
func TestPrimaryKeyNullableIsReportedWhenTheColumnAllowsNull(t *testing.T) {
	w := primaryKeyNullabilityWorld(persistence.Optional)
	out := ValidatePrimaryKeyNullability(w)
	if len(out) != 1 {
		t.Fatalf("diagnostics=%d, want one", len(out))
	}
	if out[0].Code != "PERSISTENCE_PRIMARY_KEY_NULLABLE" {
		t.Fatalf("code=%q", out[0].Code)
	}
	if out[0].Severity != Warning {
		t.Fatalf("severity=%v, want a warning: a provider may read a nullable key its own way", out[0].Severity)
	}
	if !strings.Contains(out[0].Message, "public.pk_order") {
		t.Fatalf("message=%q, want the table named", out[0].Message)
	}
}

// A required primary key column is what every provider expects, so nothing is
// reported.
func TestPrimaryKeyNullableIsNotReportedWhenTheColumnIsRequired(t *testing.T) {
	w := primaryKeyNullabilityWorld(persistence.Required)
	if out := ValidatePrimaryKeyNullability(w); len(out) != 0 {
		t.Fatalf("diagnostics=%v, want none", out)
	}
}

// A column that is not part of the primary key may be nullable without
// complaint: only the key itself carries no NULL.
func TestPrimaryKeyNullableIsNotReportedForANonKeyColumn(t *testing.T) {
	w := primaryKeyNullabilityWorld(persistence.Required)
	w.Persistence[0].Columns = append(w.Persistence[0].Columns, persistence.ColumnMapping{
		Attribute:   core.CanonicalID("sales.order.memo"),
		Column:      "memo",
		Storage:     persistence.StorageVarchar,
		Nullability: persistence.Optional,
	})
	if out := ValidatePrimaryKeyNullability(w); len(out) != 0 {
		t.Fatalf("diagnostics=%v, want none for a nullable non-key column", out)
	}
}

// A mapping with no primary key declares no key, so there is no key column to
// report.
func TestPrimaryKeyNullableIsNotReportedWithoutAPrimaryKey(t *testing.T) {
	w := primaryKeyNullabilityWorld(persistence.Optional)
	w.Persistence[0].PrimaryKey = nil
	if out := ValidatePrimaryKeyNullability(w); len(out) != 0 {
		t.Fatalf("diagnostics=%v, want none when the mapping declares no primary key", out)
	}
}
