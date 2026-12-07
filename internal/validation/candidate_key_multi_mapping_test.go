package validation

import (
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
)

// A Data may carry more than one persistence mapping, and every table that
// stores it must make the candidate key unique on its own. Checking only the
// first mapping reported nothing for a second table that allowed duplicates —
// measured: two mappings of one Data, the first with `primary-key` over the key
// and the second with no primary key and no unique constraint, validated `ok`
// and the old check was silent.
func TestCandidateKeyIsReportedForASecondMappingThatDoesNotCarryIt(t *testing.T) {
	w := candidateKeyWorld(nil)
	// The first mapping carries the key through its primary key.
	w.Persistence[0].PrimaryKey = []core.CanonicalID{core.CanonicalID("sales.order.code")}
	// A second mapping of the same Data stores the attribute but declares
	// neither a primary key over it nor a unique constraint.
	w.Persistence = append(w.Persistence, persistence.Mapping{
		ID:           core.CanonicalID("sales_core.order_copy"),
		SemanticData: core.CanonicalID("sales.order"),
		Table:        "public.ck_order_copy",
		Columns: []persistence.ColumnMapping{{
			Attribute:   core.CanonicalID("sales.order.code"),
			Column:      "code",
			Storage:     persistence.StorageVarchar,
			Nullability: persistence.Required,
		}},
	})
	out := ValidateCandidateKeyUniquenessCorrespondence(w)
	if len(out) != 1 {
		t.Fatalf("diagnostics=%d, want one for the second table: %v", len(out), out)
	}
	if !containsString(out[0].Message, "ck_order_copy") {
		t.Fatalf("message=%q, want the table that does not carry the key named", out[0].Message)
	}
}

// Once every mapping carries the key, nothing is reported.
func TestCandidateKeyIsNotReportedWhenEveryMappingCarriesIt(t *testing.T) {
	w := candidateKeyWorld(nil)
	w.Persistence[0].PrimaryKey = []core.CanonicalID{core.CanonicalID("sales.order.code")}
	w.Persistence = append(w.Persistence, persistence.Mapping{
		ID:           core.CanonicalID("sales_core.order_copy"),
		SemanticData: core.CanonicalID("sales.order"),
		Table:        "public.ck_order_copy",
		Columns: []persistence.ColumnMapping{{
			Attribute:   core.CanonicalID("sales.order.code"),
			Column:      "code",
			Storage:     persistence.StorageVarchar,
			Nullability: persistence.Required,
		}},
		PrimaryKey: []core.CanonicalID{core.CanonicalID("sales.order.code")},
	})
	if out := ValidateCandidateKeyUniquenessCorrespondence(w); len(out) != 0 {
		t.Fatalf("diagnostics=%v, want none when every mapping carries the key", out)
	}
}
