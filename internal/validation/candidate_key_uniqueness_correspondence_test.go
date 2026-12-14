package validation

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// candidateKeyWorld builds the smallest world that reaches the check: one Data
// with a candidate key over one attribute, and a mapping that stores that
// attribute. The unique constraint is what the test varies.
func candidateKeyWorld(constraints []persistence.UniqueConstraintMapping) ir.World {
	dataID := core.CanonicalID("sales.order")
	codeID := core.CanonicalID("sales.order.code")
	return ir.World{
		Semantics: []semantic.Namespace{{
			Data: []semantic.Data{{
				ID: dataID,
				Attributes: []semantic.Attribute{{
					ID:     codeID,
					Symbol: "code",
				}},
				CandidateKeys: []semantic.CandidateKey{{
					ID:         core.CanonicalID("sales.order.order_code"),
					Symbol:     "OrderCode",
					Attributes: []core.CanonicalID{codeID},
				}},
			}},
		}},
		Persistence: []persistence.Mapping{{
			ID:           core.CanonicalID("sales_core.order"),
			SemanticData: dataID,
			Table:        "public.ck_order",
			Columns: []persistence.ColumnMapping{{
				Attribute:   codeID,
				Column:      "code",
				Storage:     persistence.StorageVarchar,
				Nullability: persistence.Required,
			}},
			UniqueConstraints: constraints,
		}},
	}
}

// A candidate key no unique constraint carries is reported: the meaning says
// which attributes identify a row and the database accepts duplicates.
func TestCandidateKeyIsReportedWithoutAUniqueConstraint(t *testing.T) {
	w := candidateKeyWorld(nil)
	out := ValidateCandidateKeyUniquenessCorrespondence(w)
	if len(out) != 1 {
		t.Fatalf("diagnostics=%d, want one", len(out))
	}
	if out[0].Code != "CANDIDATE_KEY_NOT_CARRIED_BY_STORAGE" {
		t.Fatalf("code=%q", out[0].Code)
	}
	if out[0].Severity != Warning {
		t.Fatalf("severity=%v, want a warning: a legacy table may carry duplicate rows", out[0].Severity)
	}
	if !strings.Contains(out[0].Message, "sales.order.code") {
		t.Fatalf("message=%q, want the attribute named", out[0].Message)
	}
}

// A unique constraint over the key's attributes carries it, so nothing is
// reported. The order the declaration wrote the attributes in does not matter.
func TestCandidateKeyIsNotReportedWithAMatchingUniqueConstraint(t *testing.T) {
	w := candidateKeyWorld([]persistence.UniqueConstraintMapping{{
		Name:       "order_code_unique",
		Attributes: []core.CanonicalID{core.CanonicalID("sales.order.code")},
	}})
	if out := ValidateCandidateKeyUniquenessCorrespondence(w); len(out) != 0 {
		t.Fatalf("diagnostics=%v, want none when a unique constraint carries the key", out)
	}
}

// A unique constraint over different attributes does not carry this key, so the
// key is still reported. A check that accepted any constraint would pass a
// mapping whose UNIQUE has nothing to do with the declared identity.
func TestCandidateKeyIsReportedWhenTheUniqueConstraintSpansOtherAttributes(t *testing.T) {
	w := candidateKeyWorld([]persistence.UniqueConstraintMapping{{
		Name:       "something_else",
		Attributes: []core.CanonicalID{core.CanonicalID("sales.order.other")},
	}})
	if out := ValidateCandidateKeyUniquenessCorrespondence(w); len(out) != 1 {
		t.Fatalf("diagnostics=%v, want one: the constraint spans other attributes", out)
	}
}

// A Data with no persistence mapping is not reported: there is no table, so
// there is nothing the key fails to reach.
func TestCandidateKeyIsNotReportedWithoutATable(t *testing.T) {
	w := candidateKeyWorld(nil)
	w.Persistence = nil
	if out := ValidateCandidateKeyUniquenessCorrespondence(w); len(out) != 0 {
		t.Fatalf("diagnostics=%v, want none when no mapping realizes the Data", out)
	}
}

// A key that spans an attribute the mapping does not store is not reported: the
// mapping cannot express that combination, so the absence is a property of its
// coverage, which its own checks speak about.
func TestCandidateKeyIsNotReportedWhenTheMappingDoesNotStoreIt(t *testing.T) {
	w := candidateKeyWorld(nil)
	w.Semantics[0].Data[0].CandidateKeys[0].Attributes = []core.CanonicalID{
		core.CanonicalID("sales.order.code"),
		core.CanonicalID("sales.order.notStored"),
	}
	if out := ValidateCandidateKeyUniquenessCorrespondence(w); len(out) != 0 {
		t.Fatalf("diagnostics=%v, want none for a key the mapping cannot store", out)
	}
}
