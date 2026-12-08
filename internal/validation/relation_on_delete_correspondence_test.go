package validation

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// worldWithOnDeleteRelation builds the smallest world that reaches the check:
// one Data with a relation that states a policy, and a persistence mapping for
// that Data so the relation has a table the policy would have to reach.
func worldWithOnDeleteRelation(policy string) ir.World {
	dataID := core.CanonicalID("sales.order_line")
	relationID := core.CanonicalID("sales.order_line.order")
	var relations []semantic.Relation
	if policy != "" {
		relations = append(relations, semantic.Relation{
			ID:       relationID,
			Symbol:   "order",
			Target:   core.CanonicalID("sales.order"),
			OnDelete: policy,
		})
	}
	return ir.World{
		Semantics: []semantic.Namespace{{
			Data: []semantic.Data{{
				ID:        dataID,
				Relations: relations,
			}},
		}},
		Persistence: []persistence.Mapping{{
			ID:           core.CanonicalID("sales_core.order_line"),
			SemanticData: dataID,
			Table:        "public.od_order_line",
		}},
	}
}

// A relation that states a policy the database never carries is reported. The
// claim under test is the measured one: no foreign key type has a field for the
// policy, and the DDL emits no on delete clause.
func TestOnDeleteIsReportedWhenNoPhysicalLayerCarriesIt(t *testing.T) {
	for _, policy := range []string{"cascade", "restrict", "preserve"} {
		t.Run(policy, func(t *testing.T) {
			w := worldWithOnDeleteRelation(policy)
			out := ValidateRelationOnDeleteCorrespondence(w)
			if len(out) != 1 {
				t.Fatalf("diagnostics=%d, want one for on-delete %q", len(out), policy)
			}
			if out[0].Code != "ON_DELETE_NOT_CARRIED_BY_STORAGE" {
				t.Fatalf("code=%q", out[0].Code)
			}
			if out[0].Severity != Warning {
				t.Fatalf("severity=%v, want a warning: the declaration is valid meaning", out[0].Severity)
			}
			if !strings.Contains(out[0].Message, string(policy)) {
				t.Fatalf("message=%q, want the policy named", out[0].Message)
			}
		})
	}
}

// A relation that states no policy is not reported: nobody declared anything,
// so nothing fails to carry it.
func TestOnDeleteIsNotReportedWithoutADeclaration(t *testing.T) {
	w := worldWithOnDeleteRelation("")
	if out := ValidateRelationOnDeleteCorrespondence(w); len(out) != 0 {
		t.Fatalf("diagnostics=%v, want none without a declaration", out)
	}
}

// A relation whose Data has no persistence mapping is not reported: there is no
// table, so there is nothing the policy fails to reach. Reporting it would tell
// an author to fix a layer that does not exist yet.
func TestOnDeleteIsNotReportedWithoutATable(t *testing.T) {
	w := worldWithOnDeleteRelation("cascade")
	w.Persistence = nil
	if out := ValidateRelationOnDeleteCorrespondence(w); len(out) != 0 {
		t.Fatalf("diagnostics=%v, want none when no mapping realizes the Data", out)
	}
}
